package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"athena-erp/internal/hosts"
	"athena-erp/internal/workspace"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/term"
)

const backupUsage = `usage: athena backup [--workspace slug] [--out dir] [--with-files]
  Dump the workspace database with mariadb-dump (--single-transaction) to
  <workspace>/backups/<slug>-<UTC time>.sql.gz, next to a copy of athena.yaml.
  --out names another directory. --with-files also saves storage/uploads as
  a -files.tar.gz. The server login goes to the tool through a temporary
  private option file, never through its arguments. Works while the server
  runs and changes nothing in the database.
Examples:
  athena backup
  athena backup --with-files --out ~/safe`

const restoreUsage = `usage: athena restore <file> [--workspace slug]
  Load a backup made by athena backup into an existing workspace folder.
  The database is created when missing. It is refused when the database
  already holds tables other than athena_workspace, or when the workspace
  ID in the file is missing or differs from athena.yaml. Only files made by
  athena backup are supported: the file is scanned first and refused when it
  holds USE, CONNECT, SOURCE, CREATE, DROP or ALTER DATABASE or SCHEMA, or a
  client command. Needs a terminal and the workspace slug typed back.
Examples:
  athena restore backups/acme_trading-20260101T120000Z.sql.gz --workspace acme_trading`

const dropUsage = `usage: athena drop <slug> [--no-backup] [--keep-db-user] [--db-admin-user name] [--db-user-host host]
  Drop the workspace database and move its folder to <home>/.trash. It first
  takes a backup (in <bench>/backups/<slug>, or inside the folder in an older
  home) and stops if that fails; --no-backup skips it. When the Workspace has
  its own database login (a_<slug>, made by athena init or new), drop also
  drops that login and so needs the database admin account (--db-admin-user
  and a hidden prompt; --db-admin-no-password for an account with none; the
  login is never saved). On a remote server give the --db-user-host used at
  creation. --keep-db-user leaves the login and prints its name.
  Any other login, such as root, is never dropped. Refused without a terminal, while the
  workspace runs, when the database holds another workspace ID than
  athena.yaml, or unless you type the slug back (the server host instead,
  when athena.yaml points at a server other than the home's login). Secret
  keys stay where they are; drop prints the folder and how to remove it.
Examples:
  athena drop old_demo
  athena drop old_demo --no-backup
  athena drop old_demo --keep-db-user`

const dbUsage = `usage: athena db shell [--workspace slug]
  Open the mariadb client on the workspace database. The login reaches the
  client through a temporary private option file. MariaDB only.
Examples:
  athena db shell
  athena db shell --workspace acme_trading`

// terminalIO carries the streams destructive commands use, so tests can
// drive the terminal-only paths.
type terminalIO struct {
	in  io.Reader
	out io.Writer
	tty bool
}

func newTerminalIO(out io.Writer) terminalIO {
	return terminalIO{in: os.Stdin, out: out, tty: term.IsTerminal(int(os.Stdin.Fd()))}
}

// confirmTyped asks the user to type word and reports whether they did.
func (t terminalIO) confirmTyped(word string) bool {
	fmt.Fprintf(t.out, "Type %s to continue: ", word)
	answer, _ := bufio.NewReader(t.in).ReadString('\n')
	return strings.TrimSpace(answer) == word
}

const backupTimeFormat = "20060102T150405Z"

var dumpTools = []string{"mariadb-dump", "mysqldump"}

const dumpHint = "install the MariaDB client tools (macOS: brew install mariadb; Debian or Ubuntu: apt install mariadb-client; Windows: the MariaDB MSI)"

// defaultBackupDir is <home>/backups/<slug> in a bench and <workspace>/backups
// in an older home.
func defaultBackupDir(p workspace.Workspace) string {
	if h, err := workspace.LoadHome(p.Home); err == nil && h.Layout == workspace.LayoutBench {
		return filepath.Join(p.Home, "backups", p.Manifest.Slug)
	}
	return filepath.Join(p.Root, "backups")
}

