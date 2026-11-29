package server

import (
	"context"
	"errors"
	"fmt"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/integrations"

	"connectrpc.com/connect/v2"
)

// importWriter creates imported rows through RecordService.CreateRecord, so
// every field rule, Grant, row Scope and Rule applies exactly as for a Record
// typed into the Desk. One row failing never stops the rest.
type importWriter struct {
	records recordService
	fields  map[string]recordTypeField
}

func (w importWriter) CreateRecords(ctx context.Context, recordType string, rows []integrations.PlannedRow) ([]integrations.WriteOutcome, error) {
	outcomes := make([]integrations.WriteOutcome, 0, len(rows))
	for _, row := range rows {
		outcome := integrations.WriteOutcome{Row: row.Row}
		values, err := w.values(row.Values)
		if err == nil {
			var res *athenav1.CreateRecordResponse
			res, err = w.records.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: recordType, Values: values})
			if err == nil {
				outcome.ID = res.GetRecord().GetId()
			}
		}
		if err != nil {
			outcome.Err = rowError(err)
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes, nil
}

// rowError is the message a failed row shows: the server's own refusal text,
// or a short note when the fault was not the caller's.
func rowError(err error) string {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

// values turns one row of text into field values. Blank cells stay unset, so
// defaults and required checks run on the server.
func (w importWriter) values(row integrations.Row) (map[string]*athenav1.FieldValue, error) {
	out := map[string]*athenav1.FieldValue{}
	for name, text := range row {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		field := w.fields[name]
		switch field.Type {
		case "Checkbox":
			switch strings.ToLower(text) {
			case "true", "yes", "1":
				out[name] = &athenav1.FieldValue{Kind: &athenav1.FieldValue_BoolValue{BoolValue: true}}
			case "false", "no", "0":
				out[name] = &athenav1.FieldValue{Kind: &athenav1.FieldValue_BoolValue{BoolValue: false}}
			default:
				return nil, fmt.Errorf("%s must be true or false", field.Label)
			}
		case "Image":
			return nil, fmt.Errorf("%s is an image and cannot be imported", field.Label)
		default:
			out[name] = &athenav1.FieldValue{Kind: &athenav1.FieldValue_StringValue{StringValue: text}}
		}
	}
	return out, nil
}

func (s integrationService) ImportRecords(ctx context.Context, req *athenav1.ImportRecordsRequest) (res *athenav1.ImportRecordsResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "import_records", req.GetRecordTypeKey())
	defer func() { end(err) }()
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := accessFor(ctx); err != nil {
		return nil, err
	}
	d, err := s.records.recordType(ctx, req.GetRecordTypeKey())
	if err != nil {
		return nil, err
	}
	if d.kind() == kindChild {
		return nil, invalid("a child Record Type imports through its parent; import is for top-level Record Types")
	}
	var result integrations.ApplyResult
	if req.GetDryRun() {
		plan, err := integrations.DryRun(ctx, s.db, d.Name, req.GetFormat(), req.GetData())
		if err != nil {
			return nil, integrationError("import records", err)
		}
		result.Plan = plan
	} else {
		result, err = integrations.Apply(ctx, s.db, d.Name, req.GetFormat(), req.GetData(), importWriter{records: s.records, fields: fieldsByKey(d)})
		if err != nil && !isPlanInvalid(err) {
			return nil, integrationError("import records", err)
		}
	}
	res = &athenav1.ImportRecordsResponse{Columns: result.Plan.Columns, Valid: result.Plan.Valid()}
	for _, row := range result.Plan.Rows {
		message := &athenav1.ImportRow{Row: int32(row.Row), Values: row.Values}
		for _, issue := range row.Issues {
			message.Issues = append(message.Issues, &athenav1.ImportIssue{Row: int32(issue.Row), Column: issue.Column, Message: issue.Message})
		}
		res.Rows = append(res.Rows, message)
	}
	for _, outcome := range result.Outcomes {
		res.Outcomes = append(res.Outcomes, &athenav1.ImportOutcome{Row: int32(outcome.Row), RecordId: outcome.ID, Error: outcome.Err})
	}
	return res, nil
}

// isPlanInvalid reports an apply that wrote nothing because the plan holds
// issues. The response carries the plan, so it is a result, not a failure.
func isPlanInvalid(err error) bool {
	return errors.Is(err, integrations.ErrPlanInvalid)
}

func (s integrationService) ExportRecords(ctx context.Context, req *athenav1.ExportRecordsRequest) (res *athenav1.ExportRecordsResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "export_records", req.GetRecordTypeKey())
	defer func() { end(err) }()
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := accessFor(ctx); err != nil {
		return nil, err
	}
	d, err := s.records.recordType(ctx, req.GetRecordTypeKey())
	if err != nil {
		return nil, err
	}
	if req.GetFormat() != integrations.FormatCSV && req.GetFormat() != integrations.FormatJSON {
		return nil, invalid("export format must be csv or json")
	}
	if d.kind() == kindChild {
		return nil, invalid("a child Record Type exports through its parent; export is for top-level Record Types")
	}
	headers, err := integrations.ExportColumns(ctx, s.db, d.Name)
	if err != nil {
		return nil, integrationError("export records", err)
	}
	fields := fieldsByKey(d)
	var rows []integrations.Row
	token := ""
	for {
		page, err := s.records.ListRecords(ctx, &athenav1.ListRecordsRequest{RecordTypeKey: d.Name, PageSize: 200, PageToken: token})
		if err != nil {
			return nil, err
		}
		for _, record := range page.GetRecords() {
			row := integrations.Row{}
			for name := range fields {
				row[name] = exportText(record.GetValues()[name])
			}
			rows = append(rows, row)
		}
		if len(rows) > integrations.MaxImportRows {
			return nil, connect.NewError(connect.CodeResourceExhausted, fmt.Sprintf("the export holds more than %d rows; narrow it with a list", integrations.MaxImportRows))
		}
		token = page.GetNextPageToken()
		if token == "" {
			break
		}
	}
	var data []byte
	if req.GetFormat() == integrations.FormatCSV {
		data, err = integrations.MarshalCSV(headers, rows)
	} else {
		data, err = integrations.MarshalJSON(headers, rows)
	}
	if err != nil {
		return nil, internalError("export records", err)
	}
	return &athenav1.ExportRecordsResponse{Data: data, RowCount: int32(len(rows))}, nil
}

// exportText writes one field value the way import reads it back.
func exportText(value *athenav1.FieldValue) string {
	switch kind := value.GetKind().(type) {
	case *athenav1.FieldValue_StringValue:
		return kind.StringValue
	case *athenav1.FieldValue_BoolValue:
		if kind.BoolValue {
			return "true"
		}
		return "false"
	case *athenav1.FieldValue_ImageValue:
		return kind.ImageValue.GetPath()
	}
	return ""
}
