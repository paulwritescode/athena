package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	v1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/brand"
	"athena-erp/internal/hosts"
	ask "athena-erp/internal/prompt"
	"athena-erp/internal/sample"
	"athena-erp/internal/server"
	"athena-erp/internal/workspace"
	"github.com/go-sql-driver/mysql"
	"golang.org/x/term"
)

const (
	version     = "0.1.0-dev"
	defaultAddr = "127.0.0.1:3000"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Printf("athena: %v", err)
		os.Exit(1)
	}
}

// cliCommand is one athena command: its name, its one-line menu summary,
// its handler and its help text (the same usage const the handler prints,
// so help tests read the registry without drift). The interactive menu
// lists this table, so a newly registered command appears there with no
// other change.
type cliCommand struct {
	name  string
	short string
	run   func(args []string, out io.Writer) error
	usage string
}

// allCommands lists every athena command. It is a function (not a shared
// slice) so a command handler can read the registry without an
// initialization cycle.
func allCommands() []cliCommand {
	return []cliCommand{
		{name: "init", short: "Create a home and save its MariaDB server login.", usage: initUsage, run: func(args []string, _ io.Writer) error { return initCommand(args) }},
		{name: "new", short: "Create a workspace in the current home, with its own database.", usage: newUsage, run: func(args []string, out io.Writer) error { return newCommand(args, out) }},
		{name: "run", short: "Run a workspace.", usage: runUsage, run: func(args []string, _ io.Writer) error { return runCommand(args) }},
		{name: "serve", short: "Run against ATHENA_DATABASE_URL without a workspace (deprecated).", usage: serveUsage, run: func(args []string, _ io.Writer) error { return serveCommand(args) }},
		{name: "stop", short: "Stop the running server.", usage: stopUsage, run: func(args []string, out io.Writer) error { return stopCommand(args, out) }},
		{name: "use", short: "Choose the current workspace.", usage: useUsage, run: func(args []string, out io.Writer) error { return useCommand(args, out) }},
		{name: "hosts", short: "Give a workspace a local host name (add, remove, list).", usage: hostsUsage, run: func(args []string, out io.Writer) error { return hostsCommand(args, out) }},
		{name: "list", short: "List the workspaces in the home.", usage: listUsage, run: func(args []string, out io.Writer) error { return listCommand(args, out) }},
		{name: "status", short: "Show the home, workspace, database, migrations and server.", usage: statusUsage, run: func(args []string, out io.Writer) error { return statusCommand(args, out) }},
		{name: "config", short: "Show and change settings: server, database login, files, secrets.", usage: configUsage, run: func(args []string, out io.Writer) error { return configCommand(args, out) }},
		{name: "backup", short: "Dump the workspace database to a compressed file.", usage: backupUsage, run: func(args []string, out io.Writer) error { return backupCommand(args, out) }},
		{name: "restore", short: "Load a backup into an existing workspace.", usage: restoreUsage, run: func(args []string, out io.Writer) error { return restoreCommand(args, out) }},
		{name: "drop", short: "Drop a workspace database and move its folder to .trash.", usage: dropUsage, run: func(args []string, out io.Writer) error { return dropCommand(args, out) }},
		{name: "db", short: "Open the database shell for a workspace.", usage: dbUsage, run: func(args []string, out io.Writer) error { return dbCommand(args, out) }},
		{name: "build", short: "Build the web files and binary in a source checkout.", usage: buildUsage, run: func(args []string, out io.Writer) error { return buildCommand(args, out) }},
		{name: "migrate", short: "Show or apply system migrations.", usage: migrateUsage, run: func(args []string, out io.Writer) error { return migrateCommand(args, out) }},
		{name: "audit", short: "Verify the Audit Log hash chain.", usage: auditUsage, run: func(args []string, out io.Writer) error { return auditCommand(args, out) }},
		{name: "record-types", short: "Read and change Record Types.", usage: recordTypesUsage, run: func(args []string, out io.Writer) error { return recordTypesCommand(args, out) }},
		{name: "records", short: "List, create and delete Records; submit, cancel and amend documents.", usage: recordsUsage, run: func(args []string, out io.Writer) error { return recordsCommand(args, out) }},
		{name: "expressions", short: "Type-check and evaluate expressions.", usage: expressionsUsage, run: func(args []string, out io.Writer) error { return expressionsCommand(args, out) }},
		{name: "security", short: "Show or change session and rate settings.", usage: securityUsage, run: func(args []string, out io.Writer) error { return securityCommand(args, out) }},
		{name: "user", short: "Manage sign-in users.", usage: userUsage, run: func(args []string, out io.Writer) error { return userCommand(args, out) }},
		{name: "role", short: "Manage Roles and their Grants.", usage: roleUsage, run: func(args []string, out io.Writer) error { return roleCommand(args, out) }},
		{name: "access-log", short: "Print sign-ins, failures, lockouts, denials and access changes.", usage: accessLogUsage, run: func(args []string, out io.Writer) error { return accessLogCommand(args, out) }},
		{name: "files", short: "List, read, write, rename and delete workspace files.", usage: filesUsage, run: func(args []string, out io.Writer) error { return filesCommand(args, os.Stdin, out) }},
		{name: "workspace", short: "Show or change Workspace identity and appearance.", usage: workspaceUsage, run: func(args []string, out io.Writer) error { return workspaceCommand(args, out) }},
		{name: "notifications", short: "Read an inbox as the operator.", usage: inboxUsage, run: func(args []string, out io.Writer) error { return notificationsCommand(args, out) }},
		{name: "ledger", short: "Manage the kernel's ledger masters.", usage: ledgerUsage, run: func(args []string, out io.Writer) error { return ledgerCommand(args, out) }},
		{name: "post", short: "Preview, submit and cancel voucher postings.", usage: postUsage, run: func(args []string, out io.Writer) error { return postCommand(args, out) }},
		{name: "stock", short: "Show balances and movements; hold, rebuild and check stock.", usage: stockUsage, run: func(args []string, out io.Writer) error { return stockCommand(args, out) }},
		{name: "jobs", short: "List jobs and schedule occurrences; run dead work again.", usage: jobsUsage, run: func(args []string, out io.Writer) error { return jobsCommand(args, out) }},
		{name: "events", short: "List events and outbox deliveries; emit dead work again.", usage: eventsUsage, run: func(args []string, out io.Writer) error { return eventsCommand(args, out) }},
		{name: "settle", short: "Apply and reverse settlements; list open items.", usage: settleUsage, run: func(args []string, out io.Writer) error { return settleCommand(args, out) }},
		{name: "sample", short: "Update an existing Workspace from a sample's Record Types.", usage: sampleUsage, run: func(args []string, out io.Writer) error { return sampleCommand(args, out) }},
		{name: "secrets", short: "Register secret references and rotate keys.", usage: secretsUsage, run: func(args []string, out io.Writer) error { return secretsCommand(args, out) }},
		{name: "inbox", short: "Verify and record provider webhooks; list the evidence.", usage: providerInboxUsage, run: func(args []string, out io.Writer) error { return inboxCommand(args, out) }},
		{name: "attachments", short: "List, add, read and remove Record attachments.", usage: attachmentsUsage, run: func(args []string, out io.Writer) error { return attachmentsCommand(args, out) }},
		{name: "search", short: "Full-text search over Records.", usage: searchUsage, run: func(args []string, out io.Writer) error { return searchCommand(args, out) }},
		{name: "import", short: "Create Records from a CSV or JSON file, with a dry run.", usage: importUsage, run: func(args []string, out io.Writer) error { return importCommand(args, out) }},
		{name: "export", short: "Write a Record Type's Records as CSV or JSON.", usage: exportUsage, run: func(args []string, out io.Writer) error { return exportCommand(args, out) }},
		{name: "rules", short: "Manage Starlark Rules.", usage: rulesUsage, run: func(args []string, out io.Writer) error { return rulesCommand(args, out) }},
		{name: "lists", short: "Run saved lists and export them (PDF).", usage: listsUsage, run: func(args []string, out io.Writer) error { return listsCommand(args, out) }},
		{name: "rsvp", short: "Print signed public RSVP links for invitations.", usage: rsvpUsage, run: func(args []string, out io.Writer) error { return rsvpCommand(args, out) }},
		{name: "doctor", short: "Check the database, migrations, disk, ports and UI.", usage: doctorUsage, run: func(args []string, out io.Writer) error { return doctorCommand(args, out) }},
		{name: "completion", short: "Print shell completions (zsh, bash, fish).", usage: completionUsage, run: func(args []string, out io.Writer) error { return completionCommand(args, out) }},
		{name: "version", short: "Print the version.", run: func(_ []string, out io.Writer) error { _, err := fmt.Fprintln(out, versionBanner()); return err }},
		{name: "help", short: "Show every command with its flags.", run: func(_ []string, out io.Writer) error { printUsageTo(out); return nil }},
	}
}

