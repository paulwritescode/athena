package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"athena-erp/internal/testdb"
	"athena-erp/internal/workspace"
)

// doctorLine returns the report line for one check.
func doctorLine(t *testing.T, out, name string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == name {
			return line
		}
	}
	t.Fatalf("no %s check in %q", name, out)
	return ""
}

// The database is unreachable in these fixtures, so the command fails on the
// mariadb check; the home checks are read from the report anyway.
func doctorHomeReport(t *testing.T) string {
	t.Helper()
	out, _ := runDoctor(t, "--addr", "127.0.0.1:0")
	noSecret(t, out)
	return out
}

func TestDoctorWarnsAboutEnvFileModeAndLegacyName(t *testing.T) {
	home := useFixture(t, "alpha")
	writeTestFile(t, filepath.Join(home, ".env"), "ATHENA_DB_PASSWORD="+fixtureSecret+"\n")
	if err := os.Chmod(filepath.Join(home, ".env"), 0o644); err != nil {
		t.Fatal(err)
	}
	line := doctorLine(t, doctorHomeReport(t), "env-files")
	if !strings.HasPrefix(line, "warn") || !strings.Contains(line, "legacy name") {
		t.Fatalf("env-files = %q, want a legacy name warning", line)
	}
	if runtime.GOOS != "windows" && !strings.Contains(line, "has mode 0644; run chmod 600") {
		t.Fatalf("env-files = %q, want a mode warning", line)
	}
}

func TestDoctorEnvFilesPassWhenPrivate(t *testing.T) {
	home := useFixture(t, "alpha")
	if err := os.Remove(filepath.Join(home, ".env.local")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(home, ".env"), "ATHENA_DB_PASSWORD="+fixtureSecret+"\n")
	line := doctorLine(t, doctorHomeReport(t), "env-files")
	if !strings.HasPrefix(line, "ok") {
		t.Fatalf("env-files = %q, want ok", line)
	}
}

func TestDoctorWarnsAboutRepositoryEnvLocalDatabaseURL(t *testing.T) {
	home := useFixture(t, "alpha")
	writeTestFile(t, filepath.Join(filepath.Dir(home), ".env.local"), "ATHENA_DATABASE_URL='athena:"+fixtureSecret+"@tcp(127.0.0.1:1)/x'\n")
	line := doctorLine(t, doctorHomeReport(t), "env-files")
	if !strings.Contains(line, "still sets ATHENA_DATABASE_URL") {
		t.Fatalf("env-files = %q", line)
	}
}

func TestDoctorChecksTheRepositoryGitignore(t *testing.T) {
	home := useFixture(t, "alpha")
	root := filepath.Dir(home)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	line := doctorLine(t, doctorHomeReport(t), "gitignore")
	if !strings.HasPrefix(line, "warn") || !strings.Contains(line, "workspaces/ and .env") {
		t.Fatalf("gitignore = %q, want a warning for both", line)
	}
	writeTestFile(t, filepath.Join(root, ".gitignore"), ".env\n/workspaces/\n")
	line = doctorLine(t, doctorHomeReport(t), "gitignore")
	if !strings.HasPrefix(line, "ok") {
		t.Fatalf("gitignore = %q, want ok", line)
	}
}

func TestDoctorWarnsWhenEnvironmentPointsAtNothing(t *testing.T) {
	useFixture(t, "alpha")
	t.Setenv("ATHENA_WORKSPACE", "ghost")
	t.Setenv("ATHENA_HOME", filepath.Join(t.TempDir(), "nowhere"))
	line := doctorLine(t, doctorHomeReport(t), "env-vars")
	if !strings.HasPrefix(line, "warn") || !strings.Contains(line, "ATHENA_WORKSPACE ghost") || !strings.Contains(line, "ATHENA_HOME") {
		t.Fatalf("env-vars = %q", line)
	}
}

func TestDoctorNamesHomeWorkspaceAndRules(t *testing.T) {
	useFixture(t, "alpha")
	line := doctorLine(t, doctorHomeReport(t), "home")
	if !strings.HasPrefix(line, "ok") || !strings.Contains(line, "found above (workspaces/)") || !strings.Contains(line, "workspace alpha (the only workspace)") {
		t.Fatalf("home = %q", line)
	}
}

func TestDoctorWithNoHomeWarnsInsteadOfFailing(t *testing.T) {
	isolateHome(t)
	out := doctorHomeReport(t)
	if line := doctorLine(t, out, "home"); !strings.HasPrefix(line, "warn") || !strings.Contains(line, "athena init") {
		t.Fatalf("home = %q", line)
	}
	for _, name := range []string{"env-files", "gitignore", "identity", "lock", "env-vars"} {
		if line := doctorLine(t, out, name); strings.HasPrefix(line, "fail") {
			t.Fatalf("%s failed with no home: %q", name, line)
		}
	}
}

// A database that holds another Workspace's ID fails the identity check.
func TestDoctorFailsOnAWorkspaceIDMismatch(t *testing.T) {
	db, cfg := testdb.NewWithConfig(t)
	const slug = "test_athena_doctor_id"
	t.Cleanup(func() { _, _ = db.Exec("DROP DATABASE IF EXISTS " + slug) })
	work := isolateHome(t)
	home := filepath.Join(work, "workspaces")
	initHomeFromDSN(t, home, cfg.FormatDSN())
	serverCfg := cfg.Clone()
	serverCfg.DBName = ""
	result, err := workspace.Create(context.Background(), home, "Test Athena Doctor Id", serverCfg.FormatDSN(), version)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := runDoctor(t, "--addr", "127.0.0.1:0")
	if line := doctorLine(t, out, "identity"); !strings.HasPrefix(line, "ok") {
		t.Fatalf("matching identity = %q", line)
	}
	path := filepath.Join(result.Root, "athena.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(data), "id: "+result.Manifest.ID, "id: some-other-workspace-id", 1)
	if changed == string(data) {
		t.Fatalf("athena.yaml has no id line to change")
	}
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = runDoctor(t, "--addr", "127.0.0.1:0")
	if err == nil {
		t.Fatalf("doctor passed with a mismatched ID:\n%s", out)
	}
	line := doctorLine(t, out, "identity")
	if !strings.HasPrefix(line, "fail") || !strings.Contains(line, "some-other-workspace-id") {
		t.Fatalf("identity = %q", line)
	}
	noSecret(t, out)
	if cfg.Passwd != "" && strings.Contains(out, cfg.Passwd) {
		t.Fatal("doctor output contains the server password")
	}
}
