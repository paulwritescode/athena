package workspace

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestTestServerURL(t *testing.T) {
	t.Run("a user-level home gives its server login", func(t *testing.T) {
		userHome := t.TempDir()
		t.Setenv("HOME", userHome)
		t.Setenv("USERPROFILE", userHome)
		t.Setenv("ATHENA_HOME", "")
		if err := InitHome(InitOptions{Dir: filepath.Join(userHome, "athena"), Host: "127.0.0.1", Port: 3307, User: "tester", Password: "fixture-pw"}); err != nil {
			t.Fatal(err)
		}
		t.Chdir(t.TempDir())
		url, ok := TestServerURL()
		if !ok {
			t.Fatal("no server login found")
		}
		cfg, err := mysql.ParseDSN(url)
		if err != nil || cfg.User != "tester" || cfg.Addr != "127.0.0.1:3307" || cfg.Passwd != "fixture-pw" {
			t.Fatalf("login = %+v, %v", cfg, err)
		}
	})
	t.Run("no home gives nothing", func(t *testing.T) {
		userHome := t.TempDir()
		t.Setenv("HOME", userHome)
		t.Setenv("USERPROFILE", userHome)
		t.Setenv("ATHENA_HOME", "")
		t.Chdir(t.TempDir())
		if url, ok := TestServerURL(); ok || strings.TrimSpace(url) != "" {
			t.Fatalf("got a login with no home: ok=%v", ok)
		}
	})
}
