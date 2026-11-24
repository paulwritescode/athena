package main

import (
	"bytes"
	"strings"
	"testing"

	"athena-erp/internal/testdb"

	"github.com/google/uuid"
)

func stockRun(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := stockCommand(args, &out); err != nil {
		t.Fatalf("stock %v: %v", args, err)
	}
	return out.String()
}

func stockMigrate(t *testing.T) {
	t.Helper()
	_, cfg := testdb.NewWithConfig(t)
	t.Setenv("ATHENA_DATABASE_URL", cfg.FormatDSN())
	t.Chdir(t.TempDir()) // no home here, so the DSN fallback applies
	if err := migrateCommand([]string{"up"}, &bytes.Buffer{}); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
}

func stockSeed(t *testing.T) string {
	t.Helper()
	db, cfg := testdb.NewWithConfig(t)
	t.Setenv("ATHENA_DATABASE_URL", cfg.FormatDSN())
	t.Chdir(t.TempDir()) // no home here, so the DSN fallback applies
	if err := migrateCommand([]string{"up"}, &bytes.Buffer{}); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	ledgerRun(t, "uom", "family-save", "--name", "units", "--label", "Units", "--base-unit", "each")
	itemID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO athena_stock_bins (company_name, book, owner, item_type, item_id, location_name, lot_no, serial_no, base_uom, on_hand, reserved_qty, value_on_hand, base_currency) VALUES ('acme', 'main', 'company', 'widget', ?, 'wh_main', '', '', 'each', 100, 0, 1000, 'USD')`, itemID); err != nil {
		t.Fatal(err)
	}
	rowID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO l_stock (id, company_name, book, owner, item_type, item_id, control_account_name, location_name, base_uom, qty_base, value_base, base_currency, movement_date, posting_date, dimensions, voucher_type, voucher_id, voucher_revision, source_line_no, event, posting_group_id, is_reversal) VALUES (?, 'acme', 'main', 'company', 'widget', ?, 'stock', 'wh_main', 'each', 100, 1000, 'USD', '2026-06-15', '2026-06-15', '{}', 'receipt', ?, 1, 1, 'submit', ?, 0)`,
		rowID, itemID, uuid.NewString(), uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO l_gl (id, company_name, book, account_name, period_name, posting_date, debit_base, credit_base, txn_debit, txn_credit, dimensions, voucher_type, voucher_id, voucher_revision, event, posting_group_id, is_reversal) VALUES (?, 'acme', 'main', 'stock', 'fy2026', '2026-06-15', 1000, 0, 0, 0, '{}', 'receipt', ?, 1, 'submit', ?, 0)`,
		uuid.NewString(), uuid.NewString(), uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	return itemID
}

func TestStockCLIBalanceAndLedger(t *testing.T) {
	itemID := stockSeed(t)

	if out := stockRun(t, "balance", "--company", "acme", "--book", "main"); !strings.Contains(out, itemID) || !strings.Contains(out, "100.000000") {
		t.Fatalf("balance = %q", out)
	}
	if out := stockRun(t, "ledger", "--company", "acme", "--item", itemID); !strings.Contains(out, "100.000000") || !strings.Contains(out, "1000.000000") {
		t.Fatalf("ledger = %q", out)
	}
}

func TestStockCLIReserveReleaseRebuildCheck(t *testing.T) {
	itemID := stockSeed(t)

	out := stockRun(t, "reserve", "--company", "acme", "--book", "main", "--owner", "company",
		"--item-type", "widget", "--item", itemID, "--location", "wh_main",
		"--quantity", "30", "--uom", "each", "--holder-type", "cart", "--holder-id", "c1")
	if !strings.Contains(out, "Held 30.000000 each") {
		t.Fatalf("reserve = %q", out)
	}
	holdID := strings.TrimSpace(out[strings.LastIndex(out, " as ")+4 : len(out)-2])
	if out := stockRun(t, "release", "--id", holdID); !strings.Contains(out, "Released hold") {
		t.Fatalf("release = %q", out)
	}
	if out := stockRun(t, "rebuild", "--company", "acme", "--book", "main"); !strings.Contains(out, "Rebuilt 1 bins") {
		t.Fatalf("rebuild = %q", out)
	}
	// The check needs the company master for its base currency.
	ledgerRun(t, "currency", "save", "--code", "USD", "--label", "Dollar")
	ledgerRun(t, "company", "save", "--name", "acme", "--label", "Acme", "--base-currency", "USD")
	if out := stockRun(t, "check", "--company", "acme", "--book", "main", "--cutoff", "2026-12-31"); !strings.Contains(out, "Stock equals the books.") {
		t.Fatalf("check = %q", out)
	}
}
