package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"athena-erp/internal/auth"
	"athena-erp/internal/envcheck"
	"athena-erp/internal/hosts"
	ask "athena-erp/internal/prompt"
	"athena-erp/internal/sample"
	"athena-erp/internal/server"
	"athena-erp/internal/workspace"

	"github.com/go-sql-driver/mysql"
)

const initUsage = `usage: athena init [directory] [--name name] [--sample name] [--yes]
  Set up a bench (a folder for your Workspaces) and its first Workspace in
  one go: it checks for a MariaDB server, creates the Workspace database and
  a login limited to it, creates the administrator, and prints how to run it.
  Questions are asked on a terminal; every answer also has a flag. Secrets
  are never flags or environment variables: pass them on standard input, in
  this order: --db-admin-password-stdin, then --admin-password-stdin.
  --yes takes the default of every question that has one. A database admin
  account with no password needs --db-admin-no-password.
  --host-name sets the local host name (default <slug>.localhost, which
  needs no setup; a bare name edits the hosts file, see athena hosts) and
  --listen-port the port.
  --generate-admin-password prints a generated administrator password once.
  --save-admin-login keeps the database admin login in the bench so that
  athena new does not ask again (default no; it stays on this machine).
  The older form with --user or --password-stdin saves one shared server
  login in a home, as before.
Examples:
  athena init
  athena init ~/benches/shop --name "Honeygyde" --sample event-management
  printf '%s\n%s\n' "$DBADMIN" "$ADMINPW" | athena init --name honeygyde --dir ./honeygyde-bench --db-admin-password-stdin --admin-password-stdin --yes
  athena init --user app --password-stdin < password.txt`

// wizard carries the machine it runs on, so tests can stand in for one.
type wizard struct {
	out      io.Writer
	in       *bufio.Reader
	env      envcheck.Env
	userHome string
	cwd      string
}

type initOptions struct {
	dir, name, sample, dbHost, userHost, hostName string
	dbPort, listenPort                            int
	admin                                         adminFlags
	adminPasswordStdin, generate                  bool
	open, yes, saveLogin                          bool
}

func initCommand(args []string) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.Usage = func() { io.WriteString(flags.Output(), initUsage+"\n") }
	var o initOptions
	flags.StringVar(&o.name, "name", "", "name of the first Workspace")
	flags.StringVar(&o.dir, "dir", "", "bench folder (default the current folder when empty, else ./<slug>-bench)")
	flags.StringVar(&o.dbHost, "db-host", "127.0.0.1", "database server host")
	flags.IntVar(&o.dbPort, "db-port", 3306, "database server port")
	flags.StringVar(&o.userHost, "db-user-host", "", "host the Workspace login connects from (needed for a remote server)")
	flags.StringVar(&o.sample, "sample", "", "sample company to fill the Workspace with (event-management, or none)")
	flags.StringVar(&o.hostName, "host-name", "", "local host name to open the Workspace at (default <slug>.localhost, or a bare name that needs the hosts file)")
	flags.IntVar(&o.listenPort, "listen-port", 3000, "port athena run listens on")
	flags.BoolVar(&o.adminPasswordStdin, "admin-password-stdin", false, "read the administrator password from one line of standard input")
	flags.BoolVar(&o.generate, "generate-admin-password", false, "generate the administrator password and print it once")
	flags.BoolVar(&o.open, "open", false, "open the browser at the end")
	flags.BoolVar(&o.yes, "yes", false, "take the default of every question that has one")
	flags.BoolVar(&o.saveLogin, "save-admin-login", false, "keep the database admin login in the bench for athena new")
	o.admin.register(flags, true)
	// The older flags: --host and --port stay the server host and port.
	host := flags.String("host", "127.0.0.1", "legacy: MariaDB host")
	port := flags.Int("port", 3306, "legacy: MariaDB port")
	user := flags.String("user", "", "legacy: MariaDB user that can create databases")
	passwordStdin := flags.Bool("password-stdin", false, "legacy: read the MariaDB password from one line of standard input")
	positional := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		positional, args = args[0], args[1:]
	}
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if positional == "" && flags.NArg() > 0 {
		positional = flags.Arg(0)
	} else if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if *user != "" || *passwordStdin {
		return legacyInit(positional, *host, *port, *user, *passwordStdin)
	}
	if positional != "" {
		if o.dir != "" {
			return errors.New("give the folder once, as an argument or --dir")
		}
		o.dir = positional
	}
	userHome, _ := os.UserHomeDir()
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	w := wizard{out: os.Stdout, in: bufio.NewReader(os.Stdin), env: envcheck.System(runtime.GOOS), userHome: userHome, cwd: cwd}
	sess := newSession(w.in, w.out, o.admin.passwordStdin || o.adminPasswordStdin, o.yes)
	given(sess, flags, map[string]string{
		"name": "name", "dir": "dir", "sample": "sample", "listen-port": "port", "host-name": "hostname",
	})
	return w.run(context.Background(), sess, o)
}

