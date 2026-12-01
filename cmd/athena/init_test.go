package main

import (
	"bytes"
	"database/sql"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"athena-erp/internal/auth"
	"athena-erp/internal/testdb"
	"athena-erp/internal/workspace"

	"github.com/go-sql-driver/mysql"
)

// pipeCapture runs fn with os.Stdin fed from input and returns what it
// wrote to os.Stdout.
func pipeCapture(t *testing.T, input string, fn func() error) (string, error) {
	t.Helper()
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.WriteString(inW, input); inW.Close() }()
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inR, outW
	done := make(chan string)
	go func() { b, _ := io.ReadAll(outR); done <- string(b) }()
	runErr := fn()
	os.Stdin, os.Stdout = oldIn, oldOut
	outW.Close()
	return <-done, runErr
}

func TestRefuseUserHome(t *testing.T) {
	home := t.TempDir()
	for _, dir := range []string{filepath.Join(home, "athena"), filepath.Join(home, "athena", "bench"), home, filepath.Dir(home)} {
		if err := refuseUserHome(dir, home); err == nil {
			t.Errorf("%s must be refused", dir)
		}
	}
	for _, dir := range []string{filepath.Join(home, "benches", "shop"), filepath.Join(home, "athena2")} {
		if err := refuseUserHome(dir, home); err != nil {
			t.Errorf("%s refused: %v", dir, err)
		}
	}
}

func TestInitWithoutAnswersNamesTheFlag(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	_, err := pipeCapture(t, "", func() error { return initCommand([]string{"--yes"}) })
	if err == nil || !strings.Contains(err.Error(), "--name") {
		t.Fatalf("err = %v, want one naming --name", err)
	}
}

func TestInitRefusesTheUserLevelHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	_, err := pipeCapture(t, "", func() error {
		return initCommand([]string{"--name", "shop", "--dir", filepath.Join(home, "athena", "bench"), "--yes"})
	})
	if err == nil || !strings.Contains(err.Error(), "user-level home") {
		t.Fatalf("err = %v", err)
	}
}

func TestInitInAnExistingBenchRefuses(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	bench := filepath.Join(t.TempDir(), "bench")
	if err := workspace.InitBench(workspace.InitOptions{Dir: bench}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	_, err := pipeCapture(t, "", func() error {
		return initCommand([]string{"--name", "shop", "--dir", bench, "--yes"})
	})
	if err == nil || !strings.Contains(err.Error(), "athena new") {
		t.Fatalf("err = %v", err)
	}
}

func TestInitDropFlowWithADedicatedLogin(t *testing.T) {
	// testdb skips the test without a server and holds the login privately.
	_, dbCfg := testdb.NewWithConfig(t)
	cfg := dbCfg.Clone()
	cfg.DBName = ""
	var err error
	host, port, _ := net.SplitHostPort(cfg.Addr)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ATHENA_HOME", "")
	t.Chdir(t.TempDir())
	bench := filepath.Join(t.TempDir(), "bench")
	name := "test wiz " + strconv.FormatInt(time.Now().UnixNano(), 36)
	slug := workspace.Slugify(name)
	adminPW := "correct horse battery"
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	admin := sql.OpenDB(connector)
	defer admin.Close()
	t.Cleanup(func() {
		admin.Exec("DROP DATABASE IF EXISTS `" + slug + "`")
		admin.Exec("DROP USER IF EXISTS '" + workspace.LoginName(slug) + "'@'localhost'")
		admin.Exec("DROP USER IF EXISTS '" + workspace.LoginName(slug) + "'@'127.0.0.1'")
	})

	out, err := pipeCapture(t, cfg.Passwd+"\n"+adminPW+"\n", func() error {
		return initCommand([]string{"--name", name, "--dir", bench, "--db-host", host, "--db-port", port,
			"--db-admin-user", cfg.User, "--db-admin-password-stdin", "--admin-password-stdin", "--yes"})
	})
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	for _, secret := range []string{cfg.Passwd, adminPW} {
		if strings.Contains(out, secret) {
			t.Fatal("a password appeared in the output")
		}
	}
	root := filepath.Join(bench, "workspaces", slug)
	m, err := workspace.LoadManifest(root)
	if err != nil || m.Database.User != workspace.LoginName(slug) {
		t.Fatalf("manifest = %+v, %v", m, err)
	}
	env, err := workspace.ReadEnvFile(filepath.Join(root, ".env"))
	if err != nil || env["ATHENA_DB_PASSWORD"] == "" {
		t.Fatalf("workspace .env: %v", err)
	}
	info, _ := os.Stat(filepath.Join(root, ".env"))
	if info.Mode().Perm() != 0o600 {
		t.Fatalf(".env mode = %v", info.Mode().Perm())
	}
	if saved, _ := os.ReadFile(filepath.Join(bench, ".env")); strings.Contains(string(saved), cfg.Passwd) {
		t.Fatal("the admin password was saved")
	}

	// The login reaches its own database only, and the administrator signs in.
	login := mysql.NewConfig()
	login.User, login.Passwd, login.Net, login.Addr, login.DBName = m.Database.User, env["ATHENA_DB_PASSWORD"], "tcp", cfg.Addr, slug
	lc, err := mysql.NewConnector(login)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(lc)
	defer db.Close()
	var hash string
	if err := db.QueryRow("SELECT password_hash FROM athena_users WHERE username = ?", auth.RootUsername).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if ok, _ := auth.VerifyPassword(adminPW, hash); !ok {
		t.Fatal("the administrator does not accept the chosen password")
	}
	// A name outside test_*, which a default MariaDB install opens to everyone.
	if _, err := db.Exec("CREATE DATABASE `zz_other_wiz`"); err == nil {
		admin.Exec("DROP DATABASE `zz_other_wiz`")
		t.Fatal("the Workspace login can create databases")
	}

	// Drop removes the database and the generated login, with the admin
	// password typed at the hidden prompt.
	globalHome = bench
	t.Cleanup(func() { globalHome = "" })
	oldRead := readSecretFn
	readSecretFn = func(string) (string, error) { return cfg.Passwd, nil }
	t.Cleanup(func() { readSecretFn = oldRead })
	var dropOut bytes.Buffer
	if err := dropCommandIO([]string{slug, "--no-backup", "--db-admin-user", cfg.User}, terminalIO{in: strings.NewReader(slug + "\n"), out: &dropOut, tty: true}); err != nil {
		t.Fatalf("drop: %v\n%s", err, dropOut.String())
	}
	var n int
	if err := admin.QueryRow("SELECT COUNT(*) FROM mysql.user WHERE user = ?", workspace.LoginName(slug)).Scan(&n); err != nil || n != 0 {
		t.Fatalf("login rows left = %d, %v", n, err)
	}
	if err := admin.QueryRow("SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = ?", slug).Scan(&n); err != nil || n != 0 {
		t.Fatalf("database left = %d, %v", n, err)
	}
	if strings.Contains(dropOut.String(), cfg.Passwd) {
		t.Fatal("the admin password appeared in drop output")
	}
}

func TestWriteGeneratedPasswordIsPrivate(t *testing.T) {
	home := t.TempDir()
	path, err := writeGeneratedPassword(home, "honeygyde", "s3cret-value-123")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("password file mode = %v, err = %v", info.Mode().Perm(), err)
	}
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil || dir.Mode().Perm() != 0o700 {
		t.Fatalf("secrets folder mode = %v, err = %v", dir.Mode().Perm(), err)
	}
}
