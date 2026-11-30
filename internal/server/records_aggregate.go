package server

import (
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"strings"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
)

// maxAggregatePoints caps a series; a year of days is the longest the Desk draws.
const maxAggregatePoints = 400

// AggregateRecords groups the Records the caller may read by day, week or month
// and counts them or sums one field. It uses the same read scope, live-row and
// filter rules as ListRecords, so a total never counts a row a list would hide.
func (s recordService) AggregateRecords(ctx context.Context, req *athenav1.AggregateRecordsRequest) (*athenav1.AggregateRecordsResponse, error) {
	recordType, err := s.recordType(ctx, req.GetRecordTypeKey())
	if err != nil {
		return nil, err
	}
	p, err := accessFor(ctx)
	if err != nil {
		return nil, err
	}
	hidden := hiddenFields(p, recordType)
	fields := fieldsByKey(recordType)
	groupColumn := "created_at"
	if key := req.GetGroupField(); key != "" {
		field, ok := fields[key]
		if !ok || field.Type != "Date" {
			return nil, invalid("group_field must be a Date field of this Record Type")
		}
		if hidden[key] {
			return nil, invalid("group_field is not readable")
		}
		groupColumn = key
	}
	bucket := req.GetBucket()
	if bucket == "" {
		bucket = "month"
	}
	if bucket != "day" && bucket != "week" && bucket != "month" {
		return nil, invalid("bucket must be day, week or month")
	}
	var measure recordTypeField
	measureSQL := "COUNT(*)"
	if key := req.GetMeasureField(); key != "" {
		field, ok := fields[key]
		switch {
		case !ok:
			return nil, invalid("measure_field is not a field of this Record Type")
		case field.Type != "Number" && field.Type != "Currency" && field.Type != "Quantity" && field.Type != "Money":
			return nil, invalid("measure_field must be a Number, Currency, Quantity or Money field")
		case hidden[key]:
			return nil, invalid("measure_field is not readable")
		}
		measure = field
		measureSQL = "SUM(" + dialect.QuoteIdent(key) + ")"
	}
	scope, err := rowScopeFor(ctx, s.db, p, recordType, auth.ActionRead)
	if err != nil {
		return nil, err
	}
	column := dialect.QuoteIdent(groupColumn)
	where, args := "1 = 1", []any{}
	if live := liveClause(dialect, recordType); live != "" {
		where += " AND " + live
	}
	if !scope.unrestricted {
		where += " AND (" + scope.where + ")"
		args = append(args, scope.args...)
	}
	if scoped, err := resolveViewScope(ctx, s.db, req.GetViewScopeRecordId()); err != nil {
		return nil, err
	} else if w, a, ok := scoped.predicate(recordType); ok {
		where += " AND " + w
		args = append(args, a...)
	}
	if req.GetFilter() != "" {
		predicate, err := filterPredicate(ctx, s.db, visibleDefinition(recordType, hidden), req.GetFilter())
		if err != nil {
			return nil, err
		}
		where += " AND (" + predicate.Where + ")"
		args = append(args, predicate.Args...)
	}
	for _, bound := range []struct{ value, op string }{{req.GetFrom(), ">="}, {req.GetTo(), "<="}} {
		if bound.value == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, bound.value); err != nil {
			return nil, invalid("from and to are YYYY-MM-DD dates")
		}
		where += fmt.Sprintf(" AND DATE(%s) %s ?", column, bound.op)
		args = append(args, bound.value)
	}
	where += " AND " + column + " IS NOT NULL"
	query := fmt.Sprintf("SELECT %s AS bucket, %s AS value FROM %s WHERE %s GROUP BY bucket ORDER BY bucket LIMIT %d",
		bucketExpression(column, bucket), measureSQL, dialect.QuoteIdent(recordTypeTableName(recordType.Name)), where, maxAggregatePoints)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, internalError("aggregate records", err)
	}
	defer rows.Close()
	res := &athenav1.AggregateRecordsResponse{}
	for rows.Next() {
		var day string
		var raw sql.NullString
		if err := rows.Scan(&day, &raw); err != nil {
			return nil, internalError("read aggregate", err)
		}
		res.Points = append(res.Points, &athenav1.AggregatePoint{Bucket: day, Value: aggregateText(measure, raw.String)})
	}
	if err := rows.Err(); err != nil {
		return nil, internalError("aggregate records", err)
	}
	return res, nil
}

// bucketExpression is the SQL that turns a date column into the first day of
// its day, week (Monday) or month, as YYYY-MM-DD text.
func bucketExpression(column, bucket string) string {
	if dialect.Name() == "postgres" {
		return fmt.Sprintf("to_char(date_trunc('%s', %s), 'YYYY-MM-DD')", bucket, column)
	}
	switch bucket {
	case "day":
		return fmt.Sprintf("DATE_FORMAT(%s, '%%Y-%%m-%%d')", column)
	case "week":
		return fmt.Sprintf("DATE_FORMAT(DATE_SUB(DATE(%s), INTERVAL WEEKDAY(%s) DAY), '%%Y-%%m-%%d')", column, column)
	default:
		return fmt.Sprintf("DATE_FORMAT(%s, '%%Y-%%m-01')", column)
	}
}

// aggregateText renders one sum: money from its minor units in its currency,
// other numbers as trimmed decimals, a count as it is.
func aggregateText(measure recordTypeField, raw string) string {
	if raw == "" {
		return "0"
	}
	if measure.Name == "" {
		return strings.TrimSuffix(strings.TrimSuffix(raw, ".0000"), ".000000")
	}
	if measure.Type == "Money" {
		whole, _, _ := strings.Cut(raw, ".")
		n, ok := new(big.Int).SetString(whole, 10)
		if ok && n.IsInt64() {
			return moneyText(measure, n.Int64())
		}
		return raw
	}
	if strings.Contains(raw, ".") {
		raw = strings.TrimRight(strings.TrimRight(raw, "0"), ".")
	}
	if raw == "" || raw == "-" {
		return "0"
	}
	return raw
}
