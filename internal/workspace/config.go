package workspace

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
	"gopkg.in/yaml.v3"
)

// Layered configuration (ADR-0042, Proposed). A closed catalog of keys is
// read from the first layer that defines it:
//
//	flag, process environment, Workspace .env.local, Workspace .env,
//	Workspace athena.yaml, home .env.local, home .env, home athena-home.yaml,
//	the clone's root .env (some keys only), then the default.
//
// ATHENA_SERVER_URL is the legacy whole-login variable. It is read at the
// environment and .env levels only and wins over the separate database
// parts that sit at its own level or below it.

// Level names one layer of the precedence list. A lower number wins.
type Level int

// The layers in precedence order.
const (
	LevelFlag Level = iota
	LevelEnvironment
	LevelWorkspaceEnvLocal
	LevelWorkspaceEnv
	LevelWorkspaceYAML
	LevelHomeEnvLocal
	LevelHomeEnv
	LevelHomeYAML
	LevelCloneEnv
	LevelDefault
)

var levelNames = [...]string{
	"flag",
	"environment",
	"workspace .env.local",
	"workspace .env",
	"workspace athena.yaml",
	"home .env.local",
	"home .env",
	"home athena-home.yaml",
	"clone .env",
	"default",
}

func (l Level) String() string {
	if l < 0 || int(l) >= len(levelNames) {
		return "unknown"
	}
	return levelNames[l]
}

// Store says where `athena config set` writes a key.
type Store int

const (
	// StoreYAML keeps the key in athena.yaml or athena-home.yaml.
	StoreYAML Store = iota
	// StoreEnv keeps the key in .env (or .env.local when it already lives there).
	StoreEnv
)

// ConfigKey is one entry of the closed catalog.
type ConfigKey struct {
	Name   string
	Env    string
	Store  Store
	Secret bool
	// yamlPath is the key's place in the YAML files; empty for env-only keys.
	yamlPath []string
	// cloneEnv marks keys the clone's root .env may supply.
	cloneEnv bool
}

// Catalog keys.
const (
	KeyServerAddr       = "server.addr"
	KeyServerHost       = "server.host"
	KeyDatabaseHost     = "database.host"
	KeyDatabasePort     = "database.port"
	KeyDatabaseUser     = "database.user"
	KeyDatabasePassword = "database.password"
	KeyFilesDir         = "files.dir"
	KeySecretsDir       = "secrets.dir"
	KeyTelemetry        = "telemetry.endpoint"
	KeyProvisionUser    = "provision.user"
	KeyProvisionPass    = "provision.password"
)

// Default values.
const (
	DefaultAddr = "127.0.0.1:3000"
	DefaultHost = "127.0.0.1"
	DefaultPort = "3306"
)

var catalog = []ConfigKey{
	{Name: KeyServerAddr, Env: "ATHENA_ADDR", Store: StoreYAML, yamlPath: []string{"server", "addr"}, cloneEnv: true},
	{Name: KeyServerHost, Env: "ATHENA_HOST", Store: StoreYAML, yamlPath: []string{"server", "host"}},
	{Name: KeyDatabaseHost, Env: "ATHENA_DB_HOST", Store: StoreYAML, yamlPath: []string{"database", "host"}},
	{Name: KeyDatabasePort, Env: "ATHENA_DB_PORT", Store: StoreYAML, yamlPath: []string{"database", "port"}},
	{Name: KeyDatabaseUser, Env: "ATHENA_DB_USER", Store: StoreYAML, yamlPath: []string{"database", "user"}},
	{Name: KeyDatabasePassword, Env: "ATHENA_DB_PASSWORD", Store: StoreEnv, Secret: true},
	{Name: KeyFilesDir, Env: "ATHENA_FILES_DIR", Store: StoreEnv, cloneEnv: true},
	{Name: KeySecretsDir, Env: "ATHENA_SECRETS_DIR", Store: StoreEnv},
	{Name: KeyTelemetry, Env: "OTEL_EXPORTER_OTLP_ENDPOINT", Store: StoreEnv, cloneEnv: true},
	{Name: KeyProvisionUser, Env: "ATHENA_PROVISION_USER", Store: StoreYAML, yamlPath: []string{"provision", "user"}},
	{Name: KeyProvisionPass, Env: "ATHENA_PROVISION_PASSWORD", Store: StoreEnv, Secret: true},
}

// hostNamePattern accepts dotted lowercase host names with no underscores.
var hostNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// Catalog returns the closed list of configuration keys.
func Catalog() []ConfigKey { return append([]ConfigKey(nil), catalog...) }

