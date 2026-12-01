package main

import (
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

	"athena-erp/internal/hosts"
	"athena-erp/internal/workspace"
)

const hostsUsage = `usage: athena hosts add|remove|list [slug] [--name host]
  Give a Workspace a local host name to open it by. The default is
  <slug>.localhost (underscores become dashes): browsers send it to this
  machine on their own, so athena only records it as server.host. A bare
  name such as honeygyde needs a line in the hosts file; athena writes a
  block marked "# BEGIN athena <slug>" and "# END athena <slug>" there after
  you type the name to confirm, keeps a copy of the file in <home>/backups,
  and uses sudo (which asks for its own password) when the file is not
  writable. No DNS setting is changed. remove deletes the block and
  server.host; list shows the name of one Workspace or of all of them. The
  server still listens on 127.0.0.1 only.
  On Windows athena prints the steps to do by hand.

Examples:
  athena hosts add honeygyde
  athena hosts add honeygyde --name honeygyde
  athena hosts list
  athena hosts remove honeygyde`

// hostsFilePath and sudoTee are variables so tests never touch the real
// hosts file or run sudo.
var (
	hostsFilePath = defaultHostsFile()
	sudoTee       = runSudoTee
)

func defaultHostsFile() string {
	if runtime.GOOS == "windows" {
		return `C:\Windows\System32\drivers\etc\hosts`
	}
	return "/etc/hosts"
}

func hostsCommand(args []string, out io.Writer) error {
	return hostsCommandIO(args, newTerminalIO(out))
}

func hostsCommandIO(args []string, tio terminalIO) error {
	if len(args) == 0 || isHelpArg(args) {
		fmt.Fprintln(tio.out, hostsUsage)
		return nil
	}
	action, args := args[0], args[1:]
	flags := flag.NewFlagSet("hosts", flag.ContinueOnError)
	flags.Usage = func() { io.WriteString(flags.Output(), hostsUsage+"\n") }
	nameFlag := flags.String("name", "", "host name (default <slug>.localhost)")
	var slug string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		slug, args = args[0], args[1:]
	}
	if ok, err := parse(flags, args); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	switch action {
	case "add", "remove":
		if slug == "" {
			return fmt.Errorf("athena hosts %s takes one workspace slug; see athena list", action)
		}
		p, err := locateWorkspace(slug)
		if err != nil {
			return err
		}
		if action == "add" {
			err = addHostName(tio, p, *nameFlag)
		} else {
			err = removeHostName(tio, p)
		}
		if err == nil {
			fmt.Fprintf(tio.out, "%s opens at %s\n", p.Manifest.Slug, workspaceURL(p))
		}
		return err
	case "list":
		return listHostNames(tio.out, slug)
	}
	return fmt.Errorf("unknown hosts action %q: use add, remove or list", action)
}

// addHostName records the host name of a Workspace as server.host and, for a
// bare name, writes its block to the hosts file after a typed confirmation.
func addHostName(tio terminalIO, p workspace.Workspace, name string) error {
	if name == "" {
		label, err := hosts.Label(p.Manifest.Slug)
		if err != nil {
			return err
		}
		name = label + hosts.LocalhostSuffix
	}
	if err := hosts.ValidName(name); err != nil {
		return err
	}
	if hosts.NeedsHostsEntry(name) {
		if err := writeHostsBlock(tio, p, name); err != nil {
			return err
		}
	}
	target := workspace.NewSetTarget(p.Root, false)
	if err := workspace.SetKey(target, workspace.KeyServerHost, name); err != nil {
		return err
	}
	return nil
}

// removeHostName drops the hosts block (after a typed confirmation) and
// unsets server.host.
func removeHostName(tio terminalIO, p workspace.Workspace) error {
	if err := removeHostsBlock(tio, p); err != nil {
		return err
	}
	if _, err := workspace.UnsetKey(workspace.NewSetTarget(p.Root, false), workspace.KeyServerHost); err != nil {
		return err
	}
	return nil
}

func listHostNames(out io.Writer, slug string) error {
	home, err := locateHome(true)
	if err != nil {
		return err
	}
	slugs := []string{slug}
	if slug == "" {
		if slugs, err = workspace.ListWorkspaces(home.Dir); err != nil {
			return err
		}
	}
	content, _ := readHostsFile()
	cwd, _ := filepath.Abs(".")
	for _, s := range slugs {
		p, err := workspace.ResolveInHome(home.Dir, cwd, s)
		if err != nil {
			return err
		}
		mapped, _ := hosts.List(content, s)
		name := configuredHost(p)
		note := "built in"
		switch {
		case name == "":
			name, note = "(none)", "opens at 127.0.0.1"
		case hosts.NeedsHostsEntry(name) && mapped == name:
			note = "in the hosts file"
		case hosts.NeedsHostsEntry(name):
			note = "NOT in the hosts file: run athena hosts add " + s + " --name " + name
		}
		fmt.Fprintf(out, "%-20s %-30s %s\n", s, name, note)
	}
	return nil
}

