package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"athena-erp/internal/workspace"
)

// configFixture makes ./workspaces with a saved server login (password
// fixtureSecret) and one Workspace, and returns the home.
func configFixture(t *testing.T) string {
	t.Helper()
	work := isolateHome(t)
	for _, name := range []string{"ATHENA_ADDR", "ATHENA_DB_HOST", "ATHENA_DB_PORT", "ATHENA_DB_USER", "ATHENA_DB_PASSWORD", "ATHENA_FILES_DIR", "ATHENA_SECRETS_DIR", "OTEL_EXPORTER_OTLP_ENDPOINT", "ATHENA_SERVER_URL"} {
		t.Setenv(name, "")
	}
	home := filepath.Join(work, "workspaces")
	if err := workspace.InitHome(workspace.InitOptions{Dir: home, Host: "127.0.0.1", Port: 3306, User: "app", Password: fixtureSecret}); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(home, "acme", "athena.yaml"), "# identity\nid: id-acme\nname: Acme\nslug: acme\ndatabase:\n  name: acme\n")
	return home
}

func runConfig(t *testing.T, tty bool, stdin string, args ...string) (string, string, error) {
	t.Helper()
	return runCaptured(t, func(out *bytes.Buffer) error {
		return configCommandIO(args, configIO{in: strings.NewReader(stdin), out: out, tty: tty})
	})
}

