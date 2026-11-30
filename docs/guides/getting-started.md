# Getting started with Athena

This guide takes you from a fresh `git clone` to a running, signed-in
Workspace: install the requirements, set up MariaDB, build Athena, create
a home and a Workspace, run it, sign in and invite the first owner.
Everything was run against a throwaway MariaDB 11.8.8 on macOS (arm64)
unless a step is marked **unverified**. The same path runs unattended as
`scripts/e2e-install.sh`. For the command line in depth and for driving
Athena with an AI agent, see the [CLI and AI guide](cli-and-ai.md).

Athena keeps one home per user. The home holds the database server login;
each Workspace is a folder in the home with its own database. Only one
Athena server runs at a time per user. Sign-in is local only (no TLS, no
OIDC, no multi-factor) and the server stays on loopback; do not expose it
to a network. Much of Athena is Proposed, not production-ready; see the
[README](../../README.md#status).

## 1. Requirements

| Need | Version | Used for | Notes |
|---|---|---|---|
| Git | any recent | clone | |
| Go | 1.26 or newer (`go.mod`: `go 1.26.0`) | build the server and CLI | Distro packages are often older; use the official installer from <https://go.dev/dl/>. |
| MariaDB | 11.8 is the tested version | the database | MariaDB is the only tested engine. Other versions are untested. PostgreSQL is implemented but untested; do not use it. |
| Node.js | 20.19 or newer (`web/package.json` `engines`) | build the desk (not needed to run) | |
| pnpm | 11.22.0 exactly (`packageManager` in `web/package.json`) | frontend packages | npm and Yarn are not supported. |
| Make | GNU Make | `make build`, `make run`, `make test` | |
| Buf | current | only `make generate` after a `proto/` change | Not needed to build or run. |

Operating systems: macOS and Linux build and run (`go build` was run for
`GOOS=darwin` and `GOOS=linux`). **Windows is not supported yet.**
`GOOS=windows go build ./cmd/athena` fails in `internal/workspace/lock.go`
(`syscall.Flock` and `syscall.LOCK_EX` are undefined on Windows). The
`doctor` disk check uses `syscall.Statfs`, which Windows lacks too (see
`.agents/tasks/packs-design/report.md` section 11). On Windows use
WSL2 and follow the Linux steps inside it.

## 2. Install the requirements

### macOS (Homebrew)

```sh
brew install go mariadb node git make
corepack enable            # then pnpm is taken from web/package.json
brew services start mariadb
```

`brew install mariadb` gives the current MariaDB release; check
`mariadb --version` shows 11.8 or newer. Buf, if you need it:
`brew install bufbuild/buf/buf`.

### Linux

Install Go from <https://go.dev/dl/> (unpack to `/usr/local/go`, add
`/usr/local/go/bin` to `PATH`). Install Node.js 20.19 or newer from
<https://nodejs.org> or your version manager, then `corepack enable`
(or `npm install --global pnpm@11.22.0`). Then MariaDB and build tools:

```sh
# Debian and Ubuntu
sudo apt update && sudo apt install -y git make build-essential mariadb-server
# Fedora and RHEL family
sudo dnf install -y git make gcc mariadb-server
# Arch
sudo pacman -S --needed git make base-devel mariadb
sudo mariadb-install-db --user=mysql --basedir=/usr --datadir=/var/lib/mysql
```

Start it (Arch and Fedora also need the enable):

```sh
sudo systemctl enable --now mariadb      # the unit is named mariadb on Debian, Fedora and Arch
```

Distribution MariaDB packages can be older than 11.8 (Debian 12 and
Ubuntu 24.04 ship 10.11). Athena is tested on 11.8 only. For 11.8 use the
repository setup at <https://mariadb.org/download/>. The Linux install
steps are **unverified**; they were not run on a Linux machine.

### Windows

Native Windows is not supported (see above). Use WSL2:

```powershell
wsl --install -d Ubuntu
```

