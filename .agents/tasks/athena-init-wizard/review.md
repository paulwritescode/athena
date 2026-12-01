# Review: athena init wizard (branch athena-init-wizard), pass 2

Scope: `git diff ec4654b...HEAD` (head 9495558), FEAT-001..005 findings and commit messages. Suites were not re-run.

The wizard, per-Workspace login (`a_<slug>`), bench layout, drop cleanup and rename plan are sound, and the five findings from pass 1 are fixed in 9495558. One documentation claim left behind by that fix is now false and contradicts the task's main secret rule.

Watch for: AGENTS.md still says the database admin login is "not stored unless `--save-admin-login` is given" (confirmed).

**Verdict**: APPROVED

## High-level view

Provisioning is tight: the login is created with `CREATE USER` (adopted only on a retry of the same interrupted creation), granted `ALL PRIVILEGES` on one backtick-quoted database with `_`, `%` and `\` escaped, never `*.*`. Passwords come from `crypto/rand`, are limited to a safe alphabet, are redacted from errors, and land in `workspaces/<slug>/.env` at 0600; `secrets/` is 0700. Login names are lowercase, deterministic, capped at 32 characters with a SHA-256 suffix for long slugs. `DropLogin` refuses any name other than `LoginName(slug)`, and drop proves the admin login before dropping anything. The admin password is never saved (the save option, `provision.*` config keys and Q-SAVE are gone, and a test asserts the keys do not exist). A generated administrator password goes to `secrets/<slug>/administrator-password` at 0600 and only the path is printed. Secrets never come from argv or environment variables. The branch leaves `web/`, `docs/design`, `go.mod`, `gen/` and protos untouched, the ADR-0018 body is unchanged, ADR-0044 is Proposed with a Q-ADMIN row, and the rename plan is docs only.

<details>
<summary>Issues (3)</summary>

1. **Stale AGENTS.md claim (confirmed)** — the Runtime shape bullet says the admin account is "not stored unless `--save-admin-login` is given". That flag no longer exists and the claim tells agents the admin password can be stored. Reword to "never stored".
2. **Stale flag help (confirmed)** — `init.go` registers `--generate-admin-password` as "generate the administrator password and print it once", but it now writes a 0600 file and prints only the path. Fix the help text so the README and help agree.
3. **Stale comment (confirmed)** — the `adminLogin` comment in `cmd/athena/admin.go` still mentions an "optional saved login of athena init". Remove it.

</details>

<details>
<summary>Details</summary>

### Documentation left behind by the removal of the saved admin login

Commit 9495558 removed `--save-admin-login`, `savedAdmin` and the `provision.*` keys, and ADR-0044 and the decision log were updated. Three places were not: the AGENTS.md runtime bullet (guidance every agent reads, now wrong on the repository's most sensitive rule), the `--generate-admin-password` flag help, and a comment in `admin.go`. All are text-only fixes.

### Accepted limits recorded, not blocking

The hosts block marker is keyed by slug, so two benches with the same slug on one machine share a block. ADR-0044 records the one-bench-per-machine assumption. On a non-loopback server, drop needs `--db-user-host`, which it now accepts. If the login drop fails after the database is dropped, the message tells the user to drop it by hand; this is a rare failure path.

</details>

<details>
<summary>File map</summary>

Go: `cmd/athena` (init, admin, hosts, backup/drop, main, use, doctor, tests), `internal/workspace` (provision, create, workspace, config), `internal/prompt`, `internal/envcheck`, `internal/hosts`, `internal/server/setup.go`. Docs: AGENTS.md, README, CHANGELOG, ADR-0044, decision log, getting-started, cli-and-ai, module-rename-plan. Scripts: both e2e scripts. Full diff: `git diff ec4654b...HEAD`.

</details>
