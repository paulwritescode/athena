# Athena command line and configuration: a Frappe-style project root

Read-only investigation. No code, config or database was changed. Repo `athena-erp`, branch `main`, 2026-12-01. The live Gravitus home (`~/athena`) was listed by file name and key name only; no secret value was read or printed.

**Status words.** **Implemented** = true in the repo today. **Proposed** = my recommendation, not accepted by the sponsor, not to be written as settled anywhere. **Open** = a real choice for the sponsor, with a recommended answer in section 10. Nothing in this report is Accepted.

---

## 1. Executive summary and recommended model

**What is wrong.** `athena run` finds its home only by walking up from the current directory looking for `athena-home.yaml` (`workspace.FindHome`, `internal/workspace/workspace.go`). The home is `~/athena`, which is not an ancestor of `~/projects/duchess/athena-erp` or its `bin/`, so the walk reaches `/` and fails with `no Athena home found here or in any parent directory; run athena init first`. `make run` bypasses homes entirely: it sources the repo-root `.env.local`, requires `ATHENA_DATABASE_URL`, and runs `athena serve`, which connects to one hard-coded database name with no workspace identity. That database is stale (see 2.5), so the command fails. Two separate startup paths, two config sources, and neither works from the project root.

**What Frappe does that Athena should copy (verified from sources, section 3).**
1. A command run anywhere inside the bench finds the bench by walking up parents, then `chdir`s to its root.
2. One directory (`sites/`) holds shared config (`common_site_config.json`) plus one folder per site (`site_config.json`). That is already the shape of Athena's home (`athena-home.yaml` plus one folder per Workspace with `athena.yaml`). Athena has the right shape; it lacks a way to find it from the project root.
3. The site is chosen by `--site`, then the `FRAPPE_SITE` environment variable, then a `default_site` key in the common config (set by `bench use`). The old `currentsite.txt` pointer file is no longer read by current Frappe, which warns when it finds one. It is not the model to copy.
4. Secrets (`db_password`, `root_password`, `encryption_key`) live in those JSON files, outside git, never in the app repo.

**Recommended model (Proposed).**
- **Project root = bench.** The cloned repo, or any directory `athena init` was run in. Its home directory is `<root>/workspaces/` (the "sites" folder), ignored by git. `athena-home.yaml` inside it is the common config; `<root>/workspaces/<slug>/athena.yaml` is the per-Workspace config. No new marker file and no new vocabulary.
- **Discovery.** `--home`, then `ATHENA_HOME`, then walk up from the current directory (at each level accept `athena-home.yaml` there or `workspaces/athena-home.yaml` below it), then fall back to the user-level home `~/athena`. The fallback alone fixes the sponsor's failure with no file moved and keeps Gravitus untouched.
- **Workspace choice.** `--workspace`/`-w`, then the current directory when it is inside a Workspace folder (Implemented), then `ATHENA_WORKSPACE`, then the pointer written by `athena use <slug>`, then "the only Workspace" automatically, else a helpful list.
- **One env convention.** Non-secret settings in YAML, secrets in a `0600` `.env` beside each YAML file, any value overridable by a flag or a process environment variable. Legacy `.env.local` and `ATHENA_SERVER_URL` keep working.
- **Simple verbs.** `athena run`, `athena migrate` (bare = apply pending), `athena use`, `athena list`, `athena status`, `athena stop`, `athena config`, `athena backup`, `athena restore`, `athena drop`, `athena build`. Every current command keeps working. `make run` becomes a thin wrapper over `athena run`.

**Recommended first step.** Slice 1 (section 9): discovery fallback, single-Workspace auto-select, `ATHENA_WORKSPACE`, `athena use`, `athena list`, `athena status`. It is code-only, moves no data, and makes `athena run` work from the repo root for Gravitus.

---

## 2. Current state (Implemented)

### 2.1 Command surface (from `go run ./cmd/athena help`; registry in `cmd/athena/main.go: allCommands`)
Setup and run: `init`, `new`, `run`, `serve`, `migrate status|up`, `doctor`, `completion`, `version`, `help`. With no arguments in a terminal, an interactive menu opens (`cmd/athena/menu.go`).
Workspace work (all take `--workspace slug`, most `--json`): `record-types`, `records`, `expressions`, `security`, `user`, `role`, `access-log`, `files`, `workspace appearance|identity`, `notifications`, `ledger`, `post`, `settle`, `stock`, `jobs`, `events`, `sample update`, `secrets`, `inbox`, `attachments`, `search`, `import`, `export`, `lists`, `rsvp`, `rules`, `audit`.

| Command | Flags |
| --- | --- |
| `init [directory]` | `--host` (127.0.0.1), `--port` (3306), `--user`; password from `ATHENA_SERVER_PASSWORD` or a terminal prompt |
| `new [name]` | `--driver`, `--logo`, `--sample` |
| `run` | `--workspace`, `--addr` (127.0.0.1:3000) |
| `serve` | `--addr`, `--files-dir` (default `$ATHENA_FILES_DIR`) |
| `migrate status\|up` | `--workspace`, `--json`; `up` also `--to N`, `--dry-run`. Bare `athena migrate` prints usage only (`migrate.go: migrateCommand`). |
| `doctor` | `--workspace`, `--addr`, `--json` |

There is no `use`, `list`, `stop`, `status`, `config`, `backup`, `restore`, `drop`, `build` or `--home`. Stopping is `make stop` (`scripts/stop-athena.sh`, which uses `lsof`).

### 2.2 How the home and Workspace are found today
- `workspace.FindHome(dir)` walks up from the current directory. At each level it first renames a legacy `athena-workspace.yaml` (`UpgradeLegacyHome`), then checks for `athena-home.yaml`. No environment variable, no flag, no fallback.
- `workspace.Resolve(dir, slug)`: with `--workspace` it uses `<home>/<slug>`. Without it, it walks up from the current directory to the nearest `athena.yaml`, stopping at the home. In the home itself it fails with `this is the home, not a workspace; run from a workspace directory or pass --workspace <slug>`. It requires the Workspace to be a direct child of the home (symlink-safe via `EvalSymlinks`), validates `athena.yaml` (`id`, `name`, `slug`, `database.name == slug`, `schema_format_version <= 1`) and requires `slug == directory name`.
- `cmd/athena/main.go: resolveWorkspace` then loads env and builds the endpoint: `workspace.LoadEnv(<workspace>/.env.local, <home>/.env.local)` (earlier file wins; a variable already in the process environment beats every file; quotes stripped), `workspace.LoadHome`, `workspace.ParseEndpoint(driver, env["ATHENA_SERVER_URL"], manifest.Database.Name)`. `ParseEndpoint` refuses a URL that already contains a database name. Six call sites in `cmd/athena` use `FindHome`/`Resolve`/`resolveWorkspace`.
- `athena new` uses `FindHome(".")`, so it also only works inside a home. `athena init [dir]` makes `dir` (default the current directory) the home itself.
- `migrationTarget` (`migrate.go`) tries the Workspace first and falls back to `ATHENA_DATABASE_URL` when no `--workspace` is given and resolution failed. A failed home lookup can therefore end up on a different database without saying so.

