package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"athena-erp/internal/workspace"
)

// hostsFixture points the hosts file at a temp file and stubs sudo.
func hostsFixture(t *testing.T, initial string) (workspace.Workspace, string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "hosts")
	if err := os.WriteFile(file, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	oldPath, oldSudo := hostsFilePath, sudoTee
	t.Cleanup(func() { hostsFilePath, sudoTee = oldPath, oldSudo })
	hostsFilePath = file
	var sudoed []string
	sudoTee = func(path, content string) error {
		sudoed = append(sudoed, path)
		_ = os.Chmod(path, 0o644)
		return os.WriteFile(path, []byte(content), 0o644)
	}
	root := filepath.Join(dir, "workspaces", "honeygyde")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, workspace.ManifestFile), []byte("name: Honeygyde\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := workspace.Workspace{Manifest: workspace.Manifest{Slug: "honeygyde", Name: "Honeygyde"}, Root: root, Home: dir}
	return p, file, &sudoed
}

func tio(in string, tty bool) (terminalIO, *bytes.Buffer) {
	var out bytes.Buffer
	return terminalIO{in: strings.NewReader(in), out: &out, tty: tty}, &out
}

func TestHostsDefaultNameWritesNoHostsFile(t *testing.T) {
	p, file, _ := hostsFixture(t, "127.0.0.1 localhost\n")
	io, _ := tio("", false)
	if err := addHostName(io, p, ""); err != nil {
		t.Fatal(err)
	}
	if got := configuredHost(p); got != "honeygyde.localhost" {
		t.Fatalf("server.host = %q", got)
	}
	if data, _ := os.ReadFile(file); string(data) != "127.0.0.1 localhost\n" {
		t.Fatalf("hosts file changed: %q", data)
	}
	if got := workspaceURL(p); got != "http://honeygyde.localhost:3000" {
		t.Fatalf("url = %q", got)
	}
}

func TestHostsBareNameNeedsTypedConfirmation(t *testing.T) {
	p, file, _ := hostsFixture(t, "127.0.0.1 localhost\n")
	if err := addHostName(terminalIO{in: strings.NewReader(""), out: &bytes.Buffer{}}, p, "honeygyde"); err == nil || !strings.Contains(err.Error(), "needs a terminal") {
		t.Fatalf("no terminal: %v", err)
	}
	io, _ := tio("nope\n", true)
	if err := addHostName(io, p, "honeygyde"); err == nil || !strings.Contains(err.Error(), "not confirmed") {
		t.Fatalf("wrong word: %v", err)
	}
	if data, _ := os.ReadFile(file); string(data) != "127.0.0.1 localhost\n" || configuredHost(p) != "" {
		t.Fatal("a refused add changed something")
	}
}

func TestHostsAddRemoveRoundTripWithBackup(t *testing.T) {
	p, file, sudoed := hostsFixture(t, "127.0.0.1 localhost\n")
	io, _ := tio("honeygyde\n", true)
	if err := addHostName(io, p, "honeygyde"); err != nil {
		t.Fatal(err)
	}
	want := "127.0.0.1 localhost\n# BEGIN athena honeygyde\n127.0.0.1 honeygyde\n# END athena honeygyde\n"
	if data, _ := os.ReadFile(file); string(data) != want {
		t.Fatalf("hosts file = %q", data)
	}
	if configuredHost(p) != "honeygyde" || len(*sudoed) != 0 {
		t.Fatalf("host %q sudo %v", configuredHost(p), *sudoed)
	}
	backups, _ := filepath.Glob(filepath.Join(p.Home, "backups", "hosts-*"))
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if b, _ := os.ReadFile(backups[0]); string(b) != "127.0.0.1 localhost\n" {
		t.Fatalf("backup = %q", b)
	}
	// A repeat add writes nothing and asks nothing.
	io, out := tio("", false)
	if err := addHostName(io, p, "honeygyde"); err != nil || out.Len() != 0 {
		t.Fatalf("repeat add: %v %q", err, out)
	}
	io, _ = tio("remove\n", true)
	if err := removeHostName(io, p); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != "127.0.0.1 localhost\n" || configuredHost(p) != "" {
		t.Fatalf("after remove: %q host %q", data, configuredHost(p))
	}
}

func TestHostsUsesSudoWhenNotWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write any file")
	}
	p, file, sudoed := hostsFixture(t, "127.0.0.1 localhost\n")
	if err := os.Chmod(file, 0o444); err != nil {
		t.Fatal(err)
	}
	io, out := tio("honeygyde\n", true)
	if err := addHostName(io, p, "honeygyde"); err != nil {
		t.Fatal(err)
	}
	if len(*sudoed) != 1 || !strings.Contains(out.String(), "sudo asks for its own password") {
		t.Fatalf("sudo calls %v output %q", *sudoed, out)
	}
}

func TestHostsRefusesAMappedName(t *testing.T) {
	p, _, _ := hostsFixture(t, "10.0.0.9 honeygyde\n")
	io, _ := tio("honeygyde\n", true)
	if err := addHostName(io, p, "honeygyde"); err == nil || !strings.Contains(err.Error(), "already mapped") {
		t.Fatalf("err = %v", err)
	}
}

func TestSetHostAndPortWritesTheAddress(t *testing.T) {
	p, _, _ := hostsFixture(t, "")
	io, _ := tio("", false)
	if err := setHostAndPort(io, p, "", 3456); err != nil {
		t.Fatal(err)
	}
	if got := workspaceURL(p); got != "http://honeygyde.localhost:3456" {
		t.Fatalf("url = %q", got)
	}
}
