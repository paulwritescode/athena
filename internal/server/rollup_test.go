package server

import (
	"context"
	"sync"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"connectrpc.com/connect/v2"
)

// invoiceFixture saves a submittable invoice and a payment that links to it.
// The invoice is saved first without its rollup and live fields, so a test can
// add the rollup later and watch it fill from existing payments.
type invoiceFixture struct {
	invoice, payment string
	invoiceType      *athenav1.RecordType
}

func newInvoiceFixture(t *testing.T, recordTypes recordTypeService, prefix string) invoiceFixture {
	t.Helper()
	f := invoiceFixture{invoice: prefix + "_invoice", payment: prefix + "_payment"}
	f.invoiceType = &athenav1.RecordType{Key: f.invoice, Label: "Invoice", Kind: "document", Class: "non_posting", Submittable: true, Fields: []*athenav1.RecordTypeField{
		{Key: "customer", Label: "Customer", Type: "Text"},
		moneyField("total", "Total"),
		{Key: "due", Label: "Due", Type: "Date"},
	}}
	res, err := recordTypes.SaveRecordType(context.Background(), &athenav1.SaveRecordTypeRequest{RecordType: f.invoiceType})
	if err != nil {
		t.Fatalf("save invoice: %v", err)
	}
	f.invoiceType.Revision = res.GetRecordType().GetRevision()
	mustSave(t, recordTypes, &athenav1.RecordType{Key: f.payment, Label: "Payment", Kind: "document", Class: "non_posting", Submittable: true, Fields: []*athenav1.RecordTypeField{
		{Key: "invoice", Label: "Invoice", Type: "Link", TargetRecordTypeKey: f.invoice},
		moneyField("amount", "Amount"),
		{Key: "method", Label: "Method", Type: "Text"},
	}})
	return f
}

// withDerived saves the invoice again with the paid rollup, a remaining
// formula, two live fields and a "receive payment" action.
func (f invoiceFixture) withDerived(t *testing.T, recordTypes recordTypeService) {
	t.Helper()
	paid := moneyField("paid", "Paid")
	paid.Rollup = &athenav1.RollupSpec{SourceRecordTypeKey: f.payment, LinkField: "invoice", MeasureField: "amount", CapField: "total"}
	days := numField("days_to_due", "Days to due")
	days.Formula, days.Live = "days_between(today(), doc.due)", true
	status := &athenav1.RecordTypeField{Key: "status", Label: "Status", Type: "Text", Live: true,
		Formula: `amount(doc.remaining) <= dec("0") ? "Paid" : (doc.due < today() ? "Overdue" : (amount(doc.paid) > dec("0") ? "Part paid" : "Unpaid"))`}
	def := f.invoiceType
	def.Fields = append(def.Fields, paid, formulaOf(moneyField("remaining", "Remaining"), "doc.total - doc.paid"), days, status)
	def.Actions = []*athenav1.RecordAction{{Key: "receive", Label: "Receive payment", Icon: "banknote", CreatesRecordTypeKey: f.payment, LinkField: "invoice", Submit: true,
		DisabledIf: `amount(doc.remaining) <= dec("0")`, DisabledReason: "Fully paid",
		Fields: []*athenav1.RecordActionField{{TargetField: "amount", Label: "Amount", DefaultExpression: "doc.remaining"}, {TargetField: "method", Label: "Method", DefaultExpression: `"cash"`}}}}
	res, err := recordTypes.SaveRecordType(context.Background(), &athenav1.SaveRecordTypeRequest{RecordType: def, ExpectedRevision: def.Revision})
	if err != nil {
		t.Fatalf("save invoice with derived fields: %v", err)
	}
	def.Revision = res.GetRecordType().GetRevision()
}

func fixtureInvoice(t *testing.T, records recordService, f invoiceFixture, total, due string) *athenav1.Record {
	t.Helper()
	record, err := create(t, records, f.invoice, map[string]*athenav1.FieldValue{"customer": text("Acme"), "total": text(total), "due": text(due)})
	if err != nil {
		t.Fatalf("create invoice: %v", err)
	}
	return record
}

