package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"athena-erp/internal/workspace"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/term"
)

const configUsage = `usage: athena config list|get|set|unset|migrate [--workspace slug] [--global]
  list [--sources] [--json]    every setting with its value; secrets show as ********.
                               --sources adds the layer each value came from
  get <key> [--reveal]         one setting; --reveal prints a secret and works
                               only on a terminal. Do not redirect it to a
                               file: the file would hold the secret in plain text
  set <key> [value] [--global] write a setting for the Workspace, or for the home
                               with --global. A secret (database.password) is read
                               from standard input or a prompt, never an argument
  unset <key> [--global]       remove a setting from the Workspace or the home
  migrate [--dry-run]          move a legacy ATHENA_SERVER_URL in the home
                               .env.local to separate settings in .env and the
                               home YAML. Needs a terminal and a typed confirmation
  Settings: server.addr, database.host, database.port, database.user,
  database.password, files.dir, secrets.dir, telemetry.endpoint.
  secrets.dir defaults to <home>/secrets/<slug>, outside the Workspace folder.
  Order, first wins: flag, environment, Workspace .env.local, .env and
  athena.yaml, then the home .env.local, .env and athena-home.yaml.
Examples:
  athena config list --sources
  athena config set database.user app --global
  athena config set database.password --global < password.txt`

// configIO carries the streams config commands use, so tests can drive the
// terminal-only paths.
type configIO struct {
	in  io.Reader
	out io.Writer
	tty bool
}

func configCommand(args []string, out io.Writer) error {
	return configCommandIO(args, configIO{in: os.Stdin, out: out, tty: term.IsTerminal(int(os.Stdin.Fd()))})
}

