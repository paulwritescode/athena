// CSV and JSON import with dry run (batch-2 G15, Requirement 15.8):
// parsing, structural validation against the Record Type definition,
// and a plan the caller previews before anything is written. Applying
// goes through RecordWriter, which the server implements on the one
// write path in C10 slice 5; the server's field rules stay
// authoritative there, so the checks here are sound pre-checks only:
// unknown columns, missing required values, and Enum, Date and Link
// shapes the server reads exactly the same way. Export codecs marshal
// definition-ordered rows back out; the RPC, gate and CLI surface land
// with slice 5.
package integrations

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Import formats.
const (
	FormatCSV  = "csv"
	FormatJSON = "json"
)

// MaxImportBytes caps one import payload; MaxImportRows caps its data
// rows. Larger files split into smaller imports.
const (
	MaxImportBytes = 5 << 20
	MaxImportRows  = 10000
)

// ErrPlanInvalid is an apply whose plan carries issues: nothing is
// written and the result holds the plan to show.
var ErrPlanInvalid = errors.New("integrations: the import plan carries issues; fix them and run again")

// Row is one import record: field name to text value, exactly as the
// server's field rules read it.
type Row map[string]string

// Issue is one problem: Row 0 is file-level (an unknown column, a
// missing required column), otherwise the 1-based data row with the
// header excluded.
type Issue struct {
	Row     int
	Column  string
	Message string
}

// PlannedRow is one data row with the issues found in it.
type PlannedRow struct {
	Row    int
	Values Row
	Issues []Issue
}

// Plan is a validated import: the columns in file order and every data
// row with its issues.
type Plan struct {
	RecordType string
	Columns    []string
	Rows       []PlannedRow
}

// Valid reports whether the plan carries no issue.
func (p Plan) Valid() bool {
	for _, row := range p.Rows {
		if len(row.Issues) > 0 {
			return false
		}
	}
	return len(p.fileIssues()) == 0
}

// fileIssues returns the file-level issues, kept on a zeroth row.
func (p Plan) fileIssues() []Issue {
	for _, row := range p.Rows {
		if row.Row == 0 {
			return row.Issues
		}
	}
	return nil
}

// WriteOutcome is one applied row: the created Record id, or the row's
// error from the write path.
type WriteOutcome struct {
	Row int
	ID  string
	Err string
}

// RecordWriter creates Records through the one write path, returning
// one outcome per row in order. The server implements it in slice 5.
type RecordWriter interface {
	CreateRecords(ctx context.Context, recordType string, rows []PlannedRow) ([]WriteOutcome, error)
}

// ApplyResult is an apply: the plan it ran and one outcome per row.
type ApplyResult struct {
	Plan     Plan
	Outcomes []WriteOutcome
}

// CreatedIDs returns the ids of the rows that were created, in row order.
func (r ApplyResult) CreatedIDs() []string {
	var out []string
	for _, outcome := range r.Outcomes {
		if outcome.Err == "" {
			out = append(out, outcome.ID)
		}
	}
	return out
}

// importField mirrors the definition keys import validation reads. It
// follows the server's recordTypeField tags; unknown keys are ignored
// so definition growth never breaks imports.
type importField struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Values   []struct {
		Value string `json:"value"`
	} `json:"values"`
}

// loadFields reads the Record Type's fields from its saved definition.
func loadFields(ctx context.Context, db *sql.DB, recordType string) ([]importField, error) {
	if !recordKeyPattern.MatchString(recordType) {
		return nil, fmt.Errorf("integrations: record type %q is not a Record Type key", recordType)
	}
	var raw string
	if err := db.QueryRowContext(ctx, `SELECT definition FROM athena_record_types WHERE name = ?`, recordType).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("integrations: unknown Record Type %q", recordType)
		}
		return nil, fmt.Errorf("integrations: read the Record Type: %w", err)
	}
	var definition struct {
		Fields []importField `json:"fields"`
	}
	if err := json.Unmarshal([]byte(raw), &definition); err != nil {
		return nil, fmt.Errorf("integrations: read the Record Type: %w", err)
	}
	return definition.Fields, nil
}

