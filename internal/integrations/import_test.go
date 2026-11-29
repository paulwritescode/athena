// Import tests: CSV and JSON parsing, dry-run plans against a saved
// Record Type, apply through a stub writer, and export codecs.
package integrations_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"athena-erp/internal/integrations"
)

// stubWriter records the rows it is asked to create and answers one
// created id per row.
type stubWriter struct {
	calls int
	rows  []integrations.PlannedRow
	fail  map[int]string
}

func (w *stubWriter) CreateRecords(_ context.Context, _ string, rows []integrations.PlannedRow) ([]integrations.WriteOutcome, error) {
	w.calls++
	w.rows = rows
	var out []integrations.WriteOutcome
	for _, row := range rows {
		if message, ok := w.fail[row.Row]; ok {
			out = append(out, integrations.WriteOutcome{Row: row.Row, Err: message})
			continue
		}
		out = append(out, integrations.WriteOutcome{Row: row.Row, ID: fmt.Sprintf("created-%d", row.Row)})
	}
	return out, nil
}

const customerDefinition = `{"name":"customer","label":"Customer","kind":"master","fields":[` +
	`{"name":"full_name","label":"Full name","type":"Text","required":true},` +
	`{"name":"status","label":"Status","type":"Enum","values":[{"value":"active","label":"Active"},{"value":"held","label":"Held"}]},` +
	`{"name":"since","label":"Since","type":"Date"},` +
	`{"name":"parent","label":"Parent","type":"Link","target_record_type":"customer"}]}`

func TestImportCSV(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	if _, err := db.ExecContext(ctx, `INSERT INTO athena_record_types (name, label, definition) VALUES ('customer', 'Customer', ?)`, customerDefinition); err != nil {
		t.Fatal(err)
	}

	data := []byte("full_name,status,since,parent\nAcme,active,2026-01-04,\nBiren,held,,01911111-2222-7333-8444-555555555555\n")
	plan, err := integrations.DryRun(ctx, db, "customer", integrations.FormatCSV, data)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !plan.Valid() {
		t.Fatalf("plan carries issues: %+v", plan.Rows)
	}
	if len(plan.Columns) != 4 || len(plan.Rows) != 2 {
		t.Fatalf("plan = %+v, want 4 columns and 2 rows", plan)
	}

	writer := &stubWriter{}
	result, err := integrations.Apply(ctx, db, "customer", integrations.FormatCSV, data, writer)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if writer.calls != 1 || len(result.Outcomes) != 2 {
		t.Fatalf("apply wrote %d calls with %+v, want one call of 2 rows", writer.calls, result.Outcomes)
	}
	if ids := result.CreatedIDs(); len(ids) != 2 || ids[0] != "created-1" {
		t.Fatalf("created ids = %v, want both rows", ids)
	}

	// Per-row write failures come back as outcomes, not a transport error.
	writer = &stubWriter{fail: map[int]string{2: "Status must be one of the listed choices"}}
	result, err = integrations.Apply(ctx, db, "customer", integrations.FormatCSV, data, writer)
	if err != nil {
		t.Fatalf("apply with row failure: %v", err)
	}
	if len(result.CreatedIDs()) != 1 || result.Outcomes[1].Err == "" {
		t.Fatalf("outcomes = %+v, want row 2 failed", result.Outcomes)
	}
}

func TestImportIssues(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	if _, err := db.ExecContext(ctx, `INSERT INTO athena_record_types (name, label, definition) VALUES ('customer', 'Customer', ?)`, customerDefinition); err != nil {
		t.Fatal(err)
	}
	dry := func(data string) integrations.Plan {
		t.Helper()
		plan, err := integrations.DryRun(ctx, db, "customer", integrations.FormatCSV, []byte(data))
		if err != nil {
			t.Fatalf("dry run: %v", err)
		}
		return plan
	}

	plan := dry("full_name,nickname\nAcme,Al\n")
	if plan.Valid() {
		t.Fatal("unknown column plans valid, want an issue")
	}
	plan = dry("status\nactive\n")
	if plan.Valid() {
		t.Fatal("missing required column plans valid, want an issue")
	}
	plan = dry("full_name,status,since,parent\n,active,not-a-date,not-a-uuid\nAcme,lost,2026-13-40,01911111-2222-7333-8444-555555555555\n")
	if plan.Valid() {
		t.Fatal("bad rows plan valid, want issues")
	}
	byRow := map[int]int{}
	for _, row := range plan.Rows {
		byRow[row.Row] = len(row.Issues)
	}
	if byRow[1] != 3 || byRow[2] != 2 {
		t.Fatalf("issues by row = %v, want row 1 with 3 and row 2 with 2", byRow)
	}

	// An invalid plan writes nothing and the writer is never called.
	writer := &stubWriter{}
	result, err := integrations.Apply(ctx, db, "customer", integrations.FormatCSV,
		[]byte("full_name,status\n,lost\n"), writer)
	if err != integrations.ErrPlanInvalid {
		t.Fatalf("apply of an invalid plan = %+v, %v, want the plan with ErrPlanInvalid", result, err)
	}
	if writer.calls != 0 {
		t.Fatal("writer ran for an invalid plan, want no call")
	}

	// Ragged rows, unknown types and unknown formats fail the run.
	if _, err := integrations.DryRun(ctx, db, "customer", integrations.FormatCSV, []byte("a,b\n1\n")); err == nil {
		t.Fatal("ragged CSV ran, want an error")
	}
	if _, err := integrations.DryRun(ctx, db, "ghost", integrations.FormatCSV, []byte("a\n1\n")); err == nil {
		t.Fatal("unknown Record Type ran, want an error")
	}
	if _, err := integrations.DryRun(ctx, db, "customer", "xml", []byte("<a/>")); err == nil {
		t.Fatal("unknown format ran, want an error")
	}
}