Open the Ubuntu shell and follow the Linux steps. Keep the clone inside
the Linux file system (`~/athena-erp`), not under `/mnt/c`. **Unverified**:
no Windows or WSL2 machine was available.

## 3. Set up MariaDB

Start the service (macOS `brew services start mariadb`, Linux `sudo
systemctl enable --now mariadb`). Check it answers:

```sh
mariadb --version
sudo mariadb -e "select version();"      # Linux; on macOS Homebrew use: mariadb -e "select version();"
```

Secure a fresh install (sets a root password, removes the anonymous user
and the test database). Linux: `sudo mariadb-secure-installation`. Homebrew:
`mariadb-secure-installation` (**unverified**; the command ships with
MariaDB but was not run here).

Create the login Athena uses. `athena new` runs `CREATE DATABASE` for
every Workspace and then creates tables, so the login needs `CREATE`
and full rights on the Workspace databases. Workspace names are yours to
choose, so the simple grant is on all databases:

```sql
CREATE USER 'athena'@'127.0.0.1' IDENTIFIED BY 'a-long-unique-passphrase';
CREATE USER 'athena'@'localhost'  IDENTIFIED BY 'a-long-unique-passphrase';
GRANT ALL PRIVILEGES ON *.* TO 'athena'@'127.0.0.1';
GRANT ALL PRIVILEGES ON *.* TO 'athena'@'localhost';
FLUSH PRIVILEGES;
```

Run it as the MariaDB administrator (`sudo mariadb` on Linux, `mariadb -u
root -p` elsewhere). This exact sequence was run against the throwaway
server. `ALL PRIVILEGES ON *.*` is broad. To narrow it, name your
databases with one prefix and grant only that pattern, for example
`GRANT ALL PRIVILEGES ON `acme\_%`.* TO ...` plus `CREATE`; Athena's own
test suite also needs `test_athena_%` (**unverified** narrow grant).

Pick the password with care, because it also becomes the first
`administrator` password (next section): 12 to 256 characters and not the
word `administrator`. Avoid `@`, `:` and `/` in it so a connection URL
stays simple (**unverified** whether Athena escapes them).

### The administrator password

Each Workspace has one root account, `administrator` (ADR-0018, Accepted).
The first time a Workspace starts (`athena run` or `athena serve`) and
the account does not exist, Athena creates it and sets its password to
**the password of the database login the server connects with**. That is
the password you typed for `athena init --user ...` (stored in the home
`.env.local` as `ATHENA_SERVER_URL`), or the password inside
`ATHENA_DATABASE_URL` when you use `make run`. It is the MariaDB root
password only if you ran `init` as `root`. Exact rules, from
`internal/auth/service.go`:

- The database password is used when it is 12 to 256 characters and is
  not equal to the username `administrator` (case-insensitive).
- Otherwise Athena creates a random password and prints it once in the
  server log (`Administrator account created with a generated password,
  shown once: ...`). It is never shown again.
- The password is stored only as an Argon2id hash. It is a copy taken at
  that moment: changing the MariaDB password later does not change it,
  and changing it in Athena does not change MariaDB.
- To change it, sign in as `administrator` and use the user menu →
  **Change password**. Nobody sets a password for another account:
  the operator can start a reset from the command line,
  `athena user reset administrator --workspace <slug>`, which prints a
  one-time challenge, shown once, and the account holder chooses a new
  password with it. The command ran against the throwaway Workspace and
  printed a challenge; whether the old password still signs in until the
  challenge is used was not tested. The account cannot be suspended
  (`athena user set administrator --disable` is refused; verified).
- Several Workspaces in one home share one login, so each starts with
  the same root password until it is changed.
- Never commit it. The password sits in `.env.local` (the home) and in
  your shell history if you type it inline. `athena init` writes
  `.env.local` owner-only and adds a `.gitignore` for it. Prefer the
  `ATHENA_SERVER_PASSWORD` prompt or a variable set from a password
  manager over typing it into a command.

Verified against the throwaway server: signing in with the login
password returned HTTP 200 and a wrong password returned 401.

### Connection URL and `.env.local`

