package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
)

// maxRelatedSummaries caps the related types one summary reports.
const maxRelatedSummaries = 4

// summarySeriesMonths is the longest monthly series a summary carries.
const summarySeriesMonths = 12

// GetRecordSummary returns the Record as GetRecord does (same Grant, row Scope
// and field masking) with a short account of the Record Types that link to it.
// A related type the caller may not read, or whose link field is above the
// caller's level, is left out silently. No view scope applies: the summary
// describes this one Record.
func (s recordService) GetRecordSummary(ctx context.Context, req *athenav1.GetRecordSummaryRequest) (res *athenav1.GetRecordSummaryResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "get_record_summary", req.GetRecordTypeKey())
	defer func() { end(err) }()
	one, err := s.GetRecord(ctx, &athenav1.GetRecordRequest{RecordTypeKey: req.GetRecordTypeKey(), Id: req.GetId()})
	if err != nil {
		return nil, err
	}
	p, err := accessFor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT definition FROM athena_record_types ORDER BY label`)
	if err != nil {
		return nil, internalError("list Record Types", err)
	}
	defer rows.Close()
	var candidates []recordTypeDefinition
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, internalError("read Record Type", err)
		}
		var other recordTypeDefinition
		if err := json.Unmarshal(payload, &other); err != nil {
			return nil, internalError("decode Record Type", err)
		}
		if kernelKinds[other.kind()] {
			continue
		}
		if p != nil && !p.Can(other.Name, auth.ActionRead) {
			continue
		}
		candidates = append(candidates, other)
	}
	if err := rows.Err(); err != nil {
		return nil, internalError("list Record Types", err)
	}
	out := &athenav1.GetRecordSummaryResponse{Record: one.GetRecord()}
	for _, other := range candidates {
		for _, link := range linksTo(other, req.GetRecordTypeKey()) {
			if len(out.Related) == maxRelatedSummaries {
				return out, nil
			}
			if link != "parent_id" && hiddenFields(p, other)[link] {
				continue
			}
			summary, err := s.relatedSummary(ctx, p, other, link, req.GetId())
			if err != nil {
				return nil, err
			}
			out.Related = append(out.Related, summary)
		}
	}
	return out, nil
}

// linksTo names the columns of other that point at the Record Type key: its
// Link fields, and parent_id when it is a child of that type.
func linksTo(other recordTypeDefinition, key string) []string {
	var links []string
	if other.kind() == kindChild && other.ParentRecordType == key {
		links = append(links, "parent_id")
	}
	for _, field := range other.Fields {
		if field.Type == "Link" && field.TargetRecordType == key {
			links = append(links, field.Name)
		}
	}
	return links
}

// relatedSummary counts the Records of other whose link column holds id, with
// the row Scope ListRecords applies, and reads their latest date, status split
// and monthly series.
func (s recordService) relatedSummary(ctx context.Context, p *auth.Principal, other recordTypeDefinition, link, id string) (*athenav1.RelatedSummary, error) {
	scope, err := rowScopeFor(ctx, s.db, p, other, auth.ActionRead)
	if err != nil {
		return nil, err
	}
	where, args := dialect.QuoteIdent(link)+" = ?", []any{id}
	if live := liveClause(dialect, other); live != "" {
		where += " AND " + live
	}
	if !scope.unrestricted {
		where += " AND (" + scope.where + ")"
		args = append(args, scope.args...)
	}
	table := dialect.QuoteIdent(recordTypeTableName(other.Name))
	summary := &athenav1.RelatedSummary{RecordTypeKey: other.Name, LinkField: link}
	if err := s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s", table, where), args...).Scan(&summary.Count); err != nil {
		return nil, internalError("count related records", err)
	}
	if summary.Count == 0 {
		return summary, nil
	}
	hidden := hiddenFields(p, other)
	column := dialect.QuoteIdent("created_at")
	for _, field := range other.Fields {
		if field.Type == "Date" && !hidden[field.Name] {
			column = dialect.QuoteIdent(field.Name)
			break
		}
	}
	var last sql.NullString
	err = s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s AND %s IS NOT NULL ORDER BY %s DESC LIMIT 1",
		bucketExpression(column, "day"), table, where, column, column), args...).Scan(&last)
	if err != nil && err != sql.ErrNoRows {
		return nil, internalError("read latest date", err)
	}
	summary.LastDate = last.String
	if summary.ByStatus, err = s.statusSplit(ctx, other, hidden, table, where, args); err != nil {
		return nil, err
	}
	query := fmt.Sprintf("SELECT %s AS bucket, COUNT(*) FROM %s WHERE %s AND %s IS NOT NULL GROUP BY bucket ORDER BY bucket DESC LIMIT %d",
		bucketExpression(column, "month"), table, where, column, summarySeriesMonths)
	points, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, internalError("read related series", err)
	}
	defer points.Close()
	for points.Next() {
		var bucket, count string
		if err := points.Scan(&bucket, &count); err != nil {
			return nil, internalError("read related series", err)
		}
		summary.Series = append(summary.Series, &athenav1.AggregatePoint{Bucket: bucket, Value: count})
	}
	if err := points.Err(); err != nil {
		return nil, internalError("read related series", err)
	}
	slices.Reverse(summary.Series)
	return summary, nil
}

// statusSplit counts the Records by their first stored Enum field, or by
// document state when the type has no readable Enum. Types with neither return
// no split.
func (s recordService) statusSplit(ctx context.Context, other recordTypeDefinition, hidden map[string]bool, table, where string, args []any) ([]*athenav1.StatusCount, error) {
	column, names := "", map[string]string{}
	for _, field := range other.Fields {
		if field.Type == "Enum" && !field.Live && field.Formula == "" && !hidden[field.Name] {
			column = field.Name
			for _, v := range field.Values {
				names[v.Value] = v.Label
			}
			break
		}
	}
	if column == "" && other.Submittable {
		column = "docstate"
		names = map[string]string{"0": "draft", "1": "submitted", "2": "cancelled"}
	}
	if column == "" {
		return nil, nil
	}
	quoted := dialect.QuoteIdent(column)
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf("SELECT %s, COUNT(*) FROM %s WHERE %s GROUP BY %s ORDER BY COUNT(*) DESC, %s", quoted, table, where, quoted, quoted), args...)
	if err != nil {
		return nil, internalError("read related status", err)
	}
	defer rows.Close()
	var split []*athenav1.StatusCount
	for rows.Next() {
		var value sql.NullString
		var count int64
		if err := rows.Scan(&value, &count); err != nil {
			return nil, internalError("read related status", err)
		}
		if !value.Valid || strings.TrimSpace(value.String) == "" {
			continue
		}
		label := value.String
		if named := names[label]; named != "" {
			label = named
		}
		split = append(split, &athenav1.StatusCount{Status: label, Count: count})
	}
	return split, rows.Err()
}