func backupCommand(args []string, out io.Writer) error {
	if isHelpArg(args) {
		fmt.Fprintln(out, backupUsage)
		return nil
	}
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug")
	outDir := flags.String("out", "", "directory for the backup (default <bench>/backups/<slug>, or <workspace>/backups in an older home)")
	withFiles := flags.Bool("with-files", false, "also save storage/uploads")
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	p, endpoint, err := resolveWorkspace(*slug)
	if err != nil {
		return err
	}
	path, err := runBackup(context.Background(), p, endpoint, *outDir, *withFiles)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Backup written: %s\n", path)
	return nil
}

// runBackup writes the dump, the athena.yaml copy and optionally the files
// archive, and returns the dump path. A failed dump leaves no partial file.
func runBackup(ctx context.Context, p workspace.Workspace, endpoint *workspace.DBEndpoint, outDir string, withFiles bool) (string, error) {
	if err := requireMariaDB(endpoint); err != nil {
		return "", err
	}
	tool, err := findTool(dumpHint, dumpTools...)
	if err != nil {
		return "", err
	}
	if outDir == "" {
		outDir = defaultBackupDir(p)
	}
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return "", err
	}
	base := filepath.Join(outDir, p.Manifest.Slug+"-"+time.Now().UTC().Format(backupTimeFormat))
	dumpPath := base + ".sql.gz"
	f, err := os.OpenFile(dumpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if err := dumpInto(ctx, f, tool, endpoint); err != nil {
		_ = os.Remove(dumpPath)
		return "", err
	}
	manifest, err := os.ReadFile(filepath.Join(p.Root, workspace.ManifestFile))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(base+".athena.yaml", manifest, 0o600); err != nil {
		return "", err
	}
	if withFiles {
		if err := archiveUploads(filepath.Join(p.Root, "storage", "uploads"), base+"-files.tar.gz"); err != nil {
			return "", err
		}
	}
	return dumpPath, nil
}

// dumpInto runs the dump tool and gzips its output into f, then closes f.
func dumpInto(ctx context.Context, f *os.File, tool string, endpoint *workspace.DBEndpoint) error {
	cmd, cleanup, err := clientCommand(ctx, tool, endpoint, "--single-transaction", "--routines", "--triggers", "--events", endpoint.DatabaseName())
	if err != nil {
		f.Close()
		return err
	}
	defer cleanup()
	zw := gzip.NewWriter(f)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = zw, &stderr
	runErr := cmd.Run()
	if err := zw.Close(); runErr == nil {
		runErr = err
	}
	if err := f.Close(); runErr == nil {
		runErr = err
	}
	if runErr != nil {
		return fmt.Errorf("%s failed: %v: %s", filepath.Base(tool), runErr, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// archiveUploads writes the regular files under dir to a tar.gz. A missing
// directory is not an error: a new workspace has no uploads yet.
func archiveUploads(dir, dest string) error {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	zw := gzip.NewWriter(out)
	tw := tar.NewWriter(zw)
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(tw, src)
		return err
	})
	for _, c := range []io.Closer{tw, zw, out} {
		if err := c.Close(); walkErr == nil {
			walkErr = err
		}
	}
	if walkErr != nil {
		_ = os.Remove(dest)
	}
	return walkErr
}

// openDump opens a backup file, decompressing it when it ends in .gz.
func openDump(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(path, ".gz") {
		return f, nil
	}
	zr, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s is not a gzip file: %w", path, err)
	}
	return struct {
		io.Reader
		io.Closer
	}{zr, closerFunc(func() error { zr.Close(); return f.Close() })}, nil
}

type closerFunc func() error

func (c closerFunc) Close() error { return c() }

var dumpIDPattern = regexp.MustCompile(`'([0-9A-Fa-f]{8}-[0-9A-Fa-f-]{27})'`)

// dumpWorkspaceID finds the workspace ID in the athena_workspace INSERT of a
// dump. mariadb-dump puts the values on the line after "VALUES", so it keeps
// the INSERT line and the two after it, and nothing else, in memory.
func dumpWorkspaceID(r io.Reader) (string, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	prefix := []byte("INSERT INTO `athena_workspace`")
	var kept []byte
	linesLeft := 0
	continued := false
	for {
		frag, more, err := br.ReadLine()
		if err != nil {
			return "", nil
		}
		if !continued && linesLeft == 0 && bytes.HasPrefix(frag, prefix) {
			linesLeft = 3
		}
		if linesLeft > 0 && len(kept) < 1<<20 {
			kept = append(kept, frag...)
		}
		if !more && linesLeft > 0 {
			kept = append(kept, '\n')
			linesLeft--
			if m := dumpIDPattern.FindSubmatch(kept); m != nil {
				return string(m[1]), nil
			}
			if linesLeft == 0 {
				return "", nil
			}
		}
		continued = more
	}
}

