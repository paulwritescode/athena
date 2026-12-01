package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

const fixturePassword = "fixture-pw-7731"

// configFixture builds <root>/workspaces (the home) with one Workspace "acme"
// and returns the home and Workspace directories.
func configFixture(t *testing.T) (home, ws string) {
	t.Helper()
	root := t.TempDir()
	home = filepath.Join(root, "workspaces")
	ws = filepath.Join(home, "acme")
	for _, d := range []string{home, ws} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(home, HomeFile), "# home comment\nformat_version: 1\ndatabase:\n    driver: mariadb\n    credentials_env: ATHENA_SERVER_URL\n")
	writeFile(t, filepath.Join(ws, ManifestFile), "# identity\nid: abc\nname: Acme\nslug: acme\nschema_format_version: 1\ncore_version: x\ndatabase:\n    name: acme\n")
	return home, ws
}

func noEnv(string) (string, bool) { return "", false }

func TestConfigPrecedenceMatrix(t *testing.T) {
	home, ws := configFixture(t)
	root := filepath.Dir(home)
	// Each step adds the next-higher layer for server.addr; the winner moves up.
	layers := []struct {
		name  string
		apply func()
		want  string
		level Level
	}{
		{"default", func() {}, DefaultAddr, LevelDefault},
		{"clone .env", func() { writeFile(t, filepath.Join(root, ".env"), "ATHENA_ADDR=127.0.0.1:1001\n") }, "127.0.0.1:1001", LevelCloneEnv},
		{"home yaml", func() {
			writeFile(t, filepath.Join(home, HomeFile), "format_version: 1\nserver:\n    addr: 127.0.0.1:1002\ndatabase:\n    driver: mariadb\n")
		}, "127.0.0.1:1002", LevelHomeYAML},
		{"home .env", func() { writeFile(t, filepath.Join(home, ".env"), "ATHENA_ADDR=127.0.0.1:1003\n") }, "127.0.0.1:1003", LevelHomeEnv},
		{"home .env.local", func() { writeFile(t, filepath.Join(home, ".env.local"), "ATHENA_ADDR=127.0.0.1:1004\n") }, "127.0.0.1:1004", LevelHomeEnvLocal},
		{"workspace yaml", func() {
			writeFile(t, filepath.Join(ws, ManifestFile), "id: abc\nname: Acme\nslug: acme\nserver:\n    addr: 127.0.0.1:1005\ndatabase:\n    name: acme\n")
		}, "127.0.0.1:1005", LevelWorkspaceYAML},
		{"workspace .env", func() { writeFile(t, filepath.Join(ws, ".env"), "ATHENA_ADDR=127.0.0.1:1006\n") }, "127.0.0.1:1006", LevelWorkspaceEnv},
		{"workspace .env.local", func() { writeFile(t, filepath.Join(ws, ".env.local"), "ATHENA_ADDR=127.0.0.1:1007\n") }, "127.0.0.1:1007", LevelWorkspaceEnvLocal},
	}
	for _, l := range layers {
		l.apply()
		c, err := LoadConfig(ConfigOptions{Home: home, Workspace: ws, Env: noEnv})
		if err != nil {
			t.Fatal(err)
		}
		v, _ := c.Get(KeyServerAddr)
		if v.Value != l.want || v.Level != l.level {
			t.Fatalf("after %s: got %q from %s, want %q from %s", l.name, v.Value, v.Level, l.want, l.level)
		}
	}
	env := func(k string) (string, bool) {
		if k == "ATHENA_ADDR" {
			return "127.0.0.1:1008", true
		}
		return "", false
	}
	c, _ := LoadConfig(ConfigOptions{Home: home, Workspace: ws, Env: env})
	if v, _ := c.Get(KeyServerAddr); v.Value != "127.0.0.1:1008" || v.Level != LevelEnvironment {
		t.Fatalf("environment: got %q from %s", v.Value, v.Level)
	}
	c, _ = LoadConfig(ConfigOptions{Home: home, Workspace: ws, Env: env, Flags: map[string]string{KeyServerAddr: "127.0.0.1:1009"}})
	if v, _ := c.Get(KeyServerAddr); v.Value != "127.0.0.1:1009" || v.Level != LevelFlag {
		t.Fatalf("flag: got %q from %s", v.Value, v.Level)
	}
}

