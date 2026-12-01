package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// InitOptions is the server login InitHome saves.
type InitOptions struct {
	Dir      string
	Host     string
	Port     int
	User     string
	Password string
}

// homeGitignore keeps private and per-machine files out of Git.
const homeGitignore = "# Private settings and per-machine state.\n.env\n.env.local\n.env.*.local\n.current\n.trash/\n.athena/\n"

// benchFolders are the folders InitBench creates besides workspaces/ and
// secrets/, each with a short README.
var benchFolders = map[string]string{
	WorkspacesFolder: "Workspaces live here, one folder each, with its athena.yaml and its files.\n",
	"packs":          "Installed Packs, one folder each with a version. Pack install is not implemented yet.\n",
	"extensions":     "Code apps for a custom build. Nothing reads this folder yet.\n",
	"backups":        "Database dumps from athena backup, one folder per Workspace.\n",
	"logs":           "Reserved for server logs. athena run does not write here yet.\n",
}

// InitBench is InitHome for a bench (ADR-0044, Proposed): it also writes
// layout: bench, creates workspaces/, packs/, extensions/, backups/, logs/ and
// a 0700 secrets/, and writes a .env without a server password. A bench has no
// server login of its own; each Workspace gets its own.
func InitBench(o InitOptions) error {
	if exists(filepath.Join(o.Dir, HomeFile)) {
		return fmt.Errorf("%s already contains a home", o.Dir)
	}
	if exists(filepath.Join(o.Dir, ".env")) {
		return fmt.Errorf("%s already has a .env; remove it or choose another directory", o.Dir)
	}
	if o.Host == "" {
		o.Host = DefaultHost
	}
	if o.Port == 0 {
		o.Port = 3306
	}
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return err
	}
	for name, readme := range benchFolders {
		dir := filepath.Join(o.Dir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if path := filepath.Join(dir, "README.md"); !exists(path) {
			if err := os.WriteFile(path, []byte(readme), 0o644); err != nil {
				return err
			}
		}
	}
	secrets := filepath.Join(o.Dir, "secrets")
	if err := os.MkdirAll(secrets, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(secrets, 0o700); err != nil {
		return err
	}
	env := "# Private settings for this bench. Keep it private; it is never committed.\n"
	if err := atomicWrite(filepath.Join(o.Dir, ".env"), []byte(env), 0o600); err != nil {
		return err
	}
	if !exists(filepath.Join(o.Dir, ".gitignore")) {
		if err := os.WriteFile(filepath.Join(o.Dir, ".gitignore"), []byte(homeGitignore+"secrets/\nbackups/\nlogs/\n"), 0o644); err != nil {
			return err
		}
	}
	home := Home{FormatVersion: 1, Layout: LayoutBench, Database: HomeDatabase{Driver: DriverMariaDB, CredentialsEnv: ServerURLEnv, Host: o.Host, Port: o.Port}}
	data, err := yaml.Marshal(home)
	if err != nil {
		return err
	}
	header := "# Athena bench. Workspaces are in workspaces/, each with its own database and login.\n# Secrets are in .env and secrets/, which must stay private.\n"
	return os.WriteFile(filepath.Join(o.Dir, HomeFile), append([]byte(header), data...), 0o644)
}

// InitHome writes athena-home.yaml (host, port and user, never the password),
// a 0600 .env holding ATHENA_DB_PASSWORD, and a .gitignore into o.Dir. It
// refuses to overwrite an existing home or .env. The marker file is written
// last, so a failed run leaves no half home.
func InitHome(o InitOptions) error {
	if exists(filepath.Join(o.Dir, HomeFile)) {
		return fmt.Errorf("%s already contains a home", o.Dir)
	}
	if exists(filepath.Join(o.Dir, ".env")) {
		return fmt.Errorf("%s already has a .env; remove it or choose another directory", o.Dir)
	}
	if o.User == "" {
		return errors.New("a database user is required")
	}
	if o.Host == "" {
		o.Host = DefaultHost
	}
	if o.Port == 0 {
		o.Port = 3306
	}
	quoted, err := QuoteEnv(o.Password)
	if err != nil {
		return fmt.Errorf("the database password cannot be saved: %w", err)
	}
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return err
	}
	env := "# Database server password for every workspace in this home. Keep private.\n" + "ATHENA_DB_PASSWORD=" + quoted + "\n"
	if err := atomicWrite(filepath.Join(o.Dir, ".env"), []byte(env), 0o600); err != nil {
		return err
	}
	if !exists(filepath.Join(o.Dir, ".gitignore")) {
		if err := os.WriteFile(filepath.Join(o.Dir, ".gitignore"), []byte(homeGitignore), 0o644); err != nil {
			return err
		}
	}
	home := Home{FormatVersion: 1, Database: HomeDatabase{Driver: DriverMariaDB, CredentialsEnv: ServerURLEnv, Host: o.Host, Port: o.Port, User: o.User}}
	data, err := yaml.Marshal(home)
	if err != nil {
		return err
	}
	header := "# Athena home. Each workspace is a sibling directory with its own database.\n# The server password is in .env, which must stay private.\n"
	return os.WriteFile(filepath.Join(o.Dir, HomeFile), append([]byte(header), data...), 0o644)
}