func newPayment(t *testing.T, records recordService, f invoiceFixture, invoice *athenav1.Record, amount string) *athenav1.Record {
	t.Helper()
	record, err := create(t, records, f.payment, map[string]*athenav1.FieldValue{"invoice": text(invoice.GetId()), "amount": text(amount), "method": text("cash")})
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	return record
}

func reload(t *testing.T, records recordService, key string, record *athenav1.Record) *athenav1.Record {
	t.Helper()
	res, err := records.GetRecord(context.Background(), &athenav1.GetRecordRequest{RecordTypeKey: key, Id: record.GetId()})
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	return res.GetRecord()
}

func TestRollupSubmitAddsAndCancelRemoves(t *testing.T) {
	fixedToday(t)
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "rl_a")
	f.withDerived(t, recordTypes)
	invoice := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-12-01"))
	if got := valueOf(invoice, "paid"); got != "0.00" {
		t.Fatalf("a new invoice starts at zero, got %q", got)
	}
	first := submit(t, records, f.payment, newPayment(t, records, f, invoice, "30.00"))
	submit(t, records, f.payment, newPayment(t, records, f, invoice, "20.00"))
	after := reload(t, records, f.invoice, invoice)
	if valueOf(after, "paid") != "50.00" || valueOf(after, "remaining") != "50.00" {
		t.Fatalf("paid %q remaining %q, want 50.00 and 50.00", valueOf(after, "paid"), valueOf(after, "remaining"))
	}
	if after.GetRevision() <= invoice.GetRevision() {
		t.Fatalf("the invoice revision did not move: %d then %d", invoice.GetRevision(), after.GetRevision())
	}
	if _, err := cancel(records, f.payment, first); err != nil {
		t.Fatal(err)
	}
	after = reload(t, records, f.invoice, invoice)
	if valueOf(after, "paid") != "20.00" || valueOf(after, "remaining") != "80.00" {
		t.Fatalf("after cancel paid %q remaining %q", valueOf(after, "paid"), valueOf(after, "remaining"))
	}
	activity, err := records.ListRecordActivity(context.Background(), &athenav1.ListRecordActivityRequest{RecordTypeKey: f.invoice, Id: invoice.GetId()})
	if err != nil || activity.GetEvents()[0].GetEvent() != "total_removed" {
		t.Fatalf("the invoice timeline does not show the removal: %v %v", activity, err)
	}
}

func TestRollupRefusesPassingTheCapAndLeavesTheTotal(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "rl_b")
	f.withDerived(t, recordTypes)
	invoice := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-12-01"))
	submit(t, records, f.payment, newPayment(t, records, f, invoice, "70.00"))
	over := newPayment(t, records, f, invoice, "40.00")
	_, err := records.SubmitRecord(context.Background(), &athenav1.SubmitRecordRequest{RecordTypeKey: f.payment, Id: over.GetId(), ExpectedRevision: over.GetRevision()})
	requireCode(t, err, connect.CodeFailedPrecondition)
	if got := valueOf(reload(t, records, f.invoice, invoice), "paid"); got != "70.00" {
		t.Fatalf("a refused submit changed the total to %q", got)
	}
	if state := reload(t, records, f.payment, over).GetDocstate(); state != 0 {
		t.Fatalf("the refused payment is in state %d, want draft", state)
	}
	exact := newPayment(t, records, f, invoice, "30.00")
	submit(t, records, f.payment, exact)
	if got := valueOf(reload(t, records, f.invoice, invoice), "remaining"); got != "0.00" {
		t.Fatalf("paying the balance leaves %q", got)
	}
}

func TestRollupTwoPaymentsAtOnceCannotPassTheCap(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "rl_c")
	f.withDerived(t, recordTypes)
	invoice := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-12-01"))
	payments := []*athenav1.Record{newPayment(t, records, f, invoice, "60.00"), newPayment(t, records, f, invoice, "60.00")}
	errs := make([]error, len(payments))
	var wg sync.WaitGroup
	for i, p := range payments {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = records.SubmitRecord(context.Background(), &athenav1.SubmitRecordRequest{RecordTypeKey: f.payment, Id: p.GetId(), ExpectedRevision: p.GetRevision()})
		}()
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("exactly one payment may pass, got %v and %v", errs[0], errs[1])
	}
	if got := valueOf(reload(t, records, f.invoice, invoice), "paid"); got != "60.00" {
		t.Fatalf("paid = %q, want 60.00", got)
	}
}