func lookupCommand(name string) *cliCommand {
	list := allCommands()
	for i := range list {
		if list[i].name == name {
			return &list[i]
		}
	}
	return nil
}

func run(args []string) error {
	if len(args) == 0 {
		if isInteractive(os.Stdin, os.Stdout) {
			return runMenu(os.Stdin, os.Stdout)
		}
		printUsage()
		return nil
	}
	args, home, err := extractGlobalFlags(args)
	if err != nil {
		return err
	}
	globalHome = home
	if len(args) == 0 {
		printUsage()
		return nil
	}
	name := args[0]
	if name == "init" && home != "" {
		// init takes the home directory as its argument; --home names it too.
		args = append([]string{"init", home}, args[1:]...)
	}
	switch name {
	case "--version", "-v":
		name = "version"
	case "--help", "-h":
		name = "help"
	}
	if cmd := lookupCommand(name); cmd != nil {
		return cmd.run(args[1:], os.Stdout)
	}
	printUsage()
	return fmt.Errorf("unknown command %q", args[0])
}

func usageBanner() string {
	return "Athena ERP " + version
}

// versionBanner is the bare version line.
func versionBanner() string {
	return version
}

func printUsage() {
	printUsageTo(os.Stdout)
}

func printUsageTo(out io.Writer) {
	fmt.Fprint(out, usageBanner())
	fmt.Fprintf(out, `

Global flags (any command): --home dir, -w slug (same as --workspace).
Usage:
  athena init [directory] [--name name] [--sample name] [--yes]
      Set up a bench and its first workspace step by step: finds a MariaDB
      server, creates the database, a login limited to it and the
      administrator, then prints how to run it. Secrets come from standard
      input (--db-admin-password-stdin, --admin-password-stdin) or a hidden
      prompt. With --user or --password-stdin it saves one shared server
      login in a home instead (the older form).
  athena new [name] [--driver mariadb|postgres] [--logo file] [--sample name]
      Create a workspace in the current home, with its own database and
      its own database login. It asks for the database admin account
      (--db-admin-user, --db-admin-password-stdin) and the administrator
      password; --use-home-login uses the home's server login instead.
      The flags work before the name too. --driver must match the home
      driver; postgres is untested. --logo sets the light-theme logo
      (PNG or SVG, at most 512 KB). --sample event-management fills the
      new workspace with the Circle Space test company.
  athena run [--workspace slug] [--addr host:port]
      Run a workspace. The address is --addr, then server.addr, then %s.
      Inside a workspace directory the workspace is found automatically.
  athena stop
      Stop the running server through the process id in its lock.
  athena use <slug>
      Make a workspace the current one (writes <home>/.current).
  athena list [--json]
      List the workspaces in the home and mark the current one.
  athena status [--json] [--no-db] [--workspace slug]
      Show the home, the workspace and why each was chosen, the database,
      pending migrations and whether a server is running. Writes nothing.
  athena config list|get|set|unset|migrate [--workspace slug] [--global]
      Show and change settings: server.addr, database.host, database.port,
      database.user, database.password, files.dir, secrets.dir and
      telemetry.endpoint. list masks secrets; set reads a secret from standard
      input or a prompt, never an argument. migrate moves a legacy
      ATHENA_SERVER_URL to separate settings (terminal only, --dry-run first).
  athena backup [--workspace slug] [--out dir] [--with-files]
      Dump the workspace database to <workspace>/backups as a .sql.gz file.
  athena restore <file> [--workspace slug]
      Load a backup into an empty workspace database (terminal, typed slug).
  athena drop <slug> [--no-backup] [--keep-db-user]
      Back up, drop the database and its own login (never another user)
      and move the folder to <home>/.trash (terminal, typed slug).
  athena db shell [--workspace slug]
      Open the mariadb client on the workspace database.
  athena build [web|binary]
      Build the web files and bin/athena inside a source checkout.
  athena serve [--addr %s]
      Deprecated. Run against ATHENA_DATABASE_URL without a workspace.
  athena migrate status [--workspace slug] [--json]
      List the system migrations and whether the database has applied them.
      Writes nothing.
  athena migrate [up] [--workspace slug] [--to N] [--dry-run] [--all] [--json]
      Apply pending system migrations; a bare "athena migrate" means up. The
      server also applies them at start. --to N stops after migration N;
      --dry-run lists them without applying; --all runs every workspace in
      the home and stops at the first failure.
  athena record-types list|show|save|delete [--workspace slug] [--json]
      Read and change Record Types with the same kernel code as the desk:
      kind, class, parent and field attributes. "save --file" takes a JSON
      RecordType; --dry-run prints the plan, --confirm-data-loss allows
      steps that delete stored values. "delete <key> --yes" drops the table.
  athena records list|lookup|create|delete|submit|cancel|amend|versions|activity|history <record-type> [--workspace slug] [--json]
      List, create and delete Records. create takes --values '{"field":"text"}',
      for child Record Types --parent id, and --name for a manual document name;
      delete takes <id> --revision N. lookup finds Records by display label.
      submit, cancel and amend run the document lifecycle (<id> --revision N);
      versions, activity and history print a document's snapshots, timeline and
      Audit Log rows.
  athena expressions check|eval|preview <record-type> [expression] [--workspace slug] [--json]
      Type-check an expression against a Record Type, evaluate it for one
      Record (--record id), or calculate formulas and field states for values
      that are not saved (--values). records list also takes --filter.
  athena security show|set [key value] [--workspace slug]
  athena user invite|list|set|resend|reset|suspend|reactivate|sessions <username> [--workspace slug] [--json]
      Manage sign-in users. "invite <username> --owner" creates an instance
      owner, which the first start of the desk needs; owners hold the
      Instance Owner role and are created here only (create is the same
      command under its old name). Users choose their own passwords through
      one-time challenges. set takes --roles a,b, --disable, --enable,
      --unlock and --display-name.
  athena role list|show|save|delete|assign|revoke|explain [name] [--workspace slug] [--json]
      Manage Roles and their Grants. "save --file role.json" takes a JSON
      Role: system permissions (build, audit, files:read, files:write, rules:read, rules:write, lists:send, ledger:read, ledger:write, ledger:close, stock:read, stock:write, settings:appearance, settings:workspace, settings:security, access:ownership, access:users, access:roles, access:assign, access:recover, access:sessions, access:explore) and Grants of actions
      on a Record Type with a permission level and an optional row condition.
  athena access-log [--event name] [--limit N] [--workspace slug] [--json]
      Print sign-ins, failures, lockouts, denials and access changes.
  athena files list|get|put|mv|rm|history [path] [--workspace slug] [--json]
      List, read, write, rename and delete the files of a workspace (record_types/,
      rules/, packs/, generated/) with the same checks as the desk: paths stay
      inside the folders, files are UTF-8 text up to 1 MiB, Record Type files are
      validated, and every change keeps a version and an Audit Log entry. "list"
      shows which file backs which Record Type, Rule or Report. "put" reads
      --file or standard input; --expected-hash, --new and "rm --yes" guard
      against overwriting. "history" lists versions and "get --revision N" reads one.
  athena notifications list|read|read-all [--user name] [--workspace slug]
      Read an inbox as the operator. Defaults to administrator.
  athena workspace appearance show|set [--workspace slug]
      Choose a preset or custom accent and chart colors.
  athena workspace identity show|set [--workspace slug]
      Show or set the display name and the light and dark logos (--name,
      --logo-light file, --logo-dark file).
  athena ledger company|period|currency|account|determination|setting ... [--workspace slug] [--json]
      Manage the kernel's ledger masters. company save|list, period
      save|list|close|reopen, currency save|list|rate-save|rate-get, account
      type-save|type-list|save|list, determination save|list|resolve, setting
      save|list|save-value|publish|discard|list-values|resolve|preview. Run
      "athena ledger" with no nouns for every flag.
  athena post preview|submit|cancel|status|log <record-type> <id> [--workspace slug] [--json]
      Preview the plans a submit would write, submit or cancel a voucher,
      and show its posting groups and attempts. submit takes --revision N
      and refuses when the plan changed since --preview-hash H.
  athena settle apply|reverse|open-items [--workspace slug] [--json]
      Apply a settlement voucher's lines to open items (realised gains and
      losses post through the posting engine), unwind one in the current
      period, and list a party's open items. Run "athena settle" with no
      subcommand for every flag.
  athena stock balance|ledger|reserve|release|rebuild|check [--workspace slug] [--json]
      Show bin balances and stock movements, take and free holds, rebuild
      balances and compare stock value to the books. Run "athena stock"
      with no verb for every flag.
  athena jobs list|show|retry|occurrences [--workspace slug] [--json]
      List jobs newest first, show one with its payload and result, run dead
      work again as a new job (the dead row stays), and list schedule
      occurrences in period order. list takes --status, --kind, --limit N
      and --page token; occurrences takes --schedule, --scope and --status.
  athena events list|show|outbox|requeue|subscriptions [--workspace slug] [--json]
      List committed events newest first, show one envelope, list outbox
      delivery rows, emit a dead delivery again as a fresh event (the dead
      row stays), and list the declared consumer subscriptions.
  athena sample update --sample event-management [--workspace slug] [--dry-run]
      Bring an existing workspace up to the sample's Record Types without
      touching its records; --dry-run prints the plan and writes nothing.
      Take a database dump first.
  athena secrets save|rotate [--workspace slug] [--json]
      Register a secret reference (never a value) and rotate a key to a
      new active version from a 32-byte file, retiring the old one.
      rotate takes --key, --from and --key-dir (default: the secrets.dir setting).
  athena inbox ingest|list [--workspace slug] [--json]
      Verify a provider webhook's HMAC-SHA256 signature with a secrets key
      (the previous key verifies for 72 hours after a rotation), check its
      merchant, amount and identity, and record it once under one
      Operation_ID; list prints the evidence newest first. ingest takes
      --provider, --event-id, --key, --body-file, --signature or
      --signature-file, and --key-dir (default: the secrets.dir setting).
  athena attachments list|add|get|rm <record-type> <id> [--workspace slug] [--json]
      Keep PNG, JPEG and WebP images with a Record as immutable versions of a
      file name. add takes --file and --name, get takes --out, rm needs --yes.
  athena search <text> [--limit N] [--workspace slug] [--json]
      Full-text search over saved Records.
  athena import <record-type> --file path [--format csv|json] [--dry-run] [--workspace slug] [--json]
      Create Records from CSV or JSON through the one write path; an invalid
      file writes nothing and lists every issue by row and column.
  athena export <record-type> [--format csv|json] [--out path] [--workspace slug]
      Write a Record Type's Records so import reads them back.
  athena lists export <id> --pdf [--out path] [--max-rows N] [--workspace slug]
      Render a saved list to PDF bytes (Workspace name, logo, title,
      filter and time in a repeated header).
  athena rsvp link <invitation-id> [--expires YYYY-MM-DD] [--key-dir dir] [--workspace slug] [--json]
      Print the signed public RSVP path for one invitation, signed with the
      rsvp_links secrets key. The key directory defaults to the secrets.dir setting;
      the secret itself is never printed.
  athena rules list|show|save|rm|versions|simulate|runs [key] [--workspace slug] [--json]
      Manage Starlark Rules (validation, derivation, guard, transform, posting). Rules run
      at document events inside the save, through Go host functions only, under
      step and time limits, with no files, network, clock or floats. "save --file
      rule.star" creates a version; "simulate" is a rolled-back dry run with a diff;
      "runs" prints the Rule Run log. Memory-guarded, proposed (ADR-0016, ADR-0020).
  athena audit verify|anchor [--anchor seq:hash] [--workspace slug] [--json]
      verify checks the Audit Log hash chain from the first row to the last and
      prints the chain head. anchor verifies, then prints only "seq:hash" for a
      daily job to store outside the database. Both exit with an error when the
      chain is broken.
      These commands apply pending migrations first, as the server does.
  athena doctor [--workspace slug] [--addr 127.0.0.1:3000] [--json]
      Check that this machine can run Athena: MariaDB reachable, system
      migrations applied, local disk room, the HTTP address free and the
      UI built into the binary (node is only needed to build it). Exits 0
      when no check fails, 1 when any fails; the last line is a
      machine-readable doctor status= line.
  athena completion zsh|bash|fish
      Print shell completions generated from the command registry.
  athena version
`, defaultAddr, defaultAddr)
}

