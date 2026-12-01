package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"athena-erp/internal/realtime"
	"athena-erp/internal/server"
	"athena-erp/internal/webui"
	"athena-erp/internal/workspace"
)

const doctorUsage = `usage: athena doctor [--workspace slug] [--addr 127.0.0.1:3000] [--json]

Check that this machine can run Athena: MariaDB is reachable, all system
migrations are applied, the Audit Log head that live updates read can be
read, local disk has room, the HTTP address is free and
the UI is built into this binary (node is needed only to build it).

Exit status is 0 when no check fails and 1 when any check fails. The last
line is always machine-readable: doctor status=<ok|warn|fail> followed by
checks=, ok=, warn= and fail= counts. --json prints the report as JSON.

Examples:
  athena doctor --workspace demo
  athena doctor --json`

type doctorStatus string

const (
	doctorOK   doctorStatus = "ok"
	doctorWarn doctorStatus = "warn"
	doctorFail doctorStatus = "fail"
)

type doctorCheck struct {
	Name   string       `json:"name"`
	Status doctorStatus `json:"status"`
	Detail string       `json:"detail"`
}

type doctorReport struct {
	Checks []doctorCheck `json:"checks"`
	Status doctorStatus  `json:"status"`
	Total  int           `json:"total"`
	OK     int           `json:"ok"`
	Warn   int           `json:"warn"`
	Fail   int           `json:"fail"`
}

// doctorWarnDiskFree warns when less than 1 GiB is free where Athena writes.
const doctorWarnDiskFree = 1 << 30

func doctorCommand(args []string, out io.Writer) error {
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, doctorUsage)
		return nil
	}
	flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	addr := flags.String("addr", defaultAddr, "HTTP listen address to probe")
	asJSON := flags.Bool("json", false, "print JSON")
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	report := runDoctorChecks(*slug, *addr)
	if *asJSON {
		if err := writeJSON(out, report); err != nil {
			return err
		}
	} else {
		for _, c := range report.Checks {
			fmt.Fprintf(out, "%-4s %-10s %s\n", c.Status, c.Name, c.Detail)
		}
		fmt.Fprintf(out, "doctor status=%s checks=%d ok=%d warn=%d fail=%d\n",
			report.Status, report.Total, report.OK, report.Warn, report.Fail)
	}
	if report.Fail > 0 {
		return fmt.Errorf("doctor: %d of %d checks failed", report.Fail, report.Total)
	}
	return nil
}

func runDoctorChecks(slug, addr string) doctorReport {
	endpoint, svc, targetErr := migrationTarget(slug)
	diskPath := "."
	if svc != nil {
		diskPath = svc.Root
	}
	target := inspectDoctorTarget(slug)
	checks := []doctorCheck{
		checkDoctorMariaDB(endpoint, targetErr),
		checkDoctorMigrations(endpoint, svc, targetErr),
		checkDoctorRealtime(endpoint, targetErr),
		checkDoctorDisk(diskPath),
		checkDoctorPort(addr),
		checkDoctorFrontend(),
		checkDoctorHome(target),
		checkDoctorEnvFiles(target),
		checkDoctorGitignore(target),
		checkDoctorSecrets(target, slug),
		checkDoctorIdentity(endpoint, svc, targetErr),
		checkDoctorLock(),
		checkDoctorEnvVars(target),
	}
	report := doctorReport{Checks: checks, Status: doctorOK, Total: len(checks)}
	for _, c := range checks {
		switch c.Status {
		case doctorOK:
			report.OK++
		case doctorWarn:
			report.Warn++
		case doctorFail:
			report.Fail++
		}
	}
	if report.Fail > 0 {
		report.Status = doctorFail
	} else if report.Warn > 0 {
		report.Status = doctorWarn
	}
	return report
}

// doctorTargetLabel names the database without its secrets.
func doctorTargetLabel(endpoint *workspace.DBEndpoint) string {
	if endpoint == nil {
		return "unknown database"
	}
	return endpoint.Driver + "/" + endpoint.DatabaseName()
}

func checkDoctorMariaDB(endpoint *workspace.DBEndpoint, targetErr error) doctorCheck {
	const name = "mariadb"
	if targetErr != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: fmt.Sprintf("cannot resolve the database: %v", targetErr)}
	}
	connector, err := endpoint.Connector()
	if err != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: fmt.Sprintf("cannot use %s: %v", doctorTargetLabel(endpoint), err)}
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: fmt.Sprintf("cannot reach %s: %v", doctorTargetLabel(endpoint), err)}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("%s reachable", doctorTargetLabel(endpoint))}
}

