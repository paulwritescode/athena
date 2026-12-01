package workspace

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// recorder is a database/sql driver that records statements and runs none.
type recorder struct {
	mu   sync.Mutex
	exec []string
}

func (r *recorder) Open(string) (driver.Conn, error) { return &recConn{r}, nil }

type recConn struct{ r *recorder }

func (c *recConn) Prepare(q string) (driver.Stmt, error) { return &recStmt{c.r, q}, nil }
func (c *recConn) Close() error                          { return nil }
func (c *recConn) Begin() (driver.Tx, error)             { return nil, io.EOF }

type recStmt struct {
	r *recorder
	q string
}

func (s *recStmt) Close() error  { return nil }
func (s *recStmt) NumInput() int { return -1 }
func (s *recStmt) Exec([]driver.Value) (driver.Result, error) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	s.r.exec = append(s.r.exec, s.q)
	return driver.RowsAffected(0), nil
}
func (s *recStmt) Query([]driver.Value) (driver.Rows, error) { return nil, io.EOF }

var recorderSeq int

func newRecorder(t *testing.T) (*sql.DB, *recorder) {
	t.Helper()
	rec := &recorder{}
	recorderSeq++
	name := "athena-recorder-" + string(rune('a'+recorderSeq))
	sql.Register(name, rec)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, rec
}

func TestLoginName(t *testing.T) {
	if got := LoginName("honeygyde"); got != "a_honeygyde" {
		t.Fatalf("short name = %q", got)
	}
	a := LoginName("acme_trading_company_east_division_north")
	b := LoginName("acme_trading_company_east_division_south")
	if len(a) != loginNameLimit || len(b) != loginNameLimit {
		t.Fatalf("lengths %d and %d, want %d", len(a), len(b), loginNameLimit)
	}
	if a == b {
		t.Fatal("two long slugs with the same start collided")
	}
	if a != LoginName("acme_trading_company_east_division_north") {
		t.Fatal("LoginName is not deterministic")
	}
	if got := LoginName(strings.Repeat("x", 30)); len(got) != 32 {
		t.Fatalf("a 30-character slug gives %d characters", len(got))
	}
	if got := LoginName(strings.Repeat("x", 31)); len(got) != 32 || !strings.Contains(got, "_") {
		t.Fatalf("a 31-character slug gives %q", got)
	}
}

func TestNewPasswordIsRandomAndAccepted(t *testing.T) {
	a, err := NewPassword()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewPassword()
	if a == b || !passwordPattern.MatchString(a) {
		t.Fatalf("passwords repeat or have an unexpected form (%d characters)", len(a))
	}
}

func TestUserHosts(t *testing.T) {
	for _, host := range []string{"", "localhost", "127.0.0.1", "::1"} {
		hosts, err := UserHosts(host, "")
		if err != nil || len(hosts) != 2 || hosts[0] != "localhost" || hosts[1] != "127.0.0.1" {
			t.Fatalf("UserHosts(%q) = %v, %v", host, hosts, err)
		}
	}
	if _, err := UserHosts("db.example.com", ""); err == nil || !strings.Contains(err.Error(), "--db-user-host") {
		t.Fatalf("a remote server without a host must be refused: %v", err)
	}
	if hosts, err := UserHosts("db.example.com", "10.0.0.5"); err != nil || len(hosts) != 1 || hosts[0] != "10.0.0.5" {
		t.Fatalf("explicit host = %v, %v", hosts, err)
	}
	if _, err := UserHosts("db.example.com", "x'; DROP"); err == nil {
		t.Fatal("a host with a quote must be refused")
	}
}

func TestProvisionGrantsOnlyTheEscapedDatabase(t *testing.T) {
	db, rec := newRecorder(t)
	pw, _ := NewPassword()
	if err := Provision(context.Background(), db, "acme_trading", []string{"localhost", "127.0.0.1"}, pw, false); err != nil {
		t.Fatal(err)
	}
	if len(rec.exec) != 4 {
		t.Fatalf("statements = %d, want 4: %v", len(rec.exec), rec.exec)
	}
	if !strings.HasPrefix(rec.exec[0], "CREATE USER 'a_acme_trading'@'localhost' IDENTIFIED BY '") || strings.Contains(rec.exec[0], "IF NOT EXISTS") {
		t.Fatalf("create = %q", rec.exec[0])
	}
	if want := "GRANT ALL PRIVILEGES ON `acme\\_trading`.* TO 'a_acme_trading'@'localhost'"; rec.exec[1] != want {
		t.Fatalf("grant = %q, want %q", rec.exec[1], want)
	}
	for _, q := range rec.exec {
		if strings.Contains(q, "*.*") {
			t.Fatalf("a global grant was issued: %q", q)
		}
	}
}

