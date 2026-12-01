# Secrets, live-home and confirmation review of the cli-redesign branch

Read-only, static review of `git diff 43242b8..HEAD` in the cli-redesign worktree (65 files, plus `scripts/e2e-cli.sh` and `scripts/e2e-install.sh`). No code was changed. I did not run the branch binary against `~/athena`; the environment blocked that, so the legacy-name checks (item 4) rest on code and test reading only.

The product code handles credentials well: the server login reaches `mariadb`/`mariadb-dump` through a 0600 option file in a 0700 temp directory with a filtered child environment, secrets are masked in `config list`/`get` and JSON, and `init`/`config set` read passwords from stdin or a prompt. The problems are in the e2e scripts and in the test setup, which handle the real live database password carelessly. **Verdict**: NEEDS_CHANGES

Watch for: (a) the e2e scripts put the live database password in argv (confirmed), (b) `testdb` now loads the live home's login into the test process environment, which child processes inherit (confirmed), (c) the default `secrets.dir` moved inside the Workspace folder (confirmed).

## High-level view

Credential handling in `cmd/athena` is sound. The option-file approach in `dbclient.go` keeps the password out of argv and out of the child environment, files are written 0600, and secret values are masked everywhere the CLI prints settings. No code path prints, logs or returns a DSN or password in what I traced.

The e2e scripts are the weak point. They read the live password out of `~/athena` and then pass it as an argument to `sh -c` and to `athena config set`, which exposes it in the process list for the length of those commands. The e2e-install script also exports the live password as `ROOTPW`/`ROOTPW_OLD` into the environment of every later child. Separately, `internal/testdb` now sets `ATHENA_TEST_DATABASE_URL` from the real home at package init, so every Go test child inherits the live login.

Writes to `~/athena` and the live `gravitus` database: no test or script writes there. `cmd/athena` tests move HOME to a temp directory in `TestMain` and `isolateHome`. The e2e scripts swap HOME for a fake one and touch only the `test_athena_*` databases. The live-home checks run `status --no-db` and `list`, which locate the home read-only. The one remaining rename risk is the legacy-marker upgrade on non-read-only commands, which is not a live problem today because `~/athena` already has `athena-home.yaml`.

`restore`, `drop` and `config migrate` all require a terminal on stdin and a typed word, and no `--yes` or equivalent exists on them. The `~/athena` fallback is new and only used after the walk-up finds nothing. Legacy `ATHENA_SERVER_URL` in a home `.env.local` resolves as before, with two small behaviour changes noted below.

<details>
<summary>Issues (8)</summary>

1. **Live password in argv (e2e-cli.sh)** — confirmed. `check "init keeps the password out of the YAML" sh -c "... '$DBPASS' ..."` and `"$ATHENA" config set database.password "$DBPASS"` put the real password in a process argument. Use `grep -F -f` on a 0600 temp file, or compare in-shell, and test the refusal with a dummy value.
2. **Live password in argv (e2e-install.sh)** — confirmed. The "init twice is refused" check runs `sh -c "printf ... \"$DBPASS\" | ..."`. Pipe from a function or here-string in the current shell instead.
3. **Live password exported to children (e2e-install.sh)** — confirmed. `ROOTPW_ENV "$ROOTPASS"` exports the password, which equals the live database password when it seeds root, into the environment of python, curl and athena. Pass it to the one python call only (`ROOTPW=... python3 ...`) and do not export.
4. **testdb loads the live login into the test process env** — confirmed. `internal/testdb/testdb.go` `init()` calls `workspace.TestServerURL()` and `os.Setenv(EnvURL, url)`. Children such as the `stop_test.go` lock helper (`cmd.Env = append(os.Environ(), ...)`) and anything else spawned from a test inherit the live password. Keep the value in a package variable and not in the environment, or strip it from child environments.
5. **Tests run against the live server using the real login** — likely. With no `ATHENA_TEST_DATABASE_URL`, `go test` now creates and drops `test_athena_*` databases on the live server with the live account, without an opt-in. The databases are namespaced, but this was previously an explicit choice. Consider requiring an explicit variable, or at least documenting it.
6. **secrets.dir now defaults inside the Workspace** — confirmed. `server/public.go` and `resolveKeyDir` default to `<Workspace>/secrets`, where before the key directory had to be outside the Workspace and its backups (ADR-0033 Z4 wording in the old `secrets.go` comment). It is gitignored (`/secrets/`) and the key files are 0600 in 0700 directories, but `athena drop` moves the folder, keys included, into `<home>/.trash`, and any folder-level copy takes the keys with it. Confirm this is intended and update ADR-0033/0042.
7. **drop does not verify database identity before DROP** — possible. `dropCommandIO` runs `DROP DATABASE` on `endpoint.DatabaseName()` after the typed slug, without comparing the database's Workspace ID to `athena.yaml` (the check `restore` and `doctor` do). The manifest can now also override host, port and user (`WorkspaceDatabase`), so a wrong manifest could point at another server. Add an ID check before the drop.
8. **restore pipes the dump to the client unfiltered** — possible. The Workspace ID check reads only the `athena_workspace` INSERT. A file with `USE other_db;` or `DROP DATABASE ...` statements would run against any database the login can reach, including the live one. Passing the database on the command line does not stop `USE`. Low likelihood because the file must be hand-made or from another tool; consider scanning for `USE`/`CREATE DATABASE`/`DROP DATABASE` statements or documenting that only `athena backup` files are accepted.

