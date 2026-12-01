package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"athena-erp/internal/server"
	"athena-erp/internal/testdb"
	"athena-erp/internal/workspace"
)

func TestMigrateCommand(t *testing.T) {
	// Private database: this test walks migrations from status through
	// partial targets on a fresh database.
	_, cfg := testdb.NewWithConfig(t)
	isolateHome(t)
	t.Setenv("ATHENA_DATABASE_URL", cfg.FormatDSN())

	run := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := migrateCommand(args, &out); err != nil {
			t.Fatalf("migrate %v: %v", args, err)
		}
		return out.String()
	}

	if out := run("status"); !strings.Contains(out, "pending") || strings.Contains(out, "applied") {
		t.Fatalf("fresh status = %q", out)
	}
	if out := run("up", "--dry-run"); !strings.Contains(out, "Would apply 1 core_tables") {
		t.Fatalf("dry run = %q", out)
	}
	if out := run("status"); strings.Contains(out, "applied") {
		t.Fatalf("dry run changed the database: %q", out)
	}
	if out := run("up", "--to", "2"); !strings.Contains(out, "Applied 2 record_operations") || strings.Contains(out, "entry_history") {
		t.Fatalf("up --to 2 = %q", out)
	}
	if out := run("up"); !strings.Contains(out, "Applied 5 vocabulary_rename") {
		t.Fatalf("up = %q", out)
	}
	if out := run("up"); !strings.Contains(out, "No pending migrations") {
		t.Fatalf("second up = %q", out)
	}

	var lines []migrationLine
	if err := json.Unmarshal([]byte(run("status", "--json")), &lines); err != nil {
		t.Fatal(err)
	}
	migrations := server.SystemMigrations()
	last := lines[len(lines)-1]
	want := migrations[len(migrations)-1]
	if len(lines) != len(migrations) || !last.Applied || last.AppliedAt == nil || last.Name != want.Name || last.Version != want.Version {
		t.Fatalf("json status = %+v", lines)
	}
	if strings.Contains(run("status", "--json"), cfg.Passwd) && cfg.Passwd != "" {
		t.Fatal("output contains the password")
	}

	if err := migrateCommand([]string{"sideways"}, &bytes.Buffer{}); err == nil {
		t.Fatal("unknown subcommand accepted")
	}
	if err := migrateCommand([]string{"up", "--to", "99"}, &bytes.Buffer{}); err == nil {
		t.Fatal("out-of-range --to accepted")
	}
}

// Bare "athena migrate" means "migrate up", with the deprecation warning when
// it falls back to ATHENA_DATABASE_URL.
func TestMigrateBareMeansUp(t *testing.T) {
	_, cfg := testdb.NewWithConfig(t)
	isolateHome(t)
	t.Setenv("ATHENA_DATABASE_URL", cfg.FormatDSN())
	var out bytes.Buffer
	stderr, err := captureStderr(t, func() error { return migrateCommand(nil, &out) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Applied 1 core_tables") {
		t.Fatalf("bare migrate = %q", out.String())
	}
	if !strings.Contains(stderr, "ATHENA_DATABASE_URL is deprecated") {
		t.Fatalf("stderr = %q, want the deprecation warning", stderr)
	}
	out.Reset()
	if err := migrateCommand([]string{"--dry-run"}, &out); err != nil || !strings.Contains(out.String(), "No pending migrations") {
		t.Fatalf("flags after nothing = %q, %v", out.String(), err)
	}
}

func TestMigrateAllStopsAtTheFirstFailure(t *testing.T) {
	useFixture(t, "alpha", "beta")
	var out bytes.Buffer
	err := migrateCommand([]string{"--all"}, &out)
	if err == nil || !strings.HasPrefix(err.Error(), "alpha: ") {
		t.Fatalf("err = %v, want a failure naming alpha", err)
	}
	if strings.Contains(out.String(), "beta") {
		t.Fatalf("output %q shows the second Workspace after a failure", out.String())
	}
	noSecret(t, out.String(), err.Error())
}

func TestMigrateAllRefusesWorkspace(t *testing.T) {
	useFixture(t, "alpha")
	err := migrateCommand([]string{"--all", "--workspace", "alpha"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--all and --workspace") {
		t.Fatalf("err = %v", err)
	}
}

// With a real server login the first Workspace migrates, the second has lost
// its database, and the command stops there with an error.
func TestMigrateAllAppliesInOrderThenStops(t *testing.T) {
	db, cfg := testdb.NewWithConfig(t)
	const first, second = "test_athena_cli_one", "test_athena_cli_two"
	t.Cleanup(func() {
		_, _ = db.Exec("DROP DATABASE IF EXISTS " + first)
		_, _ = db.Exec("DROP DATABASE IF EXISTS " + second)
	})
	work := isolateHome(t)
	home := filepath.Join(work, "workspaces")
	initHomeFromDSN(t, home, cfg.FormatDSN())
	serverCfg := cfg.Clone()
	serverCfg.DBName = ""
	for _, name := range []string{"Test Athena Cli One", "Test Athena Cli Two"} {
		if _, err := workspace.Create(context.Background(), home, name, serverCfg.FormatDSN(), version); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("DROP DATABASE " + second); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := migrateCommand([]string{"--all"}, &out)
	if err == nil || !strings.HasPrefix(err.Error(), second+": ") {
		t.Fatalf("err = %v, want a failure naming %s", err, second)
	}
	if !strings.Contains(out.String(), first+":\nApplied 1 core_tables") || strings.Contains(out.String(), second+":") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestMigrationTargetWarnsAboutTheDatabaseURL(t *testing.T) {
	t.Run("no Workspace uses it and warns", func(t *testing.T) {
		isolateHome(t)
		t.Setenv("ATHENA_DATABASE_URL", "athena:"+fixtureSecret+"@tcp(127.0.0.1:1)/nodb")
		var endpointSet bool
		stderr, err := captureStderr(t, func() error {
			endpoint, _, err := migrationTarget("")
			endpointSet = endpoint != nil
			return err
		})
		if err != nil || !endpointSet {
			t.Fatalf("target = %v, %v", endpointSet, err)
		}
		if !strings.Contains(stderr, "ATHENA_DATABASE_URL is deprecated") {
			t.Fatalf("stderr = %q", stderr)
		}
		noSecret(t, stderr)
	})
	t.Run("a Workspace wins and the variable is ignored", func(t *testing.T) {
		useFixture(t, "alpha")
		t.Setenv("ATHENA_DATABASE_URL", "athena:"+fixtureSecret+"@tcp(127.0.0.1:2)/other")
		var svc bool
		stderr, err := captureStderr(t, func() error {
			endpoint, s, err := migrationTarget("")
			svc = s != nil && endpoint != nil && endpoint.DatabaseName() == "alpha"
			return err
		})
		if err != nil || !svc {
			t.Fatalf("target = %v, %v", svc, err)
		}
		if !strings.Contains(stderr, "a Workspace is in use; it is ignored") {
			t.Fatalf("stderr = %q", stderr)
		}
		noSecret(t, stderr)
	})
	t.Run("an explicit Workspace never falls back", func(t *testing.T) {
		isolateHome(t)
		t.Setenv("ATHENA_DATABASE_URL", "athena:"+fixtureSecret+"@tcp(127.0.0.1:1)/nodb")
		if _, _, err := migrationTarget("alpha"); err == nil {
			t.Fatal("--workspace fell back to ATHENA_DATABASE_URL")
		}
	})
}
