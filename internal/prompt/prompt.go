// Package prompt resolves the answers of an interactive command. Each
// question takes its value from a flag, then an environment variable (never
// for a secret), then the default when --yes is set, then a prompt on a
// terminal. Without a terminal it fails with an error that names the flag.
// A secret is read hidden from a terminal, or arrives already read from
// standard input; it has no environment variable and no flag value.
package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Question is one thing the command needs to know.
type Question struct {
	// Key names the answer in Session.Given.
	Key string
	// Flag is the flag that sets it, for example "--name". It is named in the
	// error when there is no way to ask.
	Flag string
	// Env is an optional environment variable. It is ignored for a secret.
	Env string
	// Prompt is the text shown on a terminal.
	Prompt string
	// Default is used with --yes and offered on a terminal. Empty means there
	// is no default.
	Default string
	// Secret reads hidden input and never echoes or offers a default.
	Secret bool
	// Validate checks the answer; its error is shown and, on a terminal, the
	// question is asked again.
	Validate func(string) error
}

// Session holds where answers come from and where questions go.
type Session struct {
	In  *bufio.Reader
	Out io.Writer
	// TTY is true when questions may be asked. It is false when standard
	// input carried secrets or is not a terminal.
	TTY bool
	// Yes takes every default without asking.
	Yes bool
	// Given holds answers from flags, and secrets read from standard input.
	Given map[string]string
	// Getenv reads the environment; nil means no variables are set.
	Getenv func(string) string
	// ReadSecret reads one hidden line from the terminal.
	ReadSecret func(label string) (string, error)
}

// maxAttempts bounds how often one question is asked again.
const maxAttempts = 3

// Ask returns the answer to q.
func (s *Session) Ask(q Question) (string, error) {
	if v := s.Given[q.Key]; v != "" {
		return v, s.check(q, v)
	}
	if !q.Secret && q.Env != "" && s.Getenv != nil {
		if v := s.Getenv(q.Env); v != "" {
			return v, s.check(q, v)
		}
	}
	if s.Yes && !q.Secret {
		if q.Default == "" {
			return "", s.missing(q)
		}
		return q.Default, s.check(q, q.Default)
	}
	if !s.TTY {
		return "", s.missing(q)
	}
	var last error
	for i := 0; i < maxAttempts; i++ {
		var v string
		var err error
		if q.Secret {
			v, err = s.ReadSecret(q.Prompt + ": ")
		} else {
			v, err = s.line(q)
		}
		if err != nil {
			return "", err
		}
		if v == "" && !q.Secret {
			v = q.Default
		}
		if last = s.check(q, v); last == nil {
			return v, nil
		}
		fmt.Fprintf(s.Out, "  %v\n", last)
	}
	return "", last
}

// AskNew asks for a new secret twice and returns it when both entries match.
func (s *Session) AskNew(q Question) (string, error) {
	if s.Given[q.Key] != "" || !s.TTY {
		return s.Ask(q)
	}
	for i := 0; i < maxAttempts; i++ {
		first, err := s.Ask(q)
		if err != nil {
			return "", err
		}
		again, err := s.ReadSecret("Type it again: ")
		if err != nil {
			return "", err
		}
		if first == again {
			return first, nil
		}
		fmt.Fprintln(s.Out, "  The two entries differ. Try again.")
	}
	return "", errors.New("the two entries never matched")
}

// Confirm asks a yes or no question and returns the default without a
// terminal or with --yes only when yes is set; otherwise it returns false.
// The answer must be typed in full: "yes" or "no".
func (s *Session) Confirm(label string, def bool) (bool, error) {
	if s.Yes || !s.TTY {
		return def && s.Yes, nil
	}
	hint := "yes/no, default no"
	if def {
		hint = "yes/no, default yes"
	}
	for i := 0; i < maxAttempts; i++ {
		fmt.Fprintf(s.Out, "%s (%s): ", label, hint)
		line, err := s.In.ReadString('\n')
		if err != nil && line == "" {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "":
			return def, nil
		case "yes", "y":
			return true, nil
		case "no", "n":
			return false, nil
		}
	}
	return false, nil
}

func (s *Session) line(q Question) (string, error) {
	if q.Default != "" {
		fmt.Fprintf(s.Out, "%s [%s]: ", q.Prompt, q.Default)
	} else {
		fmt.Fprintf(s.Out, "%s: ", q.Prompt)
	}
	line, err := s.In.ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("read %s: %w", strings.ToLower(q.Prompt), err)
	}
	return strings.TrimSpace(line), nil
}

func (s *Session) check(q Question, v string) error {
	if q.Validate == nil {
		return nil
	}
	return q.Validate(v)
}

func (s *Session) missing(q Question) error {
	what := strings.ToLower(q.Prompt)
	if q.Flag == "" {
		return fmt.Errorf("%s is needed and there is no terminal to ask", what)
	}
	return fmt.Errorf("%s is needed: pass %s (there is no terminal to ask)", what, q.Flag)
}

// ReadSecretLines reads n lines from r, one per secret, in order. A line
// that is missing is an error naming which one. Trailing CR and LF are cut.
func ReadSecretLines(r *bufio.Reader, names ...string) ([]string, error) {
	out := make([]string, 0, len(names))
	for _, name := range names {
		line, err := r.ReadString('\n')
		if err != nil && line == "" {
			return nil, fmt.Errorf("%s: no line on standard input", name)
		}
		out = append(out, strings.TrimRight(line, "\r\n"))
	}
	return out, nil
}