// LookupKey finds a catalog key by name.
func LookupKey(name string) (ConfigKey, bool) {
	for _, k := range catalog {
		if k.Name == name {
			return k, true
		}
	}
	return ConfigKey{}, false
}

// KeyNames lists the catalog key names.
func KeyNames() []string {
	names := make([]string, len(catalog))
	for i, k := range catalog {
		names[i] = k.Name
	}
	return names
}

// MaskedValue is what list and get print in place of a secret.
const MaskedValue = "********"

// Value is one resolved key with where it came from.
type Value struct {
	Key    string
	Value  string
	Set    bool
	Secret bool
	Level  Level
	// File is the file the value came from, empty for flag, environment and default.
	File string
}

// Source is the layer name, for example "home .env".
func (v Value) Source() string { return v.Level.String() }

// Display is the value as list and get print it: a secret is masked.
func (v Value) Display() string {
	if !v.Set {
		return ""
	}
	if v.Secret {
		return MaskedValue
	}
	return v.Value
}

// ConfigOptions says what to read.
type ConfigOptions struct {
	// Home is the home directory; required.
	Home string
	// Workspace is the Workspace root, empty for home-level configuration.
	Workspace string
	// Flags holds values given on the command line, by key name.
	Flags map[string]string
	// Env reads the process environment; os.LookupEnv when nil.
	Env func(string) (string, bool)
}

type configLayer struct {
	level Level
	file  string
	env   map[string]string
	yaml  map[string]string
}

// Config is the layered configuration of a home, and of one Workspace in it.
type Config struct {
	opts   ConfigOptions
	layers []configLayer
}