func TestProvisionRetryResetsThePassword(t *testing.T) {
	db, rec := newRecorder(t)
	pw, _ := NewPassword()
	if err := Provision(context.Background(), db, "honeygyde", []string{"localhost"}, pw, true); err != nil {
		t.Fatal(err)
	}
	if len(rec.exec) != 3 || !strings.Contains(rec.exec[0], "CREATE USER IF NOT EXISTS") || !strings.HasPrefix(rec.exec[1], "ALTER USER 'a_honeygyde'@'localhost' IDENTIFIED BY") {
		t.Fatalf("retry statements = %v", rec.exec)
	}
}

func TestProvisionRefusesUnsafeInput(t *testing.T) {
	db, rec := newRecorder(t)
	ctx := context.Background()
	if err := Provision(ctx, db, "Bad Slug", []string{"localhost"}, strings.Repeat("a", 32), false); err == nil {
		t.Fatal("invalid slug accepted")
	}
	if err := Provision(ctx, db, "honeygyde", []string{"localhost"}, "pw'; DROP USER root", false); err == nil {
		t.Fatal("password with a quote accepted")
	}
	if err := Provision(ctx, db, "honeygyde", nil, strings.Repeat("a", 32), false); err == nil {
		t.Fatal("no hosts accepted")
	}
	if len(rec.exec) != 0 {
		t.Fatalf("statements ran: %v", rec.exec)
	}
}

