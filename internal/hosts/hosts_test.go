package hosts

import (
	"os"
	"strings"
	"testing"
	"time"
)

const base = "127.0.0.1 localhost\n::1 localhost\n"

func TestAddRepeatAndRemove(t *testing.T) {
	added, err := Add(base, "honeygyde", "honeygyde")
	if err != nil {
		t.Fatal(err)
	}
	want := base + "# BEGIN athena honeygyde\n127.0.0.1 honeygyde\n# END athena honeygyde\n"
	if added != want {
		t.Fatalf("add = %q", added)
	}
	again, err := Add(added, "honeygyde", "honeygyde")
	if err != nil || again != added {
		t.Fatalf("repeat add changed the file: %q %v", again, err)
	}
	renamed, err := Add(added, "honeygyde", "honey")
	if err != nil || strings.Contains(renamed, "127.0.0.1 honeygyde") || !strings.Contains(renamed, "127.0.0.1 honey\n") {
		t.Fatalf("rename = %q %v", renamed, err)
	}
	if got, _ := List(renamed, "honeygyde"); got != "honey" {
		t.Fatalf("list = %q", got)
	}
	removed, err := Remove(added, "honeygyde")
	if err != nil || removed != base {
		t.Fatalf("remove = %q %v", removed, err)
	}
	again, err = Remove(removed, "honeygyde")
	if err != nil || again != base {
		t.Fatalf("repeat remove = %q %v", again, err)
	}
}

func TestAddEmptyFileAndNoTrailingNewline(t *testing.T) {
	got, err := Add("", "a", "shop")
	if err != nil || got != "# BEGIN athena a\n127.0.0.1 shop\n# END athena a\n" {
		t.Fatalf("%q %v", got, err)
	}
	got, err = Add("127.0.0.1 localhost", "a", "shop")
	if err != nil || !strings.HasPrefix(got, "127.0.0.1 localhost\n# BEGIN") {
		t.Fatalf("%q %v", got, err)
	}
}

func TestAddRefusesANameMappedElsewhere(t *testing.T) {
	for _, content := range []string{base + "10.0.0.5 shop\n", base + "10.0.0.5 other SHOP # comment\n", base + "# BEGIN athena b\n127.0.0.1 shop\n# END athena b\n"} {
		if _, err := Add(content, "a", "shop"); err == nil || !strings.Contains(err.Error(), "already mapped") {
			t.Fatalf("err = %v for %q", err, content)
		}
	}
	// A commented line maps nothing.
	if _, err := Add(base+"# 10.0.0.5 shop\n", "a", "shop"); err != nil {
		t.Fatal(err)
	}
}

func TestMalformedBlocksAreRefused(t *testing.T) {
	for _, content := range []string{"# BEGIN athena a\n127.0.0.1 x\n", "# END athena a\n", "# BEGIN athena a\n# BEGIN athena a\n# END athena a\n"} {
		if _, err := Add(content, "a", "shop"); err == nil {
			t.Fatalf("no error for %q", content)
		}
		if _, err := Remove(content, "a"); err == nil {
			t.Fatalf("remove: no error for %q", content)
		}
	}
}

func TestOtherBlocksStay(t *testing.T) {
	c, _ := Add(base, "a", "one")
	c, _ = Add(c, "b", "two")
	c, err := Remove(c, "a")
	if err != nil || strings.Contains(c, "one") || !strings.Contains(c, "127.0.0.1 two") {
		t.Fatalf("%q %v", c, err)
	}
	if got := Blocks(c); len(got) != 1 || got[0] != "b" {
		t.Fatalf("blocks = %v", got)
	}
}

func TestNames(t *testing.T) {
	if l, err := Label("acme_trading"); err != nil || l != "acme-trading" {
		t.Fatalf("%q %v", l, err)
	}
	if _, err := Label("1shop"); err == nil {
		t.Fatal("a label starting with a digit was accepted")
	}
	for _, bad := range []string{"", "Shop", "a.b", "shop.local", "-x", "a b", "x.localhost.localhost", strings.Repeat("a", 64)} {
		if ValidName(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, good := range []string{"shop", "shop.localhost", "a-1"} {
		if err := ValidName(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	if NeedsHostsEntry("shop.localhost") || !NeedsHostsEntry("shop") {
		t.Fatal("NeedsHostsEntry")
	}
	if _, err := Add(base, "a", "shop.localhost"); err == nil {
		t.Fatal(".localhost needs no entry")
	}
}

func TestBackupIsPrivate(t *testing.T) {
	dir := t.TempDir() + "/backups"
	path, err := Backup(dir, base, time.Date(2026, 12, 1, 1, 2, 3, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 || !strings.HasSuffix(path, "hosts-20261201T010203Z") {
		t.Fatalf("%v %s", info.Mode(), path)
	}
	if b, _ := os.ReadFile(path); string(b) != base {
		t.Fatal("content differs")
	}
}
