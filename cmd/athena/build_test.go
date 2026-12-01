package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeClone(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "go.mod"), "module athena-erp\n\ngo 1.22\n")
	writeTestFile(t, filepath.Join(root, "Makefile"), "build:\n")
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestBuildRunsTheRightCommandInsideAClone(t *testing.T) {
	for arg, want := range map[string]string{"": "make build", "web": "make web-build", "binary": "go build -o bin/athena ./cmd/athena"} {
		root := fakeClone(t)
		isolateHome(t)
		rec := filepath.Join(t.TempDir(), "rec")
		t.Setenv("ATHENA_FAKE_RECORD", rec)
		for _, tool := range []string{"make", "go"} {
			fakeTool(t, tool, `echo "$(basename "$0") $* in $(pwd)" >> "$ATHENA_FAKE_RECORD"`+"\n")
		}
		t.Chdir(filepath.Join(root, "bin"))
		var args []string
		if arg != "" {
			args = []string{arg}
		}
		if err := buildCommand(args, &bytes.Buffer{}); err != nil {
			t.Fatalf("build %q: %v", arg, err)
		}
		data, _ := os.ReadFile(rec)
		realRoot, _ := filepath.EvalSymlinks(root)
		if got := strings.TrimSpace(string(data)); !strings.HasPrefix(got, want+" in ") || !strings.HasSuffix(got, filepath.Base(realRoot)) {
			t.Fatalf("build %q ran %q, want %q in the clone", arg, got, want)
		}
	}
}

func TestBuildRefusesOutsideAClone(t *testing.T) {
	isolateHome(t)
	err := buildCommand(nil, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "works only inside a source checkout") {
		t.Fatalf("err = %v", err)
	}
	if err := buildCommand([]string{"bogus"}, &bytes.Buffer{}); err == nil {
		t.Fatal("unknown target accepted")
	}
}