func configCommandIO(args []string, cio configIO) error {
	out := cio.out
	if isHelp(args) {
		fmt.Fprintln(out, configUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "get", "set", "unset", "migrate":
	default:
		return fmt.Errorf("unknown config command %q; use list, get, set, unset or migrate", sub)
	}
	flags := flag.NewFlagSet("config "+sub, flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug")
	global := flags.Bool("global", false, "write the home setting instead of the Workspace setting")
	sources := flags.Bool("sources", false, "show the layer each value came from (list)")
	asJSON := flags.Bool("json", false, "print JSON (list)")
	reveal := flags.Bool("reveal", false, "print a secret value (get, terminal only)")
	dryRun := flags.Bool("dry-run", false, "print the plan and write nothing (migrate)")
	positional, flagArgs := splitPositional(rest)
	if ok, err := parse(flags, flagArgs); !ok {
		return err
	}
	if flags.NArg() > 0 {
		positional = append(positional, flags.Args()...)
	}
	switch sub {
	case "list":
		if len(positional) > 0 {
			return fmt.Errorf("unexpected argument %q", positional[0])
		}
		return configList(cio, *slug, *sources, *asJSON)
	case "get":
		if len(positional) != 1 {
			return errors.New("config get needs one setting name")
		}
		return configGet(cio, *slug, positional[0], *reveal)
	case "set":
		if len(positional) < 1 || len(positional) > 2 {
			return errors.New("config set needs a setting name and, except for a secret, a value")
		}
		return configSet(cio, *slug, *global, positional)
	case "unset":
		if len(positional) != 1 {
			return errors.New("config unset needs one setting name")
		}
		return configUnset(cio, *slug, *global, positional[0])
	default:
		if len(positional) > 0 {
			return fmt.Errorf("unexpected argument %q", positional[0])
		}
		return configMigrate(cio, *dryRun)
	}
}

// splitPositional takes the leading non-flag words off args so flags may
// follow them, as in the other commands.
func splitPositional(args []string) (positional, flagArgs []string) {
	for i, a := range args {
		if strings.HasPrefix(a, "-") {
			return args[:i], args[i:]
		}
	}
	return args, nil
}

// configTarget is the Workspace (when one is chosen) and home a config
// command reads or writes.
type configTarget struct {
	home workspace.HomeChoice
	ws   *workspace.Workspace
}

func (t configTarget) root() string {
	if t.ws != nil {
		return t.ws.Root
	}
	return ""
}

// findConfigTarget locates the home and, unless wantHomeOnly, the Workspace.
// Without a --workspace flag, a failed Workspace choice falls back to the
// home settings and says so on stderr.
func findConfigTarget(slug string, readOnly, wantHomeOnly, quiet bool) (configTarget, error) {
	home, err := locateHome(readOnly)
	if err != nil {
		return configTarget{}, err
	}
	t := configTarget{home: home}
	if wantHomeOnly {
		if !quiet {
			announceChoice(home, nil)
		}
		return t, nil
	}
	choice, err := chooseWorkspace(home.Dir, slug)
	if err != nil {
		if slug != "" {
			return configTarget{}, err
		}
		if !quiet {
			announceChoice(home, nil)
			fmt.Fprintln(os.Stderr, "athena: no Workspace chosen, so only home settings are shown")
		}
		return t, nil
	}
	cwd, err := filepath.Abs(".")
	if err != nil {
		return configTarget{}, err
	}
	ws, err := workspace.ResolveInHome(home.Dir, cwd, choice.Slug)
	if err != nil {
		return configTarget{}, err
	}
	if !quiet {
		announceChoice(home, &choice)
	}
	t.ws = &ws
	return t, nil
}

func (t configTarget) load(flags map[string]string) (*workspace.Config, error) {
	return workspace.LoadConfig(workspace.ConfigOptions{Home: t.home.Dir, Workspace: t.root(), Flags: flags})
}

type configLine struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Set    bool   `json:"set"`
	Secret bool   `json:"secret"`
	Source string `json:"source"`
	File   string `json:"file,omitempty"`
}

func lineOf(v workspace.Value) configLine {
	return configLine{Key: v.Key, Value: v.Display(), Set: v.Set, Secret: v.Secret, Source: v.Source(), File: v.File}
}

func configList(cio configIO, slug string, sources, asJSON bool) error {
	t, err := findConfigTarget(slug, true, false, false)
	if err != nil {
		return err
	}
	cfg, err := t.load(nil)
	if err != nil {
		return err
	}
	values, err := cfg.List()
	if err != nil {
		return err
	}
	if legacy := cfg.LegacyServerURL(); legacy.Set {
		values = append(values, legacy)
	}
	lines := make([]configLine, len(values))
	for i, v := range values {
		lines[i] = lineOf(v)
	}
	if asJSON {
		return writeJSON(cio.out, lines)
	}
	w := tabwriter.NewWriter(cio.out, 0, 4, 2, ' ', 0)
	for _, l := range lines {
		value := l.Value
		if !l.Set {
			value = "(not set)"
		}
		name := l.Key
		if name == workspace.ServerURLEnv {
			name += " (legacy)"
		}
		if sources {
			fmt.Fprintf(w, "%s\t%s\t%s\n", name, value, l.Source)
		} else {
			fmt.Fprintf(w, "%s\t%s\n", name, value)
		}
	}
	return w.Flush()
}

func configGet(cio configIO, slug, name string, reveal bool) error {
	if _, ok := workspace.LookupKey(name); !ok {
		return workspace.UnknownKeyError(name)
	}
	if reveal && !cio.tty {
		return errors.New("config get --reveal prints a secret and works only on a terminal")
	}
	t, err := findConfigTarget(slug, true, false, false)
	if err != nil {
		return err
	}
	cfg, err := t.load(nil)
	if err != nil {
		return err
	}
	v, err := cfg.Get(name)
	if err != nil {
		return err
	}
	if !v.Set {
		fmt.Fprintln(cio.out, "(not set)")
		return nil
	}
	if v.Secret && reveal {
		fmt.Fprintln(cio.out, v.Value)
		return nil
	}
	fmt.Fprintln(cio.out, v.Display())
	return nil
}

// readSecretValue reads a secret from a terminal prompt or one line of
// standard input. It never echoes the value.
func readSecretValue(cio configIO, label string) (string, error) {
	if cio.tty {
		fmt.Fprint(os.Stderr, label)
		secret, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(secret), err
	}
	line, err := bufio.NewReader(cio.in).ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no value on standard input")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func configSet(cio configIO, slug string, global bool, positional []string) error {
	name := positional[0]
	key, ok := workspace.LookupKey(name)
	if !ok {
		return workspace.UnknownKeyError(name)
	}
	var value string
	if key.Secret {
		if len(positional) > 1 {
			return fmt.Errorf("refusing a secret as an argument, it would show in the process list and shell history; run athena config set %s and give it on standard input or at the prompt", name)
		}
		var err error
		if value, err = readSecretValue(cio, name+": "); err != nil {
			return err
		}
	} else {
		if len(positional) < 2 {
			return fmt.Errorf("config set %s needs a value", name)
		}
		value = positional[1]
	}
	if err := workspace.ValidateValue(name, value); err != nil {
		return err
	}
	t, err := findConfigTarget(slug, false, global, false)
	if err != nil {
		return err
	}
	var target workspace.SetTarget
	switch {
	case global:
		target = workspace.NewSetTarget(t.home.Dir, true)
	case t.ws != nil:
		target = workspace.NewSetTarget(t.ws.Root, false)
	default:
		return errors.New("no Workspace chosen; pass --workspace slug or --global to set it for the home")
	}
	if err := workspace.SetKey(target, name, value); err != nil {
		return err
	}
	where := "Workspace"
	if global {
		where = "home"
	}
	if key.Secret {
		fmt.Fprintf(cio.out, "saved %s for the %s\n", name, where)
	} else {
		fmt.Fprintf(cio.out, "saved %s = %s for the %s\n", name, value, where)
	}
	return nil
}

func configUnset(cio configIO, slug string, global bool, name string) error {
	if _, ok := workspace.LookupKey(name); !ok {
		return workspace.UnknownKeyError(name)
	}
	t, err := findConfigTarget(slug, false, global, false)
	if err != nil {
		return err
	}
	var target workspace.SetTarget
	switch {
	case global:
		target = workspace.NewSetTarget(t.home.Dir, true)
	case t.ws != nil:
		target = workspace.NewSetTarget(t.ws.Root, false)
	default:
		return errors.New("no Workspace chosen; pass --workspace slug or --global to unset it for the home")
	}
	removed, err := workspace.UnsetKey(target, name)
	if err != nil {
		return err
	}
	if !removed {
		fmt.Fprintf(cio.out, "%s is not set there; nothing changed\n", name)
		return nil
	}
	fmt.Fprintf(cio.out, "removed %s\n", name)
	return nil
}

// configMigrate moves a legacy ATHENA_SERVER_URL in the home .env.local to
// separate settings. It never changes .env.local and never prints the password.
func configMigrate(cio configIO, dryRun bool) error {
	t, err := findConfigTarget("", dryRun, true, false)
	if err != nil {
		return err
	}
	local := filepath.Join(t.home.Dir, ".env.local")
	envFile := filepath.Join(t.home.Dir, ".env")
	values, err := workspace.ReadEnvFile(local)
	if err != nil {
		return err
	}
	url := values[workspace.ServerURLEnv]
	if url == "" {
		return fmt.Errorf("%s has no %s; there is nothing to migrate", local, workspace.ServerURLEnv)
	}
	if _, err := os.Stat(envFile); err == nil {
		return fmt.Errorf("%s already exists; config migrate will not overwrite it", envFile)
	}
	loaded, err := workspace.LoadHome(t.home.Dir)
	if err != nil {
		return err
	}
	if loaded.Database.Driver != workspace.DriverMariaDB {
		return errors.New("config migrate supports MariaDB homes only; PostgreSQL keeps ATHENA_SERVER_URL")
	}
	cfg, err := mysql.ParseDSN(url)
	if err != nil || cfg.Net != "tcp" {
		return errors.New("the server login in ATHENA_SERVER_URL is not a tcp MariaDB login, so it cannot be split into settings")
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return errors.New("the server login in ATHENA_SERVER_URL has no host and port")
	}
	if _, err := strconv.Atoi(port); err != nil {
		return errors.New("the server login in ATHENA_SERVER_URL has no numeric port")
	}
	var others []string
	for _, k := range sortedKeys(values) {
		if k != workspace.ServerURLEnv {
			others = append(others, k)
		}
	}
	fmt.Fprintf(cio.out, "Plan for home %s:\n", t.home.Dir)
	fmt.Fprintf(cio.out, "  write %s (mode 0600) with ATHENA_DB_PASSWORD", envFile)
	if len(others) > 0 {
		fmt.Fprintf(cio.out, " and %s", strings.Join(others, ", "))
	}
	fmt.Fprintln(cio.out)
	fmt.Fprintf(cio.out, "  add database host %s, port %s and user %s to %s\n", host, port, cfg.User, filepath.Join(t.home.Dir, workspace.HomeFile))
	fmt.Fprintf(cio.out, "  leave %s as it is; it still wins over .env until you delete it\n", local)
	if dryRun {
		fmt.Fprintln(cio.out, "Dry run: nothing was written.")
		return nil
	}
	if !cio.tty {
		return errors.New("config migrate asks for a typed confirmation and needs a terminal; run it in one, or use --dry-run to see the plan")
	}
	fmt.Fprint(cio.out, "Type migrate to continue: ")
	answer, _ := bufio.NewReader(cio.in).ReadString('\n')
	if strings.TrimSpace(answer) != "migrate" {
		return errors.New("not confirmed; nothing was written")
	}
	return applyConfigMigration(t.home.Dir, values, host, port, cfg)
}

func applyConfigMigration(home string, values map[string]string, host, port string, cfg *mysql.Config) error {
	envFile := filepath.Join(home, ".env")
	if err := workspace.SetKey(workspace.NewSetTarget(home, true), workspace.KeyDatabasePassword, cfg.Passwd); err != nil && cfg.Passwd != "" {
		return err
	}
	for _, k := range sortedKeys(values) {
		if k == workspace.ServerURLEnv {
			continue
		}
		quoted, err := workspace.QuoteEnv(values[k])
		if err != nil {
			return err
		}
		f, err := os.OpenFile(envFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, werr := fmt.Fprintf(f, "%s=%s\n", k, quoted)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return werr
		}
	}
	target := workspace.NewSetTarget(home, true)
	for _, kv := range [][2]string{{workspace.KeyDatabaseHost, host}, {workspace.KeyDatabasePort, port}, {workspace.KeyDatabaseUser, cfg.User}} {
		if err := workspace.SetKey(target, kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// resolveKeyDir returns the directory holding secret key files: the flag,
// else the secrets.dir setting of the chosen Workspace (default
// <home>/secrets/<slug>, with the older <Workspace>/secrets read when only that exists), else $ATHENA_SECRETS_DIR when no Workspace resolves.
// It reads only; the directory is created on the first key write.
func resolveKeyDir(slug, flagDir string) (string, error) {
	if flagDir != "" {
		return flagDir, nil
	}
	if t, err := findConfigTarget(slug, true, false, true); err == nil && t.ws != nil {
		if cfg, err := t.load(nil); err == nil {
			if v, err := cfg.Get(workspace.KeySecretsDir); err == nil && v.Set {
				return v.Value, nil
			}
		}
	}
	return os.Getenv(keyDirEnv), nil
}