</details>

<details>
<summary>Details</summary>

### Credential flow in the CLI

`dbclient.go` writes `[client]` settings (user, password, host or socket, `protocol=tcp`) to `athena-client-*/client.cnf`, directory chmod 0700, file 0600, passes only `--defaults-extra-file=<path>` on argv, and removes the directory after the run. `childEnv` drops any variable whose name contains PASSWORD, SECRET, TOKEN, KEY, `_URL` or MYSQL_PWD, which also covers `ATHENA_SERVER_URL` and `ATHENA_DB_PASSWORD`. Option values reject CR, LF and NUL. `TestBackupKeepsThePasswordOutOfArgvAndEnvironment` covers this.

File modes: dumps and the `athena.yaml` copy are 0600, the files archive is 0600, `backups/` and `.trash/` are created 0700, `.env` is written through `atomicWrite` at 0600, secret key files are 0600 under 0700 directories. Two small gaps: a `--out` directory or `backups/` that already exists keeps its mode, and the home directory itself is created 0755 (the secret inside it, `.env`, is 0600). The dump itself contains password hashes and session rows for the Workspace and stays protected only by its 0600 mode.

Printing: `config list/get` and `--json` use `Value.Display()`, which masks secrets, and `config get --reveal` refuses without a stdin terminal. The reveal check tests stdin only, so `athena config get database.password --reveal > file` from a terminal writes the secret to a file with the shell's umask; that is a deliberate user action but worth a line in the help. `status` reports a fixed "server login is missing or invalid" message instead of parse errors, and `config migrate` never prints the password. `readSecretValue` and `init --password-stdin` never echo.

`init` still accepts `ATHENA_SERVER_PASSWORD` from the environment, and `athena serve` still reads `ATHENA_DATABASE_URL`; both are documented and deprecated or optional.

### Live home and database

`cmd/athena/shared_test.go` replaces HOME, USERPROFILE and XDG_CONFIG_HOME with a temp directory in `TestMain` and per test, and clears `ATHENA_HOME` and `ATHENA_WORKSPACE`, so the `~/athena` fallback cannot match. `testdb`'s `init()` runs before `TestMain`, which is what finding 4 is about. `workspace.TestServerURL` itself is read-only (`ReadOnly: true`).

`e2e-cli.sh` and `e2e-install.sh` refuse slugs that do not start with `test_athena_`, use a fake HOME, and drop only `$SLUG`, `${SLUG}_a`, `${SLUG}_b`. The live-home block runs `athena status --no-db` and `athena list` with the real HOME. Both go through `locateHome(true)`, `ListWorkspaces`, `ReadCurrent` and `ReadActive`; `ReadActive` opens the lock file read-only and never creates it. Nothing in that block writes. The scripts do source the live `.env.local` and `.env` into a subshell to read the password (read-only, but it executes the file as shell). Their own `db()` helper uses `-p"$DBPASS"` on argv, which predates this branch and is the same exposure as finding 1.

`UpgradeLegacyHome` renames `athena-workspace.yaml` to `athena-home.yaml` when `locateHome(false)` or `Locate` without `ReadOnly` walks past it. It is called for every ancestor directory and, new in this branch, for each ancestor's `workspaces/` child. Commands that pass `false` include `new`, `migrate --all` (even with `--dry-run`), every Workspace command via `locateWorkspace` (so `backup`, `drop`, `db shell`, `records list` and others rename a marker as a side effect), and non-dry `config set/unset/migrate`. The previous `FindHome` did the same on every walk, so this is not a regression except for the nested `workspaces/` check. The live `~/athena` already holds `athena-home.yaml`, and the user-level fallback never calls the upgrade, so nothing renames there today. Read-only commands (`status`, `list`, `doctor`, `config list/get`, `use` listing) pass `true`. Consider passing `true` from read-only Workspace commands and from dry runs.

