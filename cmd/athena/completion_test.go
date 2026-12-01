package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func completionOutput(t *testing.T, shell string) string {
	t.Helper()
	var out bytes.Buffer
	if err := completionCommand([]string{shell}, &out); err != nil {
		t.Fatalf("completion %s: %v", shell, err)
	}
	return out.String()
}

// Every shell completes every registered command by name: the scripts
// derive from the registry, so a new command cannot drift out of them.
func TestCompletionCoversEveryCommand(t *testing.T) {
	for _, shell := range []string{"zsh", "bash", "fish"} {
		out := completionOutput(t, shell)
		for _, cmd := range allCommands() {
			if !strings.Contains(out, cmd.name) {
				t.Fatalf("%s completions miss %q", shell, cmd.name)
			}
		}
		if !strings.Contains(out, "do not edit") {
			t.Fatalf("%s completions miss the generated marker", shell)
		}
	}
}

func TestCompletionRejectsBadShell(t *testing.T) {
	for _, args := range [][]string{nil, {}, {"powershell"}} {
		if err := completionCommand(args, &bytes.Buffer{}); err == nil {
			t.Fatalf("completion %v succeeded", args)
		}
	}
}

func TestCompletionHelp(t *testing.T) {
	var out bytes.Buffer
	if err := completionCommand([]string{"help"}, &out); err != nil || !strings.Contains(out.String(), "usage: athena completion") {
		t.Fatalf("completion help = %q, %v", out.String(), err)
	}
}

// The generated scripts must parse in their own shells. A missing shell
// skips its case; the name-coverage test above still guards content.
func TestCompletionScriptsParse(t *testing.T) {
	cases := []struct {
		shell string
		bin   string
		args  []string
	}{
		{"bash", "bash", []string{"-n"}},
		{"zsh", "zsh", []string{"-n"}},
		{"fish", "fish", []string{"--no-execute"}},
	}
	for _, c := range cases {
		t.Run(c.shell, func(t *testing.T) {
			if _, err := exec.LookPath(c.bin); err != nil {
				t.Skipf("%s is not installed", c.bin)
			}
			path := filepath.Join(t.TempDir(), "athena."+c.shell)
			if err := os.WriteFile(path, []byte(completionOutput(t, c.shell)), 0o600); err != nil {
				t.Fatal(err)
			}
			args := append(append([]string{}, c.args...), path)
			if out, err := exec.Command(c.bin, args...).CombinedOutput(); err != nil {
				t.Fatalf("%s %s: %v\n%s", c.bin, strings.Join(args, " "), err, out)
			}
		})
	}
}

// The redesign's commands complete in every shell.
func TestCompletionCoversTheRepositoryRootCommands(t *testing.T) {
	for _, shell := range []string{"zsh", "bash", "fish"} {
		out := completionOutput(t, shell)
		for _, name := range []string{"use", "list", "status", "stop", "config", "backup", "restore", "drop", "db", "build"} {
			if !strings.Contains(out, name) {
				t.Fatalf("%s completions miss %q", shell, name)
			}
		}
	}
}
