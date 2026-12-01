package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrNoHome is wrapped by Locate when no home can be found.
var ErrNoHome = errors.New("no Athena home found")

// CurrentFile is the one-line state file in a home that names the current
// Workspace. Only `athena use` and the first `athena new` write it.
const CurrentFile = ".current"

// Rule strings say why a home or Workspace was chosen. status prints them.
const (
	RuleHomeFlag      = "--home"
	RuleHomeEnv       = "ATHENA_HOME"
	RuleHomeWalk      = "found above (athena-home.yaml)"
	RuleHomeWalkRoot  = "found above (workspaces/)"
	RuleHomeUserLevel = "user-level home"

	RuleWorkspaceFlag   = "--workspace"
	RuleWorkspaceFolder = "current folder"
	RuleWorkspaceEnv    = "ATHENA_WORKSPACE"
	RuleWorkspaceFile   = ".current"
	RuleWorkspaceOnly   = "the only workspace"
)

// LocateOptions says where to look for a home. Flag and Env are the values of
// --home and ATHENA_HOME, Start is the directory the walk begins at, and
// UserHome is the user's home directory for the ~/athena fallback (empty
// disables it). ReadOnly stops the walk from renaming a legacy marker file.
type LocateOptions struct {
	Flag, Env, Start, UserHome string
	ReadOnly                   bool
}

// HomeChoice is the home Locate found and the rule that matched.
type HomeChoice struct {
	Dir  string
	Rule string
}

// Locate finds the Athena home: --home, ATHENA_HOME, a walk up from Start
// (at each directory athena-home.yaml, then workspaces/athena-home.yaml), and
// last ~/athena when it holds athena-home.yaml. An explicit --home or
// ATHENA_HOME without a home file is an error and never falls through.
func Locate(o LocateOptions) (HomeChoice, error) {
	for _, explicit := range []struct{ value, rule string }{{o.Flag, RuleHomeFlag}, {o.Env, RuleHomeEnv}} {
		if explicit.value == "" {
			continue
		}
		dir, err := filepath.Abs(explicit.value)
		if err != nil {
			return HomeChoice{}, err
		}
		if err := upgradeUnlessReadOnly(dir, o.ReadOnly); err != nil {
			return HomeChoice{}, err
		}
		if !exists(filepath.Join(dir, HomeFile)) {
			return HomeChoice{}, fmt.Errorf("%s names %s, but it holds no %s; run athena init %s or point it at a home", explicit.rule, dir, HomeFile, dir)
		}
		return HomeChoice{Dir: dir, Rule: explicit.rule}, nil
	}
	start := o.Start
	if start == "" {
		start = "."
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return HomeChoice{}, err
	}
	first := dir
	for {
		if err := upgradeUnlessReadOnly(dir, o.ReadOnly); err != nil {
			return HomeChoice{}, err
		}
		if exists(filepath.Join(dir, HomeFile)) {
			return HomeChoice{Dir: dir, Rule: RuleHomeWalk}, nil
		}
		nested := filepath.Join(dir, "workspaces")
		if err := upgradeUnlessReadOnly(nested, o.ReadOnly); err != nil {
			return HomeChoice{}, err
		}
		if exists(filepath.Join(nested, HomeFile)) {
			return HomeChoice{Dir: nested, Rule: RuleHomeWalkRoot}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if o.UserHome != "" {
		fallback := filepath.Join(o.UserHome, "athena")
		if exists(filepath.Join(fallback, HomeFile)) {
			return HomeChoice{Dir: fallback, Rule: RuleHomeUserLevel}, nil
		}
	}
	return HomeChoice{}, fmt.Errorf("%w from %s. Run \"athena init\" here to create ./workspaces, or set ATHENA_HOME, or pass --home.", ErrNoHome, first)
}

func upgradeUnlessReadOnly(dir string, readOnly bool) error {
	if readOnly {
		return nil
	}
	upgraded, err := UpgradeLegacyHome(dir)
	if err != nil {
		return err
	}
	if upgraded {
		fmt.Fprintf(os.Stderr, "athena: renamed %s to %s in %s\n", legacyHomeFile, HomeFile, dir)
	}
	return nil
}

// ListWorkspaces returns the slugs of the Workspaces in a home: direct child
// directories that hold an athena.yaml and do not resolve outside the home.
// The result is sorted.
func ListWorkspaces(home string) ([]string, error) {
	home = WorkspacesDir(home)
	entries, err := os.ReadDir(home)
	if err != nil {
		return nil, err
	}
	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return nil, err
	}
	var slugs []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		path := filepath.Join(home, e.Name())
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			continue
		}
		if !exists(filepath.Join(path, ManifestFile)) {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(path); err != nil || filepath.Dir(resolved) != resolvedHome {
			continue
		}
		slugs = append(slugs, e.Name())
	}
	sort.Strings(slugs)
	return slugs, nil
}