`athena init` builds the connection for you. You only write a URL by
hand when you use the development path (`make run`). The format is the
Go MySQL driver DSN:

```text
athena:<password>@tcp(127.0.0.1:3306)/athena_erp?parseTime=true
```

For `make run`, copy `.env.example` to `.env.local` in the repository
root and edit `ATHENA_DATABASE_URL`. `make run` loads it automatically.
`.env.local` is ignored by Git; never commit it, and never paste it into
an issue, a chat or an AI prompt. The repository holds `.env.example`
with a placeholder only.

## 4. Build the program

From the repository root:

```sh
make build
```

This installs the frontend dependencies from the committed lockfile,
builds the desk, and writes the single executable to `bin/athena`.
Check it answers:

```sh
./bin/athena version
```

Put `bin/athena` on your `PATH`, or keep using the `./bin/athena` path
in the commands below.

## 5. Create a home

A home is a directory that keeps the database server login. Create it
once:

```sh
athena init ~/athena --user <mariadb-user>
```

The password is read from `ATHENA_SERVER_PASSWORD` or asked for
interactively:

```sh
ATHENA_SERVER_PASSWORD='...' athena init ~/athena --host 127.0.0.1 --port 3306 --user <mariadb-user>
```

`init` checks the login against the server before writing anything. On
success it prints `Home ready at ...` and writes `athena-home.yaml`,
an owner-only `.env.local` holding `ATHENA_SERVER_URL`, and a
`.gitignore` for it. Keep `.env.local` private; it is the keys to
every workspace database in the home.

If the server cannot be reached, `init` says so and writes nothing
(the binary prefixes every error with the date and time; the guide
shows the message after `athena: `):

```text
athena: cannot connect to MariaDB at 127.0.0.1:3306 as <user>: dial tcp ...: connect: connection refused
```

Running `init` twice in the same directory is refused with
`<dir> already contains a home`.

## 6. Create a workspace

Move into the home and create a workspace. The name becomes the folder,
the database, and the login slug, in lowercase with underscores; it
never changes afterwards:

```sh
cd ~/athena
athena new "Acme Trading"
```

On success `new` prints where the workspace lives and its database
name:

```text
Created Acme Trading in /Users/you/athena/acme_trading
Database: acme_trading
Git repository initialized on main. Commit and add a remote when ready.
Run it with:
  cd /Users/you/athena/acme_trading && athena run
```

To start from an empty Workspace, run the command above. To start with a
working example company instead, add `--sample event-management`
(Circle Space: 33 Record Types, accounts, periods, Rules, saved lists and
650 Records; see the [sample guide](circle-space-sample.md)):

```sh
athena new "Demo Events" --sample event-management
```

Verified: it printed `Applied the event-management sample (Pack "Event
Management"): 33 Record Types, 31 accounts, 12 periods, 9 Rules, 15 lists,
650 records seeded`. Packs are not installable yet; the sample is the only
bundle. Never put the sample in a real Workspace.

A new workspace contains `athena.yaml`, `AGENTS.md`, `README.md`,
`.gitignore`, `.env.example`, `record_types/` and `storage/uploads/`,
and is a Git repository on `main` with no commits.

Useful variants, all equivalent:

```sh
athena new "Acme Trading" --logo ./logo.png   # set the light-theme logo at creation
athena new --logo ./logo.png "Acme Trading"   # flags work before the name too
athena new                                    # asks for the name interactively
```

The logo is a PNG or SVG file of at most 512 KB. A missing file fails
fast, before any prompt: `read ./logo.png: no such file or directory`.

Plain-language errors and their fixes:

| What you see | What it means |
|---|---|
| `no Athena home found here or in any parent directory; run athena init first` | Run `new` from inside a home. |
| `<dir> already exists; choose another name` | A workspace with that slug exists; pick another name. |
| `workspace slug "test" is reserved (from name "Test")` | That slug is a system name; pick another name. |
| `workspace slug "9_lives" must start with a letter and use up to 48 lowercase letters, digits or underscores (from name "9 lives")` | Start the name with a letter. |
| `athena new: --driver "postgres" does not match the home driver "mariadb"` | The flag must match the home; homes are MariaDB unless converted. |