func parse(flags *flag.FlagSet, args []string) (bool, error) {
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

const newUsage = `usage: athena new [name] [--driver mariadb|postgres] [--logo file] [--sample name]
  Create a workspace in the current home, with its own database.
  It asks for a database admin account (--db-admin-user, default root; the
  password from a hidden prompt or --db-admin-password-stdin, or
  --db-admin-no-password) to create the database and a login limited to it,
  then for the administrator password (--admin-password-stdin or
  --generate-admin-password writes it to a 0600 file under secrets/ and
  prints the path). The admin login is never saved. --use-home-login makes the home's
  own server login create the database instead, as older homes did.
  --host-name sets the local host name (default <slug>.localhost, see
  athena hosts) and --listen-port the port athena run listens on.
  --sample fills the new workspace with a sample company through the kernel's
  own save paths (event-management is the Circle Space test company). It is
  for a new workspace only and is never applied to an existing one.

Examples:
  athena new "Acme Trading"
  athena new "Circle Space" --sample event-management
  printf '%s\n%s\n' "$DBADMIN" "$ADMINPW" | athena new shop --db-admin-password-stdin --admin-password-stdin
  athena new "Old Style" --use-home-login`

func newCommand(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	flags.Usage = func() { io.WriteString(flags.Output(), newUsage+"\n") }
	driverFlag := flags.String("driver", "", "database driver the home must use (default: the home driver)")
	logoFlag := flags.String("logo", "", "light-theme logo file (PNG or SVG, at most 512 KB)")
	sampleFlag := flags.String("sample", "", "sample company to apply to the new workspace (event-management)")
	nameFlag := flags.String("name", "", "workspace name (or give it as an argument)")
	useHomeLogin := flags.Bool("use-home-login", false, "create the database with the home's server login")
	userHost := flags.String("db-user-host", "", "host the workspace login connects from (needed for a remote server)")
	hostName := flags.String("host-name", "", "local host name to open the workspace at (default <slug>.localhost)")
	listenPort := flags.Int("listen-port", 3000, "port athena run listens on")
	adminPasswordStdin := flags.Bool("admin-password-stdin", false, "read the administrator password from one line of standard input")
	generate := flags.Bool("generate-admin-password", false, "generate the administrator password and print it once")
	var admin adminFlags
	admin.register(flags, true)
	// Accept flags after the name as well as before it: the name is every
	// positional, wherever it sits.
	nameArgs := args
	flagArgs := []string{}
	for i, arg := range args {
		if strings.HasPrefix(arg, "-") {
			nameArgs, flagArgs = args[:i], args[i:]
			break
		}
	}
	if ok, err := parse(flags, flagArgs); !ok {
		return err
	}
	homeChoice, err := locateHome(false)
	if err != nil {
		return err
	}
	announceChoice(homeChoice, nil)
	home := homeChoice.Dir
	loaded, err := workspace.LoadHome(home)
	if err != nil {
		return err
	}
	driver := loaded.Database.Driver
	if *driverFlag != "" && *driverFlag != driver {
		return fmt.Errorf("athena new: --driver %q does not match the home driver %q", *driverFlag, driver)
	}
	if driver == workspace.DriverPostgres {
		fmt.Fprintln(out, "warning: the PostgreSQL adapter is implemented but untested; MariaDB is the only tested engine")
	}
	// Read and validate the logo before asking for a name, so a bad path
	// or bad content fails fast instead of after an interactive prompt or
	// a created Workspace.
	var logo *v1.LogoUpload
	if *logoFlag != "" {
		var err error
		if logo, err = readLogo(*logoFlag); err != nil {
			return err
		}
		if _, err := brand.ValidateLogo(logo.GetFilename(), logo.GetContent()); err != nil {
			return err
		}
	}
	// Load the sample before creating anything, so an unknown name fails
	// without leaving a Workspace behind.
	var chosen *sample.Sample
	if *sampleFlag != "" {
		var err error
		if chosen, err = sample.Load(*sampleFlag); err != nil {
			return err
		}
	}
	if *hostName != "" {
		if err := hosts.ValidName(*hostName); err != nil {
			return err
		}
		if hosts.NeedsHostsEntry(*hostName) && !newTerminalIO(out).tty {
			return errors.New("a bare --host-name needs a line in the hosts file, which asks for a typed confirmation: use athena hosts add after creating the workspace")
		}
	}
	if err := validPort(strconv.Itoa(*listenPort)); err != nil {
		return err
	}
	nameWords := append([]string{}, nameArgs...)
	nameWords = append(nameWords, flags.Args()...)
	name := strings.Join(nameWords, " ")
	if name == "" {
		name = *nameFlag
	}
	in := bufio.NewReader(os.Stdin)
	provisioned := !*useHomeLogin && driver == workspace.DriverMariaDB
	var sess *ask.Session
	if provisioned {
		sess = newSession(in, out, admin.passwordStdin || *adminPasswordStdin, false)
		given(sess, flags, map[string]string{"db-admin-user": "dbuser"})
		if *generate && *adminPasswordStdin {
			return errors.New("use --generate-admin-password or --admin-password-stdin, not both")
		}
		var names, keys []string
		if admin.passwordStdin {
			names, keys = append(names, "--db-admin-password-stdin"), append(keys, "dbpw")
		}
		if *adminPasswordStdin {
			names, keys = append(names, "--admin-password-stdin"), append(keys, "adminpw")
		}
		if err := readStdinSecrets(sess, in, names, keys); err != nil {
			return err
		}
	}
	if name == "" {
		if sess != nil && !sess.TTY {
			return errors.New("a workspace name is needed: pass it as an argument or --name")
		}
		if name, err = prompt(in, "Workspace name: "); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var result workspace.CreateResult
	generated := ""
	if provisioned {
		host, port := homeServer(loaded)
		login, err := connectAdmin(ctx, sess, admin, host, port, nil)
		if err != nil {
			return err
		}
		var adminPassword string
		if adminPassword, generated, err = askAdminPassword(sess, *generate); err != nil {
			return err
		}
		result, err = createProvisioned(ctx, home, name, login, version, *userHost, adminPassword)
	} else {
		var serverURL string
		if serverURL, err = workspace.ServerURLFor(driver, home, ""); err != nil {
			return err
		}
		result, err = workspace.Create(ctx, home, name, serverURL, version)
	}
	if err != nil {
		return err
	}
	serverURL, err := workspace.ServerURLFor(driver, home, result.Root)
	if err != nil {
		return err
	}
	if provisioned {
		p := workspace.Workspace{Manifest: result.Manifest, Root: result.Root, Home: home}
		if err := setHostAndPort(newTerminalIO(out), p, *hostName, *listenPort); err != nil {
			return err
		}
	}
	if logo != nil {
		if err := setNewLogo(ctx, logo, result, loaded.Database.Driver, serverURL); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "Created %s in %s\nDatabase: %s\n", result.Manifest.Name, result.Root, result.Manifest.Database.Name)
	if marked, err := workspace.MarkCurrentIfFirst(home, result.Manifest.Slug); err != nil {
		return err
	} else if marked {
		fmt.Fprintf(out, "It is the first workspace here, so it is now the current one (athena use <slug> changes that).\n")
	}
	if chosen != nil {
		// Seeding saves a few hundred records and submits their vouchers; it
		// gets its own time budget, not what is left of the creation minute.
		sampleCtx, stopSample := context.WithTimeout(context.Background(), 15*time.Minute)
		defer stopSample()
		report, err := applySample(sampleCtx, chosen, result, loaded.Database.Driver, serverURL)
		if err != nil {
			return fmt.Errorf("the workspace %s was created, but applying the %s sample failed: %w\nThe workspace is half-filled; remove its database and directory and run athena new again", result.Manifest.Name, chosen.Name, err)
		}
		fmt.Fprintf(out, "Applied the %s sample (Pack %q): %d Record Types, %d accounts, %d periods, %d Rules, %d lists, %d records seeded\n", chosen.Name, chosen.Pack.Name, report.RecordTypes, report.Accounts, report.Periods, report.Rules, report.Lists, report.Total())
	}
	if result.GitInitialized {
		fmt.Fprintln(out, "Git repository initialized on main. Commit and add a remote when ready.")
	} else {
		fmt.Fprintln(out, "Git is not installed; initialize a repository yourself if you want one.")
	}
	if generated != "" {
		path, err := writeGeneratedPassword(home, result.Manifest.Slug, generated)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "The generated administrator password is in %s (mode 0600). Sign in, change it, then delete the file.\n", path)
	}
	fmt.Fprintf(out, "Run it with:\n  cd %s && athena run\n", result.Root)
	if provisioned {
		fmt.Fprintf(out, "Then open %s\n", workspaceURL(workspace.Workspace{Manifest: result.Manifest, Root: result.Root, Home: home}))
	}
	return nil
}

const runUsage = `usage: athena run [--workspace slug] [--addr host:port]
  Run a workspace. The address is --addr, then the server.addr setting
  (ATHENA_ADDR), then 127.0.0.1:3000. Inside a workspace directory the
  workspace is found automatically; from the home pass --workspace.

Examples:
  athena run --workspace acme_trading`

func runCommand(args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(flags.Output(), runUsage) }
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	addr := flags.String("addr", "", "HTTP listen address (default: the server.addr setting, then 127.0.0.1:3000)")
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	p, cfg, err := resolveWorkspace(*slug)
	if err != nil {
		return err
	}
	if *addr == "" {
		*addr = configuredAddr(p)
	}
	// The server reads the secrets directory from the environment, so a
	// secrets.dir set in an env file or YAML is handed over here. It is a
	// path, not a secret.
	if cfg, err := workspace.LoadConfig(workspace.ConfigOptions{Home: p.Home, Workspace: p.Root}); err == nil {
		if v, err := cfg.Get(workspace.KeySecretsDir); err == nil && v.Set {
			os.Setenv(keyDirEnv, v.Value)
		}
	}
	lock, err := workspace.Acquire(workspace.Active{Workspace: p.Manifest.Name + " (" + p.Manifest.Slug + ")", Root: p.Root, Addr: *addr})
	if err != nil {
		return err
	}
	defer lock.Release()
	log.Printf("Running workspace %s from %s", p.Manifest.Name, p.Root)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return server.Serve(ctx, server.Config{
		Addr:      *addr,
		Database:  cfg,
		Workspace: &server.Workspace{ID: p.Manifest.ID, Name: p.Manifest.Name, Slug: p.Manifest.Slug, Root: p.Root},
		Version:   version,
	})
}

