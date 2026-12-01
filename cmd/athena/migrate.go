package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"athena-erp/internal/server"
	"athena-erp/internal/workspace"
)

// migrationLine is one migration in --json output.
type migrationLine struct {
	Version   int     `json:"version"`
	Name      string  `json:"name"`
	Applied   bool    `json:"applied"`
	AppliedAt *string `json:"applied_at,omitempty"`
}

const migrateUsage = `usage: athena migrate status|up [--workspace slug] [--json]; up also takes [--to N] [--dry-run]

Examples:
  athena migrate status --workspace demo
  athena migrate up --dry-run --workspace demo`

func migrateCommand(args []string, out io.Writer) error {
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, migrateUsage)
		return nil
	}
	// Bare migrate, or flags straight after it, means up.
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		args = append([]string{"up"}, args...)
	}
	sub := args[0]
	if sub != "status" && sub != "up" {
		return fmt.Errorf("unknown migrate command %q; use status or up", sub)
	}
	flags := flag.NewFlagSet("migrate "+sub, flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	asJSON := flags.Bool("json", false, "print JSON")
	var target *int
	var dryRun, all *bool
	if sub == "up" {
		all = flags.Bool("all", false, "apply to every Workspace in the home, stopping at the first failure")
		target = flags.Int("to", 0, "stop after this migration number (default: all)")
		dryRun = flags.Bool("dry-run", false, "list pending migrations without applying them")
	}
	if ok, err := parse(flags, args[1:]); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if all != nil && *all {
		if *slug != "" {
			return errors.New("--all and --workspace cannot be used together")
		}
		return migrateAll(*target, *dryRun, *asJSON, out)
	}
	endpoint, svc, err := migrationTarget(*slug)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if sub == "status" {
		states, err := server.MigrationStatus(ctx, endpoint, svc)
		if err != nil {
			return err
		}
		lines := make([]migrationLine, len(states))
		for i, st := range states {
			lines[i] = migrationLine{Version: st.Version, Name: st.Name, Applied: st.Applied}
			if st.Applied {
				at := st.AppliedAt.UTC().Format(time.RFC3339)
				lines[i].AppliedAt = &at
			}
		}
		if *asJSON {
			return writeJSON(out, lines)
		}
		for _, l := range lines {
			state := "pending"
			if l.Applied {
				state = "applied " + *l.AppliedAt
			}
			fmt.Fprintf(out, "%d\t%s\t%s\n", l.Version, l.Name, state)
		}
		return nil
	}
	return migrateUp(ctx, endpoint, svc, *target, *dryRun, *asJSON, out)
}

// migrateUp applies pending migrations to one Workspace and prints the result.
func migrateUp(ctx context.Context, endpoint *workspace.DBEndpoint, svc *server.Workspace, target int, dryRun, asJSON bool, out io.Writer) error {
	lines, err := applyMigrations(ctx, endpoint, svc, target, dryRun)
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(out, lines)
	}
	printMigrations(out, lines, dryRun)
	return nil
}

// applyMigrations runs server.Migrate and returns the applied lines.
func applyMigrations(ctx context.Context, endpoint *workspace.DBEndpoint, svc *server.Workspace, target int, dryRun bool) ([]migrationLine, error) {
	applied, err := server.Migrate(ctx, endpoint, svc, server.MigrationOptions{Target: target, DryRun: dryRun})
	if err != nil {
		return nil, err
	}
	lines := make([]migrationLine, len(applied))
	for i, m := range applied {
		lines[i] = migrationLine{Version: m.Version, Name: m.Name, Applied: !dryRun}
	}
	return lines, nil
}

func printMigrations(out io.Writer, lines []migrationLine, dryRun bool) {
	if len(lines) == 0 {
		fmt.Fprintln(out, "No pending migrations.")
		return
	}
	verb := "Applied"
	if dryRun {
		verb = "Would apply"
	}
	for _, l := range lines {
		fmt.Fprintf(out, "%s %s %s\n", verb, strconv.Itoa(l.Version), l.Name)
	}
}

// migrateAllResult is one Workspace in migrate --all --json output.
type migrateAllResult struct {
	Workspace  string          `json:"workspace"`
	Migrations []migrationLine `json:"migrations"`
}

// migrateAll runs up over every Workspace in the home in slug order. It stops
// at the first failure and returns an error naming that Workspace, so the exit
// status is non-zero and later Workspaces stay untouched.
func migrateAll(target int, dryRun, asJSON bool, out io.Writer) error {
	home, err := locateHome(dryRun)
	if err != nil {
		return err
	}
	slugs, err := workspace.ListWorkspaces(home.Dir)
	if err != nil {
		return err
	}
	if len(slugs) == 0 {
		return fmt.Errorf("no Workspaces in %s; create one with athena new", home.Dir)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var results []migrateAllResult
	for _, slug := range slugs {
		endpoint, svc, err := migrationTarget(slug)
		if err != nil {
			return fmt.Errorf("%s: %w", slug, err)
		}
		wsCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		lines, err := applyMigrations(wsCtx, endpoint, svc, target, dryRun)
		cancel()
		if err != nil {
			return fmt.Errorf("%s: %w", slug, err)
		}
		if asJSON {
			results = append(results, migrateAllResult{Workspace: slug, Migrations: lines})
			continue
		}
		fmt.Fprintf(out, "%s:\n", slug)
		printMigrations(out, lines, dryRun)
	}
	if asJSON {
		return writeJSON(out, results)
	}
	return nil
}

// migrationTarget resolves the Workspace like `run`. Only when no home exists
// and no --workspace was given does it fall back to the deprecated
// ATHENA_DATABASE_URL, as `serve` does. When a Workspace resolves, that
// variable is ignored with a warning. It never prints the DSN.
func migrationTarget(slug string) (*workspace.DBEndpoint, *server.Workspace, error) {
	dsn := os.Getenv("ATHENA_DATABASE_URL")
	p, endpoint, err := resolveWorkspace(slug)
	if err == nil {
		if dsn != "" {
			fmt.Fprintln(os.Stderr, "warning: ATHENA_DATABASE_URL is set but a Workspace is in use; it is ignored")
		}
		return endpoint, &server.Workspace{ID: p.Manifest.ID, Name: p.Manifest.Name, Slug: p.Manifest.Slug, Root: p.Root}, nil
	}
	if slug != "" || dsn == "" || !isNoHome(err) {
		return nil, nil, err
	}
	endpoint, perr := workspace.ParseDatabaseURL(dsn)
	if perr != nil {
		return nil, nil, errors.New("parse ATHENA_DATABASE_URL: invalid database URL")
	}
	fmt.Fprintln(os.Stderr, "warning: ATHENA_DATABASE_URL is deprecated and will be removed in two releases; use a Workspace (athena init, athena new)")
	return endpoint, nil, nil
}

func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