// ParseCSV reads headers and data rows from CSV bytes. The first row is
// the header; a UTF-8 BOM is stripped. All-empty rows are skipped
// without renumbering, so issue rows match the file's data rows.
func ParseCSV(data []byte) ([]string, []Row, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("integrations: parse the CSV: %w", err)
	}
	if len(records) == 0 {
		return nil, nil, fmt.Errorf("integrations: the CSV holds no header row")
	}
	headers := records[0]
	seen := map[string]bool{}
	for _, header := range headers {
		if header == "" {
			return nil, nil, fmt.Errorf("integrations: the CSV header holds an empty column")
		}
		if seen[header] {
			return nil, nil, fmt.Errorf("integrations: the CSV header names %q twice", header)
		}
		seen[header] = true
	}
	var rows []Row
	for i, record := range records[1:] {
		if len(record) != len(headers) {
			return nil, nil, fmt.Errorf("integrations: CSV row %d holds %d values, want %d", i+1, len(record), len(headers))
		}
		row := Row{}
		empty := true
		for j, header := range headers {
			row[header] = record[j]
			if record[j] != "" {
				empty = false
			}
		}
		if empty {
			continue
		}
		rows = append(rows, row)
	}
	return headers, rows, nil
}

// ParseJSON reads data rows from a top-level array of objects. Headers
// follow first appearance across the rows. Scalars become text;
// nested values are refused with their row and column.
func ParseJSON(data []byte) ([]string, []Row, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var documents []map[string]any
	if err := decoder.Decode(&documents); err != nil {
		return nil, nil, fmt.Errorf("integrations: parse the JSON: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, nil, fmt.Errorf("integrations: the JSON holds more than one top-level value")
	}
	var headers []string
	seen := map[string]bool{}
	rows := make([]Row, 0, len(documents))
	for i, document := range documents {
		if document == nil {
			return nil, nil, fmt.Errorf("integrations: JSON row %d is not an object", i+1)
		}
		row := Row{}
		for key, value := range document {
			if !seen[key] {
				seen[key] = true
				headers = append(headers, key)
			}
			text, err := jsonScalar(value)
			if err != nil {
				return nil, nil, fmt.Errorf("integrations: JSON row %d column %q: %v", i+1, key, err)
			}
			row[key] = text
		}
		rows = append(rows, row)
	}
	return headers, rows, nil
}

// jsonScalar renders one JSON value as import text.
func jsonScalar(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case bool:
		if v {
			return "true", nil
		}
		return "false", nil
	case json.Number:
		return v.String(), nil
	default:
		return "", fmt.Errorf("nested values are not importable")
	}
}

// Validate plans headers and rows against the Record Type's fields:
// unknown columns, missing required columns, and the sound per-row
// pre-checks (required presence, Enum membership, Date and Link
// shapes). Rows keep their file numbering.
func Validate(recordType string, headers []string, rows []Row, fields []importField) Plan {
	plan := Plan{RecordType: recordType, Columns: headers}
	byName := map[string]importField{}
	for _, field := range fields {
		byName[field.Name] = field
	}
	var file []Issue
	known := map[string]bool{}
	for _, header := range headers {
		if _, ok := byName[header]; !ok {
			file = append(file, Issue{Column: header, Message: fmt.Sprintf("unknown column %q", header)})
			continue
		}
		known[header] = true
	}
	for _, field := range fields {
		if field.Required && !known[field.Name] {
			file = append(file, Issue{Column: field.Name, Message: fmt.Sprintf("required column %q is missing", field.Label)})
		}
	}
	if len(file) > 0 {
		plan.Rows = append(plan.Rows, PlannedRow{Issues: file})
	}
	for i, row := range rows {
		planned := PlannedRow{Row: i + 1, Values: row}
		for _, header := range headers {
			field, ok := byName[header]
			if !ok {
				continue
			}
			value := row[header]
			if value == "" {
				if field.Required {
					planned.Issues = append(planned.Issues, Issue{Row: planned.Row, Column: header,
						Message: fmt.Sprintf("%s is required", field.Label)})
				}
				continue
			}
			if issue, ok := checkShape(field, value, planned.Row, header); !ok {
				planned.Issues = append(planned.Issues, issue)
			}
		}
		plan.Rows = append(plan.Rows, planned)
	}
	return plan
}