Renaming a workspace later changes only `name` in `athena.yaml`; the
slug, folder and database stay as created.

## 7. Run the workspace

From the workspace directory:

```sh
cd ~/athena/acme_trading
athena run
```

Or from the home with the slug:

```sh
cd ~/athena
athena run --workspace acme_trading
```

The server listens on `http://127.0.0.1:3000` by default
(`--addr 127.0.0.1:3001` moves it) and stays on loopback: sign-in is
local only, with no TLS, and the server must not face an untrusted
network. The first start applies the system migrations and creates the
workspace root account (step 8), then prints
`Athena ERP listening at http://127.0.0.1:3000`.

`run` takes no positional arguments: `athena run acme_trading` is
refused with `unexpected argument "acme_trading"` — pass
`--workspace acme_trading` instead. Running from the home without the
flag is refused with `this is the home, not a workspace; run from a
workspace directory or pass --workspace <slug>`.

Only one Athena server runs per user. A second `run` (or `serve`)
reports the running workspace and exits:

```text
athena: Athena is already running Acme Trading (acme_trading) at http://127.0.0.1:3000 (pid 1234); stop it first
```

`run` also refuses a database whose recorded workspace id differs from
`athena.yaml`, so a workspace never starts against the wrong database.

## 8. Sign in as the workspace root
Open <http://localhost:3000>. The desk opens on a sign-in page. Sign in
as `administrator`. Its password is the password of the MariaDB login you
gave `athena init` (see [The administrator password](#the-administrator-password)).
If that password could not be used, the first start prints a generated
one once in the server log: `Administrator account created with a
generated password, shown once: ...`.

The root account bypasses all permission checks, always signs in, and
cannot be suspended; every other account goes through invites and
Roles. Change the root password right after signing in: open the user
menu in the top bar and choose **Change password**.

## 9. Invite the first owner

The command line is the only place that can create an instance owner.
Owners hold permissions through the Instance Owner Role, like everyone
else; the root account from step 8 stays the emergency account.

```sh
athena user invite alice --owner
```

This prints a one-time invite challenge, shown once. Alice chooses her
own password with it at her first sign-in; administrators never set
passwords for others. Further users and Roles are managed from the
desk's Access page or with `athena user` and `athena role`
(`athena help` lists every flag).

## CLI and desk equivalents

Steps 5 to 7 happen before any desk can run, so they are command-line
only. From step 8 on, each side has its match:

| Step | Command line | Desk |
|---|---|---|
| Create the home | `athena init` | — (the desk needs a running workspace) |
| Create a workspace | `athena new "Name" [--logo]` | — (workspaces are created from the command line) |
| Run the workspace | `athena run` | — (this starts the desk) |
| Workspace name and logos | `athena workspace identity show` / `set --name ... --logo-light ... --logo-dark ...` | Build mode → Settings → Workspace identity, or the Setup wizard |
| Company, base money, first period | `athena ledger company save --name ... --label ...`, `currency save --code ... --label ...`, `period save --company ... --name ... --start ... --end ...` | Build mode → Setup (steps 1, 3, 4), or Ledger setup |
| Sign in as root | `athena user list` only inspects; sign-in is interactive | The sign-in page |
| Change the root password | — (administrators never set passwords, not even from the command line) | The user menu → Change password |
| Invite the first owner | `athena user invite <name> --owner` | Build mode → Access (after the first owner exists) |

## 10. Finish setup in the desk

Build mode → Setup walks the workspace to ready in six steps: company,
logo, base money, first period, first owner, and a readiness checklist.
Each step has a command-line equivalent: `athena ledger company save`,
`athena workspace identity set --logo-light ...`,
`athena ledger currency save`, `athena ledger period save ...`,
`athena user invite <name> --owner`. The financial year the period step
opens with it is the exception: it has no `ledger` command yet, so only
the wizard and the Ledger setup page create it. The logo and the owner
invite can be skipped and done later; the readiness list shows what is
ready, missing or skipped, plus the books checks (account types, posting
accounts, posting rules) that the Ledger setup page completes.

## 11. Back up

Nothing takes a database dump automatically. Dump a Workspace database by
hand, before upgrades, `athena sample update`, and anything destructive:

```sh
mariadb-dump -h 127.0.0.1 -P 3306 -u athena -p --single-transaction --routines --events acme_trading > acme_trading-$(date +%F).sql
```

`-p` asks for the password so it stays out of your shell history. The
dump contains your business data: keep it outside the repository and do
not commit it. Restore into an empty database with `mariadb ... acme_trading < file.sql`
(**unverified**; the dump command ran against the throwaway database and
produced a file, the restore was not run). The Workspace folder is a Git
repository for its configuration; uploads under `storage/uploads/` are
ignored by Git and need their own copy. Decision Z6 targets a nightly
`mariadb-dump`; Athena does not schedule it.

## 12. Check your setup

```sh
athena doctor --workspace acme_trading
```

`doctor` checks that MariaDB is reachable, system migrations are applied,
the disk has room, the HTTP address is free and the UI is built into the
binary. Verified output on a throwaway Workspace:

```text
ok   mariadb    mariadb/plain_demo reachable
ok   migrations 27 of 27 applied
ok   disk       /.../plain_demo has 5.4 GiB free
ok   port       127.0.0.1:3497 is free
warn frontend   no built UI in this binary (entry page status 404); build the web UI
doctor status=warn checks=5 ok=4 warn=1 fail=0
```

The `frontend` warning appeared because that binary came from `go build`
without the web build. A binary from `make build` embeds the UI.
`athena doctor --json` prints machine-readable output; the exit status
is 1 when any check fails. `athena migrate status --workspace acme_trading`
lists the migrations.

## Troubleshooting

| What you see | Cause and fix |
|---|---|
| `cannot connect to MariaDB at 127.0.0.1:3306 as athena: ... connection refused` | MariaDB is not running or listens elsewhere. Start the service, check the port with `--port`. Verified message. |
| `Access denied for user` | Wrong login or password, or the user exists only for `localhost` while Athena connects to `127.0.0.1`. Create both users as in section 3. |
| `Unknown database '...'` | The Workspace database was dropped or you are pointed at the wrong server or home. Run `athena doctor --workspace <slug>`; with `make run`, create the database named in `ATHENA_DATABASE_URL` or use `athena new` instead. |
| `workspace "x" not found in <home>` | The slug is wrong. Slugs are lowercase with underscores; list the folders in the home. Verified message. |
| `Athena is already running <Name> (<slug>) at http://127.0.0.1:3000 (pid N); stop it first` | One server per user. Stop it (`make stop`, or end the process) first. Verified message. |
| Port in use | Another program holds 3000. Use `--addr 127.0.0.1:3001` or `make run ADDR=127.0.0.1:3001`. `make stop` stops only an `athena` process. |
| `pnpm install` fails with a store or version mismatch | Use exactly pnpm 11.22.0 (`corepack enable`). `make` keeps its store in `.cache/pnpm`; delete `.cache` and `web/node_modules` and run `make web-deps`. **Unverified**. |
| The desk looks old, or `doctor` shows `no built UI` | The binary was built without the web build. Run `make build`, not only `go build`. |
| `make run` says `ATHENA_DATABASE_URL is not set` | Copy `.env.example` to `.env.local` and set it. Verified in the Makefile. |


## Replay this guide
`scripts/e2e-install.sh` replays this guide against throwaway homes,
workspaces, databases and loopback ports, then cleans up:

```sh
make build && ./scripts/e2e-install.sh
```

It reads the database server login from `ATHENA_TEST_DATABASE_URL`,
falling back to `ATHENA_DATABASE_URL` in `.env.local`, exactly like
`make test`, and never touches real homes or databases.
