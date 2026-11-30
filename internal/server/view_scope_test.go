package server

import (
	"context"
	"reflect"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"connectrpc.com/connect/v2"
)

func scopeTypes() map[string]recordTypeDefinition {
	link := func(name, target string) recordTypeField {
		return recordTypeField{Name: name, Type: "Link", TargetRecordType: target}
	}
	return map[string]recordTypeDefinition{
		"client":  {Name: "client"},
		"event":   {Name: "event", Fields: []recordTypeField{link("client", "client")}},
		"guest":   {Name: "guest", Fields: []recordTypeField{link("event", "event")}},
		"invoice": {Name: "invoice", Fields: []recordTypeField{link("client", "client"), link("event", "event")}},
		"line":    {Name: "line", Kind: kindChild, ParentRecordType: "invoice"},
		"loose":   {Name: "loose"},
		"d1":      {Name: "d1", Fields: []recordTypeField{link("client", "client")}},
		"d2":      {Name: "d2", Fields: []recordTypeField{link("d1", "d1")}},
		"d3":      {Name: "d3", Fields: []recordTypeField{link("d2", "d2")}},
		"d4":      {Name: "d4", Fields: []recordTypeField{link("d3", "d3")}},
	}
}

func TestViewScopePathsFollowLinksAndParentsWithinThreeHops(t *testing.T) {
	types := scopeTypes()
	cols := func(from string) [][]string {
		var out [][]string
		for _, path := range viewScopePaths(types, from, "client", viewScopeMaxHops) {
			var cs []string
			for _, hop := range path {
				cs = append(cs, hop.Column)
			}
			out = append(out, cs)
		}
		return out
	}
	for name, want := range map[string][][]string{
		"client":  nil,
		"event":   {{"client"}},
		"guest":   {{"event", "client"}},
		"line":    {{"parent_id", "client"}, {"parent_id", "event", "client"}},
		"loose":   nil,
		"d3":      {{"d2", "d1", "client"}},
		"d4":      nil,
		"invoice": {{"client"}, {"event", "client"}},
	} {
		if got := cols(name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: paths = %v, want %v", name, got, want)
		}
	}
	v := &viewScope{typeKey: "client", types: types}
	for key, want := range map[string]string{"client": scopeReachSelf, "guest": scopeReachScoped, "loose": scopeReachShared, "d4": scopeReachShared} {
		if got := v.reach(key); got != want {
			t.Errorf("reach(%s) = %q, want %q", key, got, want)
		}
	}
}