func (w wizard) run(ctx context.Context, sess *ask.Session, o initOptions) error {
	if o.generate && o.adminPasswordStdin {
		return errors.New("use --generate-admin-password or --admin-password-stdin, not both")
	}
	var names, keys []string
	if o.admin.passwordStdin {
		names, keys = append(names, "--db-admin-password-stdin"), append(keys, "dbpw")
	}
	if o.adminPasswordStdin {
		names, keys = append(names, "--admin-password-stdin"), append(keys, "adminpw")
	}
	if err := readStdinSecrets(sess, w.in, names, keys); err != nil {
		return err
	}
	name, err := sess.Ask(ask.Question{Key: "name", Flag: "--name", Env: "ATHENA_INIT_NAME", Prompt: "Workspace name"})
	if err != nil {
		return err
	}
	slug := workspace.Slugify(name)
	if err := workspace.ValidateSlug(slug); err != nil {
		return fmt.Errorf("%w (from name %q)", err, name)
	}

	dir, err := sess.Ask(ask.Question{Key: "dir", Flag: "--dir", Env: "ATHENA_INIT_DIR", Prompt: "Bench folder", Default: w.defaultDir(slug)})
	if err != nil {
		return err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return err
	}
	if err := refuseUserHome(dir, w.userHome); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, workspace.HomeFile)); err == nil {
		return w.existingBench(sess, dir, name)
	}

	host, port := o.dbHost, o.dbPort
	var det envcheck.Detection
	if isLoopback(host) {
		if det, err = w.ensureServer(ctx, sess, host, port); err != nil {
			return err
		}
	}
	admin, err := connectAdmin(ctx, sess, o.admin, host, port, det.Sockets)
	if err != nil {
		return err
	}

	chosen, err := w.chooseSample(sess)
	if err != nil {
		return err
	}
	adminPassword, generated, err := askAdminPassword(sess, o.generate)
	if err != nil {
		return err
	}
	listen, err := sess.Ask(ask.Question{Key: "port", Flag: "--listen-port", Prompt: "Port to run on", Default: strconv.Itoa(o.listenPort), Validate: validPort})
	if err != nil {
		return err
	}
	label, err := hosts.Label(slug)
	if err != nil {
		return err
	}
	hostName, err := sess.Ask(ask.Question{Key: "hostname", Flag: "--host-name", Env: "ATHENA_INIT_HOST_NAME", Prompt: "Host name to open it at (a bare name such as " + label + " edits the hosts file)", Default: label + hosts.LocalhostSuffix, Validate: hosts.ValidName})
	if err != nil {
		return err
	}
	if hosts.NeedsHostsEntry(hostName) && !sess.TTY {
		return fmt.Errorf("the host name %s needs a line in the hosts file, which asks for a typed confirmation and a terminal; use %s.localhost now and run athena hosts add later", hostName, label)
	}
	save := o.saveLogin
	if !save && sess.TTY && !sess.Yes {
		fmt.Fprintln(w.out, "Saving the admin login lets athena new add Workspaces without asking again. It is kept in this bench's .env (mode 0600) on this machine.")
		if save, err = sess.Confirm("Save the database admin login?", false); err != nil {
			return err
		}
	}

	if err := workspace.InitBench(workspace.InitOptions{Dir: dir, Host: host, Port: port}); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	result, err := createProvisioned(ctx, dir, name, admin, version, o.userHost, adminPassword)
	if err != nil {
		fmt.Fprintf(w.out, "The bench folder %s was created, but the Workspace was not. Fix the problem, then run:\n  athena --home %s new %q\n", dir, dir, name)
		return err
	}
	if _, err := workspace.MarkCurrentIfFirst(dir, result.Manifest.Slug); err != nil {
		return err
	}
	listenNumber, _ := strconv.Atoi(listen)
	created := workspace.Workspace{Manifest: result.Manifest, Root: result.Root, Home: dir}
	if err := setHostAndPort(terminalIO{in: w.in, out: w.out, tty: sess.TTY}, created, hostName, listenNumber); err != nil {
		fmt.Fprintf(w.out, "The Workspace was created, but its host name was not set. Run:\n  athena --home %s hosts add %s --name %s\n", dir, result.Manifest.Slug, hostName)
		return err
	}
	if save {
		if err := saveAdminLogin(dir, admin); err != nil {
			return err
		}
		fmt.Fprintln(w.out, "Saved the database admin login in the bench .env. Remove it with athena config unset provision.password.")
	}
	if chosen != nil {
		if err := w.applySampleTo(chosen, dir, result); err != nil {
			return err
		}
	}
	w.endScreen(dir, result, workspaceURL(created), generated)
	if o.open {
		openBrowser(workspaceURL(created))
	}
	return nil
}