func checkDoctorMigrations(endpoint *workspace.DBEndpoint, svc *server.Workspace, targetErr error) doctorCheck {
	const name = "migrations"
	if targetErr != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: "unknown: the database is unreachable"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	states, err := server.MigrationStatus(ctx, endpoint, svc)
	if err != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: fmt.Sprintf("cannot read migration state: %v", err)}
	}
	pending := 0
	for _, st := range states {
		if !st.Applied {
			pending++
		}
	}
	if pending > 0 {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: fmt.Sprintf("%d of %d applied, %d pending (run athena migrate up)", len(states)-pending, len(states), pending)}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("%d of %d applied", len(states), len(states))}
}

// checkDoctorRealtime reads the Audit Log head the live-update stream tails
// (ADR-0041, Proposed). A database without the table yet is a warning, not a
// failure, since the migrations check already says what to run.
func checkDoctorRealtime(endpoint *workspace.DBEndpoint, targetErr error) doctorCheck {
	const name = "realtime"
	if targetErr != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: "unknown: the database is unreachable"}
	}
	connector, err := endpoint.Connector()
	if err != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: fmt.Sprintf("cannot use %s: %v", doctorTargetLabel(endpoint), err)}
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	head, err := realtime.New(db, 0).Head(ctx)
	if err != nil {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: "cannot read the Audit Log head (run athena migrate up if migrations are pending)"}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("Audit Log head readable, last seq %d", head)}
}

func checkDoctorDisk(dir string) doctorCheck {
	const name = "disk"
	abs, err := filepath.Abs(dir)
	if err != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: fmt.Sprintf("cannot resolve %s: %v", dir, err)}
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(abs, &stat); err != nil {
		return doctorCheck{Name: name, Status: doctorFail, Detail: fmt.Sprintf("cannot stat %s: %v", abs, err)}
	}
	free := uint64(stat.Bavail) * uint64(stat.Bsize)
	if free < doctorWarnDiskFree {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: fmt.Sprintf("%s has only %s free", abs, doctorBytes(free))}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("%s has %s free", abs, doctorBytes(free))}
}

func doctorBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	for _, suffix := range []string{"KiB", "MiB", "GiB", "TiB"} {
		value /= unit
		if value < unit || suffix == "TiB" {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}

func checkDoctorPort(addr string) doctorCheck {
	const name = "port"
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: fmt.Sprintf("%s is busy (%v); another server may be running", addr, err)}
	}
	listener.Close()
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("%s is free", addr)}
}

// checkDoctorFrontend proves node is not needed at runtime: the UI must
// come from this binary. It asks the real handler for the entry page.
func checkDoctorFrontend() doctorCheck {
	const name = "frontend"
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	webui.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: fmt.Sprintf("no built UI in this binary (entry page status %d); build the web UI", recorder.Code)}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: "UI is served from this binary; node is not needed"}
}

// doctorTarget is what the home and Workspace rules chose, read without
// renaming any file.
type doctorTarget struct {
	home    workspace.HomeChoice
	homeErr error
	ws      workspace.WorkspaceChoice
	wsErr   error
}

func inspectDoctorTarget(slug string) doctorTarget {
	var t doctorTarget
	t.home, t.homeErr = locateHome(true)
	if t.homeErr != nil {
		return t
	}
	t.ws, t.wsErr = chooseWorkspace(t.home.Dir, slug)
	return t
}

// cloneRoot is the repository root when the home is its workspaces folder.
func (t doctorTarget) cloneRoot() (string, bool) {
	if t.homeErr != nil || filepath.Base(t.home.Dir) != "workspaces" {
		return "", false
	}
	return filepath.Dir(t.home.Dir), true
}