func TestViewScopeLimitsListsTotalsAggregatesLookupsCountsAndSearch(t *testing.T) {
	ctx := context.Background()
	recordTypes, records := newServices(t)
	field := func(key, target string) *athenav1.RecordTypeField {
		return &athenav1.RecordTypeField{Key: key, Label: key, Type: "Link", TargetRecordTypeKey: target}
	}
	name := &athenav1.RecordTypeField{Key: "name", Label: "Name", Type: "Text"}
	when := &athenav1.RecordTypeField{Key: "on", Label: "On", Type: "Date"}
	mustSave(t, recordTypes, &athenav1.RecordType{Key: "vs_client", Label: "Client", Kind: "master", LabelField: "name", Fields: []*athenav1.RecordTypeField{name}})
	mustSave(t, recordTypes, &athenav1.RecordType{Key: "vs_event", Label: "Event", Kind: "master", LabelField: "name", Fields: []*athenav1.RecordTypeField{name, field("client", "vs_client")}})
	mustSave(t, recordTypes, &athenav1.RecordType{Key: "vs_guest", Label: "Guest", Kind: "master", LabelField: "name", Fields: []*athenav1.RecordTypeField{name, when, field("event", "vs_event")}})
	mustSave(t, recordTypes, &athenav1.RecordType{Key: "vs_invoice", Label: "Invoice", Kind: "master", LabelField: "name", Fields: []*athenav1.RecordTypeField{name, field("client", "vs_client")}})
	mustSave(t, recordTypes, &athenav1.RecordType{Key: "vs_line", Label: "Line", Kind: "child", ParentRecordTypeKey: "vs_invoice", Fields: []*athenav1.RecordTypeField{name}})
	mustSave(t, recordTypes, &athenav1.RecordType{Key: "vs_note", Label: "Note", Kind: "master", LabelField: "name", Fields: []*athenav1.RecordTypeField{name}})

	make1 := func(key string, values map[string]*athenav1.FieldValue) string {
		t.Helper()
		rec, err := create(t, records, key, values)
		if err != nil {
			t.Fatalf("create %s: %v", key, err)
		}
		return rec.GetId()
	}
	acme := make1("vs_client", map[string]*athenav1.FieldValue{"name": text("Acme")})
	zeta := make1("vs_client", map[string]*athenav1.FieldValue{"name": text("Zeta")})
	acmeEvent := make1("vs_event", map[string]*athenav1.FieldValue{"name": text("Acme gala"), "client": text(acme)})
	zetaEvent := make1("vs_event", map[string]*athenav1.FieldValue{"name": text("Zeta gala"), "client": text(zeta)})
	for i, ev := range []string{acmeEvent, acmeEvent, zetaEvent} {
		make1("vs_guest", map[string]*athenav1.FieldValue{"name": text("guest" + string(rune('a'+i))), "on": text("2026-10-05"), "event": text(ev)})
	}
	acmeInvoice := make1("vs_invoice", map[string]*athenav1.FieldValue{"name": text("INV-A"), "client": text(acme)})
	make1("vs_invoice", map[string]*athenav1.FieldValue{"name": text("INV-Z"), "client": text(zeta)})
	if _, err := records.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: "vs_line", ParentId: acmeInvoice, Values: map[string]*athenav1.FieldValue{"name": text("line a")}}); err != nil {
		t.Fatal(err)
	}
	make1("vs_note", map[string]*athenav1.FieldValue{"name": text("shared note")})

	workspace := workspaceService{db: records.db}
	if _, err := workspace.SetViewScope(ctx, &athenav1.SetViewScopeRequest{RecordTypeKey: "vs_client"}); err != nil {
		t.Fatal(err)
	}
	got, err := workspace.GetViewScope(ctx, &athenav1.GetViewScopeRequest{})
	if err != nil || got.GetRecordTypeKey() != "vs_client" {
		t.Fatalf("GetViewScope = %v, %v", got, err)
	}
	if _, err := workspace.SetViewScope(ctx, &athenav1.SetViewScopeRequest{RecordTypeKey: "nope"}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("unknown scope type: %v", err)
	}

	listed := func(key, scope string) *athenav1.ListRecordsResponse {
		t.Helper()
		res, err := records.ListRecords(ctx, &athenav1.ListRecordsRequest{RecordTypeKey: key, ViewScopeRecordId: scope, IncludeTotal: true})
		if err != nil {
			t.Fatalf("list %s: %v", key, err)
		}
		return res
	}
	for _, c := range []struct {
		key        string
		acme, zeta int
		all        int
	}{
		{"vs_client", 2, 2, 2},
		{"vs_event", 1, 1, 2},
		{"vs_guest", 2, 1, 3},
		{"vs_invoice", 1, 1, 2},
		{"vs_note", 1, 1, 1},
	} {
		for scope, want := range map[string]int{acme: c.acme, zeta: c.zeta, "": c.all} {
			res := listed(c.key, scope)
			if len(res.GetRecords()) != want || int(res.GetTotal()) != want {
				t.Errorf("%s in scope %q: %d rows, total %d, want %d", c.key, scope, len(res.GetRecords()), res.GetTotal(), want)
			}
		}
	}
	if res, err := records.ListRecords(ctx, &athenav1.ListRecordsRequest{RecordTypeKey: "vs_line", ParentId: acmeInvoice, ViewScopeRecordId: acme}); err != nil || len(res.GetRecords()) != 1 {
		t.Fatalf("child line in scope: %v, %v", res, err)
	}
	if res, err := records.ListRecords(ctx, &athenav1.ListRecordsRequest{RecordTypeKey: "vs_line", ParentId: acmeInvoice, ViewScopeRecordId: zeta}); err != nil || len(res.GetRecords()) != 0 {
		t.Fatalf("child line out of scope: %v, %v", res, err)
	}
	// A Record that is not a scope Record is refused.
	if _, err := records.ListRecords(ctx, &athenav1.ListRecordsRequest{RecordTypeKey: "vs_guest", ViewScopeRecordId: acmeEvent}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("event as scope: %v", err)
	}

	// Aggregates agree with the list.
	for scope, want := range map[string]string{acme: "2", zeta: "1", "": "3"} {
		agg, err := records.AggregateRecords(ctx, &athenav1.AggregateRecordsRequest{RecordTypeKey: "vs_guest", GroupField: "on", ViewScopeRecordId: scope})
		if err != nil || len(agg.GetPoints()) != 1 || agg.GetPoints()[0].GetValue() != want {
			t.Errorf("aggregate in scope %q = %v, %v, want %s", scope, agg, err, want)
		}
	}

	// The picker is limited; an ids lookup still resolves out-of-scope labels.
	picked, err := records.LookupRecords(ctx, &athenav1.LookupRecordsRequest{RecordTypeKey: "vs_event", ViewScopeRecordId: acme})
	if err != nil || len(picked.GetItems()) != 1 || picked.GetItems()[0].GetId() != acmeEvent {
		t.Fatalf("lookup in scope: %v, %v", picked, err)
	}
	byID, err := records.LookupRecords(ctx, &athenav1.LookupRecordsRequest{RecordTypeKey: "vs_event", Ids: []string{zetaEvent}, ViewScopeRecordId: acme})
	if err != nil || len(byID.GetItems()) != 1 {
		t.Fatalf("lookup by id: %v, %v", byID, err)
	}

	// Counts and reach on the Record Type list.
	types, err := recordTypes.ListRecordTypes(ctx, &athenav1.ListRecordTypesRequest{ViewScopeRecordId: acme})
	if err != nil {
		t.Fatal(err)
	}
	counts, reach := map[string]int64{}, map[string]string{}
	for _, item := range types.GetRecordTypes() {
		counts[item.GetKey()], reach[item.GetKey()] = item.GetRecordCount(), item.GetScopeReach()
	}
	if counts["vs_guest"] != 2 || counts["vs_event"] != 1 || counts["vs_note"] != 1 || counts["vs_client"] != 2 || counts["vs_line"] != 1 {
		t.Errorf("scoped counts = %v", counts)
	}
	if reach["vs_client"] != "self" || reach["vs_guest"] != "scoped" || reach["vs_note"] != "shared" {
		t.Errorf("reach = %v", reach)
	}

	// Search reads go through the same predicate.
	access := recordAccess{s: integrationService{db: records.db}, scope: mustScope(t, records, acme)}
	hits := map[string]bool{}
	for _, id := range []string{acmeInvoice, "00000000-0000-0000-0000-000000000000"} {
		ok, err := access.CanRead(ctx, "vs_invoice", id)
		if err != nil {
			t.Fatal(err)
		}
		hits[id] = ok
	}
	if !hits[acmeInvoice] {
		t.Errorf("acme invoice should be readable in the acme scope")
	}
	other := recordAccess{s: integrationService{db: records.db}, scope: mustScope(t, records, zeta)}
	if ok, _ := other.CanRead(ctx, "vs_invoice", acmeInvoice); ok {
		t.Errorf("acme invoice must not be readable in the zeta scope")
	}

	// A saved list run passes the scope to the list.
	lists := listService{recordService: records}
	if _, err := lists.RunList(ctx, &athenav1.RunListRequest{Id: "missing", ViewScopeRecordId: acme}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("RunList on a missing list: %v", err)
	}

	if _, err := workspace.SetViewScope(ctx, &athenav1.SetViewScopeRequest{}); err != nil {
		t.Fatal(err)
	}
	if res := listed("vs_guest", acme); len(res.GetRecords()) != 3 {
		t.Errorf("with the scope type cleared the list is unfiltered, got %d rows", len(res.GetRecords()))
	}
}

func mustScope(t *testing.T, records recordService, id string) *viewScope {
	t.Helper()
	v, err := resolveViewScope(context.Background(), records.db, id)
	if err != nil || v == nil {
		t.Fatalf("resolve scope: %v, %v", v, err)
	}
	return v
}
