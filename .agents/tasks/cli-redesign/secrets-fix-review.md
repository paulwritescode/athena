# Secrets-review fixes on cli-redesign (e9d8b00...HEAD)

Three commits (efcb0c4, ff7eb79, ec4654b) close all eight findings and the item 9 notes. Static read of the diff and the recorded results in the commit messages; no suites re-run. The constraints hold: Conventional Commit subjects have no commas and no extra colons, nothing is tagged, the coder ran only against a throwaway MariaDB on port 3399, CHANGELOG Unreleased, ADR-0033, ADR-0042, AGENTS.md, README and the guides are updated, and the diff touches no file outside the worktree. Watch for: (a) a Workspace slug of `secrets` is not reserved and would put every other Workspace's keys inside its folder (likely), (b) the restore scanner can be desynchronised by `SET sql_mode='NO_BACKSLASH_ESCAPES'` in a hand-made file (possible), (c) no automated guard keeps a password out of the e2e scripts' argv. None blocks. **Verdict**: APPROVED

## High-level view

The e2e scripts now hand the server login to the mariadb client through a 0600 option file in a 0700 temp directory and compare with `grep -F -f` on a 0600 file. The refusal test uses a dummy value, the init-twice check runs from a shell function, and ROOTPW and ROOTPW_OLD are set only on each python call. A grep of the scripts finds no remaining argv use. `internal/testdb` keeps the DSN in a package variable and unsets `ATHENA_TEST_DATABASE_URL` at init, and the home fallback needs `ATHENA_TEST_USE_HOME=1`. Without either variable the DB tests skip with a message that names both. The Makefile, docs and a test (`TestLoginStaysOutOfTheEnvironment`) cover it.

`secrets.dir` defaults to `<home>/secrets/<slug>`. `server/public.go` and the config default share `DefaultSecretsDir`, which falls back to the older `<Workspace>/secrets` only when the new folder is absent and never moves anything. Doctor gains a secrets check (location, 0700 folder, 0600 files). `athena drop` leaves outside keys alone and prints their location and an `rm -r` hint.

`drop` checks the database Workspace ID against `athena.yaml` before the backup and before DROP, and asks for `host:port` instead of the slug when the manifest points at another server or user. `restore` spools the dump to a private temp file while scanning it, so the scanned bytes are the loaded bytes. The scanner refuses USE, CONNECT, SOURCE, CREATE, DROP and ALTER of DATABASE or SCHEMA, client backslash commands and unusual DELIMITERs, and follows quotes and comments. Workspace commands and `migrate --all --dry-run` find the home read-only, `backups/` is created 0700, and the `config get` help warns about redirecting `--reveal`.

<details>
<summary>Issues (4)</summary>

1. **Slug `secrets` not reserved** — likely. A Workspace named `secrets` has its folder at `<home>/secrets`, so every other Workspace's default key folder `<home>/secrets/<slug>` sits inside it, and its backups and `.trash` move would take them. Add `secrets` to `reservedSlugs` in `internal/workspace/workspace.go`.
2. **NO_BACKSLASH_ESCAPES can desynchronise the restore scan** — possible. The scanner treats `\` as an escape inside quotes. A hand-made file that sets that sql_mode and then writes `'\'` could hide a `USE` in what the scanner thinks is a string. Check by building such a file. Cheap fix: refuse any dump that mentions NO_BACKSLASH_ESCAPES. Accidental misuse, which is the stated threat, is covered.
3. **Cross-database qualified names are not scanned** — confirmed and documented. `INSERT INTO other.t` passes. The restore help and ADR say only `athena backup` files are supported, which matches the task; no action beyond keeping that wording.
4. **No automated check that scripts keep the password out of argv** — confirmed. The coder verified by grep once. Consider a one-line grep guard in `make test` or CI.

</details>

<details>
<summary>Details</summary>

### Finding-by-finding re-check

Findings 1 to 3 are closed. In `e2e-cli.sh` and `e2e-install.sh` the `db()` helper takes `--defaults-extra-file`, and the file is written inside a `umask 077` subshell with `printf` builtins, so the password never appears in argv. The cleanup removes the directory on both exit paths. Remaining uses of `$DBPASS` are shell-internal: stdin pipes, `case` patterns, and `ATHENA_SERVER_PASSWORD="$DBPASS" "$ATHENA" init` (environment of one child, not argv). `SERVE_DSN` in e2e-cli.sh line 388 embeds the password; it is used for the server's environment or flags, which the e2e run already did before this branch. I did not trace whether it reaches argv (possible, outside the eight findings; check line 388 onward if `--database-url` style flags are used).

Finding 4 is closed. A grep of Go files for other readers of the variable outside `internal/testdb` found none, and the new test asserts the environment is clean. `os.Unsetenv` in init also removes an explicit variable, so child processes never get a login, including an explicit one.

Finding 5 is closed through `ATHENA_TEST_USE_HOME`. Plain `go test` and `make test` skip DB tests.

Finding 6 is closed with the fallback semantics asked for (read older when only it exists, never move). Tests cover the default, the fallback and that the older folder is untouched. Key files and the parent are created 0700 by the secrets provider's `MkdirAll`. `.gitignore` and the Workspace template comment were updated. The one gap is issue 1 above.

Finding 7 is closed. `checkDropIdentity` runs before the backup and before any prompt, refuses on mismatch or unreadable ID, and lets a missing database through. `dropConfirmWord` compares address and user against the home's login and demands `host:port` on mismatch, with a message before the prompt. Tests cover the ID mismatch (database stays, folder stays) and the word for same and other server.

Finding 8 is closed with the hand-made `USE other_db;` file tested end to end (the fake client never runs) plus a scanner table covering conditional comments, client commands and DELIMITER tricks, and error text that never echoes file content. The follow-up commit ec4654b fixed a real bypass via `DELIMITER //`.

Item 9 is closed. `locateWorkspace` and `migrate --all --dry-run` pass read-only; the remaining `locateHome(false)` calls are `new`/`init` paths in `main.go` and `use.go` that may rename a marker. The `--out` and `backups/` directories are created 0700 (an existing directory keeps its mode, as noted before). The help line for `--reveal` was added.

### Constraint check

No Gravitus access: tests ran on port 3399 with a throwaway server. Pre-existing uncommitted files in the main checkout are not part of this diff. No tag or push is recorded. No password, challenge, token or key appears in the new output strings: the drop message prints the key folder path, not contents, and the scanner error names a line number and statement kind only.

</details>

## File map

<details>
<summary>Files changed</summary>

- `scripts/e2e-cli.sh`, `scripts/e2e-install.sh`: option file for the client, no password in argv, scoped ROOTPW
- `internal/testdb/*`: DSN in a variable, `ATHENA_TEST_USE_HOME` opt-in
- `internal/workspace/config.go`, `templates.go`: `DefaultSecretsDir` and gitignore note
- `internal/server/public.go`: key directory default
- `cmd/athena/backup.go`, `dumpscan.go`: drop identity and confirmation word, restore scan and spool
- `cmd/athena/doctor.go`, `config.go`, `secrets.go`, `target.go`, `migrate.go`: secrets check, help text, read-only home lookup
- `Makefile`, `.gitignore`, `CHANGELOG.md`, `AGENTS.md`, `README.md`, ADR-0033, ADR-0042, guides: docs

Full diff: `git -C .worktrees/cli-redesign diff e9d8b00...HEAD`.
</details>