// configuredHost is server.host of a Workspace, or "" when none is set.
func configuredHost(p workspace.Workspace) string {
	cfg, err := workspace.LoadConfig(workspace.ConfigOptions{Home: p.Home, Workspace: p.Root})
	if err != nil {
		return ""
	}
	v, err := cfg.Get(workspace.KeyServerHost)
	if err != nil || !v.Set {
		return ""
	}
	return v.Value
}

// workspaceURL is where a Workspace opens: its host name when it has one,
// else the loopback address, with the port of server.addr.
func workspaceURL(p workspace.Workspace) string {
	host := configuredHost(p)
	_, port, err := splitAddr(configuredAddr(p))
	if err != nil {
		port = "3000"
	}
	if host == "" {
		host = workspace.DefaultHost
	}
	return "http://" + host + ":" + port
}

func splitAddr(addr string) (host, port string, err error) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return "", "", errors.New("no port")
	}
	return addr[:i], addr[i+1:], nil
}

func readHostsFile() (string, error) {
	data, err := os.ReadFile(hostsFilePath)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

func writeHostsBlock(tio terminalIO, p workspace.Workspace, name string) error {
	content, err := readHostsFile()
	if err != nil {
		return err
	}
	updated, err := hosts.Add(content, p.Manifest.Slug, name)
	if err != nil {
		return err
	}
	if updated == content {
		return nil
	}
	return commitHosts(tio, p, content, updated, name, fmt.Sprintf("This adds one line to %s: 127.0.0.1 %s\n", hostsFilePath, name))
}

func removeHostsBlock(tio terminalIO, p workspace.Workspace) error {
	content, err := readHostsFile()
	if err != nil {
		return err
	}
	updated, err := hosts.Remove(content, p.Manifest.Slug)
	if err != nil {
		return err
	}
	if updated == content {
		return nil
	}
	return commitHosts(tio, p, content, updated, "remove", fmt.Sprintf("This removes the Athena block of %s from %s.\n", p.Manifest.Slug, hostsFilePath))
}

// commitHosts backs the hosts file up, asks for the typed word and writes the
// new text. Without a terminal it writes nothing.
func commitHosts(tio terminalIO, p workspace.Workspace, old, updated, word, what string) error {
	if runtime.GOOS == "windows" {
		fmt.Fprintf(tio.out, "Edit %s as Administrator by hand. The block to keep is:\n%s", hostsFilePath, hostsBlockText(updated, p.Manifest.Slug))
		return nil
	}
	if !tio.tty {
		return fmt.Errorf("changing the hosts file asks for a typed confirmation and needs a terminal")
	}
	fmt.Fprint(tio.out, what)
	if !tio.confirmTyped(word) {
		return errors.New("not confirmed; the hosts file was not changed")
	}
	backup, err := hosts.Backup(filepath.Join(p.Home, "backups"), old, time.Now())
	if err != nil {
		return fmt.Errorf("cannot keep a copy of the hosts file, so it was not changed: %w", err)
	}
	fmt.Fprintf(tio.out, "Copy of the hosts file: %s\n", backup)
	if err := writeFileKeepMode(hostsFilePath, updated); err != nil {
		if !errors.Is(err, os.ErrPermission) {
			return err
		}
		fmt.Fprintf(tio.out, "%s is not writable by you; running sudo tee (sudo asks for its own password).\n", hostsFilePath)
		return sudoTee(hostsFilePath, updated)
	}
	return nil
}

// hostsBlockText returns the Athena block of slug from content, for the
// manual steps.
func hostsBlockText(content, slug string) string {
	var b strings.Builder
	in := false
	for _, l := range strings.Split(content, "\n") {
		t := strings.TrimSpace(l)
		if t == "# BEGIN athena "+slug {
			in = true
		}
		if in {
			b.WriteString(l + "\n")
		}
		if t == "# END athena "+slug {
			break
		}
	}
	return b.String()
}

// writeFileKeepMode rewrites an existing file in place (not by rename, which
// would replace a symlink such as macOS /etc/hosts and its mode).
func writeFileKeepMode(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// runSudoTee writes content to path through sudo with fixed argv and no
// shell. The content goes on stdin; sudo asks for its password on the
// terminal itself.
func runSudoTee(path, content string) error {
	cmd := exec.Command("sudo", "tee", path)
	cmd.Stdin = strings.NewReader(content)
	cmd.Stdout = io.Discard
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sudo tee %s failed: %w", path, err)
	}
	return nil
}

// setHostAndPort records the host name and listen port of a new Workspace.
// The default name is <slug>.localhost, which needs no hosts entry. The server
// keeps listening on 127.0.0.1.
func setHostAndPort(tio terminalIO, p workspace.Workspace, name string, port int) error {
	if port != 3000 {
		addr := net.JoinHostPort(workspace.DefaultHost, strconv.Itoa(port))
		if err := workspace.SetKey(workspace.NewSetTarget(p.Root, false), workspace.KeyServerAddr, addr); err != nil {
			return err
		}
	}
	return addHostName(tio, p, name)
}