func TestImportJSON(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	if _, err := db.ExecContext(ctx, `INSERT INTO athena_record_types (name, label, definition) VALUES ('customer', 'Customer', ?)`, customerDefinition); err != nil {
		t.Fatal(err)
	}

	data := []byte(`[{"full_name":"Acme","status":"active","since":"2026-01-04","parent":null},` +
		`{"full_name":"Biren","status":"held"}]`)
	plan, err := integrations.DryRun(ctx, db, "customer", integrations.FormatJSON, data)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !plan.Valid() || len(plan.Rows) != 2 {
		t.Fatalf("plan = %+v, want 2 valid rows", plan)
	}
	if plan.Rows[0].Values["parent"] != "" {
		t.Fatalf("null parent reads %q, want empty", plan.Rows[0].Values["parent"])
	}

	_, rows, err := integrations.ParseJSON([]byte(`[{"price":12.30,"stocked":true}]`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if rows[0]["price"] != "12.30" || rows[0]["stocked"] != "true" {
		t.Fatalf("scalars read %+v, want number text and true", rows[0])
	}

	for name, payload := range map[string]string{
		"object top":   `{"full_name":"Acme"}`,
		"nested value": `[{"full_name":{"first":"Acme"}}]`,
		"scalar row":   `["Acme"]`,
		"trailing":     `[] []`,
	} {
		if _, _, err := integrations.ParseJSON([]byte(payload)); err == nil {
			t.Fatalf("%s: parse succeeded, want an error", name)
		}
	}
}

func TestImportLimits(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	if _, err := db.ExecContext(ctx, `INSERT INTO athena_record_types (name, label, definition) VALUES ('customer', 'Customer', ?)`, customerDefinition); err != nil {
		t.Fatal(err)
	}
	var big strings.Builder
	big.WriteString("full_name\n")
	for i := 0; i < integrations.MaxImportRows+1; i++ {
		big.WriteString("Acme\n")
	}
	if _, err := integrations.DryRun(ctx, db, "customer", integrations.FormatCSV, []byte(big.String())); err == nil {
		t.Fatal("oversized row count ran, want an error")
	}
	huge := make([]byte, integrations.MaxImportBytes+1)
	if _, err := integrations.DryRun(ctx, db, "customer", integrations.FormatCSV, huge); err == nil {
		t.Fatal("oversized payload ran, want an error")
	}
}

func TestExport(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	if _, err := db.ExecContext(ctx, `INSERT INTO athena_record_types (name, label, definition) VALUES ('customer', 'Customer', ?)`, customerDefinition); err != nil {
		t.Fatal(err)
	}
	headers, err := integrations.ExportColumns(ctx, db, "customer")
	if err != nil {
		t.Fatalf("columns: %v", err)
	}
	if strings.Join(headers, ",") != "full_name,status,since,parent" {
		t.Fatalf("columns = %v, want definition order", headers)
	}
	rows := []integrations.Row{
		{"full_name": "Acme, \"Bros\"", "status": "active", "since": "2026-01-04"},
		{"full_name": "Biren", "status": "held"},
	}
	csvOut, err := integrations.MarshalCSV(headers, rows)
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	back, parsed, err := integrations.ParseCSV(csvOut)
	if err != nil {
		t.Fatalf("csv round trip: %v", err)
	}
	if strings.Join(back, ",") != strings.Join(headers, ",") || len(parsed) != 2 || parsed[0]["full_name"] != `Acme, "Bros"` {
		t.Fatalf("csv round trip = %v %+v, want the rows back quoted", back, parsed)
	}
	jsonOut, err := integrations.MarshalJSON(headers, rows)
	if err != nil {
		t.Fatalf("json: %v", err)
	}
	if _, parsed, err := integrations.ParseJSON(jsonOut); err != nil || len(parsed) != 2 || parsed[1]["status"] != "held" {
		t.Fatalf("json round trip = %+v, %v, want the rows back", parsed, err)
	}
}
