package server

import (
	"context"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
	"athena-erp/internal/lifecycle"
	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
)

func runAction(records recordService, f invoiceFixture, invoice *athenav1.Record, op string, values map[string]*athenav1.FieldValue) (*athenav1.RunRecordActionResponse, error) {
	return records.RunRecordAction(context.Background(), &athenav1.RunRecordActionRequest{RecordTypeKey: f.invoice, Id: invoice.GetId(), ActionKey: "receive", OperationId: op, Values: values})
}

func rowCount(t *testing.T, records recordService, key string) int {
	t.Helper()
	var n int
	if err := records.db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+dialect.QuoteIdent(recordTypeTableName(key))).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRecordActionFillsTheLinkAndDefaultsAndSubmits(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "ra_a")
	f.withDerived(t, recordTypes)
	invoice := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-12-01"))
	res, err := runAction(records, f, invoice, uuid.NewString(), map[string]*athenav1.FieldValue{"amount": text("40.00")})
	if err != nil {
		t.Fatal(err)
	}
	payment := res.GetRecord()
	if payment.GetDocstate() != int32(lifecycle.Submitted) || valueOf(payment, "invoice") != invoice.GetId() || valueOf(payment, "amount") != "40.00" || valueOf(payment, "method") != "cash" {
		t.Fatalf("payment = %v", payment.GetValues())
	}
	// With no amount given, the default expression pays the remaining balance.
	res, err = runAction(records, f, invoice, uuid.NewString(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if valueOf(res.GetRecord(), "amount") != "60.00" {
		t.Fatalf("default amount = %q, want 60.00", valueOf(res.GetRecord(), "amount"))
	}
	after := reload(t, records, f.invoice, invoice)
	if valueOf(after, "remaining") != "0.00" {
		t.Fatalf("remaining = %q", valueOf(after, "remaining"))
	}
	// Fully paid: the action is disabled with its reason.
	_, err = runAction(records, f, after, uuid.NewString(), nil)
	requireCode(t, err, connect.CodeFailedPrecondition)
	if connect.CodeOf(err) == connect.CodeFailedPrecondition && err.Error() == "" {
		t.Fatal("no reason given")
	}
	_, err = runAction(records, f, after, "", map[string]*athenav1.FieldValue{"nonsense": text("x")})
	requireCode(t, err, connect.CodeFailedPrecondition)
}

func TestRecordActionOverpaymentLeavesNoDraft(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "ra_b")
	f.withDerived(t, recordTypes)
	invoice := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-12-01"))
	before := rowCount(t, records, f.payment)
	_, err := runAction(records, f, invoice, uuid.NewString(), map[string]*athenav1.FieldValue{"amount": text("150.00")})
	requireCode(t, err, connect.CodeFailedPrecondition)
	if after := rowCount(t, records, f.payment); after != before {
		t.Fatalf("payments went from %d to %d: a draft was left behind", before, after)
	}
	if got := valueOf(reload(t, records, f.invoice, invoice), "paid"); got != "0.00" {
		t.Fatalf("paid = %q", got)
	}
}

func TestRecordActionReplaysOnTheSameOperationID(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "ra_c")
	f.withDerived(t, recordTypes)
	invoice := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-12-01"))
	op := uuid.NewString()
	first, err := runAction(records, f, invoice, op, map[string]*athenav1.FieldValue{"amount": text("25.00")})
	if err != nil || first.GetReplayed() {
		t.Fatalf("first run: %v replayed=%v", err, first.GetReplayed())
	}
	again, err := runAction(records, f, reload(t, records, f.invoice, invoice), op, map[string]*athenav1.FieldValue{"amount": text("25.00")})
	if err != nil || !again.GetReplayed() || again.GetRecord().GetId() != first.GetRecord().GetId() {
		t.Fatalf("repeat: %v replayed=%v", err, again.GetReplayed())
	}
	if n := rowCount(t, records, f.payment); n != 1 {
		t.Fatalf("%d payments after a repeat, want 1", n)
	}
	if got := valueOf(reload(t, records, f.invoice, invoice), "paid"); got != "25.00" {
		t.Fatalf("paid = %q after a repeat", got)
	}
}

func TestRecordActionNeedsCreateOnTheTarget(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "ra_d")
	f.withDerived(t, recordTypes)
	invoice := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-12-01"))
	ctx := auth.WithPrincipal(context.Background(), &auth.Principal{Username: "clerk"})
	_, err := records.RunRecordAction(ctx, &athenav1.RunRecordActionRequest{RecordTypeKey: f.invoice, Id: invoice.GetId(), ActionKey: "receive"})
	requireCode(t, err, connect.CodePermissionDenied)
	_, err = records.RunRecordAction(context.Background(), &athenav1.RunRecordActionRequest{RecordTypeKey: f.invoice, Id: invoice.GetId(), ActionKey: "missing"})
	requireCode(t, err, connect.CodeNotFound)
}

func TestRecordTypeSaveChecksActions(t *testing.T) {
	recordTypes, _ := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "ra_e")
	save := func(mutate func(*athenav1.RecordAction)) error {
		action := &athenav1.RecordAction{Key: "receive", Label: "Receive", CreatesRecordTypeKey: f.payment, LinkField: "invoice", Submit: true,
			Fields: []*athenav1.RecordActionField{{TargetField: "amount", DefaultExpression: "doc.total"}}}
		mutate(action)
		def := &athenav1.RecordType{Key: f.invoice, Label: "Invoice", Kind: "document", Class: "non_posting", Submittable: true, Revision: f.invoiceType.Revision,
			Fields: f.invoiceType.Fields, Actions: []*athenav1.RecordAction{action}}
		_, err := recordTypes.SaveRecordType(context.Background(), &athenav1.SaveRecordTypeRequest{RecordType: def, ExpectedRevision: f.invoiceType.Revision})
		return err
	}
	requireCode(t, save(func(a *athenav1.RecordAction) { a.CreatesRecordTypeKey = "nope" }), connect.CodeInvalidArgument)
	requireCode(t, save(func(a *athenav1.RecordAction) { a.LinkField = "method" }), connect.CodeInvalidArgument)
	requireCode(t, save(func(a *athenav1.RecordAction) { a.Fields[0].TargetField = "missing" }), connect.CodeInvalidArgument)
	requireCode(t, save(func(a *athenav1.RecordAction) { a.Fields[0].DefaultExpression = "doc.nothing" }), connect.CodeInvalidArgument)
	requireCode(t, save(func(a *athenav1.RecordAction) { a.Fields[0].DefaultExpression = "doc.customer" }), connect.CodeInvalidArgument)
	requireCode(t, save(func(a *athenav1.RecordAction) { a.DisabledIf = "true" }), connect.CodeInvalidArgument)
	if err := save(func(*athenav1.RecordAction) {}); err != nil {
		t.Fatalf("a valid action was refused: %v", err)
	}
}
