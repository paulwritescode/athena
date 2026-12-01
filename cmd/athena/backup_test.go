package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"athena-erp/internal/testdb"
	"athena-erp/internal/workspace"
)

const fakeDumpID = "11111111-2222-3333-4444-555555555555"

// fakeTool puts an executable script named name first on PATH.
func fakeTool(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// recordingDump is a mariadb-dump stand-in that records what the child sees
// and prints a dump holding the athena_workspace row.
func recordingDump(t *testing.T, exit int) string {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "record.txt")
	t.Setenv("ATHENA_FAKE_RECORD", rec)
	script := `f="${1#--defaults-extra-file=}"
{
  echo "first: $1"
  echo "argv: $*"
  echo "filemode: $(ls -l "$f" | cut -c1-10)"
  echo "dirmode: $(ls -ld "$(dirname "$f")" | cut -c1-10)"
  echo "filepath: $f"
  echo "hadpassword: $(grep -c '^password=' "$f")"
  echo "--env--"
  env
} > "$ATHENA_FAKE_RECORD"
echo "INSERT INTO \` + "`athena_workspace\\`" + ` VALUES ('` + fakeDumpID + `','acme','2026-01-01 00:00:00');"
exit ` + string(rune('0'+exit)) + "\n"
	fakeTool(t, "mariadb-dump", script)
	return rec
}

func fixtureEndpoint(t *testing.T) *workspace.DBEndpoint {
	t.Helper()
	e, err := workspace.ParseEndpoint("mariadb", "athena:"+fixtureSecret+"@tcp(127.0.0.1:3306)/", "acme")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func fixtureWorkspace(t *testing.T) workspace.Workspace {
	t.Helper()
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "athena.yaml"), "id: "+fakeDumpID+"\nname: Acme\nslug: acme\ndatabase:\n  name: acme\n")
	return workspace.Workspace{Root: root, Home: filepath.Dir(root), Manifest: workspace.Manifest{ID: fakeDumpID, Name: "Acme", Slug: "acme"}}
}

func TestBackupKeepsThePasswordOutOfArgvAndEnvironment(t *testing.T) {
	isolateHome(t)
	rec := recordingDump(t, 0)
	t.Setenv("ATHENA_SERVER_PASSWORD", fixtureSecret)
	t.Setenv("ATHENA_DB_PASSWORD", fixtureSecret)
	t.Setenv("MYSQL_PWD", fixtureSecret)
	p := fixtureWorkspace(t)
	path, err := runBackup(context.Background(), p, fixtureEndpoint(t), "", false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, fixtureSecret) {
		t.Fatal("the child saw the password in its argv or environment")
	}
	for _, want := range []string{"first: --defaults-extra-file=", "filemode: -rw-------", "dirmode: drwx------", "hadpassword: 1", "--single-transaction"} {
		if !strings.Contains(text, want) {
			t.Fatalf("record misses %q:\n%s", want, text)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if file, ok := strings.CutPrefix(line, "filepath: "); ok {
			if _, err := os.Stat(file); !os.IsNotExist(err) {
				t.Fatalf("option file %s was not removed", file)
			}
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("backup file %v, %v", info, err)
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("backup dir %v, %v", info, err)
	}
	f, _ := os.Open(path)
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := dumpWorkspaceID(zr)
	f.Close()
	if id != fakeDumpID {
		t.Fatalf("dump ID = %q", id)
	}
	if _, err := os.Stat(strings.TrimSuffix(path, ".sql.gz") + ".athena.yaml"); err != nil {
		t.Fatalf("sidecar: %v", err)
	}
}

func TestBackupFailureLeavesNoFile(t *testing.T) {
	isolateHome(t)
	recordingDump(t, 1)
	p := fixtureWorkspace(t)
	if _, err := runBackup(context.Background(), p, fixtureEndpoint(t), "", false); err == nil {
		t.Fatal("backup succeeded with a failing dump")
	}
	entries, _ := os.ReadDir(filepath.Join(p.Root, "backups"))
	if len(entries) != 0 {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestBackupWithFilesArchivesUploads(t *testing.T) {
	isolateHome(t)
	recordingDump(t, 0)
	p := fixtureWorkspace(t)
	writeTestFile(t, filepath.Join(p.Root, "storage", "uploads", "a", "logo.png"), "png-bytes")
	path, err := runBackup(context.Background(), p, fixtureEndpoint(t), "", true)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(strings.TrimSuffix(path, ".sql.gz") + "-files.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	hdr, err := tar.NewReader(zr).Next()
	if err != nil || hdr.Name != "a/logo.png" {
		t.Fatalf("archive entry = %v, %v", hdr, err)
	}
}

func TestBackupNeedsADumpTool(t *testing.T) {
	isolateHome(t)
	t.Setenv("PATH", t.TempDir())
	_, err := runBackup(context.Background(), fixtureWorkspace(t), fixtureEndpoint(t), "", false)
	if err == nil || !strings.Contains(err.Error(), "install") {
		t.Fatalf("err = %v", err)
	}
}

func TestDumpWorkspaceID(t *testing.T) {
	long := strings.Repeat("x", 200000)
	for name, tc := range map[string]struct{ in, want string }{
		"found":     {"-- hi\nINSERT INTO `athena_workspace` VALUES ('" + fakeDumpID + "','a','t');\n", fakeDumpID},
		"long":      {"INSERT INTO `other` VALUES ('" + long + "');\nINSERT INTO `athena_workspace` VALUES ('" + fakeDumpID + "','a','t');\n", fakeDumpID},
		"next line": {"INSERT INTO `athena_workspace` VALUES\n('" + fakeDumpID + "','a','t');\n", fakeDumpID},
		"missing":   {"INSERT INTO `other` VALUES (1);\n", ""},
	} {
		if got, _ := dumpWorkspaceID(strings.NewReader(tc.in)); got != tc.want {
			t.Errorf("%s: got %q want %q", name, got, tc.want)
		}
	}
}

func writeDump(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.sql.gz")
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	io.WriteString(zw, body)
	zw.Close()
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRestoreRefusesAnIDMismatchOrMissingID(t *testing.T) {
	useFixture(t, "acme")
	fakeTool(t, "mariadb", "exit 0\n")
	for name, body := range map[string]string{
		"mismatch": "INSERT INTO `athena_workspace` VALUES ('" + fakeDumpID + "','acme','t');\n",
		"missing":  "CREATE TABLE a (id int);\n",
	} {
		var out bytes.Buffer
		err := restoreCommandIO([]string{writeDump(t, body), "--workspace", "acme"}, terminalIO{in: strings.NewReader("acme\n"), out: &out, tty: true})
		if err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Fatalf("%s: err = %v", name, err)
		}
		noSecret(t, err.Error(), out.String())
	}
}

// throwawayWorkspace makes a home whose Workspace "dropme" owns a throwaway
// database that already holds athena_workspace and one more table.
func throwawayWorkspace(t *testing.T) (home, dbName string) {
	t.Helper()
	db, cfg := testdb.NewWithConfig(t)
	work := isolateHome(t)
	home = filepath.Join(work, "workspaces")
	initHomeFromDSN(t, home, cfg.FormatDSN())
	dbName = cfg.DBName
	// A Workspace's database name equals its slug, so the throwaway database name is the slug.
	writeTestFile(t, filepath.Join(home, dbName, "athena.yaml"), "id: "+fakeDumpID+"\nname: Drop Me\nslug: "+dbName+"\ndatabase:\n  name: "+dbName+"\n")
	for _, q := range []string{
		"CREATE TABLE athena_workspace (id CHAR(36) NOT NULL PRIMARY KEY, slug VARCHAR(48) NOT NULL)",
		"INSERT INTO athena_workspace VALUES ('" + fakeDumpID + "','" + dbName + "')",
		"CREATE TABLE other_things (n INT)",
		"INSERT INTO other_things VALUES (7)",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return home, dbName
}

func TestDropRefusals(t *testing.T) {
	home, dbName := throwawayWorkspace(t)
	var out bytes.Buffer
	if err := dropCommandIO([]string{dbName, "--no-backup"}, terminalIO{in: strings.NewReader(dbName + "\n"), out: &out}); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("no terminal: err = %v", err)
	}
	tty := func(in string) terminalIO { return terminalIO{in: strings.NewReader(in), out: &out, tty: true} }
	if err := dropCommandIO([]string{dbName, "--no-backup"}, tty("wrong\n")); err == nil || !strings.Contains(err.Error(), "not confirmed") {
		t.Fatalf("wrong slug: err = %v", err)
	}
	lock, err := workspace.Acquire(workspace.Active{Workspace: "Drop Me (" + dbName + ")", Root: filepath.Join(home, dbName), Addr: "127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	err = dropCommandIO([]string{dbName, "--no-backup"}, tty(dbName+"\n"))
	lock.Release()
	if err == nil || !strings.Contains(err.Error(), "is running") {
		t.Fatalf("running: err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, dbName)); err != nil {
		t.Fatalf("folder moved by a refused drop: %v", err)
	}
}

func TestDropMovesTheFolderToTrashAndClearsCurrent(t *testing.T) {
	home, dbName := throwawayWorkspace(t)
	if err := workspace.WriteCurrent(home, dbName); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := dropCommandIO([]string{dbName, "--no-backup"}, terminalIO{in: strings.NewReader(dbName + "\n"), out: &out, tty: true}); err != nil {
		t.Fatal(err)
	}
	trash, _ := filepath.Glob(filepath.Join(home, ".trash", dbName+"-*", "athena.yaml"))
	if len(trash) != 1 {
		t.Fatalf("trash = %v", trash)
	}
	if _, err := os.Stat(filepath.Join(home, ".current")); !os.IsNotExist(err) {
		t.Fatalf(".current still there: %v", err)
	}
	db, err := openServer(mustEndpoint(t, home, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	db.QueryRow("SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = ?", dbName).Scan(&n)
	if n != 0 {
		t.Fatal("database still exists")
	}
}

func mustEndpoint(t *testing.T, home, dbName string) *workspace.DBEndpoint {
	t.Helper()
	url, err := workspace.ServerURLFor(workspace.DriverMariaDB, home, "")
	if err != nil {
		t.Fatal(err)
	}
	e, err := workspace.ParseEndpoint(workspace.DriverMariaDB, url, dbName)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// A real round trip: back up, drop the database's tables with the database,
// restore into the recreated empty database and read the row back.
func TestBackupAndRestoreRoundTrip(t *testing.T) {
	if _, err := findTool("", dumpTools...); err != nil {
		t.Skip("mariadb-dump is not installed")
	}
	if _, err := exec.LookPath("mariadb"); err != nil {
		t.Skip("mariadb is not installed")
	}
	home, dbName := throwawayWorkspace(t)
	endpoint := mustEndpoint(t, home, dbName)
	p, err := workspace.ResolveInHome(home, ".", dbName)
	if err != nil {
		t.Fatal(err)
	}
	path, err := runBackup(context.Background(), p, endpoint, "", false)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openServer(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	args := []string{path, "--workspace", dbName}
	var out bytes.Buffer
	if err := restoreCommandIO(args, terminalIO{in: strings.NewReader(dbName + "\n"), out: &out, tty: true}); err == nil || !strings.Contains(err.Error(), "already holds tables") {
		t.Fatalf("restore into a database with tables: err = %v", err)
	}
	if _, err := db.Exec("DROP DATABASE `" + dbName + "`"); err != nil {
		t.Fatal(err)
	}
	if err := restoreCommandIO(args, terminalIO{in: strings.NewReader(dbName + "\n"), out: &out}); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("restore without a terminal: err = %v", err)
	}
	if err := restoreCommandIO(args, terminalIO{in: strings.NewReader("nope\n"), out: &out, tty: true}); err == nil || !strings.Contains(err.Error(), "not confirmed") {
		t.Fatalf("restore with a wrong slug: err = %v", err)
	}
	if err := restoreCommandIO(args, terminalIO{in: strings.NewReader(dbName + "\n"), out: &out, tty: true}); err != nil {
		t.Fatalf("restore: %v\n%s", err, out.String())
	}
	var n int
	if err := db.QueryRow("SELECT n FROM `" + dbName + "`.other_things").Scan(&n); err != nil || n != 7 {
		t.Fatalf("restored row = %d, %v", n, err)
	}
	noSecret(t, out.String())
}

func TestWriteDefaultsFileRefusesNewlines(t *testing.T) {
	e, err := workspace.ParseEndpoint("mariadb", "athena:pw@tcp(127.0.0.1:3306)/", "acme")
	if err != nil {
		t.Fatal(err)
	}
	e.MySQL.Passwd = "a\nb"
	if _, _, err := writeDefaultsFile(e); err == nil {
		t.Fatal("a newline password was accepted")
	}
}

func TestRestoreRefusesDatabaseSwitchingStatementsBeforeAnyClientRuns(t *testing.T) {
	home := useFixture(t, "acme")
	writeTestFile(t, filepath.Join(home, "acme", "athena.yaml"), "id: "+fakeDumpID+"\nname: Acme\nslug: acme\ndatabase:\n  name: acme\n")
	ran := filepath.Join(t.TempDir(), "client-ran")
	fakeTool(t, "mariadb", "touch '"+ran+"'\nexit 0\n")
	for name, extra := range map[string]string{
		"use":             "USE other_db;\n",
		"drop database":   "DROP DATABASE gravitus;\n",
		"create database": "CREATE DATABASE other_db;\n",
	} {
		body := "INSERT INTO `athena_workspace` VALUES ('" + fakeDumpID + "','acme','t');\n" + extra
		var out bytes.Buffer
		err := restoreCommandIO([]string{writeDump(t, body), "--workspace", "acme"}, terminalIO{in: strings.NewReader("acme\n"), out: &out, tty: true})
		if err == nil || !strings.Contains(err.Error(), "athena backup") || !strings.Contains(err.Error(), "refusing") {
			t.Fatalf("%s: err = %v", name, err)
		}
		if strings.Contains(err.Error(), "other_db") || strings.Contains(err.Error(), "gravitus") {
			t.Fatalf("%s: error repeats the file's content: %v", name, err)
		}
		if _, statErr := os.Stat(ran); statErr == nil {
			t.Fatalf("%s: the client ran", name)
		}
	}
}

func TestDropConfirmWordIsTheHostWhenTheManifestPointsElsewhere(t *testing.T) {
	home := useFixture(t, "acme", "elsewhere")
	writeTestFile(t, filepath.Join(home, "elsewhere", "athena.yaml"), "id: id-elsewhere\nname: E\nslug: elsewhere\ndatabase:\n  name: elsewhere\n  host: db.example.test\n  port: 3307\n")
	p, endpoint, err := resolveWorkspace("acme")
	if err != nil {
		t.Fatal(err)
	}
	if word, foreign, err := dropConfirmWord(p, endpoint, "acme"); err != nil || foreign || word != "acme" {
		t.Fatalf("home server: word=%q foreign=%v err=%v", word, foreign, err)
	}
	p, endpoint, err = resolveWorkspace("elsewhere")
	if err != nil {
		t.Fatal(err)
	}
	if word, foreign, err := dropConfirmWord(p, endpoint, "elsewhere"); err != nil || !foreign || word != "db.example.test:3307" {
		t.Fatalf("other server: word=%q foreign=%v err=%v", word, foreign, err)
	}
}

func TestReportKeysLeftNeverMovesKeys(t *testing.T) {
	root := t.TempDir()
	keys := filepath.Join(t.TempDir(), "secrets", "acme")
	writeTestFile(t, filepath.Join(keys, "rsvp_links.v1"), "k")
	var out bytes.Buffer
	reportKeysLeft(&out, keys, root, filepath.Join(root, ".trash", "acme-x"))
	if !strings.Contains(out.String(), keys) || !strings.Contains(out.String(), "left in place") || !strings.Contains(out.String(), "rm -r") {
		t.Fatalf("message = %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(keys, "rsvp_links.v1")); err != nil {
		t.Fatalf("key file touched: %v", err)
	}
	out.Reset()
	reportKeysLeft(&out, filepath.Join(root, "secrets"), root, "/trash/acme-x")
	if !strings.Contains(out.String(), "moved with the folder") {
		t.Fatalf("inside message = %q", out.String())
	}
}

func TestDropRefusesADatabaseWithAnotherWorkspaceID(t *testing.T) {
	home, dbName := throwawayWorkspace(t)
	other := "99999999-8888-7777-6666-555555555555"
	writeTestFile(t, filepath.Join(home, dbName, "athena.yaml"), "id: "+other+"\nname: Drop Me\nslug: "+dbName+"\ndatabase:\n  name: "+dbName+"\n")
	var out bytes.Buffer
	err := dropCommandIO([]string{dbName, "--no-backup"}, terminalIO{in: strings.NewReader(dbName + "\n"), out: &out, tty: true})
	if err == nil || !strings.Contains(err.Error(), "another workspace ID") {
		t.Fatalf("err = %v", err)
	}
	db, err := openServer(mustEndpoint(t, home, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	db.QueryRow("SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = ?", dbName).Scan(&n)
	if n != 1 {
		t.Fatal("the database was dropped despite the ID mismatch")
	}
	if _, err := os.Stat(filepath.Join(home, dbName)); err != nil {
		t.Fatalf("folder moved: %v", err)
	}
}

func TestDropLeavesSecretKeysInPlaceAndSaysWhere(t *testing.T) {
	home, dbName := throwawayWorkspace(t)
	keys := filepath.Join(home, "secrets", dbName)
	writeTestFile(t, filepath.Join(keys, "rsvp_links.v1"), "k")
	var out bytes.Buffer
	if err := dropCommandIO([]string{dbName, "--no-backup"}, terminalIO{in: strings.NewReader(dbName + "\n"), out: &out, tty: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(keys, "rsvp_links.v1")); err != nil {
		t.Fatalf("drop moved or deleted the key: %v", err)
	}
	if !strings.Contains(out.String(), keys) || !strings.Contains(out.String(), "left in place") {
		t.Fatalf("output = %q", out.String())
	}
}