// ReadCurrent returns the slug in <home>/.current, or "" when there is none.
func ReadCurrent(home string) (string, error) {
	data, err := os.ReadFile(filepath.Join(home, CurrentFile))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(line), nil
}

// WriteCurrent writes the current Workspace slug to <home>/.current.
func WriteCurrent(home, slug string) error {
	if err := ValidateSlug(slug); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(home, ".current-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(slug + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(home, CurrentFile))
}

// MarkCurrentIfFirst makes slug the current Workspace when the home has no
// .current and slug is its only Workspace. It never switches an existing
// pointer and reports whether it wrote one.
func MarkCurrentIfFirst(home, slug string) (bool, error) {
	if exists(filepath.Join(home, CurrentFile)) {
		return false, nil
	}
	slugs, err := ListWorkspaces(home)
	if err != nil {
		return false, err
	}
	if len(slugs) != 1 || slugs[0] != slug {
		return false, nil
	}
	return true, WriteCurrent(home, slug)
}

// ChooseOptions says how to pick a Workspace in a home. Flag is --workspace,
// Env is ATHENA_WORKSPACE and Cwd is the current directory.
type ChooseOptions struct {
	Home, Cwd, Flag, Env string
}

// WorkspaceChoice is the Workspace ChooseWorkspace picked, the rule that
// matched and an optional one-line note for the user.
type WorkspaceChoice struct {
	Slug, Rule, Note string
}

// ChooseWorkspace picks the Workspace: --workspace, the Workspace folder the
// current directory is in, ATHENA_WORKSPACE, <home>/.current, then the only
// Workspace. Otherwise it fails and says what to run. It does not check that
// a flag or variable names a Workspace that exists; Resolve does.
func ChooseWorkspace(o ChooseOptions) (WorkspaceChoice, error) {
	if o.Flag != "" {
		return WorkspaceChoice{Slug: o.Flag, Rule: RuleWorkspaceFlag}, nil
	}
	if folder := workspaceFolder(o.Home, o.Cwd); folder != "" {
		choice := WorkspaceChoice{Slug: folder, Rule: RuleWorkspaceFolder}
		if o.Env != "" && o.Env != folder {
			choice.Note = fmt.Sprintf("note: ATHENA_WORKSPACE=%s ignored, working inside %s", o.Env, folder)
		}
		return choice, nil
	}
	if o.Env != "" {
		return WorkspaceChoice{Slug: o.Env, Rule: RuleWorkspaceEnv}, nil
	}
	slugs, err := ListWorkspaces(o.Home)
	if err != nil {
		return WorkspaceChoice{}, err
	}
	current, err := ReadCurrent(o.Home)
	if err != nil {
		return WorkspaceChoice{}, err
	}
	if current != "" {
		for _, s := range slugs {
			if s == current {
				return WorkspaceChoice{Slug: current, Rule: RuleWorkspaceFile}, nil
			}
		}
		return WorkspaceChoice{}, fmt.Errorf("the current workspace %q no longer exists in %s; run athena use <slug>", current, o.Home)
	}
	switch len(slugs) {
	case 0:
		return WorkspaceChoice{}, fmt.Errorf("no workspaces in %s. Create one: athena new \"Name\"", o.Home)
	case 1:
		return WorkspaceChoice{Slug: slugs[0], Rule: RuleWorkspaceOnly}, nil
	}
	return WorkspaceChoice{}, fmt.Errorf("several workspaces in %s (%s) and none is chosen; run: athena use <slug>", o.Home, strings.Join(slugs, ", "))
}

// workspaceFolder returns the name of the Workspace folder that holds cwd,
// or "" when cwd is outside the home or directly in it.
func workspaceFolder(home, cwd string) string {
	if cwd == "" {
		return ""
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return ""
	}
	home = WorkspacesDir(home)
	candidates := [][2]string{{home, abs}}
	if rh, err := filepath.EvalSymlinks(home); err == nil {
		if rc, err := filepath.EvalSymlinks(abs); err == nil {
			candidates = append(candidates, [2]string{rh, rc})
		}
	}
	for _, c := range candidates {
		rel, err := filepath.Rel(c[0], c[1])
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		first, _, _ := strings.Cut(rel, string(filepath.Separator))
		if exists(filepath.Join(home, first, ManifestFile)) {
			return first
		}
	}
	return ""
}
