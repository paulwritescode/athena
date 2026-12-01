package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const buildUsage = `usage: athena build [web|binary]
  Build Athena from a source checkout (the clone). With no argument it runs
  make build, which builds the web files and then bin/athena. web runs
  make web-build. binary runs go build -o bin/athena ./cmd/athena. It finds
  the clone by walking up from the current directory and works nowhere else.
Examples:
  athena build
  athena build web
  athena build binary`

// findClone walks up from dir to the source checkout: a go.mod naming
// module athena-erp beside a Makefile.
func findClone(dir string) (string, bool) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	for {
		mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		_, makeErr := os.Stat(filepath.Join(dir, "Makefile"))
		if err == nil && makeErr == nil && bytes.HasPrefix(mod, []byte("module athena-erp")) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func buildCommand(args []string, out io.Writer) error {
	if isHelpArg(args) {
		fmt.Fprintln(out, buildUsage)
		return nil
	}
	if len(args) > 1 {
		return fmt.Errorf("unexpected argument %q", args[1])
	}
	target := ""
	if len(args) == 1 {
		target = args[0]
	}
	var argv []string
	switch target {
	case "":
		argv = []string{"make", "build"}
	case "web":
		argv = []string{"make", "web-build"}
	case "binary":
		argv = []string{"go", "build", "-o", "bin/athena", "./cmd/athena"}
	default:
		return fmt.Errorf("unknown build target %q; use web or binary", target)
	}
	root, ok := findClone(".")
	if !ok {
		return errors.New("athena build works only inside a source checkout (a folder with go.mod for athena-erp and a Makefile)")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = root
	cmd.Stdout, cmd.Stderr = out, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", argv[0], err)
	}
	return nil
}