// LoadConfig reads every layer that exists. Missing files are skipped.
func LoadConfig(o ConfigOptions) (*Config, error) {
	if o.Home == "" {
		return nil, errors.New("config: a home is required")
	}
	if o.Env == nil {
		o.Env = os.LookupEnv
	}
	c := &Config{opts: o}
	add := func(level Level, dir string, kind string) error {
		layer := configLayer{level: level}
		switch kind {
		case "env":
			layer.file = filepath.Join(dir, map[Level]string{
				LevelWorkspaceEnvLocal: ".env.local", LevelHomeEnvLocal: ".env.local",
				LevelWorkspaceEnv: ".env", LevelHomeEnv: ".env", LevelCloneEnv: ".env",
			}[level])
			values, err := ReadEnvFile(layer.file)
			if err != nil {
				return err
			}
			layer.env = values
		case "yaml":
			file := ManifestFile
			if level == LevelHomeYAML {
				file = HomeFile
			}
			layer.file = filepath.Join(dir, file)
			values, err := readYAMLKeys(layer.file)
			if err != nil {
				return err
			}
			layer.yaml = values
		}
		c.layers = append(c.layers, layer)
		return nil
	}
	if o.Workspace != "" {
		for _, step := range []struct {
			level Level
			kind  string
		}{{LevelWorkspaceEnvLocal, "env"}, {LevelWorkspaceEnv, "env"}, {LevelWorkspaceYAML, "yaml"}} {
			if err := add(step.level, o.Workspace, step.kind); err != nil {
				return nil, err
			}
		}
	}
	for _, step := range []struct {
		level Level
		kind  string
	}{{LevelHomeEnvLocal, "env"}, {LevelHomeEnv, "env"}, {LevelHomeYAML, "yaml"}} {
		if err := add(step.level, o.Home, step.kind); err != nil {
			return nil, err
		}
	}
	if filepath.Base(o.Home) == "workspaces" {
		if err := add(LevelCloneEnv, filepath.Dir(o.Home), "env"); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Get resolves one catalog key.
func (c *Config) Get(name string) (Value, error) {
	key, ok := LookupKey(name)
	if !ok {
		return Value{}, UnknownKeyError(name)
	}
	v := Value{Key: key.Name, Secret: key.Secret, Level: LevelDefault}
	if flag, ok := c.opts.Flags[key.Name]; ok && flag != "" {
		v.Value, v.Set, v.Level = flag, true, LevelFlag
		return v, nil
	}
	if env, ok := c.opts.Env(key.Env); ok && env != "" {
		v.Value, v.Set, v.Level = env, true, LevelEnvironment
		return v, nil
	}
	for _, layer := range c.layers {
		if layer.level == LevelCloneEnv && !key.cloneEnv {
			continue
		}
		var raw string
		var found bool
		if layer.env != nil {
			raw, found = layer.env[key.Env]
		} else if len(key.yamlPath) > 0 {
			raw, found = layer.yaml[key.Name]
		}
		if found && raw != "" {
			v.Value, v.Set, v.Level, v.File = raw, true, layer.level, layer.file
			return v, nil
		}
	}
	switch key.Name {
	case KeyServerAddr:
		v.Value, v.Set = DefaultAddr, true
	case KeyDatabaseHost:
		v.Value, v.Set = DefaultHost, true
	case KeyDatabasePort:
		v.Value, v.Set = DefaultPort, true
	case KeySecretsDir:
		if c.opts.Workspace != "" {
			v.Value, v.Set = DefaultSecretsDir(c.opts.Home, c.opts.Workspace), true
		}
	}
	return v, nil
}

// DefaultSecretsDir is where a Workspace keeps its secret key files when
// secrets.dir is unset: <home>/secrets/<slug>, outside the Workspace folder
// and so outside its backups, Git and the trash (ADR-0033, ADR-0042). The
// slug is the Workspace folder's name. A Workspace that already holds keys
// in the older <Workspace>/secrets folder and none at the new place keeps
// reading the old one; nothing is ever moved automatically.
func DefaultSecretsDir(home, workspaceDir string) string {
	fresh := filepath.Join(home, "secrets", filepath.Base(workspaceDir))
	older := filepath.Join(workspaceDir, "secrets")
	if _, err := os.Stat(fresh); err != nil {
		if info, err := os.Stat(older); err == nil && info.IsDir() {
			return older
		}
	}
	return fresh
}

// List resolves every catalog key, in catalog order.
func (c *Config) List() ([]Value, error) {
	out := make([]Value, 0, len(catalog))
	for _, k := range catalog {
		v, err := c.Get(k.Name)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// LegacyServerURL returns the legacy ATHENA_SERVER_URL value and the layer it
// came from. Set is false when no layer defines it. Its Value is the secret
// login; callers print only Display.
func (c *Config) LegacyServerURL() Value {
	v := Value{Key: ServerURLEnv, Secret: true, Level: LevelDefault}
	if env, ok := c.opts.Env(ServerURLEnv); ok && env != "" {
		v.Value, v.Set, v.Level = env, true, LevelEnvironment
		return v
	}
	for _, layer := range c.layers {
		if layer.env == nil || layer.level == LevelCloneEnv {
			continue
		}
		if raw := layer.env[ServerURLEnv]; raw != "" {
			v.Value, v.Set, v.Level, v.File = raw, true, layer.level, layer.file
			return v
		}
	}
	return v
}

// ServerURL builds the database server login for the driver, without a
// database name. A legacy ATHENA_SERVER_URL is used as it stands unless a
// database part is set at a layer that ranks above it; then that part
// replaces the matching piece. Without a URL the MariaDB login is built from
// database.host, port, user and password. PostgreSQL needs ATHENA_SERVER_URL.
func (c *Config) ServerURL(driver string) (string, error) {
	legacy := c.LegacyServerURL()
	if driver == DriverPostgres {
		if !legacy.Set {
			return "", fmt.Errorf("the PostgreSQL server login must be set in %s; separate database settings are MariaDB only", ServerURLEnv)
		}
		return legacy.Value, nil
	}
	if driver != "" && driver != DriverMariaDB {
		return "", fmt.Errorf("database driver %q is not supported; use mariadb or postgres", driver)
	}
	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(DefaultHost, DefaultPort)
	if legacy.Set {
		parsed, err := mysql.ParseDSN(legacy.Value)
		if err != nil {
			return "", fmt.Errorf("the server login in %s (%s) is not a valid MariaDB login", ServerURLEnv, legacy.Level)
		}
		cfg = parsed
	}
	parts := map[string]Value{}
	override := false
	for _, name := range []string{KeyDatabaseHost, KeyDatabasePort, KeyDatabaseUser, KeyDatabasePassword} {
		v, err := c.Get(name)
		if err != nil {
			return "", err
		}
		parts[name] = v
		if v.Set && v.Level != LevelDefault && (!legacy.Set || v.Level < legacy.Level) {
			override = true
		}
	}
	if legacy.Set && !override {
		return legacy.Value, nil
	}
	applies := func(v Value) bool {
		return v.Set && (!legacy.Set || (v.Level != LevelDefault && v.Level < legacy.Level))
	}
	host, port := DefaultHost, DefaultPort
	if legacy.Set {
		if h, p, err := net.SplitHostPort(cfg.Addr); err == nil {
			host, port = h, p
		}
	}
	if v := parts[KeyDatabaseHost]; applies(v) {
		host = v.Value
	}
	if v := parts[KeyDatabasePort]; applies(v) {
		if n, err := strconv.Atoi(v.Value); err != nil || n < 1 || n > 65535 {
			return "", fmt.Errorf("database.port (%s) must be a number from 1 to 65535", v.Level)
		}
		port = v.Value
	}
	cfg.Addr = net.JoinHostPort(host, port)
	if v := parts[KeyDatabaseUser]; applies(v) {
		cfg.User = v.Value
	}
	if v := parts[KeyDatabasePassword]; applies(v) {
		cfg.Passwd = v.Value
	}
	if cfg.User == "" {
		return "", errors.New("the database server login is not set; run athena init, or athena config set database.user and database.password")
	}
	return cfg.FormatDSN(), nil
}

// ServerURLFor loads the layered configuration and builds the login for a
// home, and for one Workspace in it when workspaceRoot is not empty.
func ServerURLFor(driver, home, workspaceRoot string) (string, error) {
	c, err := LoadConfig(ConfigOptions{Home: home, Workspace: workspaceRoot})
	if err != nil {
		return "", err
	}
	return c.ServerURL(driver)
}

// UnknownKeyError names the catalog keys.
func UnknownKeyError(name string) error {
	return fmt.Errorf("unknown setting %q; the settings are %s", name, strings.Join(KeyNames(), ", "))
}

// ValidateValue checks a value for a catalog key before it is written.
func ValidateValue(name, value string) error {
	key, ok := LookupKey(name)
	if !ok {
		return UnknownKeyError(name)
	}
	if value == "" {
		return fmt.Errorf("%s needs a value; use athena config unset to remove it", name)
	}
	if strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("%s cannot hold a line break", name)
	}
	if strings.Contains(value, "'") && strings.Contains(value, `"`) {
		return fmt.Errorf("%s cannot hold both quote characters", name)
	}
	switch key.Name {
	case KeyServerAddr:
		if _, port, err := net.SplitHostPort(value); err != nil || port == "" {
			return fmt.Errorf("%s must look like host:port, for example %s", name, DefaultAddr)
		}
	case KeyDatabasePort:
		if n, err := strconv.Atoi(value); err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("%s must be a number from 1 to 65535", name)
		}
	case KeyDatabaseHost, KeyDatabaseUser, KeyProvisionUser:
		if strings.ContainsAny(value, " \t") {
			return fmt.Errorf("%s cannot hold spaces", name)
		}
	case KeyServerHost:
		// Underscores are not valid in host names, so a slug such as
		// acme_trading must be written acme-trading.
		if len(value) > 253 || !hostNamePattern.MatchString(value) {
			return fmt.Errorf("%s must be a host name of lowercase letters, digits, hyphens and dots, for example honeygyde.localhost", name)
		}
	case KeyTelemetry:
		if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
			return fmt.Errorf("%s must be an http(s) URL such as http://127.0.0.1:4318", name)
		}
	}
	return nil
}

// ReadEnvFile reads KEY=value lines from one file. A missing file is empty.
// The process environment is not consulted.
func ReadEnvFile(path string) (map[string]string, error) {
	values := map[string]string{}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = unquoteEnv(strings.TrimSpace(value))
	}
	return values, scanner.Err()
}