// CreateResult describes a created workspace.
type CreateResult struct {
	Root     string
	Manifest Manifest
	// GitInitialized is false when git is not installed.
	GitInitialized bool
}

// Create makes a new workspace in the home: it stages the workspace files
// beside their final directory, creates the workspace database and records the
// workspace ID in it, then moves the files into place and initializes Git.
// serverURL is the home's server login, which creates the database and stays
// the Workspace's login (older homes).
//
// Each step can be retried. A staging directory left by an interrupted run is
// reused with its ID and any edited files. An existing workspace directory, or a
// database that holds tables but no matching workspace ID, is never adopted.
func Create(ctx context.Context, home, name, serverURL, coreVersion string) (CreateResult, error) {
	return create(ctx, home, name, serverURL, coreVersion, nil)
}

// ProvisionOptions makes Create give the Workspace its own database login.
type ProvisionOptions struct {
	// UserHost names the host the login connects from; empty means loopback
	// for a server on this machine.
	UserHost string
	// BeforeMove runs with the Workspace login's server URL after the database
	// and login exist and before the staging folder moves into place. A
	// failure leaves the staging folder for a retry.
	BeforeMove func(ctx context.Context, workspaceServerURL string, manifest Manifest) error
}

// CreateProvisioned is Create for a bench: adminURL is an administrator login
// that may create databases and users. It creates the database and the
// Workspace's own login (LoginName), writes the login to athena.yaml
// database.user and its password to the staging .env (0600) before the folder
// moves into place, and never writes the administrator login anywhere. A
// retry reuses the password in the staging .env. Only MariaDB is supported.
func CreateProvisioned(ctx context.Context, home, name, adminURL, coreVersion string, opt ProvisionOptions) (CreateResult, error) {
	return create(ctx, home, name, adminURL, coreVersion, &opt)
}

func create(ctx context.Context, home, name, serverURL, coreVersion string, prov *ProvisionOptions) (CreateResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return CreateResult{}, errors.New("a workspace name is required")
	}
	slug := Slugify(name)
	if err := ValidateSlug(slug); err != nil {
		return CreateResult{}, fmt.Errorf("%w (from name %q)", err, name)
	}
	loaded, err := LoadHome(home)
	if err != nil {
		return CreateResult{}, err
	}
	if prov != nil && loaded.Database.Driver != DriverMariaDB {
		return CreateResult{}, errors.New("a Workspace login is created for MariaDB only")
	}
	container := WorkspacesDir(home)
	if err := os.MkdirAll(container, 0o755); err != nil {
		return CreateResult{}, err
	}
	final := filepath.Join(container, slug)
	if _, err := os.Lstat(final); err == nil {
		return CreateResult{}, fmt.Errorf("%s already exists; choose another name", final)
	}
	staging := filepath.Join(container, "."+slug+".creating")

	manifest, err := stageFiles(staging, name, slug, coreVersion)
	if err != nil {
		return CreateResult{}, fmt.Errorf("stage workspace files: %w", err)
	}
	if prov != nil {
		if err := provisionLogin(ctx, loaded, staging, serverURL, &manifest, *prov); err != nil {
			return CreateResult{}, err
		}
	} else if err := createDatabase(ctx, loaded.Database.Driver, serverURL, manifest); err != nil {
		return CreateResult{}, err
	}
	if err := os.Rename(staging, final); err != nil {
		return CreateResult{}, fmt.Errorf("move workspace into place: %w", err)
	}
	result := CreateResult{Root: final, Manifest: manifest}
	if _, err := exec.LookPath("git"); err == nil && !exists(filepath.Join(final, ".git")) {
		cmd := exec.CommandContext(ctx, "git", "init", "--quiet", "--initial-branch=main")
		cmd.Dir = final
		if out, err := cmd.CombinedOutput(); err != nil {
			return result, fmt.Errorf("workspace created, but git init failed: %v: %s", err, out)
		}
		result.GitInitialized = true
	}
	return result, nil
}