### 2.3 Files on disk
| File | Written by | Content (names only) | Mode |
| --- | --- | --- | --- |
| `<home>/athena-home.yaml` | `workspace.InitHome` | `format_version`, `database.driver`, `database.credentials_env` | 0644 |
| `<home>/.env.local` | `InitHome` | `ATHENA_SERVER_URL` (a MariaDB DSN with user and password, no database name) | 0600 |
| `<home>/.gitignore` | `InitHome` | ignores `.env.local`, `.env.*.local` | 0644 |
| `<home>/<slug>/athena.yaml` | `stageFiles` | `id` (UUIDv7), `name`, `slug`, `schema_format_version`, `core_version`, `database.name` | 0644 |
| `<home>/<slug>/` extras | `stageFiles` | `AGENTS.md`, `README.md`, `.gitignore`, `.env.example`, `record_types/`, `storage/uploads/`; `git init` on `main` | |
| `<UserConfigDir>/athena/active.lock` | `workspace.Acquire` | JSON: workspace, root, addr, pid, started; held with `flock` | 0600 |

The live home `~/athena` has exactly this shape: `athena-home.yaml` (driver `mariadb`, `credentials_env: ATHENA_SERVER_URL`), `.env.local` (0600, key `ATHENA_SERVER_URL`), `.gitignore`, and one Workspace `gravitus/` (`athena.yaml`, `.git`, `brand`, `record_types`, `storage`). The lock is at `~/Library/Application Support/athena/active.lock` on macOS. The installed binary is `~/.local/bin/athena`; the repo also holds a built `./athena` (Mach-O, arm64) and `./bin/athena`.

### 2.4 Environment variables and config keys (names only)
| Name | Read by | Purpose |
| --- | --- | --- |
| `ATHENA_SERVER_URL` | `resolveWorkspace`, `newCommand` via `LoadEnv` | Server login DSN without a database; the only secret the home keeps |
| `ATHENA_SERVER_PASSWORD` | `initCommand` | Password for `init` without a prompt |
| `ATHENA_DATABASE_URL` | `serveCommand`, `migrationTarget`, `Makefile run/test` | Full DSN with a database name; the development path with no Workspace |
| `ATHENA_TEST_DATABASE_URL` | Go tests, `make test`, `scripts/e2e-*.sh` | Server for throwaway `test_athena_*` databases; defaults to `ATHENA_DATABASE_URL` |
| `ATHENA_FILES_DIR` | `serveCommand`, `make run` (defaults `.athena/files`) | Files page root for `serve` |
| `ATHENA_SECRETS_DIR` | `secrets`, `inbox`, `rsvp` (`keyDirEnv`) | Key directory |
| `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME` | `internal/telemetry` | Telemetry, off unless set |
| `ATHENA_BRUNO_BASE_URL`, `_USERNAME`, `_PASSWORD` | `make bruno-test` | API test runner |
| YAML keys | `athena-home.yaml`: `format_version`, `database.driver`, `database.credentials_env`. `athena.yaml`: `id`, `name`, `slug`, `schema_format_version`, `core_version`, `database.name` | |

The repo-root `.env.local` (0600) holds the keys `ATHENA_DATABASE_URL` and `OTEL_EXPORTER_OTLP_ENDPOINT`. `.env.example` documents `ATHENA_DATABASE_URL` and a commented `OTEL_EXPORTER_OTLP_ENDPOINT`. `.gitignore` already ignores `.env`, `.env.*` (except `.env.example`), `.athena/` and `bin/`.

### 2.5 Why each failure happens (observed)
- `athena run --workspace gravitus` from the repo root or `bin/`: `FindHome` walks `athena-erp`, `duchess`, `projects`, `iampaulking`, `/Users`, `/` and finds no marker. **The cause is discovery, not the Workspace.** From `~/athena` or `~/athena/gravitus` it works.
- `make run`: runs `web-build`, sources `.env.local`, then `go run ./cmd/athena serve`. I loaded the repo `.env.local` into a subshell and ran `athena doctor` (read-only; it prints the target as `mariadb/athena_erp`, not the DSN). Today's result: `cannot reach mariadb/athena_erp: dial tcp 127.0.0.1:3306: connect: connection refused`, so the migrations and realtime checks fail too. MariaDB was not accepting connections at the moment of the check. The sponsor reports the database named there was dropped; once the server is up that gives `Unknown database` (a row in the `getting-started.md` troubleshooting table). Either way the failure is structural: the file hard-codes a database name that no Workspace owns, and `serve` has no Workspace identity check.
- `doctor` and `migrate` from the repo root share the discovery defect (`resolveWorkspace` first, then the env fallback).

### 2.6 Other behavior the design must respect
- `workspace.Acquire` takes a per-user `flock`, so one Athena server runs per user across all homes (ADR-0004). `lock.go` uses `syscall.Flock` and `main.go` uses `syscall.SIGTERM`. `Flock` has no Windows implementation, so the CLI will not compile there (inferred from the code; not built here).
- The root `administrator` account is seeded at first server boot (`internal/server/server.go:127`, `kernel.go:77`). ADR-0018 (Accepted): its initial password is the database server password given at setup; if empty or weak, a random one is generated and logged once. Later rotation of the database password does not change it.
- `cmd/athena/readme_test.go` (`TestReadmeAgreesWithHelp`) fails when README commands and CLI help drift. `help_test.go` requires a usage line and an example block per command. `completion` is generated from the registry. New commands must satisfy those tests.
- `scripts/e2e-install.sh` runs `init -> new -> run` with a temp `HOME`, a temp home and a `test_athena_*` database. A user-level fallback to `~/athena` is derived from `HOME`, so those scripts stay hermetic.

---

## 3. The Frappe model, precisely

