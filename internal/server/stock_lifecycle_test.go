package server

import (
	"context"
	"fmt"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/ledger"
	"athena-erp/internal/posting"
	"athena-erp/internal/rules"
	"athena-erp/internal/types"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
)

// stockFixture adds stock vouchers to the posting fixture: a receipt (grn)
// and an issue (gin) document whose posting Rules declare stock moves.
type stockFixture struct {
	*postingFixture
	item string
}

func newStockFixture(t *testing.T) *stockFixture {
	t.Helper()
	f := &stockFixture{postingFixture: newPostingFixture(t), item: uuid.NewString()}
	ctx := context.Background()
	if _, err := f.masters.SaveAccountType(ctx, ledger.AccountType{Name: "expense", Label: "Expense", NormalBalance: "debit"}); err != nil {
		t.Fatal(err)
	}
	for _, account := range []ledger.Account{
		{Name: "stock", Label: "Stock", Type: "asset"},
		{Name: "clearing", Label: "Clearing", Type: "asset"},
		{Name: "cogs", Label: "Cost of sales", Type: "expense"},
	} {
		if _, err := f.masters.SaveAccount(ctx, account, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.masters.SaveUoMFamily(ctx, ledger.UoMFamily{Name: "units", Label: "Units", BaseUnit: "each"}, 0); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"grn", "gin", "gqo"} {
		mustSave(t, f.types, &athenav1.RecordType{Key: key, Label: key, Kind: "document", Class: "posting", Submittable: true, Fields: []*athenav1.RecordTypeField{
			{Key: "qty", Label: "Quantity", Type: "Number"},
			{Key: "cost", Label: "Cost", Type: "Number"},
		}})
	}
	f.rule(t, "grn", "grn_stock", "doc.qty", "doc.cost", "offset", "clearing", "True")
	f.rule(t, "gin", "gin_stock", `decimal("0") - doc.qty`, "None", "offset", "cogs", "True")
	return f
}

// rule saves an enabled posting Rule that posts one stock move.
func (f *stockFixture) rule(t *testing.T, recordType, key, quantity, cost, _, offset, valued string) {
	t.Helper()
	source := fmt.Sprintf(`
def post(doc, ctx):
    return {
        "book": "main",
        "posting_date": "2026-06-15",
        "lines": [],
        "stock": [{
            "company": "acme", "owner": "company", "item_type": "item", "item_id": %q,
            "control_account": "stock", "offset_account": %q, "location": "wh_main",
            "quantity": %s, "quantity_uom": "each", "unit_cost": %s, "valued": %s,
        }],
    }
def fixtures():
    return [{"name": "standard", "values": {"qty": decimal("5"), "cost": decimal("10")}}]
`, f.item, offset, quantity, cost, valued)
	if _, err := f.rules.SaveRule(context.Background(), &athenav1.SaveRuleRequest{Definition: &athenav1.RuleDefinition{
		Key: key, Label: key, RuleType: "posting", RecordTypeKey: recordType, Event: "on_submit", Enabled: true, Source: source,
	}}); err != nil {
		t.Fatalf("save rule %s: %v", key, err)
	}
}

func (f *stockFixture) doc(t *testing.T, key, qty, cost string) *athenav1.Record {
	t.Helper()
	record, err := create(t, f.records, key, map[string]*athenav1.FieldValue{"qty": text(qty), "cost": text(cost)})
	if err != nil {
		t.Fatalf("create %s: %v", key, err)
	}
	return record
}

func (f *stockFixture) bin(t *testing.T) (qty, value string) {
	t.Helper()
	if err := f.db.QueryRow(`SELECT on_hand, value_on_hand FROM athena_stock_bins WHERE item_id = ?`, f.item).Scan(&qty, &value); err != nil {
		t.Fatalf("read bin: %v", err)
	}
	return qty, value
}

func (f *stockFixture) glBalance(t *testing.T, account string) string {
	t.Helper()
	var balance string
	if err := f.db.QueryRow(`SELECT COALESCE(SUM(debit_base - credit_base), 0) FROM l_gl WHERE account_name = ?`, account).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	return balance
}

func TestSubmitMovesStockInTheSameTransactionAsThePost(t *testing.T) {
	f := newStockFixture(t)
	receipt := f.doc(t, "grn", "100", "10")
	submit(t, f.records, "grn", receipt)
	if qty, value := f.bin(t); qty != "100.000000" || value != "1000.000000" {
		t.Fatalf("bin = %s / %s, want 100 / 1000", qty, value)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_stock WHERE voucher_id = ? AND event = 'submit'`, receipt.GetId()); got != 1 {
		t.Fatalf("stock rows = %d, want 1", got)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_gl WHERE voucher_id = ?`, receipt.GetId()); got != 2 {
		t.Fatalf("ledger rows = %d, want 2 value legs", got)
	}
	if got := f.glBalance(t, "stock"); got != "1000.000000" {
		t.Fatalf("GL stock = %s, want 1000", got)
	}
	var groups, linked int
	f.db.QueryRow(`SELECT COUNT(*) FROM athena_posting_groups WHERE voucher_id = ? AND event = 'submit'`, receipt.GetId()).Scan(&groups)
	f.db.QueryRow(`SELECT COUNT(*) FROM l_stock s JOIN l_gl g ON g.posting_group_id = s.posting_group_id WHERE s.voucher_id = ?`, receipt.GetId()).Scan(&linked)
	if groups != 1 || linked != 2 {
		t.Fatalf("groups = %d, stock rows sharing the GL group = %d, want 1 and 2", groups, linked)
	}
}

func TestIssueTakesTheMovingAverageAndCancelMirrorsIt(t *testing.T) {
	f := newStockFixture(t)
	submit(t, f.records, "grn", f.doc(t, "grn", "100", "10"))
	issue := submit(t, f.records, "gin", f.doc(t, "gin", "40", "0"))
	if qty, value := f.bin(t); qty != "60.000000" || value != "600.000000" {
		t.Fatalf("bin after issue = %s / %s, want 60 / 600", qty, value)
	}
	if got := f.glBalance(t, "cogs"); got != "400.000000" {
		t.Fatalf("cost of sales = %s, want 400", got)
	}
	if _, err := cancel(f.records, "gin", issue); err != nil {
		t.Fatalf("cancel issue: %v", err)
	}
	if qty, value := f.bin(t); qty != "100.000000" || value != "1000.000000" {
		t.Fatalf("bin after cancel = %s / %s, want 100 / 1000", qty, value)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_stock WHERE voucher_id = ? AND event = 'cancel' AND is_reversal = 1`, issue.GetId()); got != 1 {
		t.Fatalf("flagged stock mirrors = %d, want 1", got)
	}
	if got := f.glBalance(t, "cogs"); got != "0.000000" {
		t.Fatalf("cost of sales after cancel = %s, want 0", got)
	}
	if got := f.glBalance(t, "stock"); got != "1000.000000" {
		t.Fatalf("GL stock after cancel = %s, want 1000", got)
	}
}

func TestNegativeStockRefusesTheSubmitAndRollsEverythingBack(t *testing.T) {
	f := newStockFixture(t)
	submit(t, f.records, "grn", f.doc(t, "grn", "10", "10"))
	issue := f.doc(t, "gin", "11", "0")
	_, err := f.records.SubmitRecord(context.Background(), &athenav1.SubmitRecordRequest{RecordTypeKey: "gin", Id: issue.GetId(), ExpectedRevision: issue.GetRevision()})
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("submit error = %v, want failed precondition", err)
	}
	if qty, _ := f.bin(t); qty != "10.000000" {
		t.Fatalf("bin = %s, want 10 untouched", qty)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_stock WHERE voucher_id = ?`, issue.GetId()); got != 0 {
		t.Fatalf("stock rows = %d, want 0", got)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM athena_posting_groups WHERE voucher_id = ?`, issue.GetId()); got != 0 {
		t.Fatalf("posting groups = %d, want 0", got)
	}
	reloaded, err := f.records.GetRecord(context.Background(), &athenav1.GetRecordRequest{RecordTypeKey: "gin", Id: issue.GetId()})
	if err != nil || reloaded.GetRecord().GetDocstate() != int32(0) {
		t.Fatalf("document = %v, %v; want it still a draft", reloaded.GetRecord().GetDocstate(), err)
	}
}

func TestCancelBlockedWhenTheReceiptWasConsumed(t *testing.T) {
	f := newStockFixture(t)
	receipt := submit(t, f.records, "grn", f.doc(t, "grn", "100", "10"))
	submit(t, f.records, "gin", f.doc(t, "gin", "40", "0"))
	_, err := cancel(f.records, "grn", receipt)
	if err == nil {
		t.Fatal("cancel of a consumed receipt succeeded")
	}
	if qty, _ := f.bin(t); qty != "60.000000" {
		t.Fatalf("bin = %s, want 60 untouched", qty)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_gl WHERE voucher_id = ? AND is_reversal = 1`, receipt.GetId()); got != 0 {
		t.Fatalf("GL reversals = %d, want 0 after the refused cancel", got)
	}
}

func TestQuantityOnlyMovesPostNoLegsAndCancelMirrors(t *testing.T) {
	f := newStockFixture(t)
	f.rule(t, "gqo", "gqo_stock", "doc.qty", "None", "offset", "clearing", "False")
	receipt := submit(t, f.records, "gqo", f.doc(t, "gqo", "7", "0"))
	if qty, value := f.bin(t); qty != "7.000000" || value != "0.000000" {
		t.Fatalf("bin = %s / %s, want 7 / 0", qty, value)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_gl`); got != 0 {
		t.Fatalf("ledger rows = %d, want none for quantity-only stock", got)
	}
	if _, err := cancel(f.records, "gqo", receipt); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if qty, _ := f.bin(t); qty != "0.000000" {
		t.Fatalf("bin after cancel = %s, want 0", qty)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_stock WHERE voucher_id = ? AND event = 'cancel' AND is_reversal = 1`, receipt.GetId()); got != 1 {
		t.Fatalf("flagged mirrors = %d, want 1", got)
	}
}

func TestStockSubmitReplaysItsFirstResult(t *testing.T) {
	f := newStockFixture(t)
	receipt := submit(t, f.records, "grn", f.doc(t, "grn", "100", "10"))
	ctx := context.Background()
	engine := &posting.Engine{DB: f.db, Dialect: dialect, Workspace: f.records.workspace}
	replay := func() error {
		tx, err := f.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		named := namedPlan{rule: "grn_stock", plan: posting.Plan{VoucherType: "grn", VoucherID: receipt.GetId(), Revision: receipt.GetRevision(),
			Event: posting.EventSubmit, Book: "main", PostingDate: "2026-06-15"},
			stock: []rules.StockMove{{Company: "acme", Owner: "company", ItemType: "item", ItemID: f.item,
				ControlAccount: "stock", OffsetAccount: "clearing", Location: "wh_main",
				Quantity: types.MustDecimal("100"), QuantityUOM: "each", UnitCost: types.MustDecimal("10"), Valued: true}}}
		opts := posting.PostOptions{Actor: "tester", Source: "test", OperationID: operationID("submit", "grn", receipt.GetId(), receipt.GetRevision(), "main")}
		if err := f.records.postWithStock(ctx, tx, engine, &named, opts); err != nil {
			return err
		}
		return tx.Commit()
	}
	if err := replay(); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_stock WHERE voucher_id = ?`, receipt.GetId()); got != 1 {
		t.Fatalf("stock rows after replay = %d, want 1", got)
	}
	if got := queryInt(t, f.db, `SELECT COUNT(*) FROM l_gl WHERE voucher_id = ?`, receipt.GetId()); got != 2 {
		t.Fatalf("ledger rows after replay = %d, want 2", got)
	}
}

func TestApprovalHashCoversStockMoves(t *testing.T) {
	plan := posting.Plan{VoucherType: "grn", VoucherID: "v1", Revision: 1, Event: posting.EventSubmit, Book: "main", PostingDate: "2026-06-15"}
	move := rules.StockMove{Company: "acme", ItemType: "item", ItemID: "i1", Location: "wh_main",
		Quantity: types.MustDecimal("5"), QuantityUOM: "each", UnitCost: types.MustDecimal("10"), Valued: true}
	hash := func(m rules.StockMove) string {
		h, err := hashNamedPlans([]namedPlan{{plan: plan, stock: []rules.StockMove{m}}})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	base := hash(move)
	same := move
	same.Quantity = types.MustDecimal("5.00")
	if hash(same) != base {
		t.Fatal("equal quantities with different scale must hash alike")
	}
	changed := move
	changed.Quantity = types.MustDecimal("6")
	if hash(changed) == base {
		t.Fatal("a changed stock quantity must change the approval hash")
	}
	bare, err := hashNamedPlans([]namedPlan{{plan: plan}})
	if err != nil {
		t.Fatal(err)
	}
	if bare == base {
		t.Fatal("dropping the stock moves must change the approval hash")
	}
}