// checkShape runs the sound shape pre-checks: the trimmed value must
// fail exactly the checks the server runs, so a flagged row would fail
// the write path too. Unknown types pass to the server unchecked.
func checkShape(field importField, value string, row int, column string) (Issue, bool) {
	trimmed := strings.TrimSpace(value)
	fail := func(format string, args ...any) (Issue, bool) {
		return Issue{Row: row, Column: column, Message: fmt.Sprintf(format, args...)}, false
	}
	switch field.Type {
	case "Enum":
		for _, choice := range field.Values {
			if choice.Value == trimmed {
				return Issue{}, true
			}
		}
		return fail("%s must be one of the listed choices", field.Label)
	case "Date":
		if _, err := time.Parse(time.DateOnly, trimmed); err != nil {
			return fail("%s must be a date as YYYY-MM-DD", field.Label)
		}
	case "Link":
		if _, err := uuid.Parse(trimmed); err != nil {
			return fail("%s must be a Record ID", field.Label)
		}
	}
	return Issue{}, true
}

// DryRun parses data and validates it against the Record Type,
// writing nothing. It is the preview an apply shows first.
func DryRun(ctx context.Context, db *sql.DB, recordType, format string, data []byte) (Plan, error) {
	if len(data) > MaxImportBytes {
		return Plan{}, fmt.Errorf("integrations: the import holds more than %d bytes", MaxImportBytes)
	}
	var headers []string
	var rows []Row
	var err error
	switch format {
	case FormatCSV:
		headers, rows, err = ParseCSV(data)
	case FormatJSON:
		headers, rows, err = ParseJSON(data)
	default:
		return Plan{}, fmt.Errorf("integrations: import format %q must be csv or json", format)
	}
	if err != nil {
		return Plan{}, err
	}
	if len(rows) > MaxImportRows {
		return Plan{}, fmt.Errorf("integrations: the import holds more than %d rows", MaxImportRows)
	}
	fields, err := loadFields(ctx, db, recordType)
	if err != nil {
		return Plan{}, err
	}
	return Validate(recordType, headers, rows, fields), nil
}

// Apply dry-runs the import and creates the rows through the write
// path. An invalid plan writes nothing and returns ErrPlanInvalid with
// the plan; per-row write failures come back as outcomes.
func Apply(ctx context.Context, db *sql.DB, recordType, format string, data []byte, writer RecordWriter) (ApplyResult, error) {
	plan, err := DryRun(ctx, db, recordType, format, data)
	if err != nil {
		return ApplyResult{}, err
	}
	if !plan.Valid() {
		return ApplyResult{Plan: plan}, ErrPlanInvalid
	}
	var rows []PlannedRow
	for _, row := range plan.Rows {
		if row.Row == 0 {
			continue
		}
		rows = append(rows, row)
	}
	outcomes, err := writer.CreateRecords(ctx, recordType, rows)
	if err != nil {
		return ApplyResult{Plan: plan}, err
	}
	return ApplyResult{Plan: plan, Outcomes: outcomes}, nil
}

// ExportColumns returns the Record Type's field names in definition
// order: the headers an export writes and an import reads back.
func ExportColumns(ctx context.Context, db *sql.DB, recordType string) ([]string, error) {
	fields, err := loadFields(ctx, db, recordType)
	if err != nil {
		return nil, err
	}
	headers := make([]string, 0, len(fields))
	for _, field := range fields {
		headers = append(headers, field.Name)
	}
	return headers, nil
}

// MarshalCSV renders rows under headers. Missing values write empty;
// values are quoted as the CSV rules require.
func MarshalCSV(headers []string, rows []Row) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write(headers); err != nil {
		return nil, err
	}
	for _, row := range rows {
		record := make([]string, 0, len(headers))
		for _, header := range headers {
			record = append(record, row[header])
		}
		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return buf.Bytes(), writer.Error()
}

// MarshalJSON renders rows as an array of objects holding the header
// keys. Keys sort alphabetically, as encoding/json writes maps.
func MarshalJSON(headers []string, rows []Row) ([]byte, error) {
	documents := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		document := make(map[string]string, len(headers))
		for _, header := range headers {
			document[header] = row[header]
		}
		documents = append(documents, document)
	}
	return json.Marshal(documents)
}
