package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

// Every command's help carries a usage line plus an example block, read
// from the registry so a new command without examples fails here. version
// and help are meta commands with no usage of their own and stay out.
func TestEveryCommandHelpHasUsageAndExamples(t *testing.T) {
	for _, cmd := range allCommands() {
		if cmd.name == "version" || cmd.name == "help" {
			if cmd.usage != "" {
				t.Errorf("%s should not carry usage text", cmd.name)
			}
			continue
		}
		if !strings.HasPrefix(cmd.usage, "usage: athena "+cmd.name) {
			t.Errorf("%s usage %q names no usage line", cmd.name, firstLine(cmd.usage))
		}
		if !strings.Contains(cmd.usage, "\nExamples:\n") {
			t.Errorf("%s usage has no Examples block", cmd.name)
		}
		if !strings.Contains(cmd.usage, "\n  athena "+cmd.name+" ") && !strings.Contains(cmd.usage, "\n  athena "+cmd.name+"\n") {
			t.Errorf("%s usage shows no example invocation", cmd.name)
		}
	}
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// The runtime --help path prints the registry text each command claims.
// init, run, serve and new print through the flag package to standard
// error, exactly as before; every other command writes its out writer.
func TestCommandHelpPathsPrintRegistryUsage(t *testing.T) {
	for _, cmd := range allCommands() {
		if cmd.name == "version" || cmd.name == "help" {
			continue
		}
		t.Run(cmd.name, func(t *testing.T) {
			var out string
			var err error
			if cmd.name == "init" || cmd.name == "run" || cmd.name == "serve" || cmd.name == "new" {
				out, err = captureStderr(t, func() error { return lookupCommand(cmd.name).run([]string{"--help"}, io.Discard) })
			} else {
				var buf bytes.Buffer
				err = lookupCommand(cmd.name).run([]string{"--help"}, &buf)
				out = buf.String()
			}
			if err != nil {
				t.Fatalf("%s --help: %v", cmd.name, err)
			}
			if !strings.Contains(out, cmd.usage) {
				t.Fatalf("%s --help %q does not print its registry usage", cmd.name, firstLine(out))
			}
		})
	}
}

func captureStderr(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	fnErr := fn()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stderr = old
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), fnErr
}
