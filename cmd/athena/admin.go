package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strconv"

	ask "athena-erp/internal/prompt"
	"athena-erp/internal/workspace"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/term"
)

// readSecretFn reads one hidden line from the terminal. Tests replace it.
var readSecretFn = func(label string) (string, error) {
	fmt.Fprint(os.Stderr, label)
	secret, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return string(secret), err
}

// adminLogin is a database login that may create databases and logins. It is
// used for one command and never written to disk (the optional saved login
// of athena init is the one exception, and it is opt-in).
type adminLogin struct {
	// DSN is a server URL without a database, with the password inside. It
	// is passed to the driver only and never printed.
	DSN      string
	User     string
	Password string
}

// adminFlags are the flags that choose the administrator login.
type adminFlags struct {
	user          string
	passwordStdin bool
	noPassword    bool
}

func (a *adminFlags) register(flags *flag.FlagSet, withStdin bool) {
	flags.StringVar(&a.user, "db-admin-user", "", "database account that may create databases and logins (default root)")
	flags.BoolVar(&a.noPassword, "db-admin-no-password", false, "the database admin account has no password")
	if withStdin {
		flags.BoolVar(&a.passwordStdin, "db-admin-password-stdin", false, "read the database admin password from one line of standard input")
	}
}

// newSession builds the prompt session for a command. Standard input that
// carried secrets, or is not a terminal, never gets questions.
func newSession(in *bufio.Reader, out io.Writer, stdinSecrets, yes bool) *ask.Session {
	return &ask.Session{
		In: in, Out: out,
		TTY:        !stdinSecrets && terminalDetect(os.Stdin),
		Yes:        yes,
		Given:      map[string]string{},
		Getenv:     os.Getenv,
		ReadSecret: readSecretFn,
	}
}

// given copies the flags that were set on the command line into the session,
// mapping flag names to question keys.
func given(sess *ask.Session, flags *flag.FlagSet, keys map[string]string) {
	flags.Visit(func(f *flag.Flag) {
		if key, ok := keys[f.Name]; ok {
			sess.Given[key] = f.Value.String()
		}
	})
}

func adminUserQuestion() ask.Question {
	return ask.Question{Key: "dbuser", Flag: "--db-admin-user", Env: "ATHENA_DB_ADMIN_USER", Prompt: "Database admin account", Default: "root"}
}

func adminPasswordQuestion() ask.Question {
	return ask.Question{Key: "dbpw", Flag: "--db-admin-password-stdin", Prompt: "Database admin password (Enter if it has none)", Secret: true}
}

// readStdinSecrets reads one line for each wanted secret, in the fixed order
// of names, and stores them in the session under keys.
func readStdinSecrets(sess *ask.Session, in *bufio.Reader, names, keys []string) error {
	if len(names) == 0 {
		return nil
	}
	lines, err := ask.ReadSecretLines(in, names...)
	if err != nil {
		return err
	}
	for i, line := range lines {
		sess.Given[keys[i]] = line
	}
	return nil
}

// connectAdmin asks for the administrator login and proves it works. An
// account with no password is also tried over the local sockets, which is how
// a fresh Homebrew install lets root in.
func connectAdmin(ctx context.Context, sess *ask.Session, f adminFlags, host string, port int, sockets []string) (adminLogin, error) {
	user, err := sess.Ask(adminUserQuestion())
	if err != nil {
		return adminLogin{}, err
	}
	password := ""
	if !f.noPassword {
		if password, err = sess.Ask(adminPasswordQuestion()); err != nil {
			return adminLogin{}, err
		}
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	candidates := []*mysql.Config{adminConfig(user, password, "tcp", addr)}
	if password == "" {
		for _, socket := range sockets {
			candidates = append(candidates, adminConfig(user, "", "unix", socket))
		}
	}
	var first error
	for _, cfg := range candidates {
		err := ping(cfg)
		if err == nil {
			return adminLogin{DSN: cfg.FormatDSN(), User: user, Password: password}, nil
		}
		if first == nil {
			first = err
		}
	}
	msg := fmt.Sprintf("cannot sign in to the database server at %s as %s: %v", addr, user, first)
	if runtime.GOOS == "linux" && user == "root" && password == "" {
		msg += "\nOn Linux, MariaDB root often signs in by operating system account only (unix_socket), which an unprivileged athena cannot use. Give another account with --db-admin-user, or create one with sudo mariadb"
	}
	return adminLogin{}, errors.New(msg)
}

func adminConfig(user, password, network, addr string) *mysql.Config {
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.Net, cfg.Addr = user, password, network, addr
	return cfg
}

// savedAdmin returns the provisioning login a bench saved with
// athena init --save-admin-login, when both halves are present.
func savedAdmin(home string, host string, port int) (adminLogin, bool) {
	cfg, err := workspace.LoadConfig(workspace.ConfigOptions{Home: home})
	if err != nil {
		return adminLogin{}, false
	}
	user, err := cfg.Get(workspace.KeyProvisionUser)
	if err != nil || !user.Set || user.Value == "" {
		return adminLogin{}, false
	}
	password, err := cfg.Get(workspace.KeyProvisionPass)
	if err != nil || !password.Set || password.Value == "" {
		return adminLogin{}, false
	}
	login := adminConfig(user.Value, password.Value, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	return adminLogin{DSN: login.FormatDSN(), User: user.Value, Password: password.Value}, true
}

// homeServer returns the server host and port a home names.
func homeServer(h workspace.Home) (string, int) {
	host, port := h.Database.Host, h.Database.Port
	if host == "" {
		host = workspace.DefaultHost
	}
	if port == 0 {
		port = 3306
	}
	return host, port
}
