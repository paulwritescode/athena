package server

import (
	"context"
	"strings"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"

	"connectrpc.com/connect/v2"
)

func builderDef(key, ruleType, event string) *athenav1.RuleDefinition {
	return &athenav1.RuleDefinition{
		Key: key, Label: key, RuleType: ruleType, RecordTypeKey: "invoice", Event: event,
		Priority: 10, Enabled: true,
		ConditionTree: `{"root":{"all":true,"conditions":[{"field":"doc.qty","op":"more_than","values":["0"]}]}}`,
		Message:       "Quantity must be above zero.",
	}
}

func TestBuilderValidationRejectsAndLogs(t *testing.T) {
	f := newRuleFixture(t)
	saved, err := f.rules.SaveRule(context.Background(), &athenav1.SaveRuleRequest{Definition: builderDef("qty_positive", "validation", "validate")})
	if err != nil {
		t.Fatal(err)
	}
	if saved.GetRule().GetDefinition().GetConditionExpr() != `doc.qty > dec('0')` {
		t.Fatalf("expr = %q", saved.GetRule().GetDefinition().GetConditionExpr())
	}
	_, err = f.invoice(t, map[string]*athenav1.FieldValue{"qty": text("0")})
	requireCode(t, err, connect.CodeFailedPrecondition)
	if !strings.Contains(connectMessage(err), "Quantity must be above zero.") {
		t.Fatalf("message = %q", connectMessage(err))
	}
	if f.countInvoices(t) != 0 {
		t.Fatal("a rejected save left a document behind")
	}
	if _, err := f.invoice(t, map[string]*athenav1.FieldValue{"qty": text("3")}); err != nil {
		t.Fatalf("valid save: %v", err)
	}
	runs := f.runs(t, &athenav1.ListRuleRunsRequest{RuleKey: "qty_positive"})
	if len(runs) != 2 || runs[0].GetOutcome() != "ok" || runs[1].GetOutcome() != "rejected" {
		t.Fatalf("runs = %v", runs)
	}
	if runs[1].GetMessage() != "Quantity must be above zero." {
		t.Fatalf("run message = %q", runs[1].GetMessage())
	}
}

func TestBuilderGuardBlocksSubmit(t *testing.T) {
	f := newRuleFixture(t)
	def := builderDef("needs_title", "guard", "before_submit")
	def.ConditionTree = `{"root":{"all":true,"conditions":[{"field":"doc.title","op":"is_not_empty"}]}}`
	def.Message = "Give the invoice a title before submitting."
	if _, err := f.rules.SaveRule(context.Background(), &athenav1.SaveRuleRequest{Definition: def}); err != nil {
		t.Fatal(err)
	}
	draft, err := f.invoice(t, map[string]*athenav1.FieldValue{"qty": text("1")})
	if err != nil {
		t.Fatalf("a guard does not run on save: %v", err)
	}
	_, err = f.records.SubmitRecord(context.Background(), &athenav1.SubmitRecordRequest{RecordTypeKey: "invoice", Id: draft.GetId(), ExpectedRevision: draft.GetRevision()})
	requireCode(t, err, connect.CodeFailedPrecondition)
	if !strings.Contains(connectMessage(err), "Give the invoice a title") {
		t.Fatalf("message = %q", connectMessage(err))
	}
}

func TestBuilderDerivationSetsFields(t *testing.T) {
	f := newRuleFixture(t)
	def := builderDef("double_total", "derivation", "validate")
	def.Message = ""
	def.Sets = []*athenav1.DerivationSet{{Field: "total", ValueExpr: `doc.qty * dec('2')`}}
	if _, err := f.rules.SaveRule(context.Background(), &athenav1.SaveRuleRequest{Definition: def}); err != nil {
		t.Fatal(err)
	}
	created, err := f.invoice(t, map[string]*athenav1.FieldValue{"qty": text("3")})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.records.GetRecord(context.Background(), &athenav1.GetRecordRequest{RecordTypeKey: "invoice", Id: created.GetId()})
	if err != nil {
		t.Fatal(err)
	}
	if total := got.GetRecord().GetValues()["total"].GetStringValue(); total != "6" {
		t.Fatalf("total = %q, want 6", total)
	}
}

