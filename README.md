# Athena ERP

Athena is a reusable ERP core: a Go server and command line, a MariaDB database, and a Vue 3 desk. It is not built for one industry or company. You define Record Types (each maps to a database table) and Records (rows), and group them into Workspaces. Nothing industry-specific is seeded; the only bundle that ships is a sample company for testing.

One Go process serves the desk and the ConnectRPC API from the same address. The default is `127.0.0.1:3000`.

## Status

Read this before you rely on anything.

- **Implemented and in use in development:** Record Types and Records with revisions and an Audit Log hash chain, document lifecycle (submit, cancel, amend), local sign-in with invites, Roles and Grants, a Starlark Rules host, ledger masters and a posting engine, jobs and events, secrets references, stock and settlements, import and export, the Build and View desk, and the `athena` command line.
- **Proposed, not accepted:** every ADR from ADR-0007 on except ADR-0006 and ADR-0018 (the root `administrator`). ADR-0001 to ADR-0004 are Accepted. See the [decision log](docs/decisions/decision-log.md) for each decision's status. Posting, Rules and access control are not production-ready.
- **Local only:** sign-in is local. There is no OIDC, no multi-factor sign-in and no TLS. Keep the server on loopback. Do not expose it to a network.
- **Not implemented:** installable Packs (a Pack is a planned bundle of Record Types and relationships), Pack upgrades, Record Type rollback, and generated Go source from dashboard Record Types.
- **Platforms:** macOS and Linux build and run. Windows does not build yet (`syscall.Flock`); use WSL2.
- **Database:** MariaDB 11.8 is the tested engine. PostgreSQL is implemented but untested.

Vocabulary: Record Type, Record, Pack, Workspace, home, Rule (Starlark only) and Grant (a permission). See [ADR-0008](docs/decisions/adr-0008-vocabulary.md).

## Quick start