func TestEnvLocalBeatsEnvAtOneLevel(t *testing.T) {
	home, _ := configFixture(t)
	writeFile(t, filepath.Join(home, ".env"), "ATHENA_FILES_DIR=/from/env\n")
	writeFile(t, filepath.Join(home, ".env.local"), "ATHENA_FILES_DIR=/from/local\n")
	c, _ := LoadConfig(ConfigOptions{Home: home, Env: noEnv})
	if v, _ := c.Get(KeyFilesDir); v.Value != "/from/local" {
		t.Fatalf("files.dir = %q", v.Value)
	}
}

func TestRootEnvCannotSupplyTheDatabaseLogin(t *testing.T) {
	home, _ := configFixture(t)
	writeFile(t, filepath.Join(filepath.Dir(home), ".env"),
		"ATHENA_DB_USER=root\nATHENA_DB_PASSWORD="+fixturePassword+"\nATHENA_SERVER_URL=u:p@tcp(1.2.3.4:3306)/\nATHENA_ADDR=127.0.0.1:4000\n")
	c, _ := LoadConfig(ConfigOptions{Home: home, Env: noEnv})
	if v, _ := c.Get(KeyDatabaseUser); v.Set {
		t.Fatalf("database.user came from the root .env: %+v", v)
	}
	if v, _ := c.Get(KeyDatabasePassword); v.Set {
		t.Fatal("database.password came from the root .env")
	}
	if c.LegacyServerURL().Set {
		t.Fatal("ATHENA_SERVER_URL came from the root .env")
	}
	if v, _ := c.Get(KeyServerAddr); v.Value != "127.0.0.1:4000" {
		t.Fatalf("server.addr = %q, the root .env may supply it", v.Value)
	}
}

func TestPartsBuildTheLogin(t *testing.T) {
	home, _ := configFixture(t)
	writeFile(t, filepath.Join(home, HomeFile), "format_version: 1\ndatabase:\n    driver: mariadb\n    host: db.internal\n    port: 3307\n    user: app\n")
	writeFile(t, filepath.Join(home, ".env"), "ATHENA_DB_PASSWORD='p@ss\"word'\n")
	url, err := ServerURLFor(DriverMariaDB, home, "")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := mysql.ParseDSN(url)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "app" || cfg.Passwd != `p@ss"word` || cfg.Addr != "db.internal:3307" || cfg.DBName != "" {
		t.Fatalf("login = %+v", cfg)
	}
}

func TestMissingUserIsAClearError(t *testing.T) {
	home, _ := configFixture(t)
	_, err := ServerURLFor(DriverMariaDB, home, "")
	if err == nil || !strings.Contains(err.Error(), "athena init") {
		t.Fatalf("err = %v", err)
	}
}

func TestLegacyServerURLOnlyHomeResolvesAsBefore(t *testing.T) {
	home, ws := configFixture(t)
	const legacy = "athena:secret@tcp(127.0.0.1:3306)/"
	writeFile(t, filepath.Join(home, ".env.local"), "ATHENA_SERVER_URL='"+legacy+"'\n")
	got, err := ServerURLFor(DriverMariaDB, home, ws)
	if err != nil || got != legacy {
		t.Fatalf("got %q err %v, want the URL untouched", got, err)
	}
	endpoint, err := ParseEndpoint(DriverMariaDB, got, "acme")
	if err != nil || endpoint.MySQL.User != "athena" || endpoint.MySQL.DBName != "acme" {
		t.Fatalf("endpoint %+v err %v", endpoint, err)
	}
	c, _ := LoadConfig(ConfigOptions{Home: home, Workspace: ws, Env: noEnv})
	if l := c.LegacyServerURL(); !l.Set || l.Level != LevelHomeEnvLocal || l.Display() != MaskedValue {
		t.Fatalf("legacy report = %+v", l)
	}
}

func TestPartsAboveTheLegacyURLOverrideOnlyTheirPiece(t *testing.T) {
	home, ws := configFixture(t)
	writeFile(t, filepath.Join(home, ".env.local"), "ATHENA_SERVER_URL='athena:secret@tcp(127.0.0.1:3306)/'\n")
	// A Workspace-level port ranks above the home URL; a home-level user is
	// below the URL's own level and loses to it.
	writeFile(t, filepath.Join(ws, ManifestFile), "id: abc\nname: Acme\nslug: acme\ndatabase:\n    name: acme\n    port: 3310\n")
	writeFile(t, filepath.Join(home, ".env"), "ATHENA_DB_USER=ignored\n")
	url, err := ServerURLFor(DriverMariaDB, home, ws)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := mysql.ParseDSN(url)
	if cfg.Addr != "127.0.0.1:3310" || cfg.User != "athena" || cfg.Passwd != "secret" {
		t.Fatalf("login = %+v", cfg)
	}
}