// defaultDir is the current folder when it is empty, else ./<slug>-bench.
func (w wizard) defaultDir(slug string) string {
	if entries, err := os.ReadDir(w.cwd); err == nil && len(entries) == 0 {
		return w.cwd
	}
	return filepath.Join(w.cwd, slug+"-bench")
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validPort(v string) error {
	if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 65535 {
		return errors.New("a port is a number from 1 to 65535")
	}
	return nil
}

// refuseUserHome keeps the wizard away from the user-level home (~/athena):
// a bench may not be that folder, inside it, or a folder that contains it.
func refuseUserHome(dir, userHome string) error {
	if userHome == "" {
		return nil
	}
	protected := filepath.Join(userHome, "athena")
	within := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	dir, protected = resolveExisting(dir), resolveExisting(protected)
	if within(dir, protected) || within(protected, dir) {
		return fmt.Errorf("%s is, is inside, or contains %s, the user-level home; choose another folder", dir, protected)
	}
	return nil
}

// resolveExisting follows symlinks in the part of path that exists.
func resolveExisting(path string) string {
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(real, rest)
		}
		if filepath.Dir(p) == p {
			return path
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

// existingBench handles init in a folder that already is a bench.
func (w wizard) existingBench(sess *ask.Session, dir, name string) error {
	refusal := fmt.Errorf("%s is already a bench; run athena new to add a Workspace", dir)
	if !sess.TTY || sess.Yes {
		return refusal
	}
	ok, err := sess.Confirm(dir+" is already a bench. Add the Workspace "+name+" to it now?", false)
	if err != nil || !ok {
		return refusal
	}
	globalHome = dir
	return newCommand([]string{"--name", name}, w.out)
}

// ensureServer makes sure a database server answers on the host. When none
// does it says how to install one, and runs the Homebrew commands only after a
// typed yes.
func (w wizard) ensureServer(ctx context.Context, sess *ask.Session, host string, port int) (envcheck.Detection, error) {
	det := envcheck.Detect(ctx, w.env, host, port)
	if det.Listening {
		return det, nil
	}
	fmt.Fprintf(w.out, "No database server answers at %s:%d.\n", host, port)
	if det.Installed {
		fmt.Fprintln(w.out, "MariaDB looks installed but is not running. Start it, then run athena init again.")
	}
	ins := envcheck.InstallInstructions(w.env.GOOS, osReleaseID(), det.HaveBrew)
	if len(ins.Commands) > 0 {
		fmt.Fprintln(w.out, "To install and start MariaDB, run:")
		for _, c := range ins.Commands {
			fmt.Fprintf(w.out, "  %s\n", c)
		}
	}
	if ins.Note != "" {
		fmt.Fprintln(w.out, ins.Note)
	}
	if ins.Runnable {
		ok, err := sess.Confirm("Run these commands now?", false)
		if err != nil {
			return det, err
		}
		if ok {
			if err := envcheck.RunInstructions(ctx, w.env, ins, w.out); err != nil {
				return det, err
			}
			if envcheck.WaitListening(ctx, w.env, host, port, 30*time.Second) {
				return envcheck.Detect(ctx, w.env, host, port), nil
			}
		}
	}
	return det, fmt.Errorf("no database server at %s:%d; start MariaDB and run athena init again", host, port)
}

// osReleaseID returns ID from /etc/os-release, or "" when unreadable.
func osReleaseID() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "ID="); ok {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

func (w wizard) chooseSample(sess *ask.Session) (*sample.Sample, error) {
	answer, err := sess.Ask(ask.Question{Key: "sample", Flag: "--sample", Env: "ATHENA_INIT_SAMPLE", Prompt: "Sample company (event-management or none)", Default: "none",
		Validate: func(v string) error {
			if v == "none" {
				return nil
			}
			_, err := sample.Load(v)
			return err
		}})
	if err != nil || answer == "none" {
		return nil, err
	}
	return sample.Load(answer)
}

// askAdminPassword returns the administrator password: generated (and
// returned a second time so it can be shown once), from standard input, or
// typed twice at a hidden prompt.
func askAdminPassword(sess *ask.Session, generate bool) (password, generated string, err error) {
	if generate {
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return "", "", err
		}
		generated = base64.RawURLEncoding.EncodeToString(raw)
		sess.Given["adminpw"] = generated
	}
	password, err = sess.AskNew(ask.Question{Key: "adminpw", Flag: "--admin-password-stdin or --generate-admin-password", Prompt: "Password for the administrator account (12 characters or more)", Secret: true,
		Validate: func(v string) error { return auth.CheckPassword(auth.RootUsername, v) }})
	return password, generated, err
}

// createProvisioned creates the database, the Workspace login and the
// administrator. The administrator exists before the folder moves into place,
// so a failure leaves no half-made Workspace.
func createProvisioned(ctx context.Context, home, name string, admin adminLogin, coreVersion, userHost, adminPassword string) (workspace.CreateResult, error) {
	return workspace.CreateProvisioned(ctx, home, name, admin.DSN, coreVersion, workspace.ProvisionOptions{
		UserHost: userHost,
		BeforeMove: func(ctx context.Context, serverURL string, m workspace.Manifest) error {
			endpoint, err := workspace.ParseEndpoint(workspace.DriverMariaDB, serverURL, m.Database.Name)
			if err != nil {
				return err
			}
			return server.SetupWorkspace(ctx, endpoint, server.Workspace{ID: m.ID, Name: m.Name, Slug: m.Slug}, adminPassword)
		},
	})
}

func (w wizard) applySampleTo(chosen *sample.Sample, dir string, result workspace.CreateResult) error {
	serverURL, err := workspace.ServerURLFor(workspace.DriverMariaDB, dir, result.Root)
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
	defer stop()
	report, err := applySample(ctx, chosen, result, workspace.DriverMariaDB, serverURL)
	if err != nil {
		return fmt.Errorf("the Workspace %s was created, but applying the %s sample failed: %w", result.Manifest.Name, chosen.Name, err)
	}
	fmt.Fprintf(w.out, "Applied the %s sample: %d records seeded\n", chosen.Name, report.Total())
	return nil
}

// saveAdminLogin keeps the admin login in the bench: the user in
// athena-home.yaml and the password in the bench .env (0600).
func saveAdminLogin(dir string, admin adminLogin) error {
	if err := workspace.SetKey(workspace.NewSetTarget(dir, true), workspace.KeyProvisionUser, admin.User); err != nil {
		return err
	}
	if admin.Password == "" {
		return nil
	}
	return workspace.SetKey(workspace.NewSetTarget(dir, true), workspace.KeyProvisionPass, admin.Password)
}

func (w wizard) endScreen(dir string, result workspace.CreateResult, url, generated string) {
	cd := dir
	if rel, err := filepath.Rel(w.cwd, dir); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
		cd = rel
	}
	fmt.Fprintf(w.out, "\n%s is ready.\n\n  cd %s\n  athena run\n\nThen open %s and sign in as %s.\n", result.Manifest.Name, shellQuote(cd), url, auth.RootUsername)
	if generated != "" {
		fmt.Fprintf(w.out, "\nAdministrator password (shown once, not saved): %s\n", generated)
	}
	fmt.Fprintf(w.out, "\nThe Workspace database login is in %s (mode 0600).\nSecret keys will be kept in %s, outside the Workspace.\n",
		filepath.Join(result.Root, ".env"), filepath.Join(dir, "secrets", result.Manifest.Slug))
}

