# ADR-0044: Bench layout, a login per Workspace and the init wizard
- **Status:** Proposed
- **Date:** 2026-12-01
- **Decision owner:** not assigned (sponsor to accept)
- **Related decisions:** [ADR-0042](adr-0042-project-root-and-configuration.md) (home discovery and layered configuration), [ADR-0004](adr-0004-project-per-database.md) (a database per Workspace, amended by ADR-0008), [ADR-0018](adr-0018-workspace-root-administrator.md) (Accepted; its body is not edited, this ADR amends it for the case below)

## Context
`athena init --user` saved one MariaDB login for the whole home, and `athena new` used it to create each Workspace database. When that login could not create databases, `athena new` failed with `Access denied`. The sponsor wants one command, `athena init`, that walks through the whole setup from a fresh machine to a sign-in, and a folder layout like a Frappe bench.

Facts: a home already holds `athena-home.yaml`, a private `.env`, Workspace folders and `secrets/<slug>/`. The layered loader reads a Workspace `.env` and `database.user`. ADR-0018 creates the root `administrator` from the database password of the Workspace login. With a login limited to one database, that password is a generated secret nobody types, so the rule cannot hold unchanged.

## Options considered
1. Keep one shared login in the home. Simple, but every Workspace shares one credential and the login must be able to create databases.
2. A login per Workspace, created by an admin account that is used once and not stored. The Workspace keeps no more rights than its own database.
3. A privileged helper or a service. More moving parts and not needed for local use.

## Decision (Proposed)
Option 2.
- **Bench layout.** `athena init` creates a bench, a home whose `athena-home.yaml` carries `layout: bench`: `workspaces/<slug>/`, `packs/`, `extensions/`, `secrets/<slug>/` (0700, outside the Workspace), `backups/<slug>/`, `logs/`, `.env` (0600) and `.gitignore`. Homes without the key keep the older flat layout, so `~/athena` works unchanged. `packs/` and `extensions/` are empty folders: Pack install and custom builds are not implemented. `logs/` is created, but `athena run` still logs to stderr.
- **Dedicated login.** Each Workspace gets a database login `a_<slug>` (a longer slug is cut to 21 characters plus `_` and 8 hex of its SHA-256, 32 in all), with `ALL PRIVILEGES` on its own database only, never `*.*`. The host is `localhost` and `127.0.0.1` on a loopback server; a remote server needs `--db-user-host`. The password is 32 random bytes in base64url. It is stored in `workspaces/<slug>/.env` as `ATHENA_DB_PASSWORD` (0600) and `athena.yaml` names `database.user`; the bench `athena-home.yaml` keeps host and port only.
- **Admin account.** The account that creates the database and login (default `root`) is asked for by `athena init` and `athena new`, read from a hidden prompt or standard input, used once and not written. It is never saved: there is no option to store the admin login, and `athena drop` asks for it again.
- **Administrator password (amends ADR-0018).** For a Workspace with its own login, the root `administrator` password is chosen in the wizard (typed twice, read from standard input, or generated and written to `secrets/<slug>/administrator-password` at mode 0600 with only the path printed, an exception to the print-once habit of ADR-0018 that keeps the secret out of terminal scrollback and logs), not taken from the database password. The wizard creates the root before the Workspace folder is moved into place, so a failure leaves nothing half-made; the server's start-up `EnsureRoot` then finds it. For Workspaces created with `--use-home-login` or older homes, ADR-0018 applies as written. The root keeps every other ADR-0018 property.
- **`athena new`** uses the same admin flow and login; `--use-home-login` keeps the old path.
- **`athena drop`** also drops the login, only when `database.user` equals the generated name for that slug (never another user); `--keep-db-user` skips it. On a server that is not on this machine, pass the same `--db-user-host` used at creation.
- **Local host names.** Default `<slug-with-dashes>.localhost`, recorded as `server.host`, which needs no system change. A bare name needs a marked block in the hosts file, written only after a typed confirmation and removed by `athena hosts remove` and `athena drop`. The server still listens on 127.0.0.1 and accepts any Host header; sign-in works on any name because the cookie is host-only.
- **Environment check.** The wizard looks for a MariaDB server and prints the install commands for the OS. It runs commands only on macOS with Homebrew after a typed `yes`, with a fixed argv; commands that need sudo are printed, never run.
- **No release channels.** `init@latest`, `--channel`, `self-update` and an installer one-liner are not built. Release channels are a later decision. The only install today is from source.
- Legacy `athena init --user` or `--password-stdin` behaves as before.

Still needed: sponsor acceptance. The Q-ADMIN row in the decision log asks the sponsor to confirm the ADR-0018 amendment.

## Consequences
- A leaked Workspace login opens one database, not the server. The database admin login is never stored, so a leaked bench `.env` opens no more than its Workspace logins.
- The root `administrator` password no longer equals the database password for new Workspaces; backups and the `.env` do not reveal it.
- On Linux, MariaDB `root` often signs in by operating system account (`unix_socket`); an unprivileged `athena init` then needs another admin account (Q-LINUX).
- Two benches on one machine with the same slug share a hosts-file block name; use one bench per machine or distinct slugs.
- Not done here: the module rename (Q-MOD), Host allow-list (Q-HOST), writing `logs/` (Q-LOGS), Pack and extension folders in use.
- Not production-ready; sign-in stays local only.

## Revisit when
The sponsor accepts or rejects the ADR-0018 amendment, hosted use is decided, or release channels are chosen.
