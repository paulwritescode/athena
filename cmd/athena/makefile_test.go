package main

import (
	"os/exec"
	"strings"
	"testing"
)

// make run, stop and restart only point at the athena commands, and make test
// no longer reads .env.local or ATHENA_DATABASE_URL.
func TestMakefileRemovedTargetsPointAtAthena(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	for target, want := range map[string]string{
		"run":     "athena run",
		"stop":    "athena stop",
		"restart": "athena stop && athena run",
	} {
		out, err := exec.Command("make", "-C", "../..", "-n", target).CombinedOutput()
		if err != nil {
			t.Fatalf("make -n %s: %v\n%s", target, err, out)
		}
		text := string(out)
		if !strings.Contains(text, "was removed") || !strings.Contains(text, want) || strings.Contains(text, ".env.local") {
			t.Fatalf("make -n %s = %q", target, text)
		}
	}
	out, err := exec.Command("make", "-C", "../..", "-n", "test").CombinedOutput()
	if err != nil {
		t.Fatalf("make -n test: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "ATHENA_DATABASE_URL") || strings.Contains(string(out), ".env.local") {
		t.Fatalf("make -n test still reads the old settings: %s", out)
	}
}