### Typed confirmation

`restore`: tty check on stdin, then `confirmTyped(slug)`, before any database create or load. `drop`: tty check first, then a backup (written before the confirmation, inside the folder), then `confirmTyped(slug)`, then `DROP DATABASE` and a move into `.trash`; it refuses while the Workspace is the running one. `config migrate`: `--dry-run` prints the plan and writes nothing; a real run needs a tty and the word `migrate`. No `--yes`, `--force` or environment bypass exists for these three (grep of the added code found none; the existing `--yes` flags belong to `role delete`, `files rm`, `rules rm`, `record-types delete`, `attachments rm`, which this branch does not touch). The check is a stdin terminal test, so a pseudo-terminal wrapper such as `script` or `expect` still satisfies it, which is inherent. Tests drive the typed path through an injectable `terminalIO` (`TestDropRefusals`, `TestConfigMigrateDryRunWritesNothingAndRealRunNeedsATerminal`).

### Legacy names

`ATHENA_SERVER_URL` is read at the process-environment, Workspace `.env.local`/`.env` and home `.env.local`/`.env` levels in the old order (Workspace over home, `.env.local` over `.env`). Without a database part set above it, `ServerURL` returns the legacy value untouched, so a home with only a legacy `.env.local` resolves as before (`TestLegacyServerURLOnlyHomeResolvesAsBefore`). `~/athena` has that shape today (`.env.local` plus `athena-home.yaml`). Differences from before:

- A set `ATHENA_SERVER_URL` in the process environment is now used even when no file defines it; before, the environment only overrode keys present in a file. Intended widening.
- A database part (`ATHENA_DB_HOST`, `ATHENA_DB_USER`, `ATHENA_DB_PASSWORD` or the YAML equivalents) at a higher-ranked layer than the legacy URL now overrides its piece, and an exported `ATHENA_DB_*` variable wins over a file URL.
- The clone root `.env.local` is no longer read by anything. `make run` and `make test` used to source it (`ATHENA_DATABASE_URL`, `ATHENA_FILES_DIR`, `OTEL_EXPORTER_OTLP_ENDPOINT`); only the clone-root `.env` is read now, for three keys. `doctor` warns about a leftover `ATHENA_DATABASE_URL` there. Intended, but a user with settings in the root `.env.local` loses them silently.
- `make test` no longer falls back to `ATHENA_DATABASE_URL`.
- The `~/athena` fallback is new. It applies only after the walk-up (which now also looks for `<dir>/workspaces/athena-home.yaml` at each ancestor) finds nothing, so an explicit `--home`, `ATHENA_HOME` or an enclosing home still wins. The fallback does not recognise a legacy `athena-workspace.yaml` marker, which matches the old behaviour of never looking in `~/athena`.

`ATHENA_WORKSPACE` and `ATHENA_HOME` are honoured as before; `ATHENA_WORKSPACE` now ranks below the current-folder rule and above `.current`, with a note on stderr when they disagree.

### Tests worth adding

Not tested: a `restore` with a hand-edited dump containing `USE`; `drop` against a database whose Workspace ID differs from `athena.yaml`; a `--out` directory that already exists with a wide mode; any check that e2e scripts keep the live password out of argv.

</details>

## File map

<details>
<summary>Files reviewed</summary>

- `cmd/athena/dbclient.go`: option-file client launcher and child environment filter
- `cmd/athena/backup.go`: backup, restore, drop, db shell
- `cmd/athena/config.go`: config list/get/set/unset/migrate and key-dir resolution
- `cmd/athena/target.go`, `use.go`, `stop.go`, `doctor.go`, `migrate.go`, `main.go`: home and Workspace location, status, list, stop, doctor checks, run and init changes
- `internal/workspace/config.go`, `locate.go`, `create.go`, `lock.go`, `testserver.go`, `workspace.go`: layered configuration, home location, init, lock reads
- `internal/server/public.go`: default secrets directory inside the Workspace
- `internal/testdb/testdb.go`, `cmd/athena/shared_test.go`: test login discovery and HOME isolation
- `scripts/e2e-cli.sh`, `scripts/e2e-install.sh`: throwaway-home end-to-end runs
- `Makefile`, `.gitignore`: removed run/stop/restart targets, `/workspaces/` ignored

Full diff: `git -C .worktrees/cli-redesign diff 43242b8..HEAD`.

</details>
