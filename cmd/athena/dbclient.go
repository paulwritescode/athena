package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"athena-erp/internal/workspace"
)

// The MariaDB client tools get the server login through a temporary option
// file (--defaults-extra-file) in a private directory, never through argv or
// the environment, so the password cannot show in a process list.

// findTool returns the first of names found on PATH, or an error with an
// install hint.
func findTool(hint string, names ...string) (string, error) {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s was not found on PATH; %s", strings.Join(names, " or "), hint)
}

// requireMariaDB refuses endpoints the client tools cannot serve.
func requireMariaDB(endpoint *workspace.DBEndpoint) error {
	if endpoint == nil || endpoint.Driver != workspace.DriverMariaDB || endpoint.MySQL == nil {
		return errors.New("this command works with MariaDB only")
	}
	return nil
}

// optionValue quotes a value for a MariaDB option file.
func optionValue(v string) (string, error) {
	if strings.ContainsAny(v, "\r\n\x00") {
		return "", errors.New("the database login holds a character an option file cannot carry")
	}
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	return `"` + v + `"`, nil
}

// writeDefaultsFile writes the [client] login for endpoint into a new 0700
// directory as a 0600 file. The returned cleanup removes the directory.
func writeDefaultsFile(endpoint *workspace.DBEndpoint) (path string, cleanup func(), err error) {
	if err := requireMariaDB(endpoint); err != nil {
		return "", nil, err
	}
	cfg := endpoint.MySQL
	var b strings.Builder
	b.WriteString("[client]\n")
	add := func(key, value string) error {
		if value == "" {
			return nil
		}
		q, err := optionValue(value)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s=%s\n", key, q)
		return nil
	}
	if err := add("user", cfg.User); err != nil {
		return "", nil, err
	}
	if err := add("password", cfg.Passwd); err != nil {
		return "", nil, err
	}
	if cfg.Net == "unix" {
		if err := add("socket", cfg.Addr); err != nil {
			return "", nil, err
		}
	} else {
		host, port := cfg.Addr, ""
		if i := strings.LastIndex(cfg.Addr, ":"); i >= 0 {
			host, port = cfg.Addr[:i], cfg.Addr[i+1:]
		}
		if err := add("host", host); err != nil {
			return "", nil, err
		}
		if port != "" {
			fmt.Fprintf(&b, "port=%s\n", port)
		}
		// A TCP login must not fall back to the socket on "localhost".
		b.WriteString("protocol=tcp\n")
	}
	dir, err := os.MkdirTemp("", "athena-client-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	if err := os.Chmod(dir, 0o700); err != nil {
		cleanup()
		return "", nil, err
	}
	path = filepath.Join(dir, "client.cnf")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

// secretEnvMarkers name environment variables the child never inherits.
var secretEnvMarkers = []string{"PASSWORD", "SECRET", "TOKEN", "KEY", "_URL", "MYSQL_PWD"}

// childEnv drops variables that could carry a credential from environ.
func childEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(name)
		secret := false
		for _, m := range secretEnvMarkers {
			if strings.Contains(upper, m) {
				secret = true
				break
			}
		}
		if !secret {
			out = append(out, kv)
		}
	}
	return out
}

// clientCommand builds a client tool command whose first argument is the
// option file. The caller sets stdio and runs it, then calls cleanup.
func clientCommand(ctx context.Context, tool string, endpoint *workspace.DBEndpoint, args ...string) (*exec.Cmd, func(), error) {
	file, cleanup, err := writeDefaultsFile(endpoint)
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, tool, append([]string{"--defaults-extra-file=" + file}, args...)...)
	cmd.Env = childEnv(os.Environ())
	return cmd, cleanup, nil
}