func restoreCommand(args []string, out io.Writer) error {
	return restoreCommandIO(args, newTerminalIO(out))
}

func restoreCommandIO(args []string, tio terminalIO) error {
	if isHelpArg(args) {
		fmt.Fprintln(tio.out, restoreUsage)
		return nil
	}
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug")
	// The file comes first in the usage line; Go flags stop at the first
	// non-flag, so split it off before parsing.
	var file string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		file, args = args[0], args[1:]
	}
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if file == "" && flags.NArg() == 1 {
		file = flags.Arg(0)
	} else if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if file == "" {
		return errors.New("athena restore needs the backup file; see athena restore --help")
	}
	p, endpoint, err := resolveWorkspace(*slug)
	if err != nil {
		return err
	}
	if err := requireMariaDB(endpoint); err != nil {
		return err
	}
	r, err := openDump(file)
	if err != nil {
		return err
	}
	id, err := dumpWorkspaceID(r)
	r.Close()
	if err != nil {
		return err
	}
	if id == "" {
		return fmt.Errorf("%s holds no workspace ID, so it cannot be matched to %s; refusing", file, p.Manifest.Slug)
	}
	if id != p.Manifest.ID {
		return fmt.Errorf("%s belongs to another workspace (ID mismatch with %s); refusing", file, p.Manifest.Slug)
	}
	// The file is copied to a private temporary file while it is scanned, so
	// what is loaded is exactly what was checked.
	spool, err := spoolCheckedDump(file)
	if err != nil {
		return err
	}
	defer spool.Close()
	ctx := context.Background()
	db, err := openServer(endpoint)
	if err != nil {
		return err
	}
	defer db.Close()
	name := endpoint.DatabaseName()
	exists, err := checkRestoreTarget(ctx, db, name, p.Manifest.ID)
	if err != nil {
		return err
	}
	tool, err := findTool(dumpHint, "mariadb", "mysql")
	if err != nil {
		return err
	}
	if !tio.tty {
		return errors.New("athena restore asks for a typed confirmation and needs a terminal")
	}
	fmt.Fprintf(tio.out, "Restore %s into database %s of workspace %s.\n", file, name, p.Manifest.Slug)
	if !tio.confirmTyped(p.Manifest.Slug) {
		return errors.New("not confirmed; nothing was changed")
	}
	if !exists {
		if _, err := db.ExecContext(ctx, fmt.Sprintf("CREATE DATABASE `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", name)); err != nil {
			return fmt.Errorf("create database %q: %w", name, err)
		}
	}
	cmd, cleanup, err := clientCommand(ctx, tool, endpoint, "--default-character-set=utf8mb4", name)
	if err != nil {
		return err
	}
	defer cleanup()
	var stderr bytes.Buffer
	cmd.Stdin, cmd.Stderr = spool, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %v: %s", filepath.Base(tool), err, strings.TrimSpace(stderr.String()))
	}
	fmt.Fprintf(tio.out, "Restored %s. Run athena migrate status to check the schema.\n", p.Manifest.Slug)
	return nil
}