// configuredAddr reads server.addr for a Workspace through the layered
// configuration (ATHENA_ADDR, env files, YAML, the clone's .env), and falls
// back to the default when the configuration cannot be read.
func configuredAddr(p workspace.Workspace) string {
	cfg, err := workspace.LoadConfig(workspace.ConfigOptions{Home: p.Home, Workspace: p.Root})
	if err != nil {
		return defaultAddr
	}
	v, err := cfg.Get(workspace.KeyServerAddr)
	if err != nil || !v.Set || v.Value == "" {
		return defaultAddr
	}
	return v.Value
}

// resolveWorkspace finds a workspace and the database endpoint its home driver,
// server login and database name give.
func resolveWorkspace(slug string) (workspace.Workspace, *workspace.DBEndpoint, error) {
	p, err := locateWorkspace(slug)
	if err != nil {
		return workspace.Workspace{}, nil, err
	}
	home, err := workspace.LoadHome(p.Home)
	if err != nil {
		return workspace.Workspace{}, nil, err
	}
	serverURL, err := workspace.ServerURLFor(home.Database.Driver, p.Home, p.Root)
	if err != nil {
		return workspace.Workspace{}, nil, err
	}
	endpoint, err := workspace.ParseEndpoint(home.Database.Driver, serverURL, p.Manifest.Database.Name)
	if err != nil {
		return workspace.Workspace{}, nil, err
	}
	return p, endpoint, nil
}

