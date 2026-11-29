package server

import (
	"context"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
	"athena-erp/internal/ledger"
	"athena-erp/internal/posting"
	"athena-erp/internal/stock"
	"athena-erp/internal/store"
	"athena-erp/internal/types"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
)

func stockReaderCtx() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{Username: "ana",
		SystemPermissions: map[string]bool{auth.PermissionStockRead: true}})
}

func stockWriterCtx() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{Username: "ana",
		SystemPermissions: map[string]bool{auth.PermissionStockRead: true, auth.PermissionStockWrite: true}})
}

// seedStockMasters seeds the masters one stock company needs: USD, acme,
// FY2026 with an open main period, asset/expense types, stock/clearing/
// cogs leaves and a units family.
func seedStockMasters(t *testing.T, masters *ledger.Service) {
	t.Helper()
	ctx := context.Background()
	if _, err := masters.SaveCurrency(ctx, ledger.Currency{Code: "USD", Label: "US dollar", Exponent: 2}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := masters.SaveCompany(ctx, ledger.Company{Name: "acme", Label: "Acme", BaseCurrency: "USD"}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := masters.SaveFiscalYear(ctx, ledger.FiscalYear{Name: "fy2026", Label: "FY 2026", Company: "acme", StartDate: "2026-01-01", EndDate: "2026-12-31"}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := masters.SavePeriod(ctx, ledger.Period{Company: "acme", Book: "main", Name: "fy2026", Label: "FY 2026", FiscalYear: "fy2026", StartDate: "2026-01-01", EndDate: "2026-12-31"}, 0); err != nil {
		t.Fatal(err)
	}
	for _, accountType := range []ledger.AccountType{
		{Name: "asset", Label: "Asset", NormalBalance: "debit"},
		{Name: "expense", Label: "Expense", NormalBalance: "debit"},
	} {
		if _, err := masters.SaveAccountType(ctx, accountType); err != nil {
			t.Fatal(err)
		}
	}
	for _, account := range []ledger.Account{
		{Name: "assets", Label: "Assets", Type: "asset", IsGroup: true},
		{Name: "stock", Label: "Stock", Type: "asset", Parent: "assets"},
		{Name: "clearing", Label: "Clearing", Type: "asset", Parent: "assets"},
		{Name: "cogs", Label: "Cost of sales", Type: "expense"},
	} {
		if _, err := masters.SaveAccount(ctx, account, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := masters.SaveUoMFamily(ctx, ledger.UoMFamily{Name: "units", Label: "Units", BaseUnit: "each"}, 0); err != nil {
		t.Fatal(err)
	}
}

func TestStockReadsRoundTrip(t *testing.T) {
	db := sharedDatabase(t)
	ctx := context.Background()
	if _, err := store.Up(ctx, db, dialect, SystemMigrations(), store.UpOptions{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	masters := &ledger.Service{DB: db, Dialect: dialect}
	seedStockMasters(t, masters)
	stockSvc := &stock.Service{DB: db, Dialect: dialect}
	engine := &posting.Engine{DB: db, Dialect: dialect}
	itemID := uuid.NewString()
	movement := stock.Movement{
		Company: "acme", Book: "main", Owner: "company",
		ItemType: "widget", ItemID: itemID, ControlAccount: "stock", OffsetAccount: "clearing",
		Location: "wh_main", Quantity: types.Quantity{Value: types.MustDecimal("10"), UoM: "each"},
		UnitCost: types.MustDecimal("5"), Valued: true,
		MovementDate: "2026-06-15", PostingDate: "2026-06-15",
		VoucherType: "receipt", VoucherID: uuid.NewString(), Revision: 1, SourceLineNo: 1,
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	planned, err := stockSvc.PlanMovement(ctx, tx, movement)
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.PostInTx(ctx, tx, posting.Plan{
		VoucherType: movement.VoucherType, VoucherID: movement.VoucherID, Revision: movement.Revision,
		Event: posting.EventSubmit, Book: movement.Book, PostingDate: movement.PostingDate, Lines: planned.Legs,
	}, posting.PostOptions{Actor: "tester", Source: "test", OperationID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stockSvc.ApplyMovement(ctx, tx, planned, result.PostingGroupID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	svc := newStockService(db)
	reader := stockReaderCtx()
	bins, err := svc.ListBins(reader, &athenav1.ListBinsRequest{Company: "acme", Book: "main"})
	if err != nil || len(bins.GetBins()) != 1 || bins.GetBins()[0].GetOnHand() != "10.000000" {
		t.Fatalf("bins: %v %+v", err, bins)
	}
	if many, err := svc.ListBins(reader, &athenav1.ListBinsRequest{ItemIds: []string{itemID, uuid.NewString()}}); err != nil || len(many.GetBins()) != 1 {
		t.Fatalf("bins by item_ids: %v %+v", err, many)
	}
	if none, err := svc.ListBins(reader, &athenav1.ListBinsRequest{ItemIds: []string{uuid.NewString()}}); err != nil || len(none.GetBins()) != 0 {
		t.Fatalf("bins by unknown item_ids: %v %+v", err, none)
	}
	rows, err := svc.ListStockRows(reader, &athenav1.ListStockRowsRequest{Company: "acme", Book: "main"})
	if err != nil || len(rows.GetRows()) != 1 || rows.GetRows()[0].GetValueBase() != "50.000000" {
		t.Fatalf("rows: %v %+v", err, rows)
	}
	writer := stockWriterCtx()
	report, err := svc.RunStockCheck(writer, &athenav1.RunStockCheckRequest{Company: "acme", Book: "main", Cutoff: "2026-12-31"})
	if err != nil || !report.GetMatched() {
		t.Fatalf("check: %v %+v", err, report)
	}
	held, err := svc.Reserve(writer, &athenav1.ReserveRequest{
		Company: "acme", Book: "main", Owner: "company", ItemType: "widget", ItemId: itemID,
		Location: "wh_main", Quantity: "4", Uom: "each", HolderType: "cart", HolderId: "c1",
	})
	if err != nil || held.GetAvailable() != "6.000000" {
		t.Fatalf("reserve: %v %+v", err, held)
	}
	freed, err := svc.ReleaseReservation(writer, &athenav1.ReleaseReservationRequest{ReservationId: held.GetReservationId()})
	if err != nil || freed.GetAvailable() != "10.000000" {
		t.Fatalf("release: %v %+v", err, freed)
	}
	rebuilt, err := svc.RebuildBins(writer, &athenav1.RebuildBinsRequest{Company: "acme", Book: "main"})
	if err != nil || rebuilt.GetBins() != 1 {
		t.Fatalf("rebuild: %v %+v", err, rebuilt)
	}
}

func TestStockGateDeniesWithoutGrants(t *testing.T) {
	db := sharedDatabase(t)
	if _, err := store.Up(context.Background(), db, dialect, SystemMigrations(), store.UpOptions{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := newStockService(db)
	bare := auth.WithPrincipal(context.Background(), &auth.Principal{Username: "ana"})
	reader := stockReaderCtx()
	if _, err := svc.ListBins(bare, &athenav1.ListBinsRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("list bins without stock:read: %v", err)
	}
	if _, err := svc.ListStockRows(bare, &athenav1.ListStockRowsRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("list rows without stock:read: %v", err)
	}
	if _, err := svc.ListIntegrityLog(bare, &athenav1.ListIntegrityLogRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("list log without stock:read: %v", err)
	}
	if _, err := svc.Reserve(reader, &athenav1.ReserveRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("reserve without stock:write: %v", err)
	}
	if _, err := svc.ReleaseReservation(reader, &athenav1.ReleaseReservationRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("release without stock:write: %v", err)
	}
	if _, err := svc.RebuildBins(reader, &athenav1.RebuildBinsRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("rebuild without stock:write: %v", err)
	}
	if _, err := svc.RunStockCheck(reader, &athenav1.RunStockCheckRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("check without stock:write: %v", err)
	}
}

func TestStockValidationErrors(t *testing.T) {
	db := sharedDatabase(t)
	if _, err := store.Up(context.Background(), db, dialect, SystemMigrations(), store.UpOptions{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := newStockService(db)
	writer := stockWriterCtx()
	if _, err := svc.Reserve(writer, &athenav1.ReserveRequest{Quantity: "lots"}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("bad quantity: %v", err)
	}
	if _, err := svc.ReleaseReservation(writer, &athenav1.ReleaseReservationRequest{}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("missing id: %v", err)
	}
	if _, err := svc.ReleaseReservation(writer, &athenav1.ReleaseReservationRequest{ReservationId: "x", Quantity: "lots"}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("bad release quantity: %v", err)
	}
	if _, err := svc.RebuildBins(writer, &athenav1.RebuildBinsRequest{}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("missing company: %v", err)
	}
	if _, err := svc.RunStockCheck(writer, &athenav1.RunStockCheckRequest{Company: "acme", Book: "main", Cutoff: "never"}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("bad cutoff: %v", err)
	}
}