// spoolCheckedDump decompresses a dump into a private temporary file while
// scanning it for statements that switch or change databases. The returned
// file is positioned at the start; closing it deletes it.
func spoolCheckedDump(path string) (*spoolFile, error) {
	in, err := openDump(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	f, err := os.CreateTemp("", "athena-restore-*.sql")
	if err != nil {
		return nil, err
	}
	sp := &spoolFile{File: f}
	if err := scanDumpForSwitching(io.TeeReader(in, f)); err != nil {
		sp.Close()
		return nil, fmt.Errorf("%s is not a file athena backup wrote: %w; refusing", path, err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		sp.Close()
		return nil, err
	}
	return sp, nil
}

// spoolFile is a temporary file that removes itself on Close.
type spoolFile struct{ *os.File }

func (s *spoolFile) Close() error {
	name := s.File.Name()
	err := s.File.Close()
	os.Remove(name)
	return err
}

// openServer connects to the database server without selecting a database.
func openServer(endpoint *workspace.DBEndpoint) (*sql.DB, error) {
	if err := requireMariaDB(endpoint); err != nil {
		return nil, err
	}
	cfg := *endpoint.MySQL
	cfg.DBName = ""
	cfg.Timeout = 5 * time.Second
	connector, err := mysql.NewConnector(&cfg)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(connector), nil
}

// checkRestoreTarget reports whether the database exists and refuses one
// that holds tables other than athena_workspace or another workspace's ID.
func checkRestoreTarget(ctx context.Context, db *sql.DB, name, id string) (bool, error) {
	if strings.ContainsAny(name, "`\x00") {
		return false, fmt.Errorf("database name %q is not safe", name)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.schemata WHERE LOWER(schema_name) = LOWER(?)`, name).Scan(&n); err != nil {
		return false, fmt.Errorf("connect to the database server: %w", err)
	}
	if n == 0 {
		return false, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = ?`, name)
	if err != nil {
		return true, err
	}
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return true, err
		}
		tables = append(tables, t)
	}
	rows.Close()
	for _, t := range tables {
		if t != "athena_workspace" {
			return true, fmt.Errorf("database %s already holds tables; restore only fills an empty database. Run athena drop first or choose another workspace", name)
		}
	}
	if len(tables) == 1 {
		if have, err := workspace.WorkspaceID(ctx, db, name); err == nil && have != id {
			return true, fmt.Errorf("database %s belongs to another workspace (ID mismatch); refusing", name)
		}
	}
	return true, nil
}

func dropCommand(args []string, out io.Writer) error {
	return dropCommandIO(args, newTerminalIO(out))
}