func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-~") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// openBrowser asks the desktop to open url. A failure is not an error: the
// address is already printed.
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		return
	}
	_ = cmd.Start()
}

// legacyInit saves one shared server login in a home, as athena init did
// before the wizard. It applies when --user or --password-stdin is given.
func legacyInit(dir, host string, port int, user string, passwordStdin bool) error {
	fmt.Fprintln(os.Stderr, "athena: saving a shared server login; plain athena init now sets up a bench step by step")
	if dir == "" {
		dir = "workspaces"
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	in := bufio.NewReader(os.Stdin)
	if user == "" {
		if user, err = prompt(in, "MariaDB user: "); err != nil {
			return err
		}
	}
	var password string
	switch {
	case passwordStdin:
		line, err := in.ReadString('\n')
		if err != nil && line == "" {
			return errors.New("--password-stdin: no password on standard input")
		}
		password = strings.TrimRight(line, "\r\n")
	default:
		var ok bool
		if password, ok = os.LookupEnv("ATHENA_SERVER_PASSWORD"); !ok {
			if password, err = promptSecret("MariaDB password: "); err != nil {
				return err
			}
		}
	}
	cfg := mysql.NewConfig()
	cfg.User = user
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(host, strconv.Itoa(port))
	if err := ping(cfg); err != nil {
		return fmt.Errorf("cannot connect to MariaDB at %s as %s: %w", cfg.Addr, cfg.User, err)
	}
	if err := workspace.InitHome(workspace.InitOptions{Dir: dir, Host: host, Port: port, User: user, Password: password}); err != nil {
		return err
	}
	next := "athena new \"Workspace name\" --use-home-login"
	if cwd, err := os.Getwd(); err != nil || dir != filepath.Join(cwd, "workspaces") {
		next = "cd " + dir + " && " + next
	}
	fmt.Printf("Home ready at %s\nCreate a workspace with:\n  %s\n", dir, next)
	return nil
}