func checkDoctorHome(t doctorTarget) doctorCheck {
	const name = "home"
	if t.homeErr != nil {
		if isNoHome(t.homeErr) {
			return doctorCheck{Name: name, Status: doctorWarn, Detail: "no Athena home found; run athena init (ATHENA_DATABASE_URL is deprecated)"}
		}
		return doctorCheck{Name: name, Status: doctorWarn, Detail: t.homeErr.Error()}
	}
	detail := fmt.Sprintf("home %s (%s)", t.home.Dir, t.home.Rule)
	if h, err := workspace.LoadHome(t.home.Dir); err == nil && h.Layout == workspace.LayoutBench {
		detail += ", bench layout"
	}
	if t.wsErr != nil {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: detail + "; no workspace chosen: " + t.wsErr.Error()}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("%s, workspace %s (%s)", detail, t.ws.Slug, t.ws.Rule)}
}

// checkDoctorEnvFiles warns about env files that other users can read, the
// legacy .env.local name, and a repository .env.local that still sets the
// deprecated ATHENA_DATABASE_URL while Workspaces exist. It reads key names
// only and never prints a value.
func checkDoctorEnvFiles(t doctorTarget) doctorCheck {
	const name = "env-files"
	if t.homeErr != nil {
		return doctorCheck{Name: name, Status: doctorOK, Detail: "no home, so no env files to check"}
	}
	dirs := []string{t.home.Dir}
	if t.wsErr == nil {
		dirs = append(dirs, filepath.Join(workspace.WorkspacesDir(t.home.Dir), t.ws.Slug))
	}
	var issues []string
	checked := 0
	for _, dir := range dirs {
		for _, file := range []string{".env", ".env.local"} {
			path := filepath.Join(dir, file)
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			checked++
			if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
				issues = append(issues, fmt.Sprintf("%s has mode %04o; run chmod 600 %s", path, info.Mode().Perm(), path))
			}
		}
	}
	if _, err := os.Stat(filepath.Join(t.home.Dir, ".env.local")); err == nil {
		issues = append(issues, fmt.Sprintf("%s is the legacy name and still wins over .env; athena config migrate --dry-run shows the move", filepath.Join(t.home.Dir, ".env.local")))
	}
	if root, ok := t.cloneRoot(); ok {
		if values, err := workspace.ReadEnvFile(filepath.Join(root, ".env.local")); err == nil {
			if _, set := values["ATHENA_DATABASE_URL"]; set {
				if slugs, err := workspace.ListWorkspaces(t.home.Dir); err == nil && len(slugs) > 0 {
					issues = append(issues, fmt.Sprintf("%s still sets ATHENA_DATABASE_URL, which is ignored while Workspaces exist; delete the line", filepath.Join(root, ".env.local")))
				}
			}
		}
	}
	if len(issues) > 0 {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: strings.Join(issues, "; ")}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("%d env files, none readable by others", checked)}
}

// checkDoctorGitignore warns when the repository does not ignore the
// workspaces folder and .env, so a login or a Workspace cannot be committed.
func checkDoctorGitignore(t doctorTarget) doctorCheck {
	const name = "gitignore"
	root, ok := t.cloneRoot()
	if !ok {
		return doctorCheck{Name: name, Status: doctorOK, Detail: "the home is not a workspaces folder in a repository; nothing to check"}
	}
	_, gitErr := os.Stat(filepath.Join(root, ".git"))
	data, readErr := os.ReadFile(filepath.Join(root, ".gitignore"))
	if gitErr != nil && readErr != nil {
		return doctorCheck{Name: name, Status: doctorOK, Detail: root + " is not a Git checkout; nothing to check"}
	}
	lines := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		lines[strings.TrimSpace(line)] = true
	}
	var missing []string
	if !lines["workspaces"] && !lines["workspaces/"] && !lines["/workspaces"] && !lines["/workspaces/"] {
		missing = append(missing, "workspaces/")
	}
	if !lines[".env"] && !lines["/.env"] && !lines[".env.*"] {
		missing = append(missing, ".env")
	}
	if len(missing) > 0 {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: fmt.Sprintf("%s does not ignore %s; add the lines so logins and Workspaces are never committed", filepath.Join(root, ".gitignore"), strings.Join(missing, " and "))}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: "workspaces/ and .env are ignored by Git"}
}

