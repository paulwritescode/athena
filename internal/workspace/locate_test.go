package workspace

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkHome(t *testing.T, dir string) string {
	t.Helper()
	writeFile(t, filepath.Join(dir, HomeFile), "format_version: 1\ndatabase:\n  driver: mariadb\n")
	return dir
}

func mkWorkspace(t *testing.T, home, slug string) {
	t.Helper()
	writeFile(t, filepath.Join(home, slug, ManifestFile), "id: id-"+slug+"\nname: "+slug+"\nslug: "+slug+"\ndatabase:\n  name: "+slug+"\n")
}

// realPath resolves symlinks so expectations match on macOS, where /var is a
// link to /private/var.
func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLocate(t *testing.T) {
	root := t.TempDir()
	// clone/ holds workspaces/ as its home; other/ holds a home at itself.
	clone := filepath.Join(root, "clone")
	cloneHome := mkHome(t, filepath.Join(clone, "workspaces"))
	if err := os.MkdirAll(filepath.Join(clone, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	direct := mkHome(t, filepath.Join(root, "direct"))
	nested := filepath.Join(direct, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	// nearest wins: direct/inner has its own workspaces/ home.
	inner := filepath.Join(direct, "inner")
	innerHome := mkHome(t, filepath.Join(inner, "workspaces"))
	userHome := t.TempDir()
	userAthena := mkHome(t, filepath.Join(userHome, "athena"))
	empty := t.TempDir()
	noMarker := filepath.Join(t.TempDir(), "plain")
	if err := os.MkdirAll(noMarker, 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		opts     LocateOptions
		wantDir  string
		wantRule string
		wantErr  string
	}{
		{"home above", LocateOptions{Start: nested}, direct, RuleHomeWalk, ""},
		{"workspaces below an ancestor", LocateOptions{Start: filepath.Join(clone, "bin")}, cloneHome, RuleHomeWalkRoot, ""},
		{"at the clone root", LocateOptions{Start: clone}, cloneHome, RuleHomeWalkRoot, ""},
		{"nearest wins", LocateOptions{Start: inner}, innerHome, RuleHomeWalkRoot, ""},
		{"flag over env over walk", LocateOptions{Flag: cloneHome, Env: direct, Start: nested}, cloneHome, RuleHomeFlag, ""},
		{"env over walk", LocateOptions{Env: direct, Start: clone}, direct, RuleHomeEnv, ""},
		{"fallback when nothing above", LocateOptions{Start: empty, UserHome: userHome}, userAthena, RuleHomeUserLevel, ""},
		{"walk beats fallback", LocateOptions{Start: nested, UserHome: userHome}, direct, RuleHomeWalk, ""},
		{"fallback needs the marker", LocateOptions{Start: empty, UserHome: t.TempDir()}, "", "", "no Athena home found from"},
		{"explicit flag without marker errors", LocateOptions{Flag: noMarker, Start: nested, UserHome: userHome}, "", "", "holds no athena-home.yaml"},
		{"explicit env without marker errors", LocateOptions{Env: noMarker, Start: nested}, "", "", "ATHENA_HOME names"},
		{"none gives the init message", LocateOptions{Start: empty}, "", "", `Run "athena init" here to create ./workspaces, or set ATHENA_HOME, or pass --home.`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Locate(tc.opts)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if realPath(t, got.Dir) != realPath(t, tc.wantDir) || got.Rule != tc.wantRule {
				t.Fatalf("got %s (%s), want %s (%s)", got.Dir, got.Rule, tc.wantDir, tc.wantRule)
			}
		})
	}
}

func TestLocateNoHomeWrapsErrNoHome(t *testing.T) {
	_, err := Locate(LocateOptions{Start: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "no Athena home found") {
		t.Fatalf("got %v", err)
	}
	if !isErrNoHome(err) {
		t.Fatalf("%v does not wrap ErrNoHome", err)
	}
}

func isErrNoHome(err error) bool {
	for err != nil {
		if err == ErrNoHome {
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func TestLocateLegacyMarkerUpgradedOnlyWhenNotReadOnly(t *testing.T) {
	for _, readOnly := range []bool{true, false} {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, legacyHomeFile), "format_version: 1\n")
		_, err := Locate(LocateOptions{Start: dir, ReadOnly: readOnly})
		_, renamed := os.Stat(filepath.Join(dir, HomeFile))
		if readOnly {
			if err == nil || renamed == nil {
				t.Fatalf("read-only: err=%v renamed=%v; want not found and no rename", err, renamed == nil)
			}
			if _, stillOld := os.Stat(filepath.Join(dir, legacyHomeFile)); stillOld != nil {
				t.Fatal("read-only locate moved the legacy file")
			}
		} else if err != nil || renamed != nil {
			t.Fatalf("not read-only: err=%v renamed=%v; want found after rename", err, renamed == nil)
		}
	}
}

func TestLocateAcceptsSymlinkedWorkspacesAndRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	real := mkHome(t, filepath.Join(root, "real"))
	mkWorkspace(t, real, "acme")
	clone := filepath.Join(root, "clone")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(clone, "workspaces")); err != nil {
		t.Fatal(err)
	}
	got, err := Locate(LocateOptions{Start: clone})
	if err != nil || got.Rule != RuleHomeWalkRoot {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := ResolveInHome(got.Dir, clone, "acme"); err != nil {
		t.Fatalf("symlinked home: %v", err)
	}
	// A Workspace symlinked out of its home is refused and not listed.
	outside := filepath.Join(root, "outside")
	mkWorkspace(t, outside, "evil")
	if err := os.Symlink(filepath.Join(outside, "evil"), filepath.Join(real, "evil")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveInHome(real, clone, "evil"); err == nil {
		t.Fatal("a Workspace symlinked out of its home was accepted")
	}
	slugs, err := ListWorkspaces(real)
	if err != nil || len(slugs) != 1 || slugs[0] != "acme" {
		t.Fatalf("ListWorkspaces = %v, %v", slugs, err)
	}
}

func TestChooseWorkspace(t *testing.T) {
	tests := []struct {
		name      string
		slugs     []string
		current   string
		cwdIn     string // slug folder to be inside, "" for the home itself
		flag, env string
		wantSlug  string
		wantRule  string
		wantNote  string
		wantErr   string
	}{
		{name: "flag wins", slugs: []string{"a", "b"}, flag: "b", env: "a", current: "a", wantSlug: "b", wantRule: RuleWorkspaceFlag},
		{name: "folder beats env with a note", slugs: []string{"a", "b"}, cwdIn: "a", env: "b", wantSlug: "a", wantRule: RuleWorkspaceFolder, wantNote: "note: ATHENA_WORKSPACE=b ignored, working inside a"},
		{name: "folder equal to env has no note", slugs: []string{"a", "b"}, cwdIn: "a", env: "a", wantSlug: "a", wantRule: RuleWorkspaceFolder},
		{name: "env beats pointer", slugs: []string{"a", "b"}, env: "b", current: "a", wantSlug: "b", wantRule: RuleWorkspaceEnv},
		{name: "pointer", slugs: []string{"a", "b"}, current: "b", wantSlug: "b", wantRule: RuleWorkspaceFile},
		{name: "pointer to a missing workspace", slugs: []string{"a", "b"}, current: "gone", wantErr: `the current workspace "gone" no longer exists`},
		{name: "only one", slugs: []string{"a"}, wantSlug: "a", wantRule: RuleWorkspaceOnly},
		{name: "several", slugs: []string{"b", "a"}, wantErr: "several workspaces"},
		{name: "none", wantErr: "no workspaces in"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := mkHome(t, t.TempDir())
			for _, s := range tc.slugs {
				mkWorkspace(t, home, s)
			}
			if tc.current != "" {
				writeFile(t, filepath.Join(home, CurrentFile), tc.current+"\n")
			}
			cwd := home
			if tc.cwdIn != "" {
				cwd = filepath.Join(home, tc.cwdIn)
			}
			got, err := ChooseWorkspace(ChooseOptions{Home: home, Cwd: cwd, Flag: tc.flag, Env: tc.env})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Slug != tc.wantSlug || got.Rule != tc.wantRule || got.Note != tc.wantNote {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestChooseWorkspaceListsTheSlugsAndSaysHowToChoose(t *testing.T) {
	home := mkHome(t, t.TempDir())
	mkWorkspace(t, home, "gravitus")
	mkWorkspace(t, home, "circle_space")
	_, err := ChooseWorkspace(ChooseOptions{Home: home, Cwd: home})
	if err == nil || !strings.Contains(err.Error(), "circle_space, gravitus") || !strings.Contains(err.Error(), "athena use <slug>") {
		t.Fatalf("got %v", err)
	}
}

func TestCurrentFile(t *testing.T) {
	home := mkHome(t, t.TempDir())
	mkWorkspace(t, home, "a")
	mkWorkspace(t, home, "b")
	if got, err := ReadCurrent(home); err != nil || got != "" {
		t.Fatalf("ReadCurrent = %q, %v", got, err)
	}
	if err := WriteCurrent(home, "Bad Slug"); err == nil {
		t.Fatal("an invalid slug was written")
	}
	if marked, err := MarkCurrentIfFirst(home, "a"); err != nil || marked {
		t.Fatalf("two workspaces, so no first: %v %v", marked, err)
	}
	if err := WriteCurrent(home, "a"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(home, CurrentFile))
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v, %v", info, err)
	}
	if got, _ := ReadCurrent(home); got != "a" {
		t.Fatalf("ReadCurrent = %q", got)
	}
	if marked, _ := MarkCurrentIfFirst(home, "b"); marked {
		t.Fatal("MarkCurrentIfFirst switched an existing pointer")
	}

	solo := mkHome(t, t.TempDir())
	mkWorkspace(t, solo, "only")
	if marked, err := MarkCurrentIfFirst(solo, "only"); err != nil || !marked {
		t.Fatalf("first workspace: %v %v", marked, err)
	}
	if got, _ := ReadCurrent(solo); got != "only" {
		t.Fatalf("ReadCurrent = %q", got)
	}
}

// TestLockHolderProcess is not a test: the ReadActive test re-executes the
// test binary with ATHENA_LOCK_HELPER set so a second process holds the lock.
func TestLockHolderProcess(t *testing.T) {
	if os.Getenv("ATHENA_LOCK_HELPER") != "1" {
		t.Skip("helper process")
	}
	lock, err := Acquire(Active{Workspace: "helper (helper)", Addr: "127.0.0.1:1"})
	if err != nil {
		os.Stdout.WriteString("error: " + err.Error() + "\n")
		os.Exit(1)
	}
	defer lock.Release()
	os.Stdout.WriteString("locked\n")
	// Hold the lock until the parent closes our stdin.
	_, _ = bufio.NewReader(os.Stdin).ReadByte()
}

func TestReadActive(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	path, err := LockPath()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ReadActive(); err != nil || got != nil {
		t.Fatalf("no lock file: %v, %v", got, err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("ReadActive created the lock file")
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestLockHolderProcess")
	cmd.Env = append(os.Environ(), "ATHENA_LOCK_HELPER=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	if strings.TrimSpace(line) != "locked" {
		t.Fatalf("helper said %q", line)
	}
	active, err := ReadActive()
	if err != nil || active == nil || active.PID != cmd.Process.Pid || active.Workspace != "helper (helper)" {
		t.Fatalf("held lock: %+v, %v", active, err)
	}
	stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadActive(); err != nil || got != nil {
		t.Fatalf("after release: %v, %v", got, err)
	}
}