func TestRollupClientCannotWriteIt(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "rl_d")
	f.withDerived(t, recordTypes)
	invoice := fixtureInvoice(t, records, f, "100.00", "2026-12-01")
	requireCode(t, update(records, f.invoice, invoice, map[string]*athenav1.FieldValue{"paid": text("100.00")}), connect.CodeInvalidArgument)
	_, err := create(t, records, f.invoice, map[string]*athenav1.FieldValue{"total": text("5.00"), "paid": text("5.00")})
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestRollupBackfillsFromExistingPaymentsOnFirstSave(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "rl_e")
	invoice := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-12-01"))
	submit(t, records, f.payment, newPayment(t, records, f, invoice, "25.00"))
	submit(t, records, f.payment, newPayment(t, records, f, invoice, "10.00"))
	newPayment(t, records, f, invoice, "5.00") // a draft does not count
	cancelled := submit(t, records, f.payment, newPayment(t, records, f, invoice, "1.00"))
	if _, err := cancel(records, f.payment, cancelled); err != nil {
		t.Fatal(err)
	}
	f.withDerived(t, recordTypes)
	after := reload(t, records, f.invoice, invoice)
	if valueOf(after, "paid") != "35.00" || valueOf(after, "remaining") != "65.00" {
		t.Fatalf("backfill gave paid %q remaining %q, want 35.00 and 65.00", valueOf(after, "paid"), valueOf(after, "remaining"))
	}
}

func TestRollupSaveChecksTheDefinition(t *testing.T) {
	recordTypes, records := newServices(t)
	_ = records
	f := newInvoiceFixture(t, recordTypes, "rl_f")
	try := func(mutate func(*athenav1.RecordTypeField)) error {
		paid := moneyField("paid", "Paid")
		paid.Rollup = &athenav1.RollupSpec{SourceRecordTypeKey: f.payment, LinkField: "invoice", MeasureField: "amount"}
		mutate(paid)
		def := &athenav1.RecordType{Key: f.invoice, Label: "Invoice", Kind: "document", Class: "non_posting", Submittable: true, Revision: f.invoiceType.Revision,
			Fields: append(append([]*athenav1.RecordTypeField{}, f.invoiceType.Fields...), paid)}
		_, err := recordTypes.SaveRecordType(context.Background(), &athenav1.SaveRecordTypeRequest{RecordType: def, ExpectedRevision: f.invoiceType.Revision})
		return err
	}
	requireCode(t, try(func(p *athenav1.RecordTypeField) { p.Rollup.SourceRecordTypeKey = "missing_type" }), connect.CodeInvalidArgument)
	requireCode(t, try(func(p *athenav1.RecordTypeField) { p.Rollup.LinkField = "method" }), connect.CodeInvalidArgument)
	requireCode(t, try(func(p *athenav1.RecordTypeField) { p.Rollup.MeasureField = "method" }), connect.CodeInvalidArgument)
	requireCode(t, try(func(p *athenav1.RecordTypeField) { p.Rollup.CapField = "paid" }), connect.CodeInvalidArgument)
	requireCode(t, try(func(p *athenav1.RecordTypeField) { p.Currency = "EUR" }), connect.CodeInvalidArgument)
	requireCode(t, try(func(p *athenav1.RecordTypeField) { p.Required = true }), connect.CodeInvalidArgument)
	requireCode(t, try(func(p *athenav1.RecordTypeField) { p.Formula = "doc.total" }), connect.CodeInvalidArgument)
	if err := try(func(*athenav1.RecordTypeField) {}); err != nil {
		t.Fatalf("a valid rollup was refused: %v", err)
	}
}
