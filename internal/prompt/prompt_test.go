package prompt

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"
)

func session(input string, tty bool) (*Session, *bytes.Buffer) {
	out := &bytes.Buffer{}
	return &Session{
		In: bufio.NewReader(strings.NewReader(input)), Out: out, TTY: tty,
		Given:  map[string]string{},
		Getenv: func(k string) string { return map[string]string{"ATHENA_NAME": "from env", "ATHENA_SECRET": "leak"}[k] },
		ReadSecret: func(string) (string, error) {
			return "hidden-value-1", nil
		},
	}, out
}

func TestAskOrder(t *testing.T) {
	q := Question{Key: "name", Flag: "--name", Env: "ATHENA_NAME", Prompt: "Name", Default: "dflt"}
	s, _ := session("typed\n", true)
	s.Given["name"] = "flag"
	if v, _ := s.Ask(q); v != "flag" {
		t.Fatalf("flag first, got %q", v)
	}
	delete(s.Given, "name")
	if v, _ := s.Ask(q); v != "from env" {
		t.Fatalf("env second, got %q", v)
	}
	q.Env = ""
	s.Yes = true
	if v, _ := s.Ask(q); v != "dflt" {
		t.Fatalf("--yes default, got %q", v)
	}
	s.Yes = false
	if v, _ := s.Ask(q); v != "typed" {
		t.Fatalf("prompt, got %q", v)
	}
}

func TestAskNoTerminalNamesFlag(t *testing.T) {
	s, _ := session("", false)
	_, err := s.Ask(Question{Key: "name", Flag: "--name", Prompt: "Workspace name"})
	if err == nil || !strings.Contains(err.Error(), "--name") {
		t.Fatalf("want an error naming --name, got %v", err)
	}
}

func TestSecretIgnoresEnvAndYes(t *testing.T) {
	q := Question{Key: "pw", Flag: "--x-stdin", Env: "ATHENA_SECRET", Prompt: "Password", Secret: true, Default: "nope"}
	s, _ := session("", false)
	s.Yes = true
	if _, err := s.Ask(q); err == nil {
		t.Fatal("a secret must not come from env or --yes")
	}
	s, out := session("", true)
	v, err := s.Ask(q)
	if err != nil || v != "hidden-value-1" {
		t.Fatalf("hidden prompt: %q %v", v, err)
	}
	if strings.Contains(out.String(), "hidden-value-1") {
		t.Fatal("secret echoed")
	}
}

func TestValidateAsksAgain(t *testing.T) {
	s, _ := session("bad\ngood\n", true)
	v, err := s.Ask(Question{Key: "k", Prompt: "K", Validate: func(v string) error {
		if v != "good" {
			return errors.New("not good")
		}
		return nil
	}})
	if err != nil || v != "good" {
		t.Fatalf("%q %v", v, err)
	}
}

func TestAskNewMismatch(t *testing.T) {
	s, _ := session("", true)
	calls := 0
	s.ReadSecret = func(string) (string, error) {
		calls++
		return map[bool]string{true: "a", false: "b"}[calls%2 == 1], nil
	}
	if _, err := s.AskNew(Question{Key: "pw", Prompt: "P", Secret: true}); err == nil {
		t.Fatal("mismatch must fail")
	}
}

func TestConfirm(t *testing.T) {
	s, _ := session("yes\n", true)
	if ok, _ := s.Confirm("Run?", false); !ok {
		t.Fatal("yes")
	}
	s, _ = session("", false)
	if ok, _ := s.Confirm("Run?", true); ok {
		t.Fatal("no terminal and no --yes must not confirm")
	}
}

func TestReadSecretLines(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("one\r\ntwo\n"))
	got, err := ReadSecretLines(r, "a", "b")
	if err != nil || got[0] != "one" || got[1] != "two" {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := ReadSecretLines(bufio.NewReader(strings.NewReader("only\n")), "a", "b"); err == nil || !strings.Contains(err.Error(), "b") {
		t.Fatalf("want error naming b, got %v", err)
	}
}
