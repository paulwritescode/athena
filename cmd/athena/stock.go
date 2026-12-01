package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"athena-erp/internal/server"
	"athena-erp/internal/stock"
	"athena-erp/internal/store"
	"athena-erp/internal/types"
	"athena-erp/internal/workspace"
)

const stockUsage = `usage: athena stock balance|ledger|reserve|release|rebuild|check [--workspace slug] [--json]
  balance --company key --book key [--owner key] [--item id] [--location key] [--lot key] [--serial key]
  ledger [--company key] [--book key] [--item id] [--location key] [--from YYYY-MM-DD] [--to YYYY-MM-DD] [--limit N]
  reserve --company key --book key --owner key --item-type key --item id --location key --quantity decimal --uom unit --holder-type key --holder-id key [--lot key] [--serial key] [--expires-at "YYYY-MM-DD HH:MM:SS"]
  release --id reservation [--quantity decimal]
  rebuild --company key --book key
  check --company key --book key --cutoff YYYY-MM-DD [--owner key]

Examples:
  athena stock balance --company acme --book main --workspace demo
  athena stock check --company acme --book main --cutoff 2026-01-31 --workspace demo`

func stockCommand(args []string, out io.Writer) error {
	if isHelp(args) {
		fmt.Fprintln(out, stockUsage)
		return nil
	}
	if len(args) == 0 {
		return fmt.Errorf("use balance, ledger, reserve, release, rebuild or check")
	}
	verb, args := args[0], args[1:]
	flags := flag.NewFlagSet("stock "+verb, flag.ContinueOnError)
	f := &stockFlags{slug: flags.String("workspace", "", "workspace slug, when running from the home directory")}
	f.asJSON = flags.Bool("json", false, "print JSON")
	str := func(name, help string) *string { return flags.String(name, "", help) }
	f.company, f.book = str("company", "company key"), str("book", "book (default main)")
	f.owner = str("owner", "stock owner key")
	f.itemType, f.item = str("item-type", "item Record Type"), str("item", "item Record id")
	f.location, f.lot, f.serial = str("location", "location key"), str("lot", "batch"), str("serial", "serial")
	f.quantity, f.uom = str("quantity", "quantity, decimal"), str("uom", "quantity unit")
	f.holderType, f.holderID = str("holder-type", "cart, event or order"), str("holder-id", "holder Record id")
	f.expires = str("expires-at", "hold expiry YYYY-MM-DD HH:MM:SS")
	f.from, f.to = str("from", "posting date from YYYY-MM-DD"), str("to", "posting date to YYYY-MM-DD")
	f.cutoff = str("cutoff", "check cutoff YYYY-MM-DD")
	f.id = str("id", "reservation id (release)")
	f.limit = flags.Int("limit", 50, "rows to list")
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	book := *f.book
	if book == "" {
		book = "main"
	}
	svc, ctx, cancel, err := stockService(*f.slug)
	if err != nil {
		return err
	}
	defer cancel()
	switch verb {
	case "balance":
		return stockBalance(ctx, svc, out, f, book)
	case "ledger":
		return stockLedger(ctx, svc, out, f, book)
	case "reserve":
		return stockReserve(ctx, svc, out, f, book)
	case "release":
		return stockRelease(ctx, svc, out, f)
	case "rebuild":
		return stockRebuild(ctx, svc, out, f, book)
	case "check":
		return stockCheck(ctx, svc, out, f, book)
	default:
		return fmt.Errorf("unknown stock verb %q; use balance, ledger, reserve, release, rebuild or check", verb)
	}
}

type stockFlags struct {
	slug                  *string
	asJSON                *bool
	company, book         *string
	owner                 *string
	itemType, item        *string
	location, lot, serial *string
	quantity, uom         *string
	holderType, holderID  *string
	expires               *string
	from, to              *string
	cutoff                *string
	id                    *string
	limit                 *int
}

// stockService opens the workspace database like the migrate command and
// returns the stock service over it. The CLI acts as the operator.
func stockService(slug string) (*stock.Service, context.Context, context.CancelFunc, error) {
	endpoint, _, err := migrationTarget(slug)
	if err != nil {
		return nil, nil, nil, err
	}
	connector, err := server.EndpointConnector(endpoint)
	if err != nil {
		return nil, nil, nil, err
	}
	db := sql.OpenDB(connector)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	release := func() { cancel(); stop(); _ = db.Close() }
	dialect := store.Dialect(store.MariaDB{})
	if endpoint.Driver == workspace.DriverPostgres {
		dialect = store.PostgreSQL{}
	}
	return &stock.Service{DB: db, Dialect: dialect}, ctx, release, nil
}

