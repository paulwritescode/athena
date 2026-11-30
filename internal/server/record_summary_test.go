package server

import (
	"context"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
	"connectrpc.com/connect/v2"
)

func summaryTypes(t *testing.T, f *accessFixture) {
	t.Helper()
	for _, rt := range []*athenav1.RecordType{
		{Key: "sumowner", Label: "Owner", Kind: "master", Fields: []*athenav1.RecordTypeField{{Key: "name", Label: "Name", Type: "Text"}}},
		{Key: "sumitem", Label: "Item", Kind: "master", Fields: []*athenav1.RecordTypeField{
			{Key: "owner", Label: "Owner", Type: "Link", TargetRecordTypeKey: "sumowner"},
			{Key: "due", Label: "Due", Type: "Date"},
			{Key: "state", Label: "State", Type: "Enum", EnumValues: []*athenav1.EnumValue{{Value: "open", Label: "Open"}, {Value: "done", Label: "Done"}}},
		}},
		{Key: "summemo", Label: "Memo", Kind: "master", Fields: []*athenav1.RecordTypeField{
			{Key: "owner", Label: "Owner", Type: "Link", TargetRecordTypeKey: "sumowner"},
		}},
	} {
		if err := saveType(t, f.types, rt); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecordSummaryCountsRelatedTypesAndRespectsGrantsAndScope(t *testing.T) {
	f := newAccessFixture(t)
	summaryTypes(t, f)
	ctx := context.Background()
	owner, err := f.records.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: "sumowner", Values: map[string]*athenav1.FieldValue{"name": text("A")}})
	if err != nil {
		t.Fatal(err)
	}
	id := owner.GetRecord().GetId()
	for _, row := range []struct{ due, state string }{{"2026-10-03", "open"}, {"2026-11-20", "done"}, {"2026-11-25", "done"}} {
		if _, err := f.records.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: "sumitem", Values: map[string]*athenav1.FieldValue{
			"owner": text(id), "due": text(row.due), "state": text(row.state)}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.records.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: "summemo", Values: map[string]*athenav1.FieldValue{"owner": text(id)}}); err != nil {
		t.Fatal(err)
	}
	res, err := f.records.GetRecordSummary(ctx, &athenav1.GetRecordSummaryRequest{RecordTypeKey: "sumowner", Id: id})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetRecord().GetId() != id || len(res.GetRelated()) != 2 {
		t.Fatalf("summary = %v", res)
	}
	var item *athenav1.RelatedSummary
	for _, r := range res.GetRelated() {
		if r.GetRecordTypeKey() == "sumitem" {
			item = r
		}
	}
	if item == nil || item.GetCount() != 3 || item.GetLastDate() != "2026-11-25" || item.GetLinkField() != "owner" {
		t.Fatalf("item summary = %v", item)
	}
	if len(item.GetByStatus()) != 2 || item.GetByStatus()[0].GetStatus() != "Done" || item.GetByStatus()[0].GetCount() != 2 {
		t.Fatalf("status = %v", item.GetByStatus())
	}
	if len(item.GetSeries()) != 2 || item.GetSeries()[0].GetBucket() != "2026-10-01" || item.GetSeries()[1].GetValue() != "2" {
		t.Fatalf("series = %v", item.GetSeries())
	}
	_, err = f.records.GetRecordSummary(ctx, &athenav1.GetRecordSummaryRequest{RecordTypeKey: "sumowner", Id: "01a22861-5f25-759d-8d79-48da73f8a997"})
	requireCode(t, err, connect.CodeNotFound)

	// A reader of owners and items, limited to open items, sees no memo type
	// and counts only the rows its scope reaches.
	f.role(t, "reader", nil,
		grantOf("sumowner", 0, "", auth.ActionRead),
		grantOf("sumitem", 0, `doc.state == "open"`, auth.ActionRead))
	f.user(t, "reader", "reader")
	b := f.browser(t)
	b.login(t, "reader")
	got, err := b.records.GetRecordSummary(ctx, &athenav1.GetRecordSummaryRequest{RecordTypeKey: "sumowner", Id: id})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.GetRelated()) != 1 || got.GetRelated()[0].GetRecordTypeKey() != "sumitem" || got.GetRelated()[0].GetCount() != 1 {
		t.Fatalf("scoped related = %v", got.GetRelated())
	}
	// No read Grant on the record's own type is refused like GetRecord.
	_, err = b.records.GetRecordSummary(ctx, &athenav1.GetRecordSummaryRequest{RecordTypeKey: "summemo", Id: id})
	requireCode(t, err, connect.CodePermissionDenied)
}