func TestBuilderSaveValidation(t *testing.T) {
	f := newRuleFixture(t)
	ctx := context.Background()
	cases := []struct {
		name string
		edit func(*athenav1.RuleDefinition)
	}{
		{"both forms", func(d *athenav1.RuleDefinition) { d.Source = "def validate(doc, ctx):\n    pass\n" }},
		{"bad tree json", func(d *athenav1.RuleDefinition) { d.ConditionTree = "{oops" }},
		{"unknown field", func(d *athenav1.RuleDefinition) {
			d.ConditionTree = `{"root":{"all":true,"conditions":[{"field":"doc.nope","op":"is","values":["a"]}]}}`
		}},
		{"missing message", func(d *athenav1.RuleDefinition) { d.Message = "" }},
		{"transform tree", func(d *athenav1.RuleDefinition) { d.RuleType = "transform"; d.Event = ""; d.RecordTypeKey = "" }},
		{"derivation without sets", func(d *athenav1.RuleDefinition) { d.RuleType = "derivation"; d.Message = "" }},
		{"set unknown field", func(d *athenav1.RuleDefinition) {
			d.RuleType = "derivation"
			d.Message = ""
			d.Sets = []*athenav1.DerivationSet{{Field: "nope", ValueExpr: `dec('1')`}}
		}},
		{"set bad expression", func(d *athenav1.RuleDefinition) {
			d.RuleType = "derivation"
			d.Message = ""
			d.Sets = []*athenav1.DerivationSet{{Field: "total", ValueExpr: `doc.qty +`}}
		}},
	}
	for _, tc := range cases {
		def := builderDef("case_rule", "validation", "validate")
		tc.edit(def)
		if _, err := f.rules.SaveRule(ctx, &athenav1.SaveRuleRequest{Definition: def}); err == nil {
			t.Errorf("%s: saved", tc.name)
		}
	}
}