// provisionLogin saves the Workspace login to the staging folder, then creates
// the database and the login with the administrator connection. The login
// name and password are written first so an interrupted run can be retried
// with the same password.
func provisionLogin(ctx context.Context, home Home, staging, adminURL string, manifest *Manifest, opt ProvisionOptions) error {
	cfg, err := mysql.ParseDSN(adminURL)
	if err != nil {
		return fmt.Errorf("parse the administrator login: %w", err)
	}
	slug := manifest.Slug
	user := LoginName(slug)
	hosts, err := UserHosts(home.Database.Host, opt.UserHost)
	if err != nil {
		return err
	}
	envPath := filepath.Join(staging, ".env")
	saved, err := ReadEnvFile(envPath)
	if err != nil {
		return err
	}
	password, retry := saved["ATHENA_DB_PASSWORD"], true
	if password == "" {
		retry = false
		if password, err = NewPassword(); err != nil {
			return err
		}
		quoted, err := QuoteEnv(password)
		if err != nil {
			return err
		}
		env := "# This Workspace's database login password. Keep it private.\nATHENA_DB_PASSWORD=" + quoted + "\n"
		if err := atomicWrite(envPath, []byte(env), 0o600); err != nil {
			return err
		}
	}
	if err := SetKey(NewSetTarget(staging, false), KeyDatabaseUser, user); err != nil {
		return err
	}
	manifest.Database.User = user

	if err := createDatabase(ctx, DriverMariaDB, adminURL, *manifest); err != nil {
		return err
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return err
	}
	admin := sql.OpenDB(connector)
	defer admin.Close()
	if err := Provision(ctx, admin, slug, hosts, password, retry); err != nil {
		return err
	}
	if opt.BeforeMove == nil {
		return nil
	}
	login := *cfg
	login.User, login.Passwd, login.DBName = user, password, ""
	return opt.BeforeMove(ctx, login.FormatDSN(), *manifest)
}

// stageFiles writes any workspace files missing from the staging directory and
// returns its manifest, reusing the ID from an earlier interrupted run.
func stageFiles(staging, name, slug, coreVersion string) (Manifest, error) {
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return Manifest{}, err
	}
	manifest := Manifest{Name: name, Slug: slug, SchemaFormatVersion: SchemaFormatVersion, CoreVersion: coreVersion, Database: WorkspaceDatabase{Name: slug}}
	if exists(filepath.Join(staging, ManifestFile)) {
		previous, err := LoadManifest(staging)
		if err != nil {
			return Manifest{}, err
		}
		manifest = previous
	} else {
		id, err := uuid.NewV7()
		if err != nil {
			return Manifest{}, err
		}
		manifest.ID = id.String()
		data, err := yaml.Marshal(manifest)
		if err != nil {
			return Manifest{}, err
		}
		header := "# Athena workspace identity. The id, slug and database name are fixed at creation;\n# renaming the workspace changes only name.\n"
		if err := os.WriteFile(filepath.Join(staging, ManifestFile), append([]byte(header), data...), 0o644); err != nil {
			return Manifest{}, err
		}
	}
	readme := strings.NewReplacer("{{name}}", manifest.Name, "{{slug}}", manifest.Slug).Replace(readmeTemplate)
	files := map[string]string{
		"AGENTS.md":             agentsTemplate,
		".gitignore":            gitignoreTemplate,
		".env.example":          envExampleTemplate,
		"README.md":             readme,
		"record_types/.gitkeep": "",
		"storage/uploads/.keep": "",
	}
	for rel, content := range files {
		path := filepath.Join(staging, rel)
		if exists(path) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return Manifest{}, err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return Manifest{}, err
		}
	}
	return manifest, nil
}