func TestConfigListMasksSecrets(t *testing.T) {
	configFixture(t)
	// A legacy login in the home .env.local must be masked as well.
	writeTestFile(t, filepath.Join("workspaces", ".env.local"), "ATHENA_SERVER_URL=athena:"+fixtureSecret+"@tcp(127.0.0.1:1)/\n")
	for _, args := range [][]string{{"list"}, {"list", "--sources"}, {"list", "--json"}} {
		out, stderr, err := runConfig(t, false, "", args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		noSecret(t, out, stderr)
		if !strings.Contains(out, "database.user") || !strings.Contains(out, workspace.MaskedValue) {
			t.Fatalf("%v output = %q", args, out)
		}
	}
	out, _, _ := runConfig(t, false, "", "list", "--sources")
	if !strings.Contains(out, "home athena-home.yaml") || !strings.Contains(out, "home .env") {
		t.Fatalf("sources missing:\n%s", out)
	}
}

func TestConfigGetMasksAndRevealNeedsATerminal(t *testing.T) {
	configFixture(t)
	out, _, err := runConfig(t, false, "", "get", "database.password")
	if err != nil || strings.TrimSpace(out) != workspace.MaskedValue {
		t.Fatalf("get = %q, %v", out, err)
	}
	out, _, err = runConfig(t, false, "", "get", "database.password", "--reveal")
	if err == nil {
		t.Fatal("--reveal worked off a terminal")
	}
	noSecret(t, out, err.Error())
	out, _, err = runConfig(t, true, "", "get", "database.password", "--reveal")
	if err != nil || strings.TrimSpace(out) != fixtureSecret {
		t.Fatalf("reveal on a terminal = %q, %v", out, err)
	}
	if _, _, err := runConfig(t, false, "", "get", "nope"); err == nil || !strings.Contains(err.Error(), "unknown setting") {
		t.Fatalf("unknown key err = %v", err)
	}
}

func TestConfigSetSecretFromStdinOnly(t *testing.T) {
	home := configFixture(t)
	_, _, err := runConfig(t, false, "", "set", "database.password", "oops-argument", "--global")
	if err == nil || strings.Contains(err.Error(), "oops-argument") {
		t.Fatalf("a secret argument must be refused without echoing it: %v", err)
	}
	out, stderr, err := runConfig(t, false, "new-pw-4455\n", "set", "database.password", "--global")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out+stderr, "new-pw-4455") {
		t.Fatalf("the secret was echoed: %q %q", out, stderr)
	}
	info, err := os.Stat(filepath.Join(home, ".env"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf(".env mode = %v, %v", info, err)
	}
	data, _ := os.ReadFile(filepath.Join(home, ".env"))
	if !strings.Contains(string(data), "ATHENA_DB_PASSWORD=new-pw-4455") || strings.Contains(string(data), fixtureSecret) {
		t.Fatalf(".env = %q", data)
	}
}

func TestConfigSetUnsetAndValidation(t *testing.T) {
	home := configFixture(t)
	if _, _, err := runConfig(t, false, "", "set", "database.port", "99999", "--global"); err == nil {
		t.Fatal("a bad port was accepted")
	}
	if _, _, err := runConfig(t, false, "", "set", "nope", "x", "--global"); err == nil {
		t.Fatal("an unknown key was accepted")
	}
	if _, _, err := runConfig(t, false, "", "set", "database.port", "3307", "--global"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(home, workspace.HomeFile))
	if !strings.Contains(string(data), "port: 3307") || !strings.Contains(string(data), "# Athena home.") {
		t.Fatalf("home yaml = %s", data)
	}
	// With one Workspace in the home, set without --global targets it.
	if _, _, err := runConfig(t, false, "", "set", "server.addr", "127.0.0.1:3100"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(home, "acme", "athena.yaml"))
	if !strings.Contains(string(data), "# identity") || !strings.Contains(string(data), "3100") {
		t.Fatalf("workspace yaml = %s", data)
	}
	out, _, err := runConfig(t, false, "", "get", "server.addr")
	if err != nil || strings.TrimSpace(out) != "127.0.0.1:3100" {
		t.Fatalf("get = %q, %v", out, err)
	}
	if _, _, err := runConfig(t, false, "", "unset", "server.addr"); err != nil {
		t.Fatal(err)
	}
	out, _, _ = runConfig(t, false, "", "get", "server.addr")
	if strings.TrimSpace(out) != workspace.DefaultAddr {
		t.Fatalf("after unset get = %q", out)
	}
}

func TestConfigMigrateDryRunWritesNothingAndRealRunNeedsATerminal(t *testing.T) {
	home := configFixture(t)
	// Turn the fixture into a legacy home: the login lives only in .env.local.
	writeTestFile(t, filepath.Join(home, workspace.HomeFile), "format_version: 1\ndatabase:\n  driver: mariadb\n  credentials_env: ATHENA_SERVER_URL\n")
	if err := os.Remove(filepath.Join(home, ".env")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(home, ".env.local"), "ATHENA_SERVER_URL=athena:"+fixtureSecret+"@tcp(127.0.0.1:3306)/\nATHENA_FILES_DIR=/srv/files\n")
	before := snapshotDir(t, home)

	out, stderr, err := runConfig(t, false, "", "migrate", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	noSecret(t, out, stderr)
	if !strings.Contains(out, "Dry run") || !strings.Contains(out, "user athena") {
		t.Fatalf("plan = %q", out)
	}
	if after := snapshotDir(t, home); after != before {
		t.Fatalf("dry run changed the home:\n%s\n---\n%s", before, after)
	}
	if _, _, err := runConfig(t, false, "migrate", "migrate"); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("real run off a terminal: %v", err)
	}
	if after := snapshotDir(t, home); after != before {
		t.Fatal("the refused run changed the home")
	}
	if _, _, err := runConfig(t, true, "no\n", "migrate"); err == nil {
		t.Fatal("a wrong confirmation was accepted")
	}
	if _, _, err := runConfig(t, true, "migrate\n", "migrate"); err != nil {
		t.Fatal(err)
	}
	url, err := workspace.ServerURLFor(workspace.DriverMariaDB, home, "")
	if err != nil || !strings.Contains(url, fixtureSecret) {
		t.Fatalf("login after migrate: %v", err)
	}
	if info, err := os.Stat(filepath.Join(home, ".env")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf(".env = %v, %v", info, err)
	}
	if _, _, err := runConfig(t, true, "migrate\n", "migrate"); err == nil {
		t.Fatal("a second migrate overwrote .env")
	}
}

// snapshotDir lists every file in dir with its content and mode, so a test
// can prove nothing was written.
func snapshotDir(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b.WriteString(path + " " + info.Mode().String() + " " + string(data) + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestResolveKeyDirDefaultsOutsideTheWorkspace(t *testing.T) {
	home := configFixture(t)
	dir, err := resolveKeyDir("", "")
	if err != nil || dir != filepath.Join(home, "secrets", "acme") {
		t.Fatalf("dir = %q, %v", dir, err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("reading the default created the directory")
	}
	if dir, _ := resolveKeyDir("", "/explicit"); dir != "/explicit" {
		t.Fatalf("flag lost: %q", dir)
	}
	t.Setenv("ATHENA_SECRETS_DIR", "/from/env")
	if dir, _ := resolveKeyDir("", ""); dir != "/from/env" {
		t.Fatalf("env lost: %q", dir)
	}
}
