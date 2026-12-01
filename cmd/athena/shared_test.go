// The CLI tests in package main share one migrated database across the
// tests that address it by DSN; see the TestMain below.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"athena-erp/internal/auth"
	"athena-erp/internal/server"
	"athena-erp/internal/store"
	"athena-erp/internal/testdb"
	"athena-erp/internal/workspace"

	"github.com/go-sql-driver/mysql"
)

// sharedDB is the package's migrated database, reused across tests. Each
// fixture resets it before use, which is far cheaper than migrating a fresh
// database per test.
var sharedDB *testdb.Shared

func TestMain(m *testing.M) {
	// A lock-holder child (see stop_test.go) keeps the HOME its parent gave
	// it, so it finds the same lock file, and needs no database.
	if os.Getenv("ATHENA_LOCK_HELPER") == "1" {
		os.Exit(m.Run())
	}
	// These tests exercise CLI behavior, not hashing cost (covered by the
	// password tests in internal/auth), so they hash at the same reduced
	// cost the property tests already use.
	auth.DefaultParams = auth.Params{MemoryKiB: 8 * 1024, Time: 1, Threads: 1}
	// No test may find the developer's real ~/athena: the user-level home
	// fallback would otherwise match it from any temp directory.
	fakeHome, err := os.MkdirTemp("", "athena-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "temp home:", err)
		os.Exit(1)
	}
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		os.Setenv(name, fakeHome)
	}
	os.Unsetenv("ATHENA_HOME")
	os.Unsetenv("ATHENA_WORKSPACE")
	// Killed runs never drop their databases; sweep them before opening
	// ours. A failed sweep warns, never fails the suite over hygiene.
	if _, err := testdb.SweepStale(time.Hour); err != nil {
		fmt.Fprintln(os.Stderr, "sweep stale test databases:", err)
	}
	shared, err := testdb.OpenShared()
	if err != nil {
		fmt.Fprintln(os.Stderr, "shared test database:", err)
		os.Exit(1)
	}
	if shared != nil {
		if _, err := store.Up(context.Background(), shared.DB(), store.MariaDB{}, server.SystemMigrations(), store.UpOptions{}); err != nil {
			fmt.Fprintln(os.Stderr, "migrate shared test database:", err)
			os.Exit(1)
		}
		if err := shared.Freeze(); err != nil {
			fmt.Fprintln(os.Stderr, "snapshot shared test database:", err)
			os.Exit(1)
		}
	}
	sharedDB = shared
	code := m.Run()
	sharedDB.Close()
	os.RemoveAll(fakeHome)
	os.Exit(code)
}

// sharedDatabase returns the shared migrated database after resetting it to
// its freshly migrated state. It skips the test when MariaDB is unavailable,
// like testdb.New.
func sharedDatabase(t *testing.T) *sql.DB {
	t.Helper()
	if sharedDB == nil {
		t.Skipf("%s is not set; skipping the MariaDB test", testdb.EnvURL)
	}
	if err := sharedDB.Reset(); err != nil {
		t.Fatalf("reset shared test database: %v", err)
	}
	return sharedDB.DB()
}

// sharedDSNEnv resets the shared database, points ATHENA_DATABASE_URL at it
// and moves to a fresh temp dir (no home, so the DSN fallback applies),
// replacing the per-test NewWithConfig + Setenv + Chdir. It returns the
// shared connection for tests that also use the database directly.
func sharedDSNEnv(t *testing.T) *sql.DB {
	t.Helper()
	db := sharedDatabase(t)
	cfg := sharedDB.Config()
	isolateHome(t)
	t.Setenv("ATHENA_DATABASE_URL", cfg.FormatDSN())
	return db
}

// isolateHome moves the test to an empty directory and points every place
// Athena looks for a home (HOME, USERPROFILE, XDG_CONFIG_HOME, ATHENA_HOME
// and ATHENA_WORKSPACE) at nothing, so a test can never find or write the
// developer's real home. It returns the temp directory it moved to.
func isolateHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	t.Setenv("ATHENA_HOME", "")
	t.Setenv("ATHENA_WORKSPACE", "")
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	return work
}

// initHomeFromDSN creates a home whose server login is the given MariaDB
// DSN (without a database name), split into the settings init writes.
func initHomeFromDSN(t *testing.T, dir, dsn string) {
	t.Helper()
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	host, portText, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	if err := workspace.InitHome(workspace.InitOptions{Dir: dir, Host: host, Port: port, User: cfg.User, Password: cfg.Passwd}); err != nil {
		t.Fatal(err)
	}
}
