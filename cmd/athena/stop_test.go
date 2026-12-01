package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"athena-erp/internal/workspace"
)

// TestStopHolderProcess is not a test: the stop test re-executes the test
// binary with ATHENA_LOCK_HELPER set so a second process holds the lock like
// a running server and exits cleanly on SIGTERM.
func TestStopHolderProcess(t *testing.T) {
	if os.Getenv("ATHENA_LOCK_HELPER") != "1" {
		t.Skip("helper process")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	lock, err := workspace.Acquire(workspace.Active{Workspace: "Helper (helper)", Addr: "127.0.0.1:1"})
	if err != nil {
		os.Stdout.WriteString("error: " + err.Error() + "\n")
		os.Exit(1)
	}
	os.Stdout.WriteString("locked\n")
	<-ctx.Done()
	lock.Release()
}

func TestStopSaysNothingRuns(t *testing.T) {
	isolateHome(t)
	var out bytes.Buffer
	if err := stopCommand(nil, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "Athena is not running." {
		t.Fatalf("output = %q", out.String())
	}
}

func TestStopEndsTheServerThroughTheLockPid(t *testing.T) {
	isolateHome(t)
	cmd := exec.Command(os.Args[0], "-test.run=TestStopHolderProcess")
	cmd.Env = append(os.Environ(), "ATHENA_LOCK_HELPER=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	if strings.TrimSpace(line) != "locked" {
		t.Fatalf("helper said %q", line)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var out bytes.Buffer
	if err := stopCommand(nil, &out); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if !strings.Contains(out.String(), "Stopped Helper (helper)") {
		t.Fatalf("output = %q", out.String())
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the helper process is still alive after stop")
	}
	out.Reset()
	if err := stopCommand(nil, &out); err != nil || !strings.Contains(out.String(), "not running") {
		t.Fatalf("second stop: %q, %v", out.String(), err)
	}
}

func TestStopRejectsArguments(t *testing.T) {
	isolateHome(t)
	if err := stopCommand([]string{"now"}, &bytes.Buffer{}); err == nil {
		t.Fatal("stop accepted an argument")
	}
}

func TestServeWarnsThatItIsDeprecated(t *testing.T) {
	isolateHome(t)
	var err error
	stderr, _ := captureStderr(t, func() error {
		// An address that cannot be listened on ends the command at once.
		err = serveCommand([]string{"--addr", "127.0.0.1:notaport"})
		return nil
	})
	if err == nil {
		t.Fatal("serve started on a bad address")
	}
	if !strings.Contains(stderr, "athena serve is deprecated and will be removed in two releases; use athena run") {
		t.Fatalf("stderr = %q", stderr)
	}
}
