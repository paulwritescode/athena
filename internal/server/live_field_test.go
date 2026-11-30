package server

import (
	"context"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"connectrpc.com/connect/v2"
)

func TestLiveFieldsAreWorkedOutOnReadAndNeverStored(t *testing.T) {
	fixedToday(t) // 2026-11-19
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "lv_a")
	f.withDerived(t, recordTypes)
	open := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-11-29"))
	late := submit(t, records, f.invoice, fixtureInvoice(t, records, f, "100.00", "2026-11-14"))
	got := reload(t, records, f.invoice, open)
	if valueOf(got, "days_to_due") != "10" || valueOf(got, "status") != "Unpaid" {
		t.Fatalf("open invoice: days %q status %q", valueOf(got, "days_to_due"), valueOf(got, "status"))
	}
	submit(t, records, f.payment, newPayment(t, records, f, open, "40.00"))
	if got := reload(t, records, f.invoice, open); valueOf(got, "status") != "Part paid" {
		t.Fatalf("status = %q, want Part paid", valueOf(got, "status"))
	}
	submit(t, records, f.payment, newPayment(t, records, f, open, "60.00"))
	if got := reload(t, records, f.invoice, open); valueOf(got, "status") != "Paid" {
		t.Fatalf("status = %q, want Paid", valueOf(got, "status"))
	}
	list, err := records.ListRecords(context.Background(), &athenav1.ListRecordsRequest{RecordTypeKey: f.invoice})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, r := range list.GetRecords() {
		seen[r.GetId()] = valueOf(r, "status") + "/" + valueOf(r, "days_to_due")
	}
	if seen[late.GetId()] != "Overdue/-5" || seen[open.GetId()] != "Paid/10" {
		t.Fatalf("list values = %v", seen)
	}
	var stored *string
	row := records.db.QueryRowContext(context.Background(), "SELECT `status` FROM "+dialect.QuoteIdent(recordTypeTableName(f.invoice))+" WHERE `id` = ?", late.GetId())
	if err := row.Scan(&stored); err != nil || stored != nil {
		t.Fatalf("a live field was stored: %v %v", stored, err)
	}
}

func TestLiveFieldsRefuseWritesFiltersAndStoredReaders(t *testing.T) {
	recordTypes, records := newServices(t)
	f := newInvoiceFixture(t, recordTypes, "lv_b")
	f.withDerived(t, recordTypes)
	invoice := fixtureInvoice(t, records, f, "100.00", "2026-12-01")
	requireCode(t, update(records, f.invoice, invoice, map[string]*athenav1.FieldValue{"status": text("Paid")}), connect.CodeInvalidArgument)
	_, err := records.ListRecords(context.Background(), &athenav1.ListRecordsRequest{RecordTypeKey: f.invoice, Filter: `doc.status == "Paid"`})
	requireCode(t, err, connect.CodeInvalidArgument)
	// A stored formula cannot read a live field.
	def := f.invoiceType
	def.Fields = append(def.Fields, formulaOf(numField("copy", "Copy"), "doc.days_to_due"))
	_, err = recordTypes.SaveRecordType(context.Background(), &athenav1.SaveRecordTypeRequest{RecordType: def, ExpectedRevision: def.Revision})
	requireCode(t, err, connect.CodeInvalidArgument)
	// A stored formula cannot use today(), but a live one can.
	def.Fields = append(def.Fields[:len(def.Fields)-1], formulaOf(numField("stored_days", "Stored days"), "days_between(today(), doc.due)"))
	_, err = recordTypes.SaveRecordType(context.Background(), &athenav1.SaveRecordTypeRequest{RecordType: def, ExpectedRevision: def.Revision})
	requireCode(t, err, connect.CodeInvalidArgument)
}