// checkDoctorSecrets reports where the secret keys live and warns when they
// sit inside the Workspace folder (the older location, which backups and
// folder copies take along) or when the key folder or a key file is open to
// other users. It reads only and never opens a key file.
func checkDoctorSecrets(t doctorTarget, slug string) doctorCheck {
	const name = "secrets"
	if t.homeErr != nil || t.wsErr != nil {
		return doctorCheck{Name: name, Status: doctorOK, Detail: "no Workspace chosen, so no key folder to check"}
	}
	dir, err := resolveKeyDir(slug, "")
	if err != nil || dir == "" {
		return doctorCheck{Name: name, Status: doctorOK, Detail: "no key folder is set"}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return doctorCheck{Name: name, Status: doctorOK, Detail: dir + " does not exist yet; no keys saved"}
	}
	var problems []string
	if root := filepath.Join(workspace.WorkspacesDir(t.home.Dir), t.ws.Slug); strings.HasPrefix(dir+string(filepath.Separator), root+string(filepath.Separator)) {
		problems = append(problems, "the key folder is inside the Workspace folder, so backups and copies take the keys along; set secrets.dir outside it and move the keys yourself")
	}
	if info.Mode().Perm()&0o077 != 0 {
		problems = append(problems, fmt.Sprintf("%s is %s; make it 0700", dir, info.Mode().Perm()))
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o077 != 0 {
				problems = append(problems, fmt.Sprintf("key file %s is %s; make it 0600", e.Name(), fi.Mode().Perm()))
			}
		}
	}
	if len(problems) > 0 {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: strings.Join(problems, "; ")}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: "keys are in " + dir + ", private to you"}
}

// checkDoctorIdentity fails when the database holds another Workspace's ID
// than athena.yaml, which a wrong database name or a mixed-up restore causes.
func checkDoctorIdentity(endpoint *workspace.DBEndpoint, svc *server.Workspace, targetErr error) doctorCheck {
	const name = "identity"
	if targetErr != nil {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: "unknown: no Workspace database could be resolved"}
	}
	if svc == nil {
		return doctorCheck{Name: name, Status: doctorOK, Detail: "no Workspace chosen, so no identity to compare"}
	}
	connector, err := endpoint.Connector()
	if err != nil {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: fmt.Sprintf("cannot use %s: %v", doctorTargetLabel(endpoint), err)}
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id, err := server.WorkspaceIdentity(ctx, db)
	if err != nil {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: "cannot read the Workspace ID from the database (athena_workspace)"}
	}
	if id != svc.ID {
		return doctorCheck{Name: name, Status: doctorFail, Detail: fmt.Sprintf("database %s holds Workspace ID %s but athena.yaml says %s; check the database name and any restore", doctorTargetLabel(endpoint), id, svc.ID)}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("database holds the Workspace ID in athena.yaml (%s)", id)}
}

// checkDoctorLock reports the server that holds the installation lock.
func checkDoctorLock() doctorCheck {
	const name = "lock"
	active, err := workspace.ReadActive()
	if err != nil {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: fmt.Sprintf("cannot read the lock: %v", err)}
	}
	if active == nil {
		return doctorCheck{Name: name, Status: doctorOK, Detail: "no server is running"}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: fmt.Sprintf("pid %d runs %s at http://%s", active.PID, active.Workspace, active.Addr)}
}

// checkDoctorEnvVars warns when ATHENA_HOME or ATHENA_WORKSPACE points at
// nothing, since the commands would then fail or fall back silently.
func checkDoctorEnvVars(t doctorTarget) doctorCheck {
	const name = "env-vars"
	var issues []string
	if dir := os.Getenv("ATHENA_HOME"); dir != "" {
		if _, err := os.Stat(filepath.Join(dir, workspace.HomeFile)); err != nil {
			issues = append(issues, fmt.Sprintf("ATHENA_HOME %s has no %s", dir, workspace.HomeFile))
		}
	}
	if slug := os.Getenv("ATHENA_WORKSPACE"); slug != "" {
		found := false
		if t.homeErr == nil {
			if slugs, err := workspace.ListWorkspaces(t.home.Dir); err == nil {
				for _, s := range slugs {
					found = found || s == slug
				}
			}
		}
		if !found {
			issues = append(issues, fmt.Sprintf("ATHENA_WORKSPACE %s names no Workspace in the home", slug))
		}
	}
	if len(issues) > 0 {
		return doctorCheck{Name: name, Status: doctorWarn, Detail: strings.Join(issues, "; ")}
	}
	return doctorCheck{Name: name, Status: doctorOK, Detail: "ATHENA_HOME and ATHENA_WORKSPACE are unset or valid"}
}