const serveUsage = `usage: athena serve [--addr 127.0.0.1:3000] [--files-dir dir]
  Deprecated, and removed in two releases: use athena run. Runs against
  ATHENA_DATABASE_URL without a workspace.

Examples:
  athena serve --addr 127.0.0.1:3000`

func serveCommand(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(flags.Output(), serveUsage) }
	addr := flags.String("addr", defaultAddr, "HTTP listen address (loopback by default)")
	filesDir := flags.String("files-dir", os.Getenv("ATHENA_FILES_DIR"), "directory the Files page manages (default $ATHENA_FILES_DIR; created if missing; empty disables Files)")
	if ok, err := parse(flags, args); !ok {
		return err
	}
	fmt.Fprintln(os.Stderr, "warning: athena serve is deprecated and will be removed in two releases; use athena run")
	config := server.Config{Addr: *addr, Version: version}
	if *filesDir != "" {
		abs, err := filepath.Abs(*filesDir)
		if err != nil {
			return fmt.Errorf("resolve --files-dir: %w", err)
		}
		if err := os.MkdirAll(abs, 0o750); err != nil {
			return fmt.Errorf("create --files-dir: %w", err)
		}
		config.FilesRoot = abs
	}
	label := "athena serve (no database)"
	if dsn := os.Getenv("ATHENA_DATABASE_URL"); dsn != "" {
		endpoint, err := workspace.ParseDatabaseURL(dsn)
		if err != nil {
			return fmt.Errorf("parse ATHENA_DATABASE_URL: %w", err)
		}
		config.Database = endpoint
		label = "athena serve (database " + endpoint.DatabaseName() + ")"
	}
	lock, err := workspace.Acquire(workspace.Active{Workspace: label, Addr: *addr})
	if err != nil {
		return err
	}
	defer lock.Release()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return server.Serve(ctx, config)
}

func ping(cfg *mysql.Config) error {
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return err
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return db.PingContext(ctx)
}

func prompt(in *bufio.Reader, label string) (string, error) {
	fmt.Print(label)
	line, err := in.ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("read %s: %w", strings.TrimSuffix(label, ": "), err)
	}
	return strings.TrimSpace(line), nil
}

func promptSecret(label string) (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", errors.New("no terminal for the password prompt; set ATHENA_SERVER_PASSWORD")
	}
	fmt.Print(label)
	secret, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	return string(secret), err
}
