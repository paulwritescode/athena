package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"athena-erp/internal/testdb"
	"athena-erp/internal/workspace"
)

func TestNewUnknownSampleFailsBeforeCreatingAnything(t *testing.T) {
	newTestHome(t, workspace.DriverMariaDB, "athena:secret@tcp(127.0.0.1:1)/")
	var out bytes.Buffer
	err := newCommand([]string{"Acme", "--sample", "nope"}, &out)
	if err == nil || !strings.Contains(err.Error(), "unknown sample") {
		t.Fatalf("err = %v, want unknown sample", err)
	}
	if out.Len() != 0 {
		t.Fatalf("output = %q, want nothing", out.String())
	}
}

func TestNewSampleAppliesToTheNewWorkspaceOnly(t *testing.T) {
	db, cfg := testdb.NewWithConfig(t)
	server := cfg.Clone()
	server.DBName = ""
	home := t.TempDir()
	initHomeFromDSN(t, home, server.FormatDSN())
	t.Chdir(home)
	name := "test f5 sample " + strings.ReplaceAll(filepath.Base(t.TempDir()), "_", "")
	var out bytes.Buffer
	if err := newCommand([]string{name, "--use-home-login", "--sample", "event-management"}, &out); err != nil {
		t.Fatalf("new --sample: %v", err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	var slug string
	for _, entry := range entries {
		if manifest, err := workspace.LoadManifest(filepath.Join(home, entry.Name())); err == nil && entry.IsDir() {
			slug = manifest.Slug
			t.Cleanup(func() { _, _ = db.Exec("DROP DATABASE IF EXISTS `" + manifest.Database.Name + "`") })
		}
	}
	if !strings.Contains(out.String(), "Applied the event-management sample") {
		t.Fatalf("output = %q", out.String())
	}
	var list bytes.Buffer
	if err := recordTypesCommand([]string{"list", "--workspace", slug}, &list); err != nil || !strings.Contains(list.String(), "sales_invoice") {
		t.Fatalf("record-types list = %q, %v", list.String(), err)
	}
	// The same name again is refused by the Workspace itself, and a plain
	// new Workspace beside it carries no sample data.
	if err := newCommand([]string{name, "--use-home-login", "--sample", "event-management"}, &out); err == nil {
		t.Fatal("a second new with the same name must be refused")
	}
	plain := name + " plain"
	if err := newCommand([]string{plain, "--use-home-login"}, &out); err != nil {
		t.Fatalf("plain new: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP DATABASE IF EXISTS `" + workspace.Slugify(plain) + "`") })
	var plainList bytes.Buffer
	if err := recordTypesCommand([]string{"list", "--workspace", workspace.Slugify(plain)}, &plainList); err != nil || strings.Contains(plainList.String(), "sales_invoice") {
		t.Fatalf("a plain workspace must not hold sample types: %q, %v", plainList.String(), err)
	}
}
