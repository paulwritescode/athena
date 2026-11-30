package sample

import (
	"errors"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/server"
	"athena-erp/internal/types"
	"context"
)

// oldShape loads the sample as it was before rollups and actions: no derived
// fields, no cheque, no payment rule, no overdue list and no view scope.
func oldShape(t *testing.T) *Sample {
	t.Helper()
	s, err := Load(EventManagement)
	if err != nil {
		t.Fatal(err)
	}
	for key, recordType := range s.Types {
		s.Types[key] = baseDefinition(recordType)
		for _, f := range s.Types[key].Fields {
			if f.GetKey() == "days_to_due" {
				f.Live = false
			}
		}
	}
	for key, recordType := range s.Types {
		fields := recordType.Fields[:0]
		for _, f := range recordType.Fields {
			if f.GetKey() != "days_to_due" {
				fields = append(fields, f)
			}
		}
		s.Types[key].Fields = fields
	}
	method := fieldOf(s.Types["payment"], "method")
	method.EnumValues = method.EnumValues[:3]
	s.Pack.ViewScope = ""
	s.Rules.Builder = s.Rules.Builder[:3]
	s.Lists = s.Lists[:len(s.Lists)-1]
	return s
}

func fieldOf(recordType *athenav1.RecordType, key string) *athenav1.RecordTypeField {
	for _, f := range recordType.GetFields() {
		if f.GetKey() == key {
			return f
		}
	}
	return nil
}

func revisions(t *testing.T, ctx context.Context, k *server.Kernel) map[string]int64 {
	t.Helper()
	listed, err := k.RecordTypes.ListRecordTypes(ctx, &athenav1.ListRecordTypesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, rt := range listed.GetRecordTypes() {
		out[rt.GetKey()] = rt.GetRevision()
	}
	return out
}

func TestSampleUpdateAddsTheNewShapeAndBackfillsPaidTotals(t *testing.T) {
	k, ctx, db := openFreshDB(t)
	if _, err := Apply(ctx, k, oldShape(t)); err != nil {
		t.Fatalf("apply the old shape: %v", err)
	}
	if fieldOf(typeOf(t, ctx, k, "sales_invoice"), "paid_amount") != nil {
		t.Fatal("the old shape already has the paid amount")
	}
	current, err := Load(EventManagement)
	if err != nil {
		t.Fatal(err)
	}
	before := revisions(t, ctx, k)

	dry, err := Update(ctx, k, current, true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !contains(dry.Changed, "sales_invoice") || !contains(dry.Changed, "payment") || len(dry.Rules) != 1 || len(dry.Lists) != 1 || dry.ViewScope != "client" {
		t.Fatalf("dry run report = %+v", dry)
	}
	for key, revision := range revisions(t, ctx, k) {
		if before[key] != revision {
			t.Fatalf("a dry run changed %s", key)
		}
	}

	report, err := Update(ctx, k, current, false)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(report.Rules) != 1 || len(report.Lists) != 1 || report.ViewScope != "client" {
		t.Fatalf("update report = %+v", report)
	}
	invoices, err := k.Records.ListRecords(ctx, &athenav1.ListRecordsRequest{RecordTypeKey: "sales_invoice", PageSize: 50})
	if err != nil || len(invoices.GetRecords()) == 0 {
		t.Fatalf("invoices: %v %v", invoices, err)
	}
	var paidSomewhere bool
	for _, invoice := range invoices.GetRecords() {
		want := scalar(t, db, "SELECT COALESCE(SUM(`amount`) / 100, 0) FROM `p_workspace__payment` WHERE `sales_invoice` = ? AND `docstate` = 1", invoice.GetId())
		sameDecimal(t, invoice.GetValues()["paid_amount"].GetStringValue(), want)
		total := types.MustDecimal(invoice.GetValues()["total_amount"].GetStringValue())
		sameDecimal(t, invoice.GetValues()["remaining"].GetStringValue(), total.Sub(types.MustDecimal(want)).String())
		paidSomewhere = paidSomewhere || types.MustDecimal(want).Sign() > 0
	}
	if !paidSomewhere {
		t.Fatal("no seeded payment reached an invoice, so the backfill was not exercised")
	}
	if method := fieldOf(typeOf(t, ctx, k, "payment"), "method"); len(method.GetEnumValues()) != 4 {
		t.Fatalf("payment methods = %v", method.GetEnumValues())
	}

	again, err := Update(ctx, k, current, false)
	if err != nil {
		t.Fatalf("second update: %v", err)
	}
	if len(again.Changed) != 0 || len(again.Created) != 0 || len(again.Rules) != 0 || len(again.Lists) != 0 {
		t.Fatalf("a second update changed things: %+v", again)
	}
}

func TestSampleUpdateRefusesAPlanThatLosesData(t *testing.T) {
	k, ctx, _ := openFreshDB(t)
	if _, err := Apply(ctx, k, oldShape(t)); err != nil {
		t.Fatal(err)
	}
	broken, err := Load(EventManagement)
	if err != nil {
		t.Fatal(err)
	}
	// Turning a Text field that holds values into a Number cannot keep them.
	fieldOf(broken.Types["payment"], "reference").Type = "Number"
	before := revisions(t, ctx, k)
	_, err = Update(ctx, k, broken, false)
	if !errors.Is(err, ErrDataLoss) {
		t.Fatalf("update = %v, want ErrDataLoss", err)
	}
	for key, revision := range revisions(t, ctx, k) {
		if before[key] != revision {
			t.Fatalf("a refused update still changed %s", key)
		}
	}
}

func typeOf(t *testing.T, ctx context.Context, k *server.Kernel, key string) *athenav1.RecordType {
	t.Helper()
	listed, err := k.RecordTypes.ListRecordTypes(ctx, &athenav1.ListRecordTypesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, rt := range listed.GetRecordTypes() {
		if rt.GetKey() == key {
			return rt
		}
	}
	t.Fatalf("no Record Type %s", key)
	return nil
}

func contains(list []string, key string) bool {
	for _, item := range list {
		if item == key {
			return true
		}
	}
	return false
}