Sources: [Sites](https://docs.frappe.io/framework/user/en/basics/sites), [Configuration](https://docs.frappe.io/framework/user/en/basics/site_config), [Apps](https://docs.frappe.io/framework/user/en/guides/basics/apps), [What are Benches](https://docs.frappe.io/cloud/what-are-benches-and-bench-groups), [bench usage](https://github.com/frappe/bench/blob/develop/docs/commands_and_usage.md), `bench/cli.py`, `bench/utils/__init__.py`, `frappe/utils/bench_helper.py` (read from the `develop` branch on 2026-12-01).

**Bench root layout.** `apps/` (app code, one git repo each), `sites/` (config and sites), `config/` (generated nginx, supervisor and Redis configs, plus `config/pids`), `logs/`, `env/` (Python virtualenv), `Procfile`. `bench.utils.is_bench_directory` tests that `apps`, `sites`, `config`, `logs` and `config/pids` all exist.

**`sites/`.** `apps.txt` (apps that may be installed), `common_site_config.json` (bench-wide config), `assets/` (built JS and CSS), and one folder per site: `site_config.json`, `private/backups`, `private/files`, `public/files`, `locks/`, `task-logs/`.

**How a command finds the bench.** `bench/cli.py: change_working_directory` calls `find_parent_bench(cwd)` and changes into the bench root, so bench commands run from anywhere inside a bench directory. Framework commands run as a Python child process with `cwd = <bench>/sites`.

**How a command finds the site** (`frappe/utils/bench_helper.py: get_sites`): `--site all` means every site; `--site X` means X; otherwise the `FRAPPE_SITE` environment variable; otherwise `default_site` from the common config; otherwise none, and the command fails with "site not specified". `bench use X` sets `default_site` (inferred from the warning text in the same function). The legacy `sites/currentsite.txt` is no longer read; if present, Frappe prints a warning telling you to run `bench use`. For HTTP requests the site comes from the `Host` header or `X-Frappe-Site-Name`, which has no Athena analogue (one Workspace per process).

**Common versus site config.**
| `common_site_config.json` | `site_config.json` |
| --- | --- |
| `webserver_port`, `socketio_port`, `background_workers`, `gunicorn_workers`, `redis_cache`, `redis_queue`, `redis_socketio`, sentinel settings, `developer_mode`, `default_site`, `serve_default_site`, `dns_multitenant`, `frappe_user`, `root_password` (MariaDB root, bench-wide), `live_reload` | `db_name`, `db_password`, `admin_password`, `host_name`, `encryption_key`, `maintenance_mode`, per-site overrides of common keys |

Site config overrides common config; `frappe.conf` exposes the merged result. (`host_name` and `encryption_key` are from my knowledge of Frappe; the fetched docs show `db_name`, `db_password`, `admin_password` for the site file and the list above for the common file.)

**Secrets.** Stored in plain text in these JSON files, in `sites/`, which is outside every app's git repo, so nothing is committed. `bench new-site` generates the per-site database name and password. The docs call `site_config.json` important state that is backed up with the database. `bench set-config key value [-g]` writes the site file (or the common file with `-g`; not fetched, from memory). Weaknesses to avoid: values pass through the command line (shell history, process list) and nothing masks them on read.

**Switching sites.** `bench use <site>`, `FRAPPE_SITE=<site>`, or `bench --site <site> <command>`. `bench --site all migrate` loops over sites. `bench start` runs the `Procfile` in the foreground.

**Verbs.** `init`, `new-site`, `drop-site`, `use`, `start`, `--site x migrate`, `build`, `console`, `mariadb`, `backup`, `restore`, `get-app`, `install-app`, `uninstall-app`, `update`, `set-config`, `doctor`.

### Mapping to Athena

| Frappe element | Athena today | Athena proposed |
| --- | --- | --- |
| Bench (cloned dir) | none; a home is a bare dir anywhere | **Project root**: the repo or any dir that has `workspaces/` |
| `sites/` | the home dir | `<root>/workspaces/` (same shape, new location) |
| `common_site_config.json` | `athena-home.yaml` + home `.env.local` | `athena-home.yaml` (non-secret) + home `.env` (secret) |
| `site_config.json` | `athena.yaml` + optional Workspace `.env.local` | `athena.yaml` (identity, optional overrides) + Workspace `.env` |
| `default_site` (`bench use`) | none | `<home>/.current` pointer, written by `athena use` |
| `FRAPPE_SITE` | none | `ATHENA_WORKSPACE` |
| `--site x` / `--site all` | `--workspace slug` | `--workspace`/`-w slug`; `migrate --all` |
| walk up to find bench | walk up to `athena-home.yaml` only | walk up; accept `workspaces/athena-home.yaml`; `ATHENA_HOME`; fallback `~/athena` |
| `bench new-site` | `athena new` | `athena new` (unchanged) |
| `bench drop-site` | none | `athena drop <slug>` |
| `bench start` / Procfile | `athena run` (one process) | `athena run` |
| `bench build` | `make web-build`, `make build` | `athena build` (wraps make) |
| `bench mariadb` / `console` | none | `athena db shell` |
| `bench backup` / `restore` | none | `athena backup` / `athena restore` |
| `bench set-config` | none | `athena config set` (secrets via stdin, masked on read) |
| `bench doctor` | `athena doctor` | `athena doctor` (more checks) |
| `bench get-app` / `install-app` | none | `athena pack get` / `athena pack install` (later) |
| `bench update` | none | `athena update` (later) |
| `db_password`, `root_password` | inside the DSN in `.env.local` | `ATHENA_DB_PASSWORD` in `.env` (0600) |
| `encryption_key` | `internal/secrets` key files under `$ATHENA_SECRETS_DIR`, referenced by Record Types (ADR-0033) | unchanged; default directory `<workspace>/secrets/` (Open, Q9) |
| `admin_password` | root `administrator`, initial password = database password (ADR-0018) | unchanged |
| Redis, Procfile, supervisor, nginx | not used | not needed (single Go process) |

---

## 4. Proposed layout and configuration model (Proposed)

### 4.1 Layout
```
athena-erp/                      project root (the clone). Git tracks everything except:
  workspaces/                    HOME (the "sites" folder). Created by `athena init`. In .gitignore.
    athena-home.yaml             common config, non-secret      <- discovery marker
    .env                         common secrets, 0600
    .current                     one line: the current Workspace slug (written by `athena use`)
    .athena/                     runtime: logs, run state (future)
    gravitus/                    one Workspace (already a git repo of its own)
      athena.yaml                identity + optional overrides   <- Workspace marker
      .env                       Workspace secret overrides, 0600 (optional)
      record_types/ storage/ backups/ secrets/ ...
  .env                           project-level dev toggles only (OTEL_*, ATHENA_ADDR); no database keys
```
The user-level home `~/athena` (holding Gravitus today) stays valid as the last-resort fallback (4.3). Nothing in the proposal requires moving it.

Why `workspaces/` and not a root `athena.yaml`: `athena.yaml` already marks a Workspace, and `Resolve` walks up looking for it; a second meaning would make a project root look like a Workspace. `athena-home.yaml` already means "common config of Workspaces". Reusing it keeps the ADR-0008 vocabulary and the existing `LoadHome` code. Nested git repos are not a problem because `workspaces/` is ignored.

### 4.2 Config files

**`athena-home.yaml` (common, non-secret; extends the Implemented file, `format_version` stays 1, all new keys optional)**
```yaml
format_version: 1
database:
  driver: mariadb                      # Implemented
  credentials_env: ATHENA_SERVER_URL   # Implemented (legacy whole-DSN variable)
  host: 127.0.0.1                      # new
  port: 3306                           # new
  user: athena_app                     # new
server:
  addr: 127.0.0.1:3000                 # new; default for run and doctor
```
**`athena.yaml` (per Workspace).** Existing identity keys unchanged, plus optional overrides `database.host|port|user` and `server.addr`. The brief asks for view scope and branding here. Both live in the **database** today (`workspace_options`, migration 26; identity and appearance via `athena workspace identity|appearance`), so they stay there. Duplicating them in YAML would create two sources of truth. Encryption keys are referenced by name from Record Types and kept as files by `internal/secrets`; no YAML key is needed.

**`.env` (secret; home and Workspace levels)**
| Name | Meaning | Secret |
| --- | --- | --- |
| `ATHENA_DB_PASSWORD` | server login password (new) | yes |
| `ATHENA_SERVER_URL` | legacy whole DSN; still honoured; wins over the host/port/user/password parts at the same level | yes |
| `ATHENA_SECRETS_DIR` | key directory | no, path only |
| `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME` | telemetry | no |
| `ATHENA_ADDR`, `ATHENA_FILES_DIR` | listen address, files directory | no |

Names use uppercase letters, digits and underscores (the clig.dev portability rule). `ATHENA_DATABASE_URL` is **not** a `.env` setting any more (see 4.5).

### 4.3 Discovery of the home (Proposed)
1. `--home dir` (new flag, every command).
2. `ATHENA_HOME` (new). It names the home directory itself.
3. Walk up from the current directory, nearest first. At each directory `D`: if `D/athena-home.yaml` exists, the home is `D` (Implemented rule); else if `D/workspaces/athena-home.yaml` exists, the home is `D/workspaces` (new; this makes the repo root and `bin/` work). The legacy `athena-workspace.yaml` upgrade still runs.
4. The user-level default home, `$HOME/athena` (`%USERPROFILE%\athena` on Windows), when it contains `athena-home.yaml`. Printed as a note: `using the user-level home ~/athena`.
5. Otherwise fail with the next command: `no Athena home found from <cwd>. Run "athena init" here to create ./workspaces, or set ATHENA_HOME, or pass --home.`
`athena status` and `athena doctor` always say which rule matched.

### 4.4 Choosing the Workspace (Proposed)
1. `--workspace slug` / `-w slug`.
2. The current directory is inside a Workspace folder (Implemented walk-up). It ranks above the environment variable because it is unambiguous and matches any relative paths the command uses. If `ATHENA_WORKSPACE` names a different slug, print one line: `note: ATHENA_WORKSPACE=x ignored, working inside y`.
3. `ATHENA_WORKSPACE`.
4. `<home>/.current` (written by `athena use`). If it names a missing Workspace: `the current workspace "x" no longer exists in <home>; run athena use <slug>`.
5. Exactly one Workspace in the home: use it and print `using the only workspace: gravitus`.
6. Several, none selected: fail listing them (`gravitus, circle_space`) and say `run: athena use <slug>`.
7. None: `no workspaces in <home>. Create one: athena new "Name"`.
Frappe's order is flag, environment, default key; step 2 is the only difference and exists because Athena already supports it.

### 4.5 One `.env` convention and precedence (Proposed)
Highest wins, per setting:
1. Command flag.
2. Process environment (shell export, CI).
3. Workspace `.env.local`, then Workspace `.env`.
4. Workspace `athena.yaml`.
5. Home `.env.local`, then home `.env`.
6. Home `athena-home.yaml`.
7. Project-root `.env` (only the non-database toggles listed above).
8. Built-in defaults (`127.0.0.1:3000`, port 3306, driver mariadb).

This follows clig.dev (flags, then the shell's environment, then project-level configuration such as `.env`, then user-level, then system-wide) and Docker Compose (the shell environment beats `.env` files), with Frappe's more-specific-wins rule between Workspace and home. `.env.local` over `.env` within one directory is the common convention and keeps every existing file winning, so nothing changes for Gravitus. New files are written as `.env`; `doctor` reports the legacy name as a warning, never an error.

Twelve-Factor says config belongs in environment variables and warns that config files are easy to commit by mistake and tend to be scattered ([12factor.net/config](https://12factor.net/config)). The model respects that: every value can be set through the environment, secrets are never in YAML, and `athena config list --sources` shows where each value came from, which answers the scattering warning.

`ATHENA_DATABASE_URL`: in a resolved Workspace it is ignored with a warning (`ATHENA_DATABASE_URL is set but a workspace is in use; it is ignored. Remove it from .env.local`). It is read only by the deprecated `athena serve` and, for tests, as a fallback for `ATHENA_TEST_DATABASE_URL`.

**This fixes the stale-database problem by design.** A Workspace's database name comes only from its `athena.yaml` (`database.name == slug`, validated), never from an env file, and the server already checks the database's `athena_workspace` ID against `athena.yaml`.

### 4.6 Zero, one, several Workspaces
Zero: `athena run` prints `No workspace yet. Create one with: athena new "Company name"` and exits 1. One: used automatically, with a note. Several: pointer, or fail with the list. `athena new` makes the new Workspace current only when it is the first, and never switches an existing pointer.

### 4.7 Migration from today's files
No file is rewritten automatically. `~/athena` (home with `.env.local` holding `ATHENA_SERVER_URL`) keeps working through the user-level fallback and the legacy names in 4.5. Optional, with consent: `athena config migrate` copies `.env.local` to `.env`, adds `host`/`port`/`user` to the YAML parsed from the DSN, and leaves the old file until the user deletes it. To use Gravitus from the project root **without moving it**: `export ATHENA_HOME=~/athena`, or `ln -s ~/athena ./workspaces`. `Resolve` already resolves the home through `EvalSymlinks` before checking that a Workspace is its direct child, so a symlinked home should work; a test must prove it.

---

## 5. Proposed command set (Proposed unless marked Implemented)

Global flags on every Workspace-aware command: `--home dir`, `--workspace slug` / `-w slug` (`--workspace` Implemented; `-w` and `--home` new), and `--json` where it exists today. Every command prints which home and Workspace it used, on stderr, when they were chosen implicitly.

### Setup
| Syntax | Purpose | Example |
| --- | --- | --- |
| `athena init [--user u] [--host h] [--port p] [--password-stdin] [--home dir]` | Create `./workspaces` with `athena-home.yaml`, `.env` (0600) and `.gitignore`; test the server login. A directory argument keeps today's meaning (that directory becomes the home). | `athena init --user athena_app` |
| `athena new [name] [--sample s] [--logo f]` | Create a Workspace and its database (Implemented). The first Workspace becomes current. | `athena new "Acme Trading"` |
| `athena use <slug>` | Set the current Workspace (`<home>/.current`). | `athena use gravitus` |
| `athena list [--json]` | List Workspaces: slug, name, database, current marker, running marker. | `athena list` |
| `athena drop <slug> [--no-backup]` | Drop the database and move the folder to `<home>/.trash/`. Backs up first, asks for the slug typed back, refuses without a terminal. | `athena drop old_demo` |
| `athena status [--json]` | Show home and why it matched, Workspace and why, database name, count of pending migrations, running server and address. Read-only. | `athena status` |

### Run
| Syntax | Purpose | Example |
| --- | --- | --- |
| `athena run [--addr host:port] [-w slug]` | Serve the chosen Workspace in the foreground. Works from anywhere inside the project root. | `athena run` |
| `athena stop` | Stop the running server through the lock file's pid (replaces `scripts/stop-athena.sh`). | `athena stop` |
| `athena db shell` | Open `mariadb` on the Workspace database; credentials passed by a temporary `0600` defaults file, never argv. | `athena db shell` |

`--dev` is **not proposed**: the UI is embedded at compile time, so a runtime dev flag has nothing to switch (Q8). `restart` and `--detach` come later because they need log and pid files and Windows work (slice 8). `console` has no Athena meaning; `athena expressions eval` and `athena db shell` cover the use cases.

### Data
| Syntax | Purpose | Example |
| --- | --- | --- |
| `athena migrate [up] [--all] [--to N] [--dry-run] [--json]` | Apply pending system migrations. Bare `migrate` equals `migrate up`, as `bench migrate` does. `--all` runs every Workspace in the home, stops at the first failure and exits non-zero. | `athena migrate --all` |
| `athena migrate status` | List migrations; writes nothing (Implemented). | `athena migrate status` |
| `athena backup [--out dir] [--with-files]` | `mariadb-dump --single-transaction` to `<workspace>/backups/<slug>-<UTC>.sql.gz` plus a copy of `athena.yaml`; `--with-files` adds `storage/uploads`. | `athena backup` |
| `athena restore <file>` | Restore into an empty database only; checks the dumped `athena_workspace` ID against `athena.yaml`; typed confirmation. | `athena restore backups/gravitus-20261201.sql.gz` |
| `athena export` / `athena import` | Record-level CSV/JSON (Implemented, unchanged). | `athena export customer --format csv` |

### Build (source checkout only)
| Syntax | Purpose | Example |
| --- | --- | --- |
| `athena build [web\|binary]` | Wrap `make web-build` / `make build`; fails with a clear message outside a checkout. | `athena build` |

### Config
| Syntax | Purpose | Example |
| --- | --- | --- |
| `athena config list [--sources] [--json]` | All known keys with value and source; secrets show `********`. | `athena config list --sources` |
| `athena config get <key> [--reveal]` | One value; a secret prints only with `--reveal` and only on a terminal. | `athena config get server.addr` |
| `athena config set <key> [value] [--global]` | Write YAML for non-secrets and `.env` (0600) for secrets. Secrets are read from stdin or a prompt, never as an argument. `--global` = home level; default = current Workspace. Keys come from a closed list so a typo errors. | `athena config set server.addr 127.0.0.1:3100 --global` |
| `athena config unset <key>` | Remove a key. | `athena config unset server.addr` |
| `athena config migrate` | Opt-in copy of legacy files to the new layout (4.7). | `athena config migrate` |

### Diagnostics
`athena doctor` (Implemented) gains the checks in 6.4.

### Packs and extensions (placeholders; section 8)
`athena pack get|install|update|list|remove`, `athena extension add|enable|list`, `athena update`. Not part of this work.

### Deprecation and alias table
| Old | New | Policy |
| --- | --- | --- |
| `athena run --workspace x` (from a home) | same | Kept |
| `athena migrate status`, `migrate up ...` | same; bare `migrate` newly means `up` | Kept |
| `athena serve` | `athena run` | Prints `serve is deprecated; use athena run` and works for two releases; removed together with `ATHENA_DATABASE_URL` support. Removal needs sponsor acceptance (Q11). |
| `ATHENA_DATABASE_URL` (non-test) | none; use a Workspace | Ignored with a warning when a Workspace resolves; removed with `serve` |
| `ATHENA_SERVER_URL`, `.env.local` | `ATHENA_DB_PASSWORD` + YAML host/port/user, `.env` | Read; `doctor` warns |
| `athena init` with no argument (cwd becomes the home) | creates `./workspaces` | Behavior change for new setups; `athena init .` keeps the old meaning; changelog entry |
| `make stop`, `scripts/stop-athena.sh` | `athena stop` | Script kept one release, then deleted |
| `make run` | `make web-build && go run ./cmd/athena run` | Wrapper |

### Makefile (Proposed)
`run` becomes `web-build` then `go run ./cmd/athena run $(ARGS)`; the `.env.local` sourcing and the `ATHENA_DATABASE_URL is not set` check are deleted. `stop` calls `athena stop`. `restart` stays stop plus run. `test` keeps `ATHENA_TEST_DATABASE_URL`; its fallback to `ATHENA_DATABASE_URL` is replaced by the server DSN from the resolved home (Q10), because tests create their own `test_athena_*` databases and need a server login, not a named database. `build`, `generate` and `telemetry` stay, except the telemetry message tells users to put `OTEL_EXPORTER_OTLP_ENDPOINT` in `.env`.

---

## 6. Secrets and safety (Proposed)

6.1 **Permissions.** `.env` files are created `0600` and new homes `0700`; `athena.yaml` stays `0644` (no secrets). On Windows mode bits do nothing; files under the user profile are private by default and `doctor` skips the mode check there.

6.2 **Never print.** No command prints a password, DSN or secret value, including in `--json`, `status`, `doctor`, errors and logs. `doctor` already prints `driver/database` instead of the DSN (`doctorTargetLabel`), and `migrationTarget` already says only `invalid database URL`. `config list` masks by key name (`*PASSWORD*`, `*SECRET*`, `*TOKEN*`, `*KEY*`, `*_URL`). A test captures the output of every config command and searches it for a fixture secret.

6.3 **Secrets enter by stdin or prompt.** `config set`, `init --password-stdin`, `ATHENA_SERVER_PASSWORD` (existing). Never as an argument (shell history, `ps`).

6.4 **`doctor` additions.** Home found and by which rule; Workspace chosen and by which rule; `.env` and `.env.local` mode no wider than 0600 (non-Windows); legacy file names; repo-root `.env.local` containing `ATHENA_DATABASE_URL` while Workspaces exist; `.gitignore` covers `workspaces/` and `.env`; Workspace database exists and its `athena_workspace` ID equals `athena.yaml`; lock holder and pid; `ATHENA_WORKSPACE` or `ATHENA_HOME` pointing at nothing.

6.5 **`.gitignore`.** Add `/workspaces/` to the repo `.gitignore` (`.env`, `.env.*`, `bin/`, `.athena/` are already ignored). `InitHome` writes `.env`, `.env.local`, `.env.*.local`, `.current`, `.trash/` and `.athena/` into the home's `.gitignore`.

6.6 **Administrator password (ADR-0018, Accepted).** Unchanged. At first boot after migrations the root `administrator` gets the database server password given at setup (now `ATHENA_DB_PASSWORD`, or the password inside a legacy DSN), or a generated one printed once. `athena new` prints the hint: `Sign in as administrator with the database password you gave athena init.` Changing `.env` later does not change the administrator password. If a per-Workspace database user is ever added (ADR-0004 lists it as not done), the ADR-0018 wording "database server password" needs an amendment (Q6).

6.7 **Safe-command classes for AI agents** (to go in `docs/guides/cli-and-ai.md`):
- Read-only, safe to run unasked: `status`, `list`, `doctor`, `migrate status`, `config list`, `config get` (non-secret), `version`, `help`, and the `list`/`show` verbs of other commands.
- Changes state, run only when asked, then say what changed: `new`, `use`, `migrate`, `config set|unset`, `backup`, record/user/role writes, `import`.
- Destructive or hard to reverse, need explicit user approval each time and never `--yes` on the user's behalf: `drop`, `restore`, `rm`/`delete` verbs, `sample update` on a real Workspace.
- Never: print or paste `.env` contents, pass a password as an argument, use `config get --reveal`, pick a Workspace the user did not name when more than one exists, or run tests against `~/athena`.

---

## 7. Windows, macOS, Linux

| Item | macOS | Linux | Windows |
| --- | --- | --- | --- |
| Project-local home `<root>/workspaces` | same | same | same (`filepath` handles separators) |
| User-level fallback home | `~/athena` | `~/athena` | `%USERPROFILE%\athena` |
| Lock file today (`os.UserConfigDir`) | `~/Library/Application Support/athena/active.lock` | `$XDG_CONFIG_HOME` or `~/.config/athena/active.lock` | `%AppData%\athena\active.lock` |
| `flock`, `SIGTERM` | works | works | `syscall.Flock` unavailable; needs a `lock_windows.go` (`LockFileEx` through `golang.org/x/sys/windows`) and `os.Interrupt` only |
| `0600` | enforced | enforced | not meaningful; skip the check |
| `make`, `lsof` | present | present | absent; `athena stop` and `athena build` must not depend on them (`build` can call `pnpm` and `go` directly) |

**Decision (Proposed): keep a user-level default home** as the last discovery step. It fixes the reported failure with no data moved, `getting-started.md` already documents `~/athena`, and Gravitus lives there. The cost: a hermetic test or script must override `HOME` (the e2e scripts already do). Not adopted: a user-level config file such as `~/.config/athena/config.yaml`; clig.dev recommends XDG for user config, but nothing user-level needs storing yet. If one is added later it goes in `$XDG_CONFIG_HOME/athena` (`%AppData%\athena` on Windows). The lock is runtime state, not config. Moving it into the home (`<home>/.athena/run.lock`) matches Frappe's per-site `locks/`, but it changes the ADR-0004 rule "one running Workspace per user" (Q7). The Windows port is its own slice (8), not a prerequisite.

---

## 8. Packaging for the next steps

`.agents/tasks/packs-design/report.md` (rev 2; sponsor chose mapping A plus code-carrying apps, mechanisms still Proposed) maps Pack = declarative app, Extension = compiled code app, Workspace = site, home plus binary = bench. This layout supports it without change:
- `athena pack get <git-url|name>` downloads a Pack into a home-level cache `<home>/packs/<name>/` (the `apps/` analogue, shared by every Workspace in that home). `athena pack install <name> [-w slug]` installs it into the chosen Workspace with a plan, a backup and a journal. Same verbs, same `-w`, same `--dry-run` and `--json`.
- Installed Packs are Workspace state (database), like Frappe's "Installed Applications" per site. Available Packs are home state (`packs/`).
- `athena extension add <module>` edits `<home>/extensions.yaml`, and `athena build` writes a custom binary to `<root>/bin/athena`. `athena update` equals pull, build, `migrate --all`, like `bench update`.
- Discovery and Workspace choice live once in `internal/workspace`, so new commands inherit `--home`, `-w`, the `ATHENA_*` variables and the precedence rules. Pack commands need no layout decision of their own.

---

## 9. Slice plan

Every slice ends with `go vet ./... && go test ./cmd/athena ./internal/workspace`, and `make test` before commit.

**Slice 0: decision and docs (no code).** New `docs/decisions/adr-0042-project-root-and-configuration.md` (Proposed; amends ADR-0004's home location and ADR-0008's wording; follows `adr-template.md`). Add it to `docs/decisions/decision-log.md` and `docs/README.md`. Mark every choice in sections 4 and 5 Proposed and the questions in section 10 Open.

**Slice 1: find the home and the Workspace.** Fixes the reported failure.
- Files: new `internal/workspace/locate.go` (`Locate(opts)` returning the home and which rule matched; `FindHome` becomes a thin caller); `internal/workspace/workspace.go` (`Resolve` takes the choice order in 4.4); new `cmd/athena/use.go` (`use`, `list`, `status`); `cmd/athena/main.go` (a shared `--home`/`-w` flag helper used by the six `FindHome`/`Resolve` call sites, registry entries, usage text); `internal/workspace/create.go` (write `.current` for the first Workspace).
- Tests (`internal/workspace/locate_test.go`, table-driven, `t.TempDir()` and `t.Setenv("HOME", ...)`): home at an ancestor; `workspaces/` at an ancestor; nearest wins over farther; `--home` beats `ATHENA_HOME` beats the walk beats the fallback; the fallback applies only when `~/athena/athena-home.yaml` exists and follows an overridden `HOME`; the none case gives the "run athena init" message; legacy `athena-workspace.yaml` is still upgraded; a symlinked `workspaces -> elsewhere` is accepted and a Workspace symlinked out of its home is refused. Workspace choice table: flag; cwd inside; env; pointer; pointer to a missing Workspace; single; several; none; env-versus-cwd note. Output tests: `status` and `list` never print a DSN.
- Verify: `go test ./internal/workspace ./cmd/athena -run 'Locate|Choose|Use|List|Status'`, then `TestReadmeAgreesWithHelp`, the help tests and the completion tests. Manual, without touching Gravitus data: from the repo root run `athena status` with `ATHENA_HOME` pointing at a throwaway home.
- Gravitus: read-only use; `athena status` and `athena list` from the repo root must show `gravitus` via the fallback.

**Slice 2: config layering and `athena config`.**
- Files: new `internal/workspace/config.go` (layered loader returning value plus source, closed key catalog, masking); `internal/workspace/workspace.go` (`HomeDatabase` gains `Host`, `Port`, `User`; the home gains `Server.Addr`); the `ParseEndpoint` caller builds a DSN from the parts and `ATHENA_DB_PASSWORD` when `ATHENA_SERVER_URL` is absent; `internal/workspace/create.go` (`InitHome` writes `.env` and the new YAML keys); new `cmd/athena/config.go`; `initCommand` (`--password-stdin`, `./workspaces` default).
- Tests: precedence matrix over all eight levels for one key; `.env.local` beats `.env`; process env beats files; a legacy `ATHENA_SERVER_URL`-only home resolves exactly as today (reuse the cases in `endpoint_test.go`); `config list --json` contains no fixture secret; `config set` of a secret from stdin writes mode 0600 and never echoes; unknown key rejected; the project-root `.env` cannot supply `ATHENA_SERVER_URL` or `ATHENA_DATABASE_URL`; YAML comments survive `config set`.
- Verify: `go test ./internal/workspace ./cmd/athena`.

**Slice 3: bare simple commands and `make` wrappers.**
- Files: `cmd/athena/migrate.go` (bare means up; `--all`; drop the silent `ATHENA_DATABASE_URL` fallback when a home exists); `cmd/athena/main.go` (`run` reads `server.addr`; `serve` deprecation note; `stop`); `internal/workspace/lock.go` (`ReadActive`); `Makefile` (`run`, `stop`, `restart`, `test` fallback); `.env.example` (OTEL and test URL only); `.gitignore` (`/workspaces/`); delete `scripts/stop-athena.sh` after one release.
- Tests: `migrate --all` over two throwaway Workspaces (MariaDB tests, `ATHENA_TEST_DATABASE_URL`) stops at the first failure; bare `migrate` equals `up`; `stop` with no lock says it is not running; `make -n run` output contains `athena run` and no `.env.local`.
- Verify: `make test`; `make run` from the repo root with a throwaway home (`ATHENA_HOME`) serves `/healthz`.

**Slice 4: doctor and safety.** New checks (6.4), `.gitignore` check, mode check, legacy-name warnings. Tests extend `cmd/athena/doctor_test.go`. Verify: `go test ./cmd/athena -run Doctor`.

**Slice 5: backup, restore, drop, `db shell`.** New `cmd/athena/backup.go`; shells out to `mariadb-dump` and `mariadb` with a temporary `0600` defaults-extra-file (never argv, never the environment). Tests: the child's argv and environment never contain the fixture password; restore refuses a non-empty database and an ID mismatch; drop refuses without a terminal and without the typed slug; round trip on a throwaway database.

**Slice 6: `athena build`, menu, completion, e2e scripts.** Update `scripts/e2e-install.sh` and `e2e-cli.sh` to also run the project-root flow (`init` in a temp root, `new`, `run` from a subdirectory, `use`, `migrate`, `stop`). Verify: `make build && ./scripts/e2e-install.sh`.

**Slice 7: documentation sweep (do it with each slice; it must finish before release).**
- `AGENTS.md`: "Runtime shape" and "Data" bullets (home location, discovery, env names), the deprecation of `athena serve` and `ATHENA_DATABASE_URL`, the Proposed ADR number.
- `README.md` quick start becomes `athena init`, `athena new "Name"`, `athena run`. `docs/guides/getting-started.md` sections 5 to 9 and the troubleshooting table (replace the `make run` advice on the `Unknown database` row). `docs/guides/cli-and-ai.md` (safe-command classes from 6.7, new verbs, run `athena status` first). `docs/guides/operations-reference.md`, `docs/architecture/overview.md`, `CHANGELOG.md`.
- `TestReadmeAgreesWithHelp` enforces README and help agreement.

**Slice 8 (later): Windows port, `--detach` and `restart`, per-home lock, Pack and extension verbs.**

### Risks
| Risk | Mitigation |
| --- | --- |
| The `~/athena` fallback runs the wrong Workspace for a developer with several | Print home and Workspace on every implicit choice; "only Workspace" applies only when exactly one exists; several fail with a list |
| Tests or scripts accidentally use the real `~/athena` | Test helpers set `HOME`/`USERPROFILE` to a temp dir; a guard test fails if `Locate` returns the real home under `go test` |
| Silent change of the `athena init` default | Documented in the deprecation table; the directory argument keeps the old meaning; changelog entry |
| `workspaces/` inside the repo mixes Workspace repos into the project tree | Ignored by git; each Workspace already has its own repo |
| Two sources for one key (`ATHENA_SERVER_URL` and the parts) confuse people | `config list --sources`; the whole-DSN variable wins at its own level and is reported as legacy |
| `config set` rewrites YAML and loses comments | Use the `yaml.v3` Node round trip; test that comments survive |
| `drop` and `restore` lose data | Backup first by default, typed slug, terminal required, no `--yes` for AI |
| The per-user lock blocks a dev Workspace while Gravitus runs | Unchanged ADR-0004 rule; `status` names the holder; Q7 |
| `.current` goes stale after a Workspace is dropped | `drop` clears it; the 4.4 step 4 error is explicit |

### Compatibility plan for the live Gravitus home
1. No code path writes into `~/athena` unless the user runs a write command that names it.
2. Slice 1 reads `~/athena` through the user-level fallback and the unchanged file names. Run its first release read-only (`athena status`, `athena list`, `athena migrate status`) before any `run`.
3. Nothing is moved, renamed or converted. `config migrate` is opt-in and copies.
4. Back up before the first `athena migrate` after upgrading (`mariadb-dump --single-transaction gravitus`; the Workspace README template documents it). No schema change is part of this work, so no system migration number is consumed.
5. Existing tests that build temp homes (`workspace_test.go`, `endpoint_test.go`, `scripts/e2e-install.sh`) stay green because the old marker, env names and precedence are kept.

---

## 10. Open questions for the sponsor (each with a recommended answer)

| # | Question | Recommended answer |
| --- | --- | --- |
| Q1 | Is `<root>/workspaces/` the right project-local home, or a different folder name, or the repo root itself? | `workspaces/`, ignored by git. Reuses `athena-home.yaml`; no root `athena.yaml`. |
| Q2 | Keep `~/athena` as a last-resort fallback? | Yes. Fixes the reported failure with no file moved and protects Gravitus. |
| Q3 | Current-Workspace pointer: a `.current` file, or a `default_workspace` key in `athena-home.yaml` as Frappe does now? | `.current` (state, not config; no YAML rewrite). Either is a one-line change. Frappe dropped `currentsite.txt` because a hidden file silently picked the site, so `status` must always say why a Workspace was chosen. |
| Q4 | Precedence between "inside a Workspace folder" and `ATHENA_WORKSPACE`? | Folder wins, with a one-line note on conflict. |
| Q5 | `.env` or keep `.env.local` as the only name? | Read both, write `.env`, warn on the legacy name. |
| Q6 | Add per-Workspace database users (Frappe makes one per site)? If yes, ADR-0018's "database server password" needs an amendment. | Not now. One server login per home; revisit with hosting. |
| Q7 | One running Workspace per user (today), or one per home? | Keep per user for now; move the lock into the home in slice 8 only if you want a dev and a live Workspace running side by side. |
| Q8 | Add `athena run --dev` (Vite dev server)? | No. The UI is embedded at build time; use `make run` (rebuilds) until a real need exists. |
| Q9 | Default key directory for `ATHENA_SECRETS_DIR` | `<workspace>/secrets/` (already ignored by the Workspace `.gitignore` template). |
| Q10 | `make test` fallback when `ATHENA_TEST_DATABASE_URL` is unset | Use the home's server DSN; skip with a message when there is none. Remove the `ATHENA_DATABASE_URL` fallback. |
| Q11 | Remove `athena serve` and `ATHENA_DATABASE_URL` after two releases? | Yes, once the project-root flow has shipped and the e2e scripts pass. |
| Q12 | ADR number for this decision | ADR-0042, Proposed. |
| Q13 | Add a one-shot `athena setup` (init, new, migrate, run)? | Not now; `init`, `new`, `run` is three short commands. |

---

## Sources
- Frappe: [Sites](https://docs.frappe.io/framework/user/en/basics/sites); [Configuration (site and common site config)](https://docs.frappe.io/framework/user/en/basics/site_config); [Apps](https://docs.frappe.io/framework/user/en/guides/basics/apps); [What are Benches and Bench Groups](https://docs.frappe.io/cloud/what-are-benches-and-bench-groups); [bench commands and usage](https://raw.githubusercontent.com/frappe/bench/develop/docs/commands_and_usage.md); [bench cli.py](https://raw.githubusercontent.com/frappe/bench/develop/bench/cli.py) (walk-up and chdir); [bench utils](https://raw.githubusercontent.com/frappe/bench/develop/bench/utils/__init__.py) (`is_bench_directory`); [frappe bench_helper.py](https://raw.githubusercontent.com/frappe/frappe/develop/frappe/utils/bench_helper.py) (`--site`, `FRAPPE_SITE`, `default_site`, `currentsite.txt` warning).
- Not verified from a fetched source: the exact behavior of `bench set-config` and `bench use`, and the `host_name` and `encryption_key` site keys (from memory). The `bench use` to `default_site` link is inferred from the warning text in `bench_helper.py`.
- CLI design: [clig.dev, Configuration and Environment variables](https://clig.dev/) (precedence list, XDG, `.env` for project config, env-name rules); [The Twelve-Factor App, III Config](https://12factor.net/config); [Docker Compose environment variable precedence](https://docs.docker.com/compose/how-tos/environment-variables/envvars-precedence/) (shell beats `.env`; project-directory `.env`).
- Repo evidence: `cmd/athena/main.go`, `migrate.go`, `doctor.go`, `secrets.go`; `internal/workspace/{workspace,create,lock,legacy,templates}.go`; `Makefile`; `.env.example`; `.gitignore`; `scripts/stop-athena.sh`; `scripts/e2e-install.sh`; `docs/decisions/adr-0004-project-per-database.md`; `adr-0018-workspace-root-administrator.md`; `docs/guides/getting-started.md`; `.agents/tasks/packs-design/report.md`.
- Not read in full: ADR-0008 and ADR-0019 bodies, `docs/guides/operations-reference.md`, `docs/architecture/overview.md`, `README.md`, `docs/guides/cli-and-ai.md`. They were checked only through the `AGENTS.md` summaries and grep. Confirm the doc-update list in slice 7 against them when slice 0 is written.

Content from web sources was rephrased for compliance with licensing restrictions.
