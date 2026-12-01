package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"athena-erp/internal/server"
	"athena-erp/internal/workspace"
)

const useUsage = `usage: athena use <slug>
  Make a workspace the current one. Commands run from the repository root
  or the home then act on it without --workspace. The choice is one line
  in <home>/.current. athena new sets it for the first workspace only.

Examples:
  athena use gravitus`

const listUsage = `usage: athena list [--json]
  List the workspaces in the home with their names and databases. The one
  a command would act on is marked. Writes nothing.

Examples:
  athena list
  athena list --json`

const statusUsage = `usage: athena status [--json] [--no-db] [--workspace slug]
  Show the home and the workspace and the rule that chose each, the
  database, pending migrations and whether a server is running. It reads
  only: it never prints the server login and never renames files. --no-db
  skips the migration check, which waits at most 3 seconds.

Examples:
  athena status
  athena status --json --no-db`

func isHelpArg(args []string) bool {
	return len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h")
}

func useCommand(args []string, out io.Writer) error {
	if isHelpArg(args) {
		fmt.Fprintln(out, useUsage)
		return nil
	}
	if len(args) != 1 {
		return errors.New("athena use takes one workspace slug; see athena list")
	}
	slug := args[0]
	if err := workspace.ValidateSlug(slug); err != nil {
		return err
	}
	home, err := locateHome(false)
	if err != nil {
		return err
	}
	slugs, err := workspace.ListWorkspaces(home.Dir)
	if err != nil {
		return err
	}
	if !contains(slugs, slug) {
		have := "none yet"
		if len(slugs) > 0 {
			have = strings.Join(slugs, ", ")
		}
		return fmt.Errorf("no workspace %q in %s (have: %s)", slug, home.Dir, have)
	}
	if err := workspace.WriteCurrent(home.Dir, slug); err != nil {
		return err
	}
	announceChoice(home, nil)
	if env := os.Getenv("ATHENA_WORKSPACE"); env != "" && env != slug {
		fmt.Fprintf(os.Stderr, "note: ATHENA_WORKSPACE=%s still takes precedence over the current workspace\n", env)
	}
	fmt.Fprintf(out, "Current workspace: %s\n", slug)
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// listLine is one Workspace in `athena list --json`.
type listLine struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Database string `json:"database"`
	Current  bool   `json:"current"`
}

func listCommand(args []string, out io.Writer) error {
	if isHelpArg(args) {
		fmt.Fprintln(out, listUsage)
		return nil
	}
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print JSON")
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	home, err := locateHome(true)
	if err != nil {
		return err
	}
	slugs, err := workspace.ListWorkspaces(home.Dir)
	if err != nil {
		return err
	}
	chosen := ""
	if choice, err := chooseWorkspace(home.Dir, ""); err == nil {
		chosen = choice.Slug
	}
	lines := make([]listLine, 0, len(slugs))
	for _, slug := range slugs {
		line := listLine{Slug: slug, Name: "(unreadable athena.yaml)", Current: slug == chosen}
		if m, err := workspace.LoadManifest(filepath.Join(workspace.WorkspacesDir(home.Dir), slug)); err == nil {
			line.Name, line.Database = m.Name, m.Database.Name
		}
		lines = append(lines, line)
	}
	if *asJSON {
		return writeJSON(out, lines)
	}
	if len(lines) == 0 {
		fmt.Fprintf(out, "No workspaces in %s. Create one: athena new \"Name\"\n", home.Dir)
		return nil
	}
	for _, l := range lines {
		mark := " "
		if l.Current {
			mark = "*"
		}
		fmt.Fprintf(out, "%s %s\t%s\t%s\n", mark, l.Slug, l.Name, l.Database)
	}
	return nil
}

// statusReport is the shape of `athena status --json`. It never holds a
// server login or password.
type statusReport struct {
	Home          string   `json:"home"`
	HomeRule      string   `json:"home_rule"`
	Workspaces    []string `json:"workspaces"`
	Workspace     string   `json:"workspace,omitempty"`
	WorkspaceRule string   `json:"workspace_rule,omitempty"`
	Note          string   `json:"note,omitempty"`
	Name          string   `json:"name,omitempty"`
	Database      string   `json:"database,omitempty"`
	Layout        string   `json:"layout,omitempty"`
	Login         string   `json:"login,omitempty"`
	URL           string   `json:"url,omitempty"`
	Migrations    string   `json:"migrations,omitempty"`
	Server        string   `json:"server"`
	Problem       string   `json:"problem,omitempty"`
}