// createDatabase creates the workspace database and its athena_workspace row.
// An existing database is accepted only if it already carries this workspace's
// ID, or is empty (left by an interrupted run of this same creation).
func createDatabase(ctx context.Context, driver, serverURL string, manifest Manifest) error {
	if driver == DriverPostgres {
		return createPostgresDatabase(ctx, serverURL, manifest)
	}
	endpoint, err := ParseEndpoint(DriverMariaDB, serverURL, "")
	if err != nil {
		return err
	}
	connector, err := endpoint.Connector()
	if err != nil {
		return err
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect to the database server: %w", err)
	}
	name := manifest.Database.Name
	var existing int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.schemata WHERE LOWER(schema_name) = ?`, name).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		var tables int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = ?`, name).Scan(&tables); err != nil {
			return err
		}
		if tables > 0 {
			id, err := WorkspaceID(ctx, db, name)
			if err != nil || id != manifest.ID {
				return fmt.Errorf("database %q already exists and does not belong to this new workspace; choose another name", name)
			}
			return nil
		}
	} else {
		// name passed ValidateSlug, so it is safe inside backticks.
		if _, err := db.ExecContext(ctx, fmt.Sprintf("CREATE DATABASE `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", name)); err != nil {
			return fmt.Errorf("create database %q: %w", name, err)
		}
	}
	statements := []string{
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS `%s`.athena_workspace (id CHAR(36) NOT NULL PRIMARY KEY, slug VARCHAR(48) NOT NULL, created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci", name),
		fmt.Sprintf("INSERT IGNORE INTO `%s`.athena_workspace (id, slug) VALUES (?, ?)", name),
	}
	if _, err := db.ExecContext(ctx, statements[0]); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, statements[1], manifest.ID, manifest.Slug)
	return err
}

// createPostgresDatabase provisions the workspace database on PostgreSQL with
// the same accept rules as the MariaDB path. The server-level connection uses
// the postgres maintenance database; a second connection writes the identity
// table inside the new database, because PostgreSQL has no cross-database
// tables. The name passed ValidateSlug, so it is safe inside quotes.
func createPostgresDatabase(ctx context.Context, serverURL string, manifest Manifest) error {
	maintenance, err := ParseEndpoint(DriverPostgres, serverURL, "postgres")
	if err != nil {
		return err
	}
	mconnector, err := maintenance.Connector()
	if err != nil {
		return err
	}
	mdb := sql.OpenDB(mconnector)
	defer mdb.Close()
	if err := mdb.PingContext(ctx); err != nil {
		return fmt.Errorf("connect to the database server: %w", err)
	}
	name := manifest.Database.Name
	var existing int
	if err := mdb.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_database WHERE datname = $1`, name).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		var tables int
		if err := mdb.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_catalog = $1 AND table_schema NOT IN ('pg_catalog', 'information_schema')`, name).Scan(&tables); err != nil {
			return err
		}
		if tables > 0 {
			id, err := postgresWorkspaceID(ctx, serverURL, name)
			if err != nil || id != manifest.ID {
				return fmt.Errorf("database %q already exists and does not belong to this new workspace; choose another name", name)
			}
			return nil
		}
	} else {
		if _, err := mdb.ExecContext(ctx, fmt.Sprintf(`CREATE DATABASE "%s"`, name)); err != nil {
			return fmt.Errorf("create database %q: %w", name, err)
		}
	}
	target, err := ParseEndpoint(DriverPostgres, serverURL, name)
	if err != nil {
		return err
	}
	tconnector, err := target.Connector()
	if err != nil {
		return err
	}
	tdb := sql.OpenDB(tconnector)
	defer tdb.Close()
	if _, err := tdb.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS athena_workspace (id CHAR(36) NOT NULL PRIMARY KEY, slug VARCHAR(48) NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	_, err = tdb.ExecContext(ctx, `INSERT INTO athena_workspace (id, slug) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`, manifest.ID, manifest.Slug)
	return err
}

// postgresWorkspaceID reads the workspace ID recorded in a PostgreSQL
// workspace database over its own connection.
func postgresWorkspaceID(ctx context.Context, serverURL, database string) (string, error) {
	target, err := ParseEndpoint(DriverPostgres, serverURL, database)
	if err != nil {
		return "", err
	}
	connector, err := target.Connector()
	if err != nil {
		return "", err
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	var id string
	err = db.QueryRowContext(ctx, `SELECT id FROM athena_workspace LIMIT 1`).Scan(&id)
	return id, err
}

// WorkspaceID returns the workspace ID recorded in a workspace database.
func WorkspaceID(ctx context.Context, db *sql.DB, database string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, fmt.Sprintf("SELECT id FROM `%s`.athena_workspace LIMIT 1", database)).Scan(&id)
	return id, err
}