func TestBuilderSimulateRunsTheCondition(t *testing.T) {
	f := newRuleFixture(t)
	ctx := context.Background()
	def := builderDef("qty_positive", "validation", "validate")
	res, err := f.rules.SimulateRule(ctx, &athenav1.SimulateRuleRequest{
		Definition: def,
		Values:     map[string]*athenav1.FieldValue{"qty": text("0")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetOutcome() != "rejected" || !strings.Contains(res.GetMessage(), "Quantity must be above zero.") {
		t.Fatalf("simulate = %v", res)
	}
	ok, err := f.rules.SimulateRule(ctx, &athenav1.SimulateRuleRequest{
		Definition: def,
		Values:     map[string]*athenav1.FieldValue{"qty": text("5")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok.GetOutcome() != "ok" {
		t.Fatalf("simulate = %v", ok)
	}
}

// Hop fixtures: guests link events, events link venues.
func hopTestTypes(t *testing.T, f *ruleFixture) {
	t.Helper()
	mustSave(t, f.types, &athenav1.RecordType{Key: "venue", Label: "Venue", Fields: []*athenav1.RecordTypeField{
		{Key: "name", Label: "Name", Type: "Text"},
		{Key: "capacity", Label: "Capacity", Type: "Number"},
	}})
	mustSave(t, f.types, &athenav1.RecordType{Key: "event", Label: "Event", Fields: []*athenav1.RecordTypeField{
		{Key: "title", Label: "Title", Type: "Text"},
		{Key: "venue", Label: "Venue", Type: "Link", TargetRecordTypeKey: "venue"},
	}})
	mustSave(t, f.types, &athenav1.RecordType{Key: "guest", Label: "Guest", Kind: "document", Class: "non_posting", Fields: []*athenav1.RecordTypeField{
		{Key: "name", Label: "Name", Type: "Text"},
		{Key: "event", Label: "Event", Type: "Link", TargetRecordTypeKey: "event"},
	}})
}

func hopRecord(t *testing.T, f *ruleFixture, key string, values map[string]*athenav1.FieldValue) string {
	t.Helper()
	rec, err := create(t, f.records, key, values)
	if err != nil {
		t.Fatalf("create %s: %v", key, err)
	}
	return rec.GetId()
}

func TestBuilderValidationReadsAcrossLink(t *testing.T) {
	f := newRuleFixture(t)
	hopTestTypes(t, f)
	gala := hopRecord(t, f, "venue", map[string]*athenav1.FieldValue{"name": text("Gala Hall"), "capacity": text("500")})
	small := hopRecord(t, f, "venue", map[string]*athenav1.FieldValue{"name": text("Booth"), "capacity": text("4")})
	wedding := hopRecord(t, f, "event", map[string]*athenav1.FieldValue{"title": text("Wedding"), "venue": text(gala)})
	meetup := hopRecord(t, f, "event", map[string]*athenav1.FieldValue{"title": text("Meetup"), "venue": text(small)})
	lonely := hopRecord(t, f, "event", map[string]*athenav1.FieldValue{"title": text("Wedding")})

	ctx := context.Background()
	one, err := f.rules.SaveRule(ctx, &athenav1.SaveRuleRequest{Definition: &athenav1.RuleDefinition{
		Key: "gala_only", Label: "gala_only", RuleType: "validation", RecordTypeKey: "guest", Event: "validate",
		Priority: 10, Enabled: true,
		ConditionTree: `{"root":{"all":true,"conditions":[{"field":"doc.event.title","op":"is","values":["Wedding"]}]}}`,
		Message:       "Only wedding guests.",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if expr := one.GetRule().GetDefinition().GetConditionExpr(); expr != `doc.event.title == 'Wedding'` {
		t.Fatalf("expr = %q", expr)
	}
	two, err := f.rules.SaveRule(ctx, &athenav1.SaveRuleRequest{Definition: &athenav1.RuleDefinition{
		Key: "big_venue", Label: "big_venue", RuleType: "validation", RecordTypeKey: "guest", Event: "validate",
		Priority: 20, Enabled: true,
		ConditionTree: `{"root":{"all":true,"conditions":[{"field":"doc.event.venue.capacity","op":"at_least","values":["100"]}]}}`,
		Message:       "The venue holds too few.",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if expr := two.GetRule().GetDefinition().GetConditionExpr(); expr != `doc.event.venue.capacity >= dec('100')` {
		t.Fatalf("expr = %q", expr)
	}

	// A wedding guest at the Gala Hall passes both Rules.
	if _, err := create(t, f.records, "guest", map[string]*athenav1.FieldValue{"name": text("Ayo"), "event": text(wedding)}); err != nil {
		t.Fatalf("hop pass: %v", err)
	}
	// The meetup fails the title Rule; the message names it.
	_, err = create(t, f.records, "guest", map[string]*athenav1.FieldValue{"name": text("Bea"), "event": text(meetup)})
	requireCode(t, err, connect.CodeFailedPrecondition)
	if !strings.Contains(connectMessage(err), "Only wedding guests.") {
		t.Fatalf("message = %q", connectMessage(err))
	}
	// A missing link reads null: the comparison is false, so the save stops.
	_, err = create(t, f.records, "guest", map[string]*athenav1.FieldValue{"name": text("Cy")})
	requireCode(t, err, connect.CodeFailedPrecondition)
	if !strings.Contains(connectMessage(err), "Only wedding guests.") {
		t.Fatalf("missing link message = %q", connectMessage(err))
	}
	// A missing middle link (the lonely wedding has no venue) passes the
	// title Rule and fails the two-hop Rule.
	_, err = create(t, f.records, "guest", map[string]*athenav1.FieldValue{"name": text("Dee"), "event": text(lonely)})
	requireCode(t, err, connect.CodeFailedPrecondition)
	if !strings.Contains(connectMessage(err), "The venue holds too few.") {
		t.Fatalf("missing middle message = %q", connectMessage(err))
	}
	runs := f.runs(t, &athenav1.ListRuleRunsRequest{RuleKey: "big_venue"})
	if len(runs) == 0 {
		t.Fatal("no runs logged")
	}
}

func TestBuilderHopSaveRefusals(t *testing.T) {
	f := newRuleFixture(t)
	hopTestTypes(t, f)
	ctx := context.Background()
	def := func(tree string) *athenav1.RuleDefinition {
		return &athenav1.RuleDefinition{
			Key: "hop_probe", Label: "hop_probe", RuleType: "validation", RecordTypeKey: "guest", Event: "validate",
			Priority: 10, Enabled: true, ConditionTree: tree, Message: "No.",
		}
	}
	// Hopping through a plain field is refused at save.
	_, err := f.rules.SaveRule(ctx, &athenav1.SaveRuleRequest{Definition: def(`{"root":{"all":true,"conditions":[{"field":"doc.name.first","op":"is","values":["a"]}]}}`)})
	requireCode(t, err, connect.CodeInvalidArgument)
	if !strings.Contains(connectMessage(err), "is not a link") {
		t.Fatalf("message = %q", connectMessage(err))
	}
	// Three hops are refused at save.
	_, err = f.rules.SaveRule(ctx, &athenav1.SaveRuleRequest{Definition: def(`{"root":{"all":true,"conditions":[{"field":"doc.event.venue.capacity.digits","op":"is","values":["a"]}]}}`)})
	requireCode(t, err, connect.CodeInvalidArgument)
	if !strings.Contains(connectMessage(err), "more than two links") {
		t.Fatalf("message = %q", connectMessage(err))
	}
	// Mismatched kinds are refused at save.
	_, err = f.rules.SaveRule(ctx, &athenav1.SaveRuleRequest{Definition: def(`{"root":{"all":true,"conditions":[{"field":"doc.name","op":"is","fields":["doc.event.venue.capacity"]}]}}`)})
	requireCode(t, err, connect.CodeInvalidArgument)
	if !strings.Contains(connectMessage(err), "cannot compare") {
		t.Fatalf("message = %q", connectMessage(err))
	}
}
