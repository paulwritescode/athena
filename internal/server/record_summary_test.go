package server

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/encoding/protojson"
)

func summaryTypes(t *testing.T, f *accessFixture) {
	t.Helper()
	for _, rt := range []*athenav1.RecordType{
		{Key: "sumowner", Label: "Owner", Kind: "master", Fields: []*athenav1.RecordTypeField{{Key: "name", Label: "Name", Type: "Text"}}},
		{Key: "sumitem", Label: "Item", Kind: "master", Fields: []*athenav1.RecordTypeField{
			{Key: "holder", Label: "Holder", Type: "Link", TargetRecordTypeKey: "sumowner"},
			{Key: "due", Label: "Due", Type: "Date"},
			{Key: "state", Label: "State", Type: "Enum", EnumValues: []*athenav1.EnumValue{{Value: "open", Label: "Open"}, {Value: "done", Label: "Done"}}},
		}},
		{Key: "summemo", Label: "Memo", Kind: "master", Fields: []*athenav1.RecordTypeField{
			{Key: "holder", Label: "Holder", Type: "Link", TargetRecordTypeKey: "sumowner"},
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
			"holder": text(id), "due": text(row.due), "state": text(row.state)}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.records.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: "summemo", Values: map[string]*athenav1.FieldValue{"holder": text(id)}}); err != nil {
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
	if item == nil || item.GetCount() != 3 || item.GetLastDate() != "2026-11-25" || item.GetLinkField() != "holder" {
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

// loadWorkshopTypes saves the second-domain fixture (testdata/workshop_types.json)
// through SaveRecordType: a customer, its jobs and parts, bills with a payment
// rollup and a "Receive payment" action, and a type nothing links to. The
// platform code knows none of these names; the hub and the summary read
// attributes only.
func loadWorkshopTypes(t *testing.T, types recordTypeService) {
	t.Helper()
	raw, err := os.ReadFile("testdata/workshop_types.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		RecordTypes []json.RawMessage `json:"recordTypes"`
		Derived     []json.RawMessage `json:"derived"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	decode := func(part json.RawMessage) *athenav1.RecordType {
		rt := &athenav1.RecordType{}
		if err := protojson.Unmarshal(part, rt); err != nil {
			t.Fatal(err)
		}
		return rt
	}
	revisions := map[string]int64{}
	for _, part := range file.RecordTypes {
		rt := decode(part)
		res, err := types.SaveRecordType(context.Background(), &athenav1.SaveRecordTypeRequest{RecordType: rt})
		if err != nil {
			t.Fatalf("save %s: %v", rt.GetKey(), err)
		}
		revisions[rt.GetKey()] = res.GetRecordType().GetRevision()
	}
	for _, part := range file.Derived {
		rt := decode(part)
		if _, err := types.SaveRecordType(context.Background(), &athenav1.SaveRecordTypeRequest{RecordType: rt, ExpectedRevision: revisions[rt.GetKey()]}); err != nil {
			t.Fatalf("save derived %s: %v", rt.GetKey(), err)
		}
	}
}

func TestRecordSummaryAndScopeReachOnTheWorkshopFixture(t *testing.T) {
	ctx := context.Background()
	types, records := newServices(t)
	loadWorkshopTypes(t, types)
	make1 := func(key string, values map[string]*athenav1.FieldValue) string {
		t.Helper()
		rec, err := create(t, records, key, values)
		if err != nil {
			t.Fatalf("create %s: %v", key, err)
		}
		return rec.GetId()
	}
	ada := make1("wk_customer", map[string]*athenav1.FieldValue{"name": text("Ada")})
	bob := make1("wk_customer", map[string]*athenav1.FieldValue{"name": text("Bob")})
	adaJob := make1("wk_job", map[string]*athenav1.FieldValue{"title": text("Gearbox"), "customer": text(ada), "due": text("2026-11-20"), "state": text("open")})
	make1("wk_job", map[string]*athenav1.FieldValue{"title": text("Brakes"), "customer": text(ada), "due": text("2026-11-25"), "state": text("done")})
	make1("wk_job", map[string]*athenav1.FieldValue{"title": text("Clutch"), "customer": text(bob), "due": text("2026-11-26"), "state": text("open")})
	make1("wk_part", map[string]*athenav1.FieldValue{"name": text("Gasket"), "job": text(adaJob)})
	adaBill := make1("wk_bill", map[string]*athenav1.FieldValue{"customer": text(ada), "total": text("100.00"), "due": text("2026-12-01")})
	make1("wk_bill", map[string]*athenav1.FieldValue{"customer": text(bob), "total": text("50.00"), "due": text("2026-12-01")})
	make1("wk_payment", map[string]*athenav1.FieldValue{"bill": text(adaBill), "customer": text(ada), "amount": text("40.00")})
	make1("wk_catalog", map[string]*athenav1.FieldValue{"name": text("Oil")})

	// The customer lists every type that links to it, one summary each.
	res, err := records.GetRecordSummary(ctx, &athenav1.GetRecordSummaryRequest{RecordTypeKey: "wk_customer", Id: ada})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, r := range res.GetRelated() {
		counts[r.GetRecordTypeKey()] = r.GetCount()
	}
	if len(counts) != 3 || counts["wk_job"] != 2 || counts["wk_bill"] != 1 || counts["wk_payment"] != 1 {
		t.Fatalf("customer related = %v", counts)
	}
	// A job has one linked type: its parts.
	res, err = records.GetRecordSummary(ctx, &athenav1.GetRecordSummaryRequest{RecordTypeKey: "wk_job", Id: adaJob})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GetRelated()) != 1 || res.GetRelated()[0].GetRecordTypeKey() != "wk_part" || res.GetRelated()[0].GetCount() != 1 {
		t.Fatalf("job related = %v", res.GetRelated())
	}

	// With the customer as the view scope, one customer's counts and reach.
	workspace := workspaceService{db: records.db}
	if _, err := workspace.SetViewScope(ctx, &athenav1.SetViewScopeRequest{RecordTypeKey: "wk_customer"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = workspace.SetViewScope(ctx, &athenav1.SetViewScopeRequest{}) })
	list, err := types.ListRecordTypes(ctx, &athenav1.ListRecordTypesRequest{ViewScopeRecordId: ada})
	if err != nil {
		t.Fatal(err)
	}
	reach, scoped := map[string]string{}, map[string]int64{}
	for _, item := range list.GetRecordTypes() {
		reach[item.GetKey()], scoped[item.GetKey()] = item.GetScopeReach(), item.GetRecordCount()
	}
	for key, want := range map[string]string{"wk_customer": "self", "wk_job": "scoped", "wk_part": "scoped", "wk_bill": "scoped", "wk_payment": "scoped", "wk_bill_line": "scoped", "wk_catalog": "shared"} {
		if reach[key] != want {
			t.Errorf("reach(%s) = %q, want %q", key, reach[key], want)
		}
	}
	if scoped["wk_job"] != 2 || scoped["wk_part"] != 1 || scoped["wk_bill"] != 1 || scoped["wk_payment"] != 1 {
		t.Errorf("scoped counts = %v", scoped)
	}
}
