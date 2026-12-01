package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"

	"athena-erp/internal/workspace"
)

const stopUsage = `usage: athena stop
  Stop the running Athena server. The process id comes from the installation
  lock the server holds, so only a server started by athena run or athena
  serve is stopped. It sends SIGTERM, waits up to 10 seconds and says whether
  the server stopped. When nothing runs it says so and exits 0.
Examples:
  athena stop && athena run`

// stopTimeout and stopPoll bound how long stop waits for the server to exit.
// Tests shorten them.
var (
	stopTimeout = 10 * time.Second
	stopPoll    = 100 * time.Millisecond
)

func stopCommand(args []string, out io.Writer) error {
	if isHelpArg(args) {
		fmt.Fprintln(out, stopUsage)
		return nil
	}
	if len(args) > 0 {
		return fmt.Errorf("unexpected argument %q", args[0])
	}
	active, err := workspace.ReadActive()
	if err != nil {
		return err
	}
	if active == nil {
		fmt.Fprintln(out, "Athena is not running.")
		return nil
	}
	if active.PID <= 0 {
		return errors.New("a server holds the lock but has not recorded its process id yet; try again in a moment")
	}
	proc, err := os.FindProcess(active.PID)
	if err != nil {
		return err
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return fmt.Errorf("stop pid %d: %w", active.PID, err)
	}
	deadline := time.Now().Add(stopTimeout)
	for {
		now, err := workspace.ReadActive()
		if err != nil {
			return err
		}
		if now == nil {
			fmt.Fprintf(out, "Stopped %s (pid %d).\n", active.Workspace, active.PID)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("Athena (pid %d, %s) is still running after %s; it was asked to stop", active.PID, now.Workspace, stopTimeout)
		}
		time.Sleep(stopPoll)
	}
}