func unquoteEnv(value string) string {
	if len(value) >= 2 && (value[0] == '\'' || value[0] == '"') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

// QuoteEnv returns value as it is written after KEY=. Plain values stay bare;
// others take a quote character they do not contain.
func QuoteEnv(value string) (string, error) {
	if strings.ContainsAny(value, "\r\n") {
		return "", errors.New("a value with a line break cannot be stored in an env file")
	}
	plain := value != ""
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_./:@%+,=-", r)) {
			plain = false
			break
		}
	}
	switch {
	case plain:
		return value, nil
	case !strings.Contains(value, "'"):
		return "'" + value + "'", nil
	case !strings.Contains(value, `"`):
		return `"` + value + `"`, nil
	}
	return "", errors.New("a value holding both quote characters cannot be stored in an env file")
}

// readYAMLKeys reads the catalog's YAML keys from a home or manifest file as
// strings. A missing file is empty.
func readYAMLKeys(path string) (map[string]string, error) {
	out := map[string]string{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, key := range catalog {
		if len(key.yamlPath) == 0 {
			continue
		}
		var cur any = root
		for _, part := range key.yamlPath {
			m, ok := cur.(map[string]any)
			if !ok {
				cur = nil
				break
			}
			cur = m[part]
		}
		if cur != nil {
			out[key.Name] = fmt.Sprint(cur)
		}
	}
	return out, nil
}

// SetTarget says which files a write at one level touches.
type SetTarget struct {
	// Dir is the Workspace root, or the home for a global write.
	Dir string
	// YAML is athena.yaml or athena-home.yaml in Dir.
	YAML string
}

// NewSetTarget returns the target for a Workspace root or, when global, a home.
func NewSetTarget(dir string, global bool) SetTarget {
	file := ManifestFile
	if global {
		file = HomeFile
	}
	return SetTarget{Dir: dir, YAML: filepath.Join(dir, file)}
}

// SetKey writes one catalog key at the target. A YAML key edits the YAML file
// in place so comments survive. An env key edits .env.local when the key
// already lives there, else .env, so the edit is never shadowed.
func SetKey(t SetTarget, name, value string) error {
	key, ok := LookupKey(name)
	if !ok {
		return UnknownKeyError(name)
	}
	if err := ValidateValue(name, value); err != nil {
		return err
	}
	if key.Store == StoreYAML {
		return editYAML(t.YAML, key.yamlPath, &value, key.Name == KeyDatabasePort)
	}
	return editEnv(envFileFor(t.Dir, key.Env), key.Env, &value)
}

// UnsetKey removes one catalog key at the target. It reports whether the key
// was defined there.
func UnsetKey(t SetTarget, name string) (bool, error) {
	key, ok := LookupKey(name)
	if !ok {
		return false, UnknownKeyError(name)
	}
	if key.Store == StoreYAML {
		before, err := readYAMLKeys(t.YAML)
		if err != nil {
			return false, err
		}
		if _, found := before[key.Name]; !found {
			return false, nil
		}
		return true, editYAML(t.YAML, key.yamlPath, nil, false)
	}
	removed := false
	for _, file := range []string{filepath.Join(t.Dir, ".env.local"), filepath.Join(t.Dir, ".env")} {
		values, err := ReadEnvFile(file)
		if err != nil {
			return false, err
		}
		if _, found := values[key.Env]; found {
			if err := editEnv(file, key.Env, nil); err != nil {
				return false, err
			}
			removed = true
		}
	}
	return removed, nil
}

// envFileFor picks the file a write for an env name goes to.
func envFileFor(dir, envName string) string {
	local := filepath.Join(dir, ".env.local")
	if values, err := ReadEnvFile(local); err == nil {
		if _, found := values[envName]; found {
			return local
		}
	}
	return filepath.Join(dir, ".env")
}

// editEnv sets or, when value is nil, removes one KEY line, keeping every
// other line. The file is replaced atomically with mode 0600.
func editEnv(path, name string, value *string) error {
	var lines []string
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		lines = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		if len(data) == 0 {
			lines = nil
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	var quoted string
	if value != nil {
		if quoted, err = QuoteEnv(*value); err != nil {
			return err
		}
	}
	out := make([]string, 0, len(lines)+1)
	written := false
	for _, line := range lines {
		key, _, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.TrimSpace(key) == name {
			if value != nil && !written {
				out = append(out, name+"="+quoted)
				written = true
			}
			continue
		}
		out = append(out, line)
	}
	if value != nil && !written {
		out = append(out, name+"="+quoted)
	}
	body := ""
	if len(out) > 0 {
		body = strings.Join(out, "\n") + "\n"
	}
	return atomicWrite(path, []byte(body), 0o600)
}

// editYAML sets or, when value is nil, removes the scalar at path in a YAML
// file by editing its node tree, so comments and order survive.
func editYAML(path string, keyPath []string, value *string, asInt bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s is not a YAML mapping", path)
	}
	node := doc.Content[0]
	for i, part := range keyPath {
		last := i == len(keyPath)-1
		idx := mapIndex(node, part)
		if last {
			switch {
			case value == nil && idx >= 0:
				node.Content = append(node.Content[:idx], node.Content[idx+2:]...)
			case value != nil && idx >= 0:
				node.Content[idx+1] = scalarNode(*value, asInt)
			case value != nil:
				node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: part}, scalarNode(*value, asInt))
			}
			continue
		}
		if idx < 0 {
			if value == nil {
				return nil
			}
			child := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: part}, child)
			node = child
			continue
		}
		next := node.Content[idx+1]
		if next.Kind != yaml.MappingNode {
			return fmt.Errorf("%s: %s is not a mapping", path, part)
		}
		node = next
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return err
	}
	return atomicWrite(path, out, mode)
}

func mapIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func scalarNode(value string, asInt bool) *yaml.Node {
	tag := "!!str"
	if asInt {
		tag = "!!int"
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
}

// atomicWrite writes a temporary file beside path and renames it into place.
func atomicWrite(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() { _ = os.Remove(name) }
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(name, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

// SortedValues orders values by key name, for stable JSON output.
func SortedValues(values []Value) []Value {
	out := append([]Value(nil), values...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