Requirements: Git, Go 1.26 or newer, MariaDB 11.8, Node.js 20.19 or newer, pnpm 11.22.0 and Make. Install steps for macOS, Linux and Windows (WSL2) are in [Getting started](docs/guides/getting-started.md#2-install-the-requirements).

```sh
git clone <repository-url> athena-erp && cd athena-erp
make build                                    # builds the desk, then bin/athena
export PATH="$PWD/bin:$PATH"

athena init                                   # wizard (Proposed): bench folder, database, login, administrator
athena new "Acme Trading"                     # another Workspace in the bench; --sample event-management fills it
athena run                                    # http://127.0.0.1:3000 (athena stop ends it)
athena list                                   # the workspaces in the home
athena use acme_trading                       # choose the current one, so no --workspace is needed
athena status                                 # which home and workspace, and why
```

`athena init` asks for the Workspace name, finds MariaDB, creates the database and a login limited to it, and sets the `administrator` password you choose (or a generated one written to a 0600 file under `secrets/`). It ends with `cd <bench>` and `athena run`. Open the address it prints, `http://<slug>.localhost:3000` by default (`athena hosts` changes the name), and sign in as `administrator`. The older `athena init --user athena` form saves one shared login instead, and then the first `administrator` password is that login's password; if it is shorter than 12 characters, Athena prints a generated one once in the server log. Release channels such as `init@latest` are not built; install from source for now. Details: [Getting started](docs/guides/getting-started.md#quick-path-athena-init-proposed-adr-0044). Change it from the user menu, and never commit it. Details: [The administrator password](docs/guides/getting-started.md#the-administrator-password).

Check the machine with `athena doctor --workspace acme_trading`. Take a database backup with `athena backup`; see [Back up](docs/guides/getting-started.md#11-back-up).

## Commands
Every command works from the repository root once a home exists: `athena` finds the home with `--home dir`, then `ATHENA_HOME`, then by walking up from the current directory (a `workspaces/` folder counts), then `~/athena`. It picks the workspace with `--workspace slug` or `-w slug`, then the workspace folder you are in, then `ATHENA_WORKSPACE`, then the one `athena use` chose, then the only one. `athena status` says which rule matched. Settings (server address, database login, files and secrets directories) are layered and shown by `athena config list --sources`; the database password lives in a private `.env` file, never in YAML. Run `athena help` for every flag.

| Command | What it does |
|---|---|
| `athena init` | Set up a bench and its first workspace step by step (the older `--user` form saves a shared server login). |
| `athena new` | Create a workspace in the current home, with its own database. |
| `athena run` | Run a workspace. |
| `athena stop` | Stop the running server. |
| `athena serve` | Run against ATHENA_DATABASE_URL without a workspace (deprecated). |
| `athena use` | Choose the current workspace. |
| `athena hosts` | Give a workspace a local host name (add, remove, list). |
| `athena list` | List the workspaces in the home. |
| `athena status` | Show the home, workspace, database, migrations and server. |
| `athena config` | Show and change settings: server, database login, files, secrets. |
| `athena backup` | Dump the workspace database to a compressed file. |
| `athena restore` | Load a backup into an existing workspace. |
| `athena drop` | Drop a workspace database and move its folder to .trash. |
| `athena db` | Open the database shell for a workspace. |
| `athena build` | Build the web files and binary in a source checkout. |
| `athena migrate` | Show or apply system migrations. |
| `athena audit` | Verify the Audit Log hash chain. |
| `athena record-types` | Read and change Record Types. |
| `athena records` | List, create and delete Records; submit, cancel and amend documents. |
| `athena expressions` | Type-check and evaluate expressions. |
| `athena security` | Show or change session and rate settings. |
| `athena user` | Manage sign-in users. |
| `athena role` | Manage Roles and their Grants. |
| `athena access-log` | Print sign-ins, failures, lockouts, denials and access changes. |
| `athena files` | List, read, write, rename and delete workspace files. |
| `athena workspace` | Show or change Workspace identity and appearance. |
| `athena notifications` | Read an inbox as the operator. |
| `athena ledger` | Manage the kernel's ledger masters. |
| `athena post` | Preview, submit and cancel voucher postings. |
| `athena stock` | Show balances and movements; hold, rebuild and check stock. |
| `athena jobs` | List jobs and schedule occurrences; run dead work again. |
| `athena events` | List events and outbox deliveries; emit dead work again. |
| `athena settle` | Apply and reverse settlements; list open items. |
| `athena sample` | Update an existing Workspace from a sample's Record Types. |
| `athena secrets` | Register secret references and rotate keys. |
| `athena inbox` | Verify and record provider webhooks; list the evidence. |
| `athena attachments` | List, add, read and remove Record attachments. |
| `athena search` | Full-text search over Records. |
| `athena import` | Create Records from a CSV or JSON file, with a dry run. |
| `athena export` | Write a Record Type's Records as CSV or JSON. |
| `athena rules` | Manage Starlark Rules. |
| `athena lists` | Run saved lists and export them (PDF). |
| `athena rsvp` | Print signed public RSVP links for invitations. |
| `athena doctor` | Check the database, migrations, disk, ports and UI. |
| `athena completion` | Print shell completions (zsh, bash, fish). |
| `athena version` | Print the version. |
| `athena help` | Show every command with its flags. |

## Guides

- [Getting started](docs/guides/getting-started.md): requirements, install per operating system, MariaDB setup, first run, backups, troubleshooting.
- [The command line, and driving Athena with an AI agent](docs/guides/cli-and-ai.md): commands by task and a prompt template.
- [Circle Space sample Workspace](docs/guides/circle-space-sample.md): what `--sample event-management` creates.
- [Operations and CLI reference notes](docs/guides/operations-reference.md): running from the repository root, telemetry, tests and long CLI notes.
- [Documentation map](docs/README.md), [`AGENTS.md`](AGENTS.md) for contributors and agents.

## Make targets

| Target | What it does |
|---|---|
| `make build` | Installs frontend packages from the lockfile, type-checks and builds the desk, writes `bin/athena`. |
| `make run`, `make stop`, `make restart` | Removed. They print the athena command to use (`athena run`, `athena stop`) and exit 1. |
| `make test` | Go tests, then Vitest. MariaDB tests use `ATHENA_TEST_DATABASE_URL` and skip without it; `ATHENA_TEST_USE_HOME=1 make test` opts in to the server login of your home (`athena init`). |
| `make web-build`, `make web-deps` | Build the desk, or only install packages. |
| `make generate` | Regenerate Protobuf code with Buf after a `proto/` change. |
| `make bruno-test` | Black-box API checks; Athena must be running. See [Bruno](docs/testing/bruno.md). |
| `make telemetry`, `make telemetry-stop` | Local Grafana for the optional OpenTelemetry export (needs Docker). |
| `make clean` | Remove `bin/` and built desk assets. |

## Repository layout

```text
cmd/athena/         command line entry point
internal/           server, auth, workspace, store, ledger, posting, rules, jobs and more
proto/athena/v1/    Protobuf API contract; generated code is in gen/
web/                Vue 3, TypeScript, Vite and shadcn-vue
sample/             the event-management sample
scripts/            end-to-end and helper scripts
bruno/              API check collection
docs/               guides, architecture, decisions and design
```

## Configuration and secrets

`.env.local` and the home's `.env.local` hold database credentials. They are ignored by Git. Commit only `.env.example` with placeholder values. Telemetry stays off unless `OTEL_EXPORTER_OTLP_ENDPOINT` is set.

## Contributing

Read [`AGENTS.md`](AGENTS.md) first. Use Conventional Commits, keep documentation in step with the code, and follow the existing frontend design rules. There is no separate contributing file. Changes are listed in [`CHANGELOG.md`](CHANGELOG.md).

## Licence

Apache License 2.0 ([LICENSE](LICENSE), [NOTICE](NOTICE)). New source files carry an `SPDX-License-Identifier: Apache-2.0` header.