func TestPostgresNeedsTheLegacyURL(t *testing.T) {
	home, _ := configFixture(t)
	if _, err := ServerURLFor(DriverPostgres, home, ""); err == nil {
		t.Fatal("want an error without ATHENA_SERVER_URL")
	}
}

func TestSecretsDirDefaultsOutsideTheWorkspace(t *testing.T) {
	home, ws := configFixture(t)
	c, _ := LoadConfig(ConfigOptions{Home: home, Workspace: ws, Env: noEnv})
	want := filepath.Join(home, "secrets", filepath.Base(ws))
	if v, _ := c.Get(KeySecretsDir); v.Value != want || v.Level != LevelDefault {
		t.Fatalf("secrets.dir = %+v, want %s", v, want)
	}
	if strings.HasPrefix(want, ws+string(filepath.Separator)) {
		t.Fatalf("default %s is inside the Workspace %s", want, ws)
	}
	home2, _ := configFixture(t)
	c, _ = LoadConfig(ConfigOptions{Home: home2, Env: noEnv})
	if v, _ := c.Get(KeySecretsDir); v.Set {
		t.Fatalf("home-level secrets.dir has a default: %+v", v)
	}
}

func TestSecretsDirReadsTheOlderFolderAsAFallbackOnly(t *testing.T) {
	home, ws := configFixture(t)
	older := filepath.Join(ws, "secrets")
	if err := os.MkdirAll(older, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := DefaultSecretsDir(home, ws); got != older {
		t.Fatalf("with keys only in the older folder the default = %s, want %s", got, older)
	}
	fresh := filepath.Join(home, "secrets", filepath.Base(ws))
	if err := os.MkdirAll(fresh, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := DefaultSecretsDir(home, ws); got != fresh {
		t.Fatalf("once the new folder exists the default = %s, want %s", got, fresh)
	}
	if _, err := os.Stat(older); err != nil {
		t.Fatalf("the older folder was touched: %v", err)
	}
}

func TestSetKeepsYAMLCommentsAndEditsTheFileTheKeyLivesIn(t *testing.T) {
	home, ws := configFixture(t)
	if err := SetKey(NewSetTarget(home, true), KeyDatabaseUser, "app"); err != nil {
		t.Fatal(err)
	}
	if err := SetKey(NewSetTarget(home, true), KeyDatabasePort, "3307"); err != nil {
		t.Fatal(err)
	}
	if err := SetKey(NewSetTarget(ws, false), KeyServerAddr, "127.0.0.1:3100"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		filepath.Join(home, HomeFile):   "# home comment",
		filepath.Join(ws, ManifestFile): "# identity",
	} {
		data, _ := os.ReadFile(path)
		if !strings.Contains(string(data), want) {
			t.Fatalf("%s lost its comment:\n%s", path, data)
		}
	}
	loaded, err := LoadHome(home)
	if err != nil || loaded.Database.User != "app" || loaded.Database.Port != 3307 {
		t.Fatalf("home = %+v err %v", loaded, err)
	}
	m, err := LoadManifest(ws)
	if err != nil || m.Server.Addr != "127.0.0.1:3100" {
		t.Fatalf("manifest = %+v err %v", m, err)
	}

	// The key already lives in .env.local, so set edits that file.
	writeFile(t, filepath.Join(home, ".env.local"), "# keep me\nATHENA_FILES_DIR=/old\nOTHER=1\n")
	if err := SetKey(NewSetTarget(home, true), KeyFilesDir, "/new dir"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(home, ".env.local"))
	if string(data) != "# keep me\nATHENA_FILES_DIR='/new dir'\nOTHER=1\n" {
		t.Fatalf(".env.local = %q", data)
	}
	if exists(filepath.Join(home, ".env")) {
		t.Fatal("set created .env although .env.local held the key")
	}
}

func TestSetSecretWritesAPrivateEnvFileAndUnsetRemovesIt(t *testing.T) {
	home, _ := configFixture(t)
	target := NewSetTarget(home, true)
	if err := SetKey(target, KeyDatabasePassword, fixturePassword); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(home, ".env"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v err %v", info, err)
	}
	removed, err := UnsetKey(target, KeyDatabasePassword)
	if err != nil || !removed {
		t.Fatalf("unset = %v, %v", removed, err)
	}
	if removed, _ := UnsetKey(target, KeyDatabasePassword); removed {
		t.Fatal("second unset reported a removal")
	}
	removed, err = UnsetKey(target, KeyDatabaseUser)
	if err != nil || removed {
		t.Fatalf("unset of an absent YAML key = %v, %v", removed, err)
	}
}

func TestUnsetRemovesAYAMLKey(t *testing.T) {
	home, _ := configFixture(t)
	target := NewSetTarget(home, true)
	if err := SetKey(target, KeyDatabaseHost, "db.example"); err != nil {
		t.Fatal(err)
	}
	if removed, err := UnsetKey(target, KeyDatabaseHost); err != nil || !removed {
		t.Fatalf("unset = %v, %v", removed, err)
	}
	data, _ := os.ReadFile(filepath.Join(home, HomeFile))
	if strings.Contains(string(data), "db.example") || !strings.Contains(string(data), "# home comment") {
		t.Fatalf("file = %s", data)
	}
}

func TestValidateValueAndQuoting(t *testing.T) {
	for name, value := range map[string]string{
		KeyDatabasePort: "abc", KeyServerAddr: "nonsense", KeyTelemetry: "ftp://x",
		KeyDatabaseHost: "a b", KeyFilesDir: "line\nbreak", KeySecretsDir: `both ' and "`,
	} {
		if err := ValidateValue(name, value); err == nil {
			t.Errorf("%s=%q accepted", name, value)
		}
	}
	if err := ValidateValue("nope", "x"); err == nil {
		t.Error("unknown key accepted")
	}
	for in, want := range map[string]string{"plain-1": "plain-1", "has space": "'has space'", "it's": `"it's"`} {
		if got, err := QuoteEnv(in); err != nil || got != want {
			t.Errorf("QuoteEnv(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := QuoteEnv(`a'b"c`); err == nil {
		t.Error("both quotes accepted")
	}
}

func TestInitHomeKeepsThePasswordOutOfYAML(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "workspaces")
	if err := InitHome(InitOptions{Dir: dir, Host: "127.0.0.1", Port: 3306, User: "app", Password: fixturePassword}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, ".env"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf(".env mode = %v err %v", info, err)
	}
	yamlData, _ := os.ReadFile(filepath.Join(dir, HomeFile))
	if strings.Contains(string(yamlData), fixturePassword) || !strings.Contains(string(yamlData), "user: app") {
		t.Fatalf("yaml = %s", yamlData)
	}
	ignore, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	for _, want := range []string{".env", ".env.local", ".current", ".trash/", ".athena/"} {
		if !strings.Contains(string(ignore), want+"\n") {
			t.Errorf(".gitignore lacks %s", want)
		}
	}
	url, err := ServerURLFor(DriverMariaDB, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg, _ := mysql.ParseDSN(url); cfg.Passwd != fixturePassword || cfg.User != "app" {
		t.Fatal("the saved login does not round trip")
	}
	if err := InitHome(InitOptions{Dir: dir, User: "app", Password: "x"}); err == nil {
		t.Fatal("second init overwrote the home")
	}
	bad := filepath.Join(t.TempDir(), "h")
	if err := InitHome(InitOptions{Dir: bad, User: "app", Password: "a\nb"}); err == nil {
		t.Fatal("a newline password was accepted")
	}
	if exists(filepath.Join(bad, HomeFile)) {
		t.Fatal("a failed init left a home marker")
	}
}

func TestMaskingKeepsSecretsOutOfDisplay(t *testing.T) {
	v := Value{Key: KeyDatabasePassword, Value: fixturePassword, Set: true, Secret: true}
	if strings.Contains(v.Display(), fixturePassword) || v.Display() != MaskedValue {
		t.Fatalf("display = %q", v.Display())
	}
	if (Value{Key: KeyDatabasePassword, Secret: true}).Display() != "" {
		t.Fatal("an unset secret shows a mask")
	}
}

func TestServerHostAndProvisionKeysValidate(t *testing.T) {
	for _, ok := range []string{"honeygyde.localhost", "acme-trading.localhost", "honeygyde"} {
		if err := ValidateValue(KeyServerHost, ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"acme_trading", "Acme.localhost", "-a", "a..b", "a b", "a.localhost/"} {
		if err := ValidateValue(KeyServerHost, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := ValidateValue(KeyProvisionUser, "athena admin"); err == nil {
		t.Error("a provision user with a space was accepted")
	}
	if key, _ := LookupKey(KeyProvisionPass); !key.Secret || key.Store != StoreEnv {
		t.Error("provision.password must be a secret env key")
	}
}