func TestDropLoginRefusesOtherUsers(t *testing.T) {
	db, rec := newRecorder(t)
	ctx := context.Background()
	for _, user := range []string{"root", "gravitus", "a_other", "administrator"} {
		if err := DropLogin(ctx, db, "honeygyde", user, []string{"localhost"}); err == nil {
			t.Fatalf("dropped %q", user)
		}
	}
	if len(rec.exec) != 0 {
		t.Fatalf("statements ran: %v", rec.exec)
	}
	if err := DropLogin(ctx, db, "honeygyde", "a_honeygyde", []string{"localhost", "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	if len(rec.exec) != 2 || rec.exec[0] != "DROP USER IF EXISTS 'a_honeygyde'@'localhost'" {
		t.Fatalf("drop statements = %v", rec.exec)
	}
}

func TestProvisionErrorsDoNotEchoThePassword(t *testing.T) {
	err := redactPassword(os.ErrInvalid, "x")
	if err != os.ErrInvalid {
		t.Fatal("an error without the password must pass through")
	}
	pw, _ := NewPassword()
	got := redactPassword(&os.PathError{Op: "CREATE USER", Path: "IDENTIFIED BY '" + pw + "'", Err: os.ErrInvalid}, pw)
	if strings.Contains(got.Error(), pw) {
		t.Fatal("password survived redaction")
	}
}

func TestInitBenchLayout(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-bench")
	if err := InitBench(InitOptions{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"workspaces", "packs", "extensions", "secrets", "backups", "logs"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || !info.IsDir() {
			t.Fatalf("%s missing: %v", name, err)
		}
	}
	if info, _ := os.Stat(filepath.Join(dir, "secrets")); info.Mode().Perm() != 0o700 {
		t.Fatalf("secrets mode = %v", info.Mode().Perm())
	}
	if info, _ := os.Stat(filepath.Join(dir, ".env")); info.Mode().Perm() != 0o600 {
		t.Fatalf(".env mode = %v", info.Mode().Perm())
	}
	if exists(filepath.Join(dir, "secrets", "README.md")) || !exists(filepath.Join(dir, "packs", "README.md")) {
		t.Fatal("README placement is wrong")
	}
	home, err := LoadHome(dir)
	if err != nil || home.Layout != LayoutBench || home.Database.User != "" {
		t.Fatalf("home = %+v, %v", home, err)
	}
	if got := WorkspacesDir(dir); got != filepath.Join(dir, "workspaces") {
		t.Fatalf("WorkspacesDir = %q", got)
	}
	if err := InitBench(InitOptions{Dir: dir}); err == nil {
		t.Fatal("a second InitBench must refuse")
	}
	ws := filepath.Join(dir, "workspaces")
	mkWorkspace(t, ws, "honeygyde")
	slugs, err := ListWorkspaces(dir)
	if err != nil || len(slugs) != 1 || slugs[0] != "honeygyde" {
		t.Fatalf("list = %v, %v", slugs, err)
	}
	resolved, err := ResolveInHome(dir, dir, "honeygyde")
	if err != nil || resolved.Root != filepath.Join(ws, "honeygyde") {
		t.Fatalf("resolve = %+v, %v", resolved, err)
	}
	inside := filepath.Join(ws, "honeygyde", "record_types")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if resolved, err := ResolveInHome(dir, inside, ""); err != nil || resolved.Manifest.Slug != "honeygyde" {
		t.Fatalf("resolve from inside = %+v, %v", resolved, err)
	}
	if got := workspaceFolder(dir, inside); got != "honeygyde" {
		t.Fatalf("workspaceFolder = %q", got)
	}
	if _, err := ResolveInHome(dir, dir, ""); err == nil {
		t.Fatal("the bench root is not a Workspace")
	}
	if marked, err := MarkCurrentIfFirst(dir, "honeygyde"); err != nil || !marked {
		t.Fatalf("mark = %v, %v", marked, err)
	}
}

func TestOlderHomeStillResolves(t *testing.T) {
	home := mkHome(t, t.TempDir())
	mkWorkspace(t, home, "acme")
	if got := WorkspacesDir(home); got != home {
		t.Fatalf("WorkspacesDir = %q, want the home", got)
	}
	if slugs, err := ListWorkspaces(home); err != nil || len(slugs) != 1 {
		t.Fatalf("list = %v, %v", slugs, err)
	}
	if ws, err := ResolveInHome(home, home, "acme"); err != nil || ws.Root != filepath.Join(home, "acme") {
		t.Fatalf("resolve = %+v, %v", ws, err)
	}
}

func TestBenchWithSymlinkedWorkspacesDir(t *testing.T) {
	dir := t.TempDir()
	bench := filepath.Join(dir, "bench")
	if err := InitBench(InitOptions{Dir: bench}); err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(dir, "elsewhere")
	mkWorkspace(t, elsewhere, "acme")
	if err := os.Remove(filepath.Join(bench, "workspaces", "README.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(bench, "workspaces")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(bench, "workspaces")); err != nil {
		t.Fatal(err)
	}
	if slugs, err := ListWorkspaces(bench); err != nil || len(slugs) != 1 || slugs[0] != "acme" {
		t.Fatalf("list = %v, %v", slugs, err)
	}
	if _, err := ResolveInHome(bench, bench, "acme"); err != nil {
		t.Fatal(err)
	}
}

func TestCreateProvisionedRefusesNonMariaDB(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, HomeFile), "format_version: 1\nlayout: bench\ndatabase:\n  driver: postgres\n")
	if _, err := CreateProvisioned(context.Background(), home, "Honeygyde", "x", "test", ProvisionOptions{}); err == nil {
		t.Fatal("PostgreSQL must be refused")
	}
}

func TestCreateProvisioned(t *testing.T) {
	adminURL := os.Getenv("ATHENA_TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("ATHENA_TEST_DATABASE_URL is not set")
	}
	t.Setenv("HOME", t.TempDir())
	// The test URL names a database; the admin login is its server part.
	endpoint, err := ParseDatabaseURL(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	endpoint.MySQL.DBName = ""
	serverURL := endpoint.MySQL.FormatDSN()
	bench := filepath.Join(t.TempDir(), "bench")
	if err := InitBench(InitOptions{Dir: bench}); err != nil {
		t.Fatal(err)
	}
	name := "Test Athena Wiz"
	slug := Slugify(name)
	called := false
	res, err := CreateProvisioned(context.Background(), bench, name, serverURL, "test", ProvisionOptions{
		BeforeMove: func(_ context.Context, url string, m Manifest) error { called = true; return nil },
	})
	connector, _ := mysqlConnector(t, serverURL)
	admin := sql.OpenDB(connector)
	defer admin.Close()
	t.Cleanup(func() {
		admin.Exec("DROP DATABASE IF EXISTS `" + slug + "`")
		DropLogin(context.Background(), admin, slug, LoginName(slug), []string{"localhost", "127.0.0.1"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("BeforeMove did not run")
	}
	if res.Root != filepath.Join(bench, "workspaces", res.Manifest.Slug) || res.Manifest.Database.User != LoginName(res.Manifest.Slug) {
		t.Fatalf("result = %+v", res)
	}
	info, err := os.Stat(filepath.Join(res.Root, ".env"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf(".env: %v %v", info, err)
	}
	loaded, err := LoadManifest(res.Root)
	if err != nil || loaded.Database.User != LoginName(loaded.Slug) {
		t.Fatalf("manifest = %+v, %v", loaded, err)
	}
}

func mysqlConnector(t *testing.T, url string) (driver.Connector, error) {
	t.Helper()
	endpoint, err := ParseEndpoint(DriverMariaDB, url, "")
	if err != nil {
		t.Fatal(err)
	}
	return endpoint.Connector()
}
