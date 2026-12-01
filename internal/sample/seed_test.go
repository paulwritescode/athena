package sample

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/server"
	"athena-erp/internal/types"
)

// applied applies the Circle Space sample to a fresh database.
func applied(t *testing.T) (*server.Kernel, context.Context, *sql.DB, Report) {
	t.Helper()
	k, ctx, db := openFreshDB(t)
	s, err := Load(EventManagement)
	if err != nil {
		t.Fatal(err)
	}
	report, err := Apply(ctx, k, s)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	return k, ctx, db, report
}

func scalar(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	var out sql.NullString
	if err := db.QueryRow(query, args...).Scan(&out); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return out.String
}

func sameDecimal(t *testing.T, got, want string) {
	t.Helper()
	g, err := types.ParseDecimal(got)
	if err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
	if !g.Equal(types.MustDecimal(want)) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func (a *appliedSample) seedCountsAndPeople(t *testing.T) {
	report := a.report
	want := map[string]int{"event": 2, "guest": guestTotal, "invitation": guestTotal, "rsvp": guestTotal, "sales_invoice": 4, "payment": 5, "purchase_invoice": 2, "goods_receipt": 2, "stock_issue": 1, "vendor": 8, "caterer": 2}
	for key, n := range want {
		if report.Seeded[key] != n {
			t.Errorf("%s: seeded %d, want %d", key, report.Seeded[key], n)
		}
	}
	if report.Rules != 9 || report.Lists != 15 {
		t.Errorf("Rules = %d, lists = %d; want 5 posting and 4 builder Rules, 15 lists", report.Rules, report.Lists)
	}
}

func TestSeedGuestNamesAreDistinctAndInvented(t *testing.T) {
	s, err := Load(EventManagement)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for g := 0; g < guestTotal; g++ {
		first := s.Seed.Names.First[(g*7)%len(s.Seed.Names.First)]
		last := s.Seed.Names.Last[(g*11+g/len(s.Seed.Names.First))%len(s.Seed.Names.Last)]
		if seen[first+" "+last] {
			t.Fatalf("guest %d repeats the name %s %s", g, first, last)
		}
		seen[first+" "+last] = true
	}
}

func TestSeedFilesRefuseNumbers(t *testing.T) {
	if err := checkSeedValues("x", map[string]any{"amount": json.Number("100.50")}); err == nil || !strings.Contains(err.Error(), "exact decimal text") {
		t.Fatalf("a JSON number must be refused: %v", err)
	}
	if err := checkSeedValues("x", map[string]any{"amount": "100.50", "ok": true}); err != nil {
		t.Fatal(err)
	}
}

func (a *appliedSample) seedBooksBalanceAndVATIsExact(t *testing.T) {
	db := a.db
	sameDecimal(t, scalar(t, db, `SELECT SUM(debit_base) - SUM(credit_base) FROM l_gl`), "0")
	// Output VAT on the four sales invoices: 16% of the standard-rated lines
	// (370,000 + 245,000 + 200,000 + 295,000 = 1,110,000), read from the
	// ledger setting, never hard-coded.
	sameDecimal(t, scalar(t, db, `SELECT SUM(credit_base) FROM l_gl WHERE account_name = 'vat_payable'`), "177600.00")
	// Input VAT: 16% of the standard-rated purchases (5,100 + 3,065).
	sameDecimal(t, scalar(t, db, `SELECT SUM(debit_base) FROM l_gl WHERE account_name = 'vat_recoverable'`), "1306.40")
	// Event income: the net of every sales line.
	sameDecimal(t, scalar(t, db, `SELECT SUM(credit_base) FROM l_gl WHERE account_name = 'event_income'`), "1130000.00")
}

func (a *appliedSample) seedLeavesTwoInvoicesPartlyUnpaid(t *testing.T) {
	db := a.db
	rows, err := db.Query(`SELECT residual_amount FROM athena_party_items WHERE source_voucher_type = 'sales_invoice' AND status <> 'settled'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var amount string
		if err := rows.Scan(&amount); err != nil {
			t.Fatal(err)
		}
		d, err := types.ParseDecimal(amount)
		if err != nil {
			t.Fatal(err)
		}
		rounded, err := d.Round(2, types.HalfUp)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, rounded.String())
	}
	sort.Strings(got)
	if len(got) != 2 || got[0] != "154200.00" || got[1] != "242200.00" {
		t.Fatalf("unpaid sales invoice residuals = %v, want 154,200.00 and 242,200.00", got)
	}
}

func (a *appliedSample) seedStockMatchesReceiptsAndIssues(t *testing.T) {
	db := a.db
	// Tilapia: 14 kg received for the wedding, none issued.
	sameDecimal(t, scalar(t, db, `SELECT b.on_hand FROM athena_stock_bins b JOIN p_workspace__ingredient i ON i.id = b.item_id WHERE i.name = 'Tilapia fillet'`), "14")
	// Launch rice: 12 kg in, 8.4 kg out, 3 kg in for the wedding.
	sameDecimal(t, scalar(t, db, `SELECT b.on_hand FROM athena_stock_bins b JOIN p_workspace__ingredient i ON i.id = b.item_id WHERE i.name = 'Basmati rice'`), "6.6")
	// The stock-to-books check holds: bins and the food stock account agree.
	sameDecimal(t, scalar(t, db, `SELECT COALESCE(SUM(value_on_hand), 0) FROM athena_stock_bins`), scalar(t, db, `SELECT SUM(debit_base - credit_base) FROM l_gl WHERE account_name = 'stock_food'`))
}

func (a *appliedSample) seedConsentComesBeforeHealthNotes(t *testing.T) {
	db := a.db
	bad := scalar(t, db, `SELECT COUNT(*) FROM p_workspace__rsvp r LEFT JOIN p_workspace__dietary_requirement d ON d.id = r.dietary
		WHERE ((d.name IS NOT NULL AND d.name <> 'No special requirement') OR (r.allergies_note IS NOT NULL AND r.allergies_note <> '')) AND (r.consent_given IS NULL OR r.consent_given = 0 OR r.consent_on IS NULL)`)
	if bad != "0" {
		t.Fatalf("%s RSVPs hold a dietary or health answer without consent", bad)
	}
	if scalar(t, db, `SELECT COUNT(*) FROM p_workspace__rsvp WHERE response = 'invited' AND (dietary IS NOT NULL OR allergies_note IS NOT NULL)`) != "0" {
		t.Fatal("a guest who has not answered holds personal notes")
	}
}

func (a *appliedSample) seedInvoicesShowWhatIsPaid(t *testing.T) {
	for _, pair := range [][2]string{{"sales_invoice", "sales_invoice"}, {"purchase_invoice", "purchase_invoice"}} {
		res, err := a.k.Records.ListRecords(a.ctx, &athenav1.ListRecordsRequest{RecordTypeKey: pair[0], PageSize: 50})
		if err != nil {
			t.Fatal(err)
		}
		for _, invoice := range res.GetRecords() {
			want := scalar(t, a.db, "SELECT COALESCE(SUM(`amount`) / 100, 0) FROM `p_workspace__payment` WHERE `"+pair[1]+"` = ? AND `docstate` = 1", invoice.GetId())
			sameDecimal(t, invoice.GetValues()["paid_amount"].GetStringValue(), want)
			total := types.MustDecimal(invoice.GetValues()["total_amount"].GetStringValue())
			paid := types.MustDecimal(invoice.GetValues()["paid_amount"].GetStringValue())
			sameDecimal(t, invoice.GetValues()["remaining"].GetStringValue(), total.Sub(paid).String())
			if invoice.GetValues()["payment_status"].GetStringValue() == "" {
				t.Fatalf("%s %s has no payment status", pair[0], invoice.GetId())
			}
		}
	}
	scope, err := a.k.Workspace.GetViewScope(a.ctx, &athenav1.GetViewScopeRequest{})
	if err != nil || scope.GetRecordTypeKey() != "client" {
		t.Fatalf("view scope = %v %v", scope, err)
	}
}

// appliedSample is one applied Circle Space workspace the read-only seed
// checks share, so the sample applies once for all of them.
type appliedSample struct {
	k      *server.Kernel
	ctx    context.Context
	db     *sql.DB
	report Report
}

func TestSeedContents(t *testing.T) {
	k, ctx, db, report := applied(t)
	a := &appliedSample{k: k, ctx: ctx, db: db, report: report}
	t.Run("counts", a.seedCountsAndPeople)
	t.Run("books", a.seedBooksBalanceAndVATIsExact)
	t.Run("unpaid", a.seedLeavesTwoInvoicesPartlyUnpaid)
	t.Run("stock", a.seedStockMatchesReceiptsAndIssues)
	t.Run("consent", a.seedConsentComesBeforeHealthNotes)
	t.Run("payments", a.seedInvoicesShowWhatIsPaid)
}

func TestApplyIsDeterministic(t *testing.T) {
	first := dump(t)
	second := dump(t)
	if len(first) == 0 || first != second {
		t.Fatalf("two applies differ:\nfirst  %.400s\nsecond %.400s", first, second)
	}
}

// dump applies the sample to a fresh database and renders every top-level
// Record with its ids replaced by their position, so two applies compare
// equal when only ids and timestamps differ.
func dump(t *testing.T) string {
	k, ctx, _, _ := applied(t)
	listed, err := k.RecordTypes.ListRecordTypes(ctx, &athenav1.ListRecordTypesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		typ    string
		record *athenav1.Record
	}
	var rows []row
	order := map[string]string{}
	for _, rt := range listed.GetRecordTypes() {
		if rt.GetKind() == "child" {
			continue
		}
		token := ""
		for {
			res, err := k.Records.ListRecords(ctx, &athenav1.ListRecordsRequest{RecordTypeKey: rt.GetKey(), PageSize: 200, PageToken: token})
			if err != nil {
				t.Fatal(err)
			}
			for _, rec := range res.GetRecords() {
				rows = append(rows, row{rt.GetKey(), rec})
				order[rec.GetId()] = fmt.Sprintf("%s#%d", rt.GetKey(), len(rows))
			}
			if token = res.GetNextPageToken(); token == "" {
				break
			}
		}
	}
	var out strings.Builder
	for _, r := range rows {
		keys := make([]string, 0, len(r.record.GetValues()))
		for key := range r.record.GetValues() {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		fmt.Fprintf(&out, "%s", order[r.record.GetId()])
		for _, key := range keys {
			v := r.record.GetValues()[key].GetStringValue()
			if mapped, ok := order[v]; ok {
				v = mapped
			}
			fmt.Fprintf(&out, "|%s=%s", key, v)
		}
		out.WriteString("\n")
	}
	return out.String()
}
