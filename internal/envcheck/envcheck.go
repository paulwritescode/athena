// Package envcheck finds out whether a MariaDB server is available on this
// machine and says how to install one. It runs commands only with a fixed
// argument list and no shell, and it runs only Homebrew, only after the
// caller has the user's typed yes. Commands that need sudo are printed, never
// run.
package envcheck

import (
	"context"
	"fmt"
	"io"
	"net"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Runner runs a program. Tests replace it with a stub.
type Runner interface {
	// Output runs name with args and returns its standard output.
	Output(ctx context.Context, name string, args ...string) (string, error)
	// Stream runs name with args and copies its output to out.
	Stream(ctx context.Context, out io.Writer, name string, args ...string) error
}

// ExecRunner runs real programs.
type ExecRunner struct{}

// Output implements Runner.
func (ExecRunner) Output(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return string(out), err
}

// Stream implements Runner.
func (ExecRunner) Stream(ctx context.Context, out io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = out, out
	return cmd.Run()
}

// Env is everything Detect looks at, so a test can stand in for a machine.
type Env struct {
	GOOS string
	Run  Runner
	// Dial reports whether a TCP connection to addr succeeds.
	Dial func(ctx context.Context, addr string) bool
	// Glob lists files that match a pattern.
	Glob func(pattern string) ([]string, error)
	// LookPath finds a program on PATH.
	LookPath func(name string) (string, error)
}

// System returns the Env of this machine.
func System(goos string) Env {
	return Env{
		GOOS: goos,
		Run:  ExecRunner{},
		Dial: func(ctx context.Context, addr string) bool {
			d := net.Dialer{Timeout: 2 * time.Second}
			c, err := d.DialContext(ctx, "tcp", addr)
			if err != nil {
				return false
			}
			_ = c.Close()
			return true
		},
		Glob:     filepath.Glob,
		LookPath: exec.LookPath,
	}
}

// socketPatterns are the places a local MariaDB server puts its socket.
var socketPatterns = []string{
	"/tmp/mysql.sock",
	"/opt/homebrew/var/mysql/*.sock",
	"/run/mysqld/mysqld.sock",
	"/var/run/mysqld/mysqld.sock",
}

// Detection is what Detect found.
type Detection struct {
	// Listening is true when the server host and port accept connections.
	Listening bool
	// Sockets lists local server sockets that exist.
	Sockets []string
	// Installed is true when a package manager says MariaDB is installed.
	Installed bool
	// HaveBrew is true when Homebrew is on PATH.
	HaveBrew bool
}

// Detect looks for a server at host and port, then for sockets, then asks the
// package manager. It never changes anything.
func Detect(ctx context.Context, e Env, host string, port int) Detection {
	var d Detection
	d.Listening = e.Dial(ctx, net.JoinHostPort(host, strconv.Itoa(port)))
	for _, pattern := range socketPatterns {
		if matches, err := e.Glob(pattern); err == nil {
			d.Sockets = append(d.Sockets, matches...)
		}
	}
	switch e.GOOS {
	case "darwin":
		if _, err := e.LookPath("brew"); err == nil {
			d.HaveBrew = true
			if out, err := e.Run.Output(ctx, "brew", "list", "--versions", "mariadb"); err == nil && strings.TrimSpace(out) != "" {
				d.Installed = true
			}
		}
	case "linux":
		if out, err := e.Run.Output(ctx, "systemctl", "is-active", "mariadb"); err == nil && strings.TrimSpace(out) == "active" {
			d.Installed = true
		} else if out, err := e.Run.Output(ctx, "systemctl", "is-active", "mysql"); err == nil && strings.TrimSpace(out) == "active" {
			d.Installed = true
		}
	}
	return d
}

// Instructions is how to get a server running on an operating system.
type Instructions struct {
	// Commands are the lines to type, in order.
	Commands []string
	// Note is extra advice, empty when there is none.
	Note string
	// Runnable is true when Athena may run Commands itself after a typed yes:
	// Homebrew on macOS, which needs no sudo.
	Runnable bool
}

// InstallInstructions returns the commands for goos. distro is the value of
// ID in /etc/os-release on Linux and may be empty.
func InstallInstructions(goos, distro string, haveBrew bool) Instructions {
	switch goos {
	case "darwin":
		in := Instructions{Commands: []string{"brew install mariadb", "brew services start mariadb"}, Runnable: haveBrew}
		if !haveBrew {
			in.Note = "Homebrew is not installed. Get it from https://brew.sh, then run these."
		}
		return in
	case "linux":
		switch distro {
		case "fedora", "rhel", "centos", "rocky", "almalinux":
			return Instructions{Commands: []string{"sudo dnf install mariadb-server", "sudo systemctl enable --now mariadb"}}
		default:
			return Instructions{Commands: []string{"sudo apt install mariadb-server", "sudo systemctl enable --now mariadb"}, Note: "On other distributions, install the mariadb-server package with your package manager."}
		}
	default:
		return Instructions{Note: "Native Windows is not supported. Use WSL2 and follow the Linux steps inside it."}
	}
}

// RunInstructions runs the Commands of a Runnable Instructions one by one
// with fixed arguments, copying their output to out. It refuses anything
// that is not Runnable, and any command that is not brew.
func RunInstructions(ctx context.Context, e Env, in Instructions, out io.Writer) error {
	if !in.Runnable {
		return fmt.Errorf("these commands are not run by Athena; run them yourself")
	}
	for _, line := range in.Commands {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "brew" {
			return fmt.Errorf("refusing to run %q", line)
		}
		fmt.Fprintf(out, "$ %s\n", line)
		if err := e.Run.Stream(ctx, out, fields[0], fields[1:]...); err != nil {
			return fmt.Errorf("%s failed: %w", line, err)
		}
	}
	return nil
}

// WaitListening polls until host and port accept connections or the wait ends.
func WaitListening(ctx context.Context, e Env, host string, port int, wait time.Duration) bool {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	deadline := time.Now().Add(wait)
	for {
		if e.Dial(ctx, addr) {
			return true
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
}
