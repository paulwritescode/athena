package envcheck

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

type stub struct {
	outputs map[string]string
	ran     []string
}

func (s *stub) Output(_ context.Context, name string, args ...string) (string, error) {
	key := name + " " + strings.Join(args, " ")
	if v, ok := s.outputs[key]; ok {
		return v, nil
	}
	return "", errors.New("not found")
}

func (s *stub) Stream(_ context.Context, out io.Writer, name string, args ...string) error {
	s.ran = append(s.ran, name+" "+strings.Join(args, " "))
	return nil
}

func env(goos string, s *stub, listening bool, brew bool) Env {
	return Env{
		GOOS: goos, Run: s,
		Dial: func(context.Context, string) bool { return listening },
		Glob: func(p string) ([]string, error) {
			if p == "/tmp/mysql.sock" {
				return []string{p}, nil
			}
			return nil, nil
		},
		LookPath: func(string) (string, error) {
			if brew {
				return "/opt/homebrew/bin/brew", nil
			}
			return "", errors.New("none")
		},
	}
}

func TestDetectDarwin(t *testing.T) {
	s := &stub{outputs: map[string]string{"brew list --versions mariadb": "mariadb 11.4\n"}}
	d := Detect(context.Background(), env("darwin", s, true, true), "127.0.0.1", 3306)
	if !d.Listening || !d.Installed || !d.HaveBrew || len(d.Sockets) != 1 {
		t.Fatalf("%+v", d)
	}
}

func TestDetectLinuxNothing(t *testing.T) {
	d := Detect(context.Background(), env("linux", &stub{}, false, false), "127.0.0.1", 3306)
	if d.Listening || d.Installed {
		t.Fatalf("%+v", d)
	}
}

func TestInstructions(t *testing.T) {
	if in := InstallInstructions("darwin", "", true); !in.Runnable || in.Commands[0] != "brew install mariadb" {
		t.Fatalf("%+v", in)
	}
	if in := InstallInstructions("darwin", "", false); in.Runnable {
		t.Fatal("no brew, nothing to run")
	}
	if in := InstallInstructions("linux", "ubuntu", true); in.Runnable || !strings.HasPrefix(in.Commands[0], "sudo apt") {
		t.Fatalf("%+v", in)
	}
	if in := InstallInstructions("linux", "fedora", false); !strings.HasPrefix(in.Commands[0], "sudo dnf") {
		t.Fatalf("%+v", in)
	}
	if in := InstallInstructions("windows", "", false); len(in.Commands) != 0 || !strings.Contains(in.Note, "WSL2") {
		t.Fatalf("%+v", in)
	}
}

func TestRunInstructionsOnlyBrew(t *testing.T) {
	s := &stub{}
	e := env("darwin", s, false, true)
	var out bytes.Buffer
	if err := RunInstructions(context.Background(), e, InstallInstructions("darwin", "", true), &out); err != nil {
		t.Fatal(err)
	}
	if len(s.ran) != 2 || s.ran[1] != "brew services start mariadb" {
		t.Fatalf("%v", s.ran)
	}
	if err := RunInstructions(context.Background(), e, Instructions{Runnable: true, Commands: []string{"sudo rm -rf /"}}, &out); err == nil {
		t.Fatal("must refuse a non-brew command")
	}
	if err := RunInstructions(context.Background(), e, InstallInstructions("linux", "ubuntu", false), &out); err == nil {
		t.Fatal("must refuse sudo commands")
	}
}
