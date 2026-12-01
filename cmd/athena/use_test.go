package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const fixtureSecret = "s3cretpw-fixture"

// useFixture builds a home with the given Workspaces and a server login that
// points at a closed port, and moves into it. The login holds a password the
// tests assert never appears in any output.
func useFixture(t *testing.T, slugs ...string) string {
	t.Helper()
	work := isolateHome(t)
	home := filepath.Join(work, "workspaces")
	writeTestFile(t, filepath.Join(home, "athena-home.yaml"), "format_version: 1\ndatabase:\n  driver: mariadb\n")
	writeTestFile(t, filepath.Join(home, ".env.local"), "ATHENA_SERVER_URL=athena:"+fixtureSecret+"@tcp(127.0.0.1:1)/\n")
	for _, slug := range slugs {
		writeTestFile(t, filepath.Join(home, slug, "athena.yaml"), "id: id-"+slug+"\nname: Name "+slug+"\nslug: "+slug+"\ndatabase:\n  name: "+slug+"\n")
	}
	return home
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runCaptured(t *testing.T, fn func(out *bytes.Buffer) error) (string, string, error) {
	t.Helper()
	var out bytes.Buffer
	var err error
	stderr, _ := captureStderr(t, func() error { err = fn(&out); return nil })
	return out.String(), stderr, err
}

func noSecret(t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if strings.Contains(text, fixtureSecret) || strings.Contains(text, "tcp(") {
			t.Fatalf("output leaks the server login: %q", text)
		}
	}
}

func TestExtractGlobalFlags(t *testing.T) {
	tests := []struct {
		args     []string
		wantRest []string
		wantHome string
		wantErr  bool
	}{
		{[]string{"run", "--home", "/h", "-w", "acme"}, []string{"run", "--workspace", "acme"}, "/h", false},
		{[]string{"--home=/h", "status", "-w=acme", "--json"}, []string{"status", "--workspace", "acme", "--json"}, "/h", false},
		{[]string{"records", "list", "invoice"}, []string{"records", "list", "invoice"}, "", false},
		{[]string{"status", "--home"}, nil, "", true},
	}
	for _, tc := range tests {
		rest, home, err := extractGlobalFlags(tc.args)
		if (err != nil) != tc.wantErr || home != tc.wantHome || (!tc.wantErr && !reflect.DeepEqual(rest, tc.wantRest)) {
			t.Errorf("%v: got %v %q %v", tc.args, rest, home, err)
		}
	}
}

func TestUseWritesCurrentAndRejectsUnknown(t *testing.T) {
	home := useFixture(t, "acme", "beta")
	out, _, err := runCaptured(t, func(out *bytes.Buffer) error { return useCommand([]string{"beta"}, out) })
	if err != nil || !strings.Contains(out, "Current workspace: beta") {
		t.Fatalf("use: %q %v", out, err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".current"))
	if err != nil || string(data) != "beta\n" {
		t.Fatalf(".current = %q, %v", data, err)
	}
	_, _, err = runCaptured(t, func(out *bytes.Buffer) error { return useCommand([]string{"nope"}, out) })
	if err == nil || !strings.Contains(err.Error(), "acme, beta") {
		t.Fatalf("unknown slug: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(home, ".current")); string(data) != "beta\n" {
		t.Fatal("a failed use changed .current")
	}
}

func TestListShowsColumnsAndJSON(t *testing.T) {
	useFixture(t, "acme", "beta")
	out, _, err := runCaptured(t, func(out *bytes.Buffer) error { return useCommand([]string{"beta"}, out) })
	if err != nil {
		t.Fatalf("%q %v", out, err)
	}
	text, stderr, err := runCaptured(t, func(out *bytes.Buffer) error { return listCommand(nil, out) })
	if err != nil {
		t.Fatal(err)
	}
	want := "  acme\tName acme\tacme\n* beta\tName beta\tbeta\n"
	if text != want {
		t.Fatalf("list = %q, want %q", text, want)
	}
	noSecret(t, text, stderr)
	js, _, err := runCaptured(t, func(out *bytes.Buffer) error { return listCommand([]string{"--json"}, out) })
	if err != nil {
		t.Fatal(err)
	}
	var lines []listLine
	if err := json.Unmarshal([]byte(js), &lines); err != nil || len(lines) != 2 || !lines[1].Current || lines[0].Current || lines[1].Database != "beta" {
		t.Fatalf("json = %q, %v", js, err)
	}
	noSecret(t, js)
}

func TestStatusNamesTheRulesAndNeverPrintsTheLogin(t *testing.T) {
	useFixture(t, "acme")
	for _, args := range [][]string{nil, {"--json"}, {"--no-db"}} {
		text, stderr, err := runCaptured(t, func(out *bytes.Buffer) error { return statusCommand(args, out) })
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		noSecret(t, text, stderr)
		if args == nil {
			for _, want := range []string{"(found above (workspaces/))", "workspace   acme (the only workspace)", "database    mariadb/acme", "migrations  unavailable", "server      not running"} {
				if !strings.Contains(text, want) {
					t.Errorf("status lacks %q:\n%s", want, text)
				}
			}
		}
	}
}

func TestStatusWithSeveralWorkspacesListsThemAndSucceeds(t *testing.T) {
	useFixture(t, "acme", "beta")
	text, _, err := runCaptured(t, func(out *bytes.Buffer) error { return statusCommand(nil, out) })
	if err != nil || !strings.Contains(text, "none chosen") || !strings.Contains(text, "acme, beta") {
		t.Fatalf("%q %v", text, err)
	}
}

func TestStatusWithNoHomeFails(t *testing.T) {
	isolateHome(t)
	_, _, err := runCaptured(t, func(out *bytes.Buffer) error { return statusCommand(nil, out) })
	if err == nil || !strings.Contains(err.Error(), "no Athena home found") {
		t.Fatalf("got %v", err)
	}
}

func TestRunAcceptsGlobalHomeAndWorkspaceFlags(t *testing.T) {
	home := useFixture(t, "acme", "beta")
	other := t.TempDir()
	t.Chdir(other)
	var err error
	var out bytes.Buffer
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err = run([]string{"status", "--no-db", "--home", home, "-w", "beta"})
	w.Close()
	os.Stdout = old
	out.ReadFrom(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "workspace   beta (--workspace)") || !strings.Contains(out.String(), "(--home)") {
		t.Fatalf("status:\n%s", out.String())
	}
	if globalHome != home {
		t.Fatalf("globalHome = %q", globalHome)
	}
	globalHome = ""
}
