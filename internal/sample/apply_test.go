package sample

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"
	"athena-erp/internal/server"
	"athena-erp/internal/testdb"
	"athena-erp/internal/workspace"
)

// openFresh opens a kernel on a new, empty throwaway database.
func openFresh(t *testing.T) (*server.Kernel, context.Context) {
	k, ctx, _ := openFreshDB(t)
	return k, ctx
}

// openFreshDB is openFresh that also hands back the database, for tests
// that read the books and the stock ledger directly.
func openFreshDB(t *testing.T) (*server.Kernel, context.Context, *sql.DB) {
	t.Helper()
	auth.DefaultParams = auth.Params{MemoryKiB: 8 * 1024, Time: 1, Threads: 1}
	db, cfg := testdb.NewWithConfig(t)
	endpoint, err := workspace.ParseDatabaseURL(cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	k, err := server.OpenKernel(ctx, endpoint, nil)
	if err != nil {
		t.Fatalf("open kernel: %v", err)
	}
	t.Cleanup(func() { _ = k.Close() })
	return k, ctx, db
}

func TestLoadEventManagement(t *testing.T) {
	s, err := Load(EventManagement)
	if err != nil {
		t.Fatal(err)
	}
	if s.Pack.Name != "Event Management" || len(s.Pack.Modules) != 6 {
		t.Fatalf("pack = %q with %d modules", s.Pack.Name, len(s.Pack.Modules))
	}
	if len(s.Types) < 30 {
		t.Fatalf("%d Record Types, want about 30", len(s.Types))
	}
	if len(s.Order) != len(s.Types) {
		t.Fatalf("save order has %d of %d types", len(s.Order), len(s.Types))
	}
	if _, err := Load("nope"); err == nil {
		t.Fatal("an unknown sample must be refused")
	}
	// Z4: guest data carries the 90-day anonymise lifetime.
	for _, key := range []string{"guest", "rsvp"} {
		if s.Lifetimes[key].DisposalAction != "anonymise" {
			t.Fatalf("%s lifetime = %+v", key, s.Lifetimes[key])
		}
	}
}

func TestApplyFromScratchAndRefuseTwice(t *testing.T) {
	k, ctx := openFresh(t)
	s, err := Load(EventManagement)
	if err != nil {
		t.Fatal(err)
	}
	report, err := Apply(ctx, k, s)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if report.RecordTypes != len(s.Types) || report.Lifetimes != 2 || report.Periods != 12 {
		t.Fatalf("report = %+v", report)
	}
	listed, err := k.RecordTypes.ListRecordTypes(ctx, &athenav1.ListRecordTypesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.GetRecordTypes()) != len(s.Types) {
		t.Fatalf("%d Record Types saved, want %d", len(listed.GetRecordTypes()), len(s.Types))
	}
	if _, err := Apply(ctx, k, s); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("second apply = %v, want ErrNotEmpty", err)
	}
}
