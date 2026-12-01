// Package hosts edits the marked Athena block of a hosts file. The functions
// work on the file's text, so tests never touch /etc/hosts.
package hosts

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// labelRule is one DNS label: lowercase, starts with a letter.
var labelRule = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// Loopback is the address every Athena host name maps to.
const Loopback = "127.0.0.1"

// LocalhostSuffix names resolve to loopback with no hosts entry.
const LocalhostSuffix = ".localhost"

// Label turns a Workspace slug into a host label. Underscores are not valid
// in host names, so they become dashes.
func Label(slug string) (string, error) {
	label := strings.ReplaceAll(slug, "_", "-")
	if !labelRule.MatchString(label) {
		return "", fmt.Errorf("%q cannot be a host name: use a lowercase letter first, then letters, digits and dashes (63 characters at most)", label)
	}
	return label, nil
}

// ValidName accepts a bare label (honeygyde), which needs a hosts entry, or a
// label ending in .localhost, which does not. Dotted names are refused so no
// real domain is shadowed, and so are .local names, which mDNS owns.
func ValidName(name string) error {
	label := strings.TrimSuffix(name, LocalhostSuffix)
	if !labelRule.MatchString(label) {
		return fmt.Errorf("%q is not a valid host name: use one lowercase label such as honeygyde or honeygyde.localhost", name)
	}
	return nil
}

// NeedsHostsEntry reports whether name must be in the hosts file to resolve.
func NeedsHostsEntry(name string) bool {
	return !strings.HasSuffix(name, LocalhostSuffix)
}

func begin(slug string) string { return "# BEGIN athena " + slug }
func end(slug string) string   { return "# END athena " + slug }

// block finds the marked block of slug. It returns the line range
// [from, to] inclusive, or ok false when there is none. An unclosed block is
// an error, so a half-edited file is never extended.
func block(lines []string, slug string) (from, to int, ok bool, err error) {
	from = -1
	for i, l := range lines {
		switch strings.TrimSpace(l) {
		case begin(slug):
			if from >= 0 {
				return 0, 0, false, fmt.Errorf("the hosts file has two %q markers", begin(slug))
			}
			from = i
		case end(slug):
			if from < 0 {
				return 0, 0, false, fmt.Errorf("the hosts file has %q before its BEGIN marker", end(slug))
			}
			return from, i, true, nil
		}
	}
	if from >= 0 {
		return 0, 0, false, fmt.Errorf("the hosts file has %q with no END marker", begin(slug))
	}
	return 0, 0, false, nil
}

func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}

func join(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// namesOnLine returns the host names a hosts line maps (after the address).
func namesOnLine(line string) []string {
	if i := strings.Index(line, "#"); i >= 0 {
		line = line[:i]
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return nil
	}
	return fields[1:]
}

// List returns the name mapped by the block of slug, or "" when there is no
// block.
func List(content, slug string) (string, error) {
	lines := splitLines(content)
	from, to, ok, err := block(lines, slug)
	if err != nil || !ok {
		return "", err
	}
	for _, l := range lines[from+1 : to] {
		if n := namesOnLine(l); len(n) > 0 {
			return n[0], nil
		}
	}
	return "", nil
}

// Blocks lists the slugs that have a block in content.
func Blocks(content string) []string {
	var slugs []string
	for _, l := range splitLines(content) {
		if s, ok := strings.CutPrefix(strings.TrimSpace(l), "# BEGIN athena "); ok {
			slugs = append(slugs, s)
		}
	}
	return slugs
}

// Add returns content with the block of slug mapping name to loopback. It is
// idempotent: the same name again returns content unchanged, and a different
// name replaces the old block. A name mapped anywhere outside the block of
// slug is refused.
func Add(content, slug, name string) (string, error) {
	if err := ValidName(name); err != nil {
		return "", err
	}
	if !NeedsHostsEntry(name) {
		return "", fmt.Errorf("%s resolves to this machine on its own and needs no hosts entry", name)
	}
	lines := splitLines(content)
	from, to, ok, err := block(lines, slug)
	if err != nil {
		return "", err
	}
	for i, l := range lines {
		if ok && i >= from && i <= to {
			continue
		}
		for _, n := range namesOnLine(l) {
			if strings.EqualFold(n, name) {
				return "", fmt.Errorf("%s is already mapped in the hosts file outside the Athena block; choose another name", name)
			}
		}
	}
	entry := []string{begin(slug), Loopback + " " + name, end(slug)}
	if ok {
		lines = append(lines[:from:from], append(entry, lines[to+1:]...)...)
	} else {
		lines = append(lines, entry...)
	}
	return join(lines), nil
}

// Remove returns content without the block of slug. No block returns content
// unchanged.
func Remove(content, slug string) (string, error) {
	lines := splitLines(content)
	from, to, ok, err := block(lines, slug)
	if err != nil || !ok {
		return content, err
	}
	return join(append(lines[:from:from], lines[to+1:]...)), nil
}

// Backup copies the hosts file text into dir as hosts-<time>, mode 0600, and
// returns the path. The caller makes the copy before any write.
func Backup(dir, content string, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "hosts-"+now.UTC().Format("20060102T150405Z"))
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
