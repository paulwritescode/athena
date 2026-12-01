# Changelog

All notable changes to Athena are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com). Athena has no tagged release yet, so everything is under Unreleased. Phase numbers (P4 to P9) refer to the build roadmap in `docs/revamp/`.

## [Unreleased]

### Added
- `athena init` wizard, bench folder layout, a database login per Workspace and a separately chosen `administrator` password, `athena new` with the same admin flow (`--use-home-login` keeps the old path), `athena drop` dropping the Workspace login, and optional local host names with `athena hosts add|remove|list` (ADR-0044, Proposed; amends ADR-0018 only once the sponsor confirms). Release channels, self-update and installers are not built.
- Commands run from the repository root: `athena use`, `list`, `status`, `stop`, `config`, `backup`, `restore`, `drop`, `db shell` and `build`, bare `athena migrate` and `migrate --all`, the `--home` and `-w` flags, and home discovery from the repository root (ADR-0042, Proposed).
- Desk low-glare light palette, one squircle corner family (`rounded-card|control|badge|checkbox|pill`, 1 px matched hairlines) and flat elevation with `--shadow-popover` on floating layers only; plain sidebar icons; a pointer, dotted underline and hover fill on hover card triggers; tables that grow to their rows with one page scrollbar (ADR-0043, Proposed). The contrast failures for the sponsor are in the ADR.
- Getting started guide with requirements, install steps for macOS, Linux and Windows (WSL2), MariaDB setup, the root `administrator` password rule, backups and troubleshooting; a CLI and AI agent guide with a prompt template; and operations reference notes moved out of the README (`docs/guides/`). Windows native builds are not supported yet.
- View scope, record hub and hover card: `athena workspace scope`, scope-aware lists, `RecordService.GetRecordSummary` and the secondary sidebar (ADR-0036, ADR-0038, ADR-0039, Proposed).
- Rollup fields, live fields and Record actions with `athena records action` and `athena sample update` (ADR-0037, Proposed).
- Event-management sample Workspace (`athena new --sample event-management`) with Rules, saved lists, reports and signed RSVP pages.
- Integration surface: provider inbox, attachments, search, comments, import and export (ADR-0035, Proposed).
- Party settlements, stock ledger and valuation, secrets and retention, events, jobs and workflows (ADR-0028, ADR-0031 to ADR-0033, Proposed), each with an `athena` command.
- `athena doctor`, `athena completion` and per-command help examples.
- Desk: Build and View switch in the sidebar, Labels page, inset canvas, right context column with charts, Home tiles, type-ahead filters and a two-column sign-in.
- Posting engine schema (G6 task 6.1, ADR-0023, Proposed): migration 14 with operations, posting groups, posting log, general ledger rows, account balances and the outbox. Backdating window and book policy stay OPEN.
- Ledger masters (G5, ADR-0022, Proposed): companies, branches, departments, cost centres, dimensions, financial years and periods with soft and hard close, currencies and exchange rates, account types and tree accounts, determination mappings and Settings with draft generations. `LedgerService`, `athena ledger`, the Ledger setup page and migration 13.
- Atomic save of a parent and child Record Type as one journaled group with compensation (G4, ADR-0021, Proposed).
- Starlark memory, row and cascade limits on saved runs and simulations (G3, ADR-0020, Proposed).
- PostgreSQL dialect, implemented but untested (G2, ADR-0019, Proposed).
- Access model v2 (G1, ADR-0017, Proposed): invite-only users with single-use Challenges, scoped and dated Role Assignments, granular access permissions, a last-owner guard, the Permission Explorer, session management and the Users & Roles page. The workspace root `administrator` (ADR-0018, Accepted).
- Design system (Proposed) in `docs/design/athena-design-system.md`, steering in `.kiro/steering/athena-design.md`, and the beta task list in `.kiro/specs/athena-beta/tasks.md`.
- Starlark Rules host (P9, ADR-0016, Proposed): validation, derivation, guard and transform Rules run on document events with step, time, read and write limits, no floats, and reads and writes only through Go host functions that apply Grants, row scope and field levels. Includes `RuleService`, Rule versions, simulate with diff, a Rule Run log, `athena rules`, the Rules page, and migration 11. Not production-ready: there is no memory limit.
- Sign-in error states: no users, wrong password, locked, disabled, database down, server down, CSRF. Wrong password and unknown user stay indistinguishable.
- Workspace files service, `athena files` CLI and Files page (P8a, ADR-0015).
- Local sign-in, database sessions, Roles, Grants and the Access Log (P8, ADR-0014, Proposed).
- Restricted CEL expressions and computed fields (P7, ADR-0013).
- Numbering series, audit hash chain and Record pickers (P6, ADR-0012).
- Document lifecycle: submit, cancel and amend (P5, ADR-0011).
- Record kinds, system fields and enforced field attributes (P4, ADR-0010).
- Exact decimal, money, quantity and date types (ADR-0007).
- Versioned system migrations and `athena migrate status|up` (ADR-0006).
- Storage dialect layer with a MariaDB implementation (ADR-0005).
- Per-Workspace databases and optional OpenTelemetry export.
- Research and design documents in `docs/revamp/`.

### Changed
- `secrets.dir` defaults to `<home>/secrets/<slug>`, outside the Workspace folder, key files 0600 in 0700 directories; keys in an older `<Workspace>/secrets` are still read and never moved, and `athena drop` leaves keys in place and says where they are. `athena doctor` gains a secrets check.
- MariaDB tests no longer use the home's server login unless `ATHENA_TEST_USE_HOME=1` is set (or `ATHENA_TEST_DATABASE_URL`); the login stays out of the test environment. `make test` is unchanged for those who set one of them.
- Workspace commands and `migrate --all --dry-run` find the home read-only, so they never rename a legacy home marker.
- `athena init` creates `./workspaces` when given no directory and saves the database login as host, port and user in `athena-home.yaml` plus `ATHENA_DB_PASSWORD` in a private `.env`. `make run`, `make stop` and `make restart` were removed and print the `athena` command to use. `make test` takes the server login from your home.
- The desk's database messages name `athena status` and `athena config` instead of `ATHENA_DATABASE_URL`.
- README rewritten as a short overview with a status section and quick start.
- Vocabulary is now Record Type, Record, Pack, Workspace and home (ADR-0008, Proposed). Old terms remain only in the legacy-name files that migrations need.
- The desk shows "Database not connected" whenever the database is not connected, including when none is configured.
- The desk self-hosts the Inter font. The browser trace forwarder answers 204 and drops spans when the collector is down.
- `athena run` gives the server a Files directory (`.athena/files`).
- Centralized frontend theme and type scale.

### Deprecated
- `athena serve`, `ATHENA_DATABASE_URL` (removed in two releases) and the `.env.local` server login (`athena config migrate` converts it).
### Fixed
- `athena drop` refuses a database whose Workspace ID differs from `athena.yaml` and asks for the server address (host:port) when the manifest points at another server; `athena restore` refuses dump files with USE, CONNECT, SOURCE, a DELIMITER other than ; or ;; or CREATE, DROP or ALTER DATABASE statements; the e2e scripts keep the database password out of argv and child environments.
- Emails without a domain dot are rejected on the server.
- A stopped database no longer shows "Server unreachable" on the sign-in page.