func dropCommandIO(args []string, tio terminalIO) error {
	if isHelpArg(args) {
		fmt.Fprintln(tio.out, dropUsage)
		return nil
	}
	flags := flag.NewFlagSet("drop", flag.ContinueOnError)
	noBackup := flags.Bool("no-backup", false, "skip the backup that drop takes first")
	userHost := flags.String("db-user-host", "", "host the Workspace login was created for (needed to drop it on a remote server)")
	keepUser := flags.Bool("keep-db-user", false, "leave the Workspace's database login in place")
	var admin adminFlags
	admin.register(flags, false)
	var slug string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		slug, args = args[0], args[1:]
	}
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if slug == "" || flags.NArg() > 0 {
		return errors.New("athena drop takes one workspace slug; see athena list")
	}
	if !tio.tty {
		return errors.New("athena drop asks for a typed confirmation and needs a terminal")
	}
	p, endpoint, err := resolveWorkspace(slug)
	if err != nil {
		return err
	}
	if err := requireMariaDB(endpoint); err != nil {
		return err
	}
	if active, err := workspace.ReadActive(); err != nil {
		return err
	} else if active != nil && (active.Root == p.Root || strings.HasSuffix(active.Workspace, "("+slug+")")) {
		return fmt.Errorf("%s is running (pid %d); run athena stop first", slug, active.PID)
	}
	ctx := context.Background()
	name := endpoint.DatabaseName()
	if strings.ContainsAny(name, "`\x00") {
		return fmt.Errorf("database name %q is not safe", name)
	}
	db, err := openServer(endpoint)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := checkDropIdentity(ctx, db, name, p.Manifest.ID, slug); err != nil {
		return err
	}
	word, foreign, err := dropConfirmWord(p, endpoint, slug)
	if err != nil {
		return err
	}
	// The login Athena made for this Workspace goes with it. The admin login
	// is checked before anything is dropped, so a wrong password leaves the
	// Workspace as it was.
	var adminDB *sql.DB
	dropUser := endpoint.MySQL != nil && endpoint.MySQL.User == workspace.LoginName(slug) && !*keepUser
	if dropUser {
		if adminDB, err = openDropAdmin(ctx, tio, p, admin); err != nil {
			return fmt.Errorf("%w; nothing was dropped (--keep-db-user leaves the login in place)", err)
		}
		defer adminDB.Close()
	}
	keyDir, _ := resolveKeyDir(slug, "")
	if !*noBackup {
		path, err := runBackup(ctx, p, endpoint, "", false)
		if err != nil {
			return fmt.Errorf("backup before drop failed, nothing was dropped (use --no-backup to skip it): %w", err)
		}
		fmt.Fprintf(tio.out, "Backup written: %s\n", path)
	}
	fmt.Fprintf(tio.out, "This drops database %s and moves %s to %s.\n", name, p.Root, filepath.Join(p.Home, ".trash"))
	if dropUser {
		fmt.Fprintf(tio.out, "It also drops the database login %s.\n", endpoint.MySQL.User)
	}
	if foreign {
		fmt.Fprintf(tio.out, "athena.yaml points at the database server %s, which is not the server login of this home.\n", word)
	}
	if !tio.confirmTyped(word) {
		return errors.New("not confirmed; nothing was dropped")
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", name)); err != nil {
		return fmt.Errorf("drop database %q: %w", name, err)
	}
	if dropUser {
		hosts, err := workspace.UserHosts(endpointHost(endpoint), *userHost)
		if err == nil {
			err = workspace.DropLogin(ctx, adminDB, slug, endpoint.MySQL.User, hosts)
		}
		if err != nil {
			fmt.Fprintf(tio.out, "The database login %s was not dropped (%v). Drop it yourself with the database admin account.\n", endpoint.MySQL.User, err)
		} else {
			fmt.Fprintf(tio.out, "Dropped the database login %s.\n", endpoint.MySQL.User)
		}
	} else if endpoint.MySQL != nil && endpoint.MySQL.User == workspace.LoginName(slug) {
		fmt.Fprintf(tio.out, "The database login %s was kept; drop it later with the database admin account.\n", endpoint.MySQL.User)
	}
	if content, err := readHostsFile(); err == nil {
		if name, _ := hosts.List(content, slug); name != "" {
			fmt.Fprintf(tio.out, "The hosts file maps %s to this Workspace.\n", name)
			if err := removeHostsBlock(tio, p); err != nil {
				fmt.Fprintf(tio.out, "The hosts file block of %s was kept (%v). Delete the lines from # BEGIN athena %s to # END athena %s in %s by hand.\n", slug, err, slug, slug, hostsFilePath)
			} else {
				fmt.Fprintf(tio.out, "Removed the hosts file block of %s.\n", slug)
			}
		}
	}
	trash := filepath.Join(p.Home, ".trash")
	if err := os.MkdirAll(trash, 0o700); err != nil {
		return err
	}
	dest := filepath.Join(trash, slug+"-"+time.Now().UTC().Format(backupTimeFormat))
	if err := os.Rename(p.Root, dest); err != nil {
		return fmt.Errorf("database dropped, but moving %s to the trash failed: %w", p.Root, err)
	}
	if cur, err := workspace.ReadCurrent(p.Home); err == nil && cur == slug {
		if err := os.Remove(filepath.Join(p.Home, ".current")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	fmt.Fprintf(tio.out, "Dropped %s. Its folder is in %s\n", slug, dest)
	reportKeysLeft(tio.out, keyDir, p.Root, dest)
	return nil
}

// checkDropIdentity refuses to drop a database whose Workspace ID differs
// from athena.yaml, the same check restore and doctor make. A database that
// does not exist has nothing to protect.
func checkDropIdentity(ctx context.Context, db *sql.DB, name, id, slug string) error {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.schemata WHERE LOWER(schema_name) = LOWER(?)`, name).Scan(&n); err != nil {
		return fmt.Errorf("connect to the database server: %w", err)
	}
	if n == 0 {
		return nil
	}
	have, err := workspace.WorkspaceID(ctx, db, name)
	if err != nil {
		return fmt.Errorf("cannot read the workspace ID of database %s, so it cannot be matched to %s; refusing to drop it", name, slug)
	}
	if have != id {
		return fmt.Errorf("database %s holds another workspace ID than athena.yaml of %s; refusing to drop it. Check the database name in athena.yaml", name, slug)
	}
	return nil
}

// dropConfirmWord is the word the user must type: the slug, or the server
// host when athena.yaml overrides the host, port or user so that the
// Workspace reaches a server other than the home's login.
func dropConfirmWord(p workspace.Workspace, endpoint *workspace.DBEndpoint, slug string) (word string, foreign bool, err error) {
	if endpoint.MySQL == nil {
		return slug, false, nil
	}
	url, err := workspace.ServerURLFor(endpoint.Driver, p.Home, "")
	if err != nil {
		// A bench has no server login of its own. The login Athena made for
		// the Workspace, on the home's server, is not a foreign one.
		if h, herr := workspace.LoadHome(p.Home); herr == nil && endpoint.MySQL.User == workspace.LoginName(slug) {
			host, port := homeServer(h)
			if endpoint.MySQL.Addr == net.JoinHostPort(host, strconv.Itoa(port)) {
				return slug, false, nil
			}
			return endpoint.MySQL.Addr, true, nil
		}
		return "", false, err
	}
	base, err := workspace.ParseEndpoint(endpoint.Driver, url, endpoint.DatabaseName())
	if err != nil {
		return "", false, err
	}
	// The login Athena made for the Workspace is not a foreign login.
	if base.MySQL.Addr == endpoint.MySQL.Addr && (base.MySQL.User == endpoint.MySQL.User || endpoint.MySQL.User == workspace.LoginName(slug)) {
		return slug, false, nil
	}
	return endpoint.MySQL.Addr, true, nil
}

// reportKeysLeft says where the Workspace's secret keys are after a drop.
// Keys outside the Workspace folder are never deleted or moved; a key folder
// inside it moved to the trash with the rest.
func reportKeysLeft(out io.Writer, keyDir, root, trashed string) {
	if keyDir == "" {
		return
	}
	if rel, err := filepath.Rel(root, keyDir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		fmt.Fprintf(out, "Its secret keys moved with the folder, to %s.\n", filepath.Join(trashed, rel))
		return
	}
	if _, err := os.Stat(keyDir); err != nil {
		return
	}
	fmt.Fprintf(out, "Its secret keys were left in place at %s. Delete that folder yourself (rm -r) once the backup no longer needs them.\n", keyDir)
}

func dbCommand(args []string, out io.Writer) error {
	if isHelpArg(args) || len(args) == 0 {
		if len(args) == 0 {
			return errors.New("athena db needs a subcommand: shell")
		}
		fmt.Fprintln(out, dbUsage)
		return nil
	}
	if args[0] != "shell" {
		return fmt.Errorf("unknown db command %q; use athena db shell", args[0])
	}
	flags := flag.NewFlagSet("db shell", flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug")
	if ok, err := parse(flags, args[1:]); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	_, endpoint, err := resolveWorkspace(*slug)
	if err != nil {
		return err
	}
	if err := requireMariaDB(endpoint); err != nil {
		return err
	}
	tool, err := findTool(dumpHint, "mariadb", "mysql")
	if err != nil {
		return err
	}
	cmd, cleanup, err := clientCommand(context.Background(), tool, endpoint, endpoint.DatabaseName())
	if err != nil {
		return err
	}
	defer cleanup()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("%s exited with status %d", filepath.Base(tool), exit.ExitCode())
		}
		return err
	}
	return nil
}

// endpointHost is the host part of the server address.
func endpointHost(e *workspace.DBEndpoint) string {
	host, _, err := net.SplitHostPort(e.MySQL.Addr)
	if err != nil {
		return e.MySQL.Addr
	}
	return host
}

// openDropAdmin opens the administrator login drop needs to remove the
// Workspace login: the flags and a hidden prompt (drop already needs a
// terminal). The admin login is never stored.
func openDropAdmin(ctx context.Context, tio terminalIO, p workspace.Workspace, f adminFlags) (*sql.DB, error) {
	host, port := workspace.DefaultHost, 3306
	if h, err := workspace.LoadHome(p.Home); err == nil {
		host, port = homeServer(h)
	}
	sess := newSession(bufio.NewReader(tio.in), tio.out, false, false)
	sess.TTY = tio.tty
	sess.Given["dbuser"] = f.user
	login, err := connectAdmin(ctx, sess, f, host, port, nil)
	if err != nil {
		return nil, err
	}
	cfg, err := mysql.ParseDSN(login.DSN)
	if err != nil {
		return nil, err
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(connector), nil
}
