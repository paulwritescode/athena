package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Non-Athena flags the README mentions (tool: flag). Everything else the
// README shows in backticks must exist in the CLI help.
var readmeForeignFlags = map[string]string{
	"--global": "pnpm, in the Bruno CLI install line",
}

// The README and the CLI help agree word-for-word on command names and
// flags: every documented command resolves in the registry, every
// documented flag exists in some help text, and every registered command
// is documented. A new command or flag without a README line fails here,
// as does a renamed one the README still shows.
func TestReadmeAgreesWithHelp(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	var top bytes.Buffer
	printUsageTo(&top)
	helpText := top.String()
	for _, cmd := range allCommands() {
		helpText += "\n" + cmd.usage
	}

	codeSpans(readme, func(span string) {
		if rest, ok := strings.CutPrefix(span, "athena "); ok {
			name := rest
			if i := strings.IndexAny(rest, " \t"); i >= 0 {
				name = rest[:i]
			}
			if lookupCommand(name) == nil {
				t.Errorf("README documents unknown command %q", name)
			}
		}
		for _, flag := range codeFlags.FindAllString(span, -1) {
			if _, foreign := readmeForeignFlags[flag]; foreign {
				continue
			}
			if !strings.Contains(helpText, flag) {
				t.Errorf("README documents unknown flag %q", flag)
			}
		}
	})
	fencedCommands(readme, func(name, line string) {
		if lookupCommand(name) == nil {
			t.Errorf("README shell block documents unknown command %q", name)
		}
		for _, flag := range codeFlags.FindAllString(line, -1) {
			if _, foreign := readmeForeignFlags[flag]; foreign {
				continue
			}
			if !strings.Contains(helpText, flag) {
				t.Errorf("README shell block documents unknown flag %q", flag)
			}
		}
	})

	prose := string(readme)
	for _, cmd := range allCommands() {
		if !strings.Contains(prose, "athena "+cmd.name) {
			t.Errorf("README never mentions command %q", cmd.name)
		}
	}
}

var codeFlags = regexp.MustCompile(`--[a-z][a-z0-9-]*`)

// codeSpans calls fn for every inline code span outside fenced blocks.
func codeSpans(readme []byte, fn func(span string)) {
	text := string(readme)
	for {
		start := strings.Index(text, "```")
		if start < 0 {
			break
		}
		rest := text[start+3:]
		end := strings.Index(rest, "```")
		if end < 0 {
			text = text[:start]
			break
		}
		text = text[:start] + rest[end+3:]
	}
	for {
		start := strings.Index(text, "`")
		if start < 0 {
			return
		}
		rest := text[start+1:]
		end := strings.Index(rest, "`")
		if end < 0 {
			return
		}
		fn(rest[:end])
		text = rest[end+1:]
	}
}

var fencedCommand = regexp.MustCompile(`athena\s+([a-z][a-z0-9-]*)`)

// fencedCommands calls fn for every athena invocation inside fenced shell
// blocks, with the command name and the full line.
func fencedCommands(readme []byte, fn func(name, line string)) {
	text := string(readme)
	for {
		start := strings.Index(text, "```")
		if start < 0 {
			return
		}
		rest := text[start+3:]
		end := strings.Index(rest, "```")
		if end < 0 {
			return
		}
		for _, line := range strings.Split(rest[:end], "\n") {
			if m := fencedCommand.FindStringSubmatch(line); m != nil {
				fn(m[1], line)
			}
		}
		text = rest[end+3:]
	}
}