func stockTx(ctx context.Context, svc *stock.Service, write func(*sql.Tx) error) error {
	tx, err := svc.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func stockBalance(ctx context.Context, svc *stock.Service, out io.Writer, f *stockFlags, book string) error {
	bins, _, err := svc.ListBins(ctx, svc.DB, stock.BinFilter{
		Company: *f.company, Book: book, Owner: *f.owner, ItemID: *f.item,
		Location: *f.location, LotNo: *f.lot, SerialNo: *f.serial,
	}, *f.limit, "")
	if err != nil {
		return err
	}
	if *f.asJSON {
		return writeJSON(out, bins)
	}
	for _, bin := range bins {
		fmt.Fprintf(out, "%s\t%s\t%s\ton %s\theld %s\tfree %s\tvalue %s %s\n",
			bin.Key.ItemID, bin.Key.Location, orDash(bin.Key.LotNo), bin.State.Qty, bin.State.Reserved,
			bin.State.Qty.Sub(bin.State.Reserved), bin.State.Value, bin.State.Currency)
	}
	return nil
}

func stockLedger(ctx context.Context, svc *stock.Service, out io.Writer, f *stockFlags, book string) error {
	rows, _, err := svc.ListStockRows(ctx, svc.DB, stock.RowFilter{
		Company: *f.company, Book: book, ItemID: *f.item,
		Location: *f.location, FromDate: *f.from, ToDate: *f.to,
	}, *f.limit, "")
	if err != nil {
		return err
	}
	if *f.asJSON {
		return writeJSON(out, rows)
	}
	for _, row := range rows {
		fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\t%s\t%s %s\t%s\n",
			row.PostingDate, row.Event, orDash(row.Bin.Location), orDash(row.Bin.LotNo), orDash(row.Bin.SerialNo),
			row.Qty, row.UoM, row.Value, row.VoucherType)
	}
	return nil
}

func stockReserve(ctx context.Context, svc *stock.Service, out io.Writer, f *stockFlags, book string) error {
	quantity, err := types.ParseDecimal(*f.quantity)
	if err != nil {
		return fmt.Errorf("quantity is not a decimal")
	}
	r := stock.Reservation{
		Company: *f.company, Book: book, Owner: *f.owner,
		ItemType: *f.itemType, ItemID: *f.item, Location: *f.location,
		LotNo: *f.lot, SerialNo: *f.serial,
		Quantity:   types.Quantity{Value: quantity, UoM: *f.uom},
		HolderType: *f.holderType, HolderID: *f.holderID, ExpiresAt: *f.expires,
	}
	var held stock.HeldReservation
	if err := stockTx(ctx, svc, func(tx *sql.Tx) error {
		var err error
		held, err = svc.Reserve(ctx, tx, r)
		return err
	}); err != nil {
		return err
	}
	if *f.asJSON {
		return writeJSON(out, held)
	}
	fmt.Fprintf(out, "Held %s %s for %s %s as %s.\n", held.Qty, held.UoM, held.HolderType, held.HolderID, held.ID)
	return nil
}

func stockRelease(ctx context.Context, svc *stock.Service, out io.Writer, f *stockFlags) error {
	if *f.id == "" {
		return fmt.Errorf("release needs --id")
	}
	quantity := types.Decimal{}
	if *f.quantity != "" {
		parsed, err := types.ParseDecimal(*f.quantity)
		if err != nil {
			return fmt.Errorf("quantity is not a decimal")
		}
		quantity = parsed
	}
	if err := stockTx(ctx, svc, func(tx *sql.Tx) error {
		return svc.ReleaseReservation(ctx, tx, *f.id, quantity)
	}); err != nil {
		return err
	}
	if *f.asJSON {
		return writeJSON(out, map[string]string{"released": *f.id})
	}
	fmt.Fprintf(out, "Released hold %s.\n", *f.id)
	return nil
}

func stockRebuild(ctx context.Context, svc *stock.Service, out io.Writer, f *stockFlags, book string) error {
	if *f.company == "" {
		return fmt.Errorf("rebuild needs --company")
	}
	count, err := svc.RebuildBins(ctx, svc.DB, *f.company, book)
	if err != nil {
		return err
	}
	if *f.asJSON {
		return writeJSON(out, map[string]int{"bins": count})
	}
	fmt.Fprintf(out, "Rebuilt %d bins.\n", count)
	return nil
}

func stockCheck(ctx context.Context, svc *stock.Service, out io.Writer, f *stockFlags, book string) error {
	if *f.company == "" || *f.cutoff == "" {
		return fmt.Errorf("check needs --company and --cutoff")
	}
	owner := *f.owner
	if owner == "" {
		owner = "operator"
	}
	report, err := svc.CheckStockToGL(ctx, svc.DB, *f.company, book, *f.cutoff, owner)
	if err != nil {
		return err
	}
	if *f.asJSON {
		return writeJSON(out, report)
	}
	for _, account := range report.Accounts {
		status := "match"
		if !account.Match {
			status = "DIFFERS, logged as " + account.LogID
		}
		fmt.Fprintf(out, "%s\tbooks %s\tstock %s\t%s\n", account.Control, account.Expected, account.Observed, status)
	}
	if report.Matched() {
		fmt.Fprintln(out, "Stock equals the books.")
	}
	return nil
}
