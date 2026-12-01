package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"athena-erp/internal/workspace"
)

// globalHome holds the value of the global --home flag for the current run.
// run() sets it on every call, before any command reads it.
var globalHome string

// extractGlobalFlags removes --home and -w (and their = forms) from args so
// no command's own flag set has to know them. -w becomes --workspace, which
// every Workspace command already takes.
func extractGlobalFlags(args []string) (rest []string, home string, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := strings.Cut(arg, "=")
		switch name {
		case "--home", "-w":
		default:
			rest = append(rest, arg)
			continue
		}
		if !hasValue {
			if i+1 >= len(args) {
				return nil, "", fmt.Errorf("%s needs a value", name)
			}
			i++
			value = args[i]
		}
		if name == "--home" {
			home = value
		} else {
			rest = append(rest, "--workspace", value)
		}
	}
	return rest, home, nil
}

// locateHome finds the home for this run. Read-only commands pass readOnly so
// the walk never renames a legacy marker file.
func locateHome(readOnly bool) (workspace.HomeChoice, error) {
	userHome, _ := os.UserHomeDir()
	return workspace.Locate(workspace.LocateOptions{
		Flag:     globalHome,
		Env:      os.Getenv("ATHENA_HOME"),
		Start:    ".",
		UserHome: userHome,
		ReadOnly: readOnly,
	})
}

// chooseWorkspace picks the Workspace in home for this run.
func chooseWorkspace(home, flagSlug string) (workspace.WorkspaceChoice, error) {
	return workspace.ChooseWorkspace(workspace.ChooseOptions{
		Home: home,
		Cwd:  ".",
		Flag: flagSlug,
		Env:  os.Getenv("ATHENA_WORKSPACE"),
	})
}

// announceChoice writes the one stderr line that says what an implicit choice
// picked, so a hidden pointer never switches the target silently. Stdout stays
// clean for --json. ws may be nil for commands that need only a home.
func announceChoice(home workspace.HomeChoice, ws *workspace.WorkspaceChoice) {
	homeImplicit := home.Rule != workspace.RuleHomeFlag
	wsImplicit := ws != nil && ws.Rule != workspace.RuleWorkspaceFlag
	if !homeImplicit && !wsImplicit {
		return
	}
	line := fmt.Sprintf("athena: using home %s (%s)", home.Dir, home.Rule)
	if ws != nil {
		line += fmt.Sprintf(", workspace %s (%s)", ws.Slug, ws.Rule)
	}
	fmt.Fprintln(os.Stderr, line)
	if ws != nil && ws.Note != "" {
		fmt.Fprintln(os.Stderr, ws.Note)
	}
}

// locateWorkspace finds the home and Workspace for a command that works on
// one Workspace, and says on stderr how each was chosen.
func locateWorkspace(slug string) (workspace.Workspace, error) {
	// Working on a Workspace never needs the legacy home marker renamed, so
	// the walk is read-only; athena new and a real config write do the rename.
	home, err := locateHome(true)
	if err != nil {
		return workspace.Workspace{}, err
	}
	choice, err := chooseWorkspace(home.Dir, slug)
	if err != nil {
		return workspace.Workspace{}, err
	}
	cwd, err := filepath.Abs(".")
	if err != nil {
		return workspace.Workspace{}, err
	}
	p, err := workspace.ResolveInHome(home.Dir, cwd, choice.Slug)
	if err != nil {
		return workspace.Workspace{}, err
	}
	announceChoice(home, &choice)
	return p, nil
}

// isNoHome reports whether err says no home was found.
func isNoHome(err error) bool {
	return errors.Is(err, workspace.ErrNoHome)
}