func statusCommand(args []string, out io.Writer) error {
	if isHelpArg(args) {
		fmt.Fprintln(out, statusUsage)
		return nil
	}
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print JSON")
	noDB := flags.Bool("no-db", false, "skip the migration check")
	slug := flags.String("workspace", "", "workspace slug")
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	home, err := locateHome(true)
	if err != nil {
		return err
	}
	report := statusReport{Home: home.Dir, HomeRule: home.Rule, Server: "not running"}
	if report.Workspaces, err = workspace.ListWorkspaces(home.Dir); err != nil {
		return err
	}
	if report.Workspaces == nil {
		report.Workspaces = []string{}
	}
	if active, err := workspace.ReadActive(); err != nil {
		report.Server = "unknown"
	} else if active != nil {
		report.Server = fmt.Sprintf("running %s at http://%s (pid %d)", active.Workspace, active.Addr, active.PID)
	}
	choice, err := chooseWorkspace(home.Dir, *slug)
	if err != nil {
		report.Problem = err.Error()
	} else {
		report.Workspace, report.WorkspaceRule, report.Note = choice.Slug, choice.Rule, choice.Note
		fillWorkspaceStatus(&report, home.Dir, choice.Slug, *noDB)
	}
	if *asJSON {
		return writeJSON(out, report)
	}
	fmt.Fprintf(out, "home        %s (%s)\n", report.Home, report.HomeRule)
	if loaded, err := workspace.LoadHome(report.Home); err == nil && loaded.Layout == workspace.LayoutBench {
		fmt.Fprintf(out, "bench       workspaces in %s\n", workspace.WorkspacesDir(report.Home))
	}
	if report.Workspace == "" {
		fmt.Fprintf(out, "workspace   none chosen: %s\n", report.Problem)
		fmt.Fprintf(out, "workspaces  %s\n", strings.Join(report.Workspaces, ", "))
	} else {
		fmt.Fprintf(out, "workspace   %s (%s)\n", report.Workspace, report.WorkspaceRule)
		if report.Note != "" {
			fmt.Fprintln(out, report.Note)
		}
		if report.Name != "" {
			fmt.Fprintf(out, "name        %s\n", report.Name)
		}
		if report.Database != "" {
			fmt.Fprintf(out, "database    %s\n", report.Database)
		}
		if report.URL != "" {
			fmt.Fprintf(out, "url         %s\n", report.URL)
		}
		if report.Login != "" {
			fmt.Fprintf(out, "login       %s\n", report.Login)
		}
		if report.Migrations != "" {
			fmt.Fprintf(out, "migrations  %s\n", report.Migrations)
		}
		if report.Problem != "" {
			fmt.Fprintf(out, "problem     %s\n", report.Problem)
		}
	}
	fmt.Fprintf(out, "server      %s\n", report.Server)
	return nil
}

// fillWorkspaceStatus adds the manifest and migration facts to the report.
// The migration check only reads; a failure is reported, not returned.
func fillWorkspaceStatus(report *statusReport, homeDir, slug string, noDB bool) {
	cwd, _ := filepath.Abs(".")
	p, err := workspace.ResolveInHome(homeDir, cwd, slug)
	if err != nil {
		report.Problem = err.Error()
		return
	}
	loaded, err := workspace.LoadHome(homeDir)
	if err != nil {
		report.Problem = err.Error()
		return
	}
	report.Name = p.Manifest.Name
	report.Database = loaded.Database.Driver + "/" + p.Manifest.Database.Name
	report.Layout = loaded.Layout
	// The database login's name, never its password.
	report.Login = p.Manifest.Database.User
	report.URL = workspaceURL(p)
	if noDB {
		return
	}
	serverURL, err := workspace.ServerURLFor(loaded.Database.Driver, homeDir, p.Root)
	if err != nil {
		report.Migrations = "unavailable: the server login is missing or invalid"
		return
	}
	endpoint, err := workspace.ParseEndpoint(loaded.Database.Driver, serverURL, p.Manifest.Database.Name)
	if err != nil {
		// The parse error can quote the login; say only that it is unusable.
		report.Migrations = "unavailable: the server login is missing or invalid"
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	svc := &server.Workspace{ID: p.Manifest.ID, Name: p.Manifest.Name, Slug: p.Manifest.Slug, Root: p.Root}
	states, err := server.MigrationStatus(ctx, endpoint, svc)
	if err != nil {
		report.Migrations = "unavailable: " + err.Error()
		return
	}
	pending := 0
	for _, st := range states {
		if !st.Applied {
			pending++
		}
	}
	if pending == 0 {
		report.Migrations = "up to date"
	} else {
		report.Migrations = fmt.Sprintf("%d pending", pending)
	}
}
