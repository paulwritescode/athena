# The command line, and driving Athena with an AI agent

Everything the desk does for setup can be done with the `athena` command.
That makes Athena easy to hand to an AI agent: the agent runs commands,
reads their output, and you review the result. This guide maps the
commands by task and gives a prompt you can paste. Install and first run
are in [Getting started](getting-started.md).

Rules that hold for every command:

- Run `athena status` first. It prints the home, the Workspace and the rule
  that chose each, so an agent knows what it will act on. `athena` finds
  the home from the repository root, a subfolder or `bin/`.
- Pick the Workspace with `--workspace <slug>` (or `-w`). Without it the
  folder you are in, `ATHENA_WORKSPACE`, `athena use` and the only
  Workspace decide, in that order. Never use
  `--project` (the old word).
- **The CLI acts as the operator, without Grants.** It is not checked
  against Roles, so it can read and change everything in the Workspace's
  database. Treat it like root access to that Workspace.
- Most commands take `--json` for output a program can read.
- `athena help` prints every command and flag. `athena <command>` with
  no verb prints that command's usage and examples.
- Commands that touch a Workspace apply pending system migrations first,
  as the server does.
- Examples use a Workspace called `acme_trading`. Verified examples ran
  against a throwaway MariaDB 11.8.8; the rest are taken from the
  command's own usage text and are marked **usage only**.

## Command map by task

### Set up a home and Workspaces

```sh
athena init --user athena                     # creates ./workspaces; password from --password-stdin, ATHENA_SERVER_PASSWORD or a prompt
athena new "Acme Trading" [--logo ./logo.png] [--sample event-management]
athena run [--workspace acme_trading] [--addr 127.0.0.1:3000]
athena doctor --workspace acme_trading [--json]
athena version
```

`athena run` and `athena stop` start and end the server from the repository
root. `athena serve` and `ATHENA_DATABASE_URL` still work without a home but
are deprecated and will be removed in two releases; use a Workspace.
`athena backup`, `restore`, `drop`, `db shell` and `build` are covered in
[Getting started](getting-started.md#11-back-up).

### Settings
```sh
athena config list [--sources] [--json]       # every setting; secrets show as ********
athena config get database.user
athena config set database.user app --global  # the home; leave out --global for the Workspace
athena config set database.password --global < password.txt   # a secret comes from stdin or a prompt, never an argument
athena config unset files.dir
athena config migrate --dry-run               # plan to split a legacy ATHENA_SERVER_URL; the real run needs a terminal
```
The settings are `server.addr`, `database.host`, `database.port`,
`database.user`, `database.password`, `files.dir`, `secrets.dir` and
`telemetry.endpoint`. The first layer that defines a value wins: flag,
environment, the Workspace `.env.local`, `.env` and `athena.yaml`, then the
home `.env.local`, `.env` and `athena-home.yaml`, then the clone's root
`.env` (address, files directory and telemetry only), then the default.
`secrets.dir` defaults to `<home>/secrets/<slug>`, outside the Workspace folder and its backups (keys already in `<Workspace>/secrets` are still read, never moved). `athena drop` leaves the keys and prints where they are. The old
`ATHENA_SERVER_URL` still works and wins over the separate database settings
at its own layer. These settings, the discovery rules and `athena use|list|status`
are Proposed (ADR-0042).

### Workspace identity, appearance and view scope

```sh
athena workspace identity show --workspace acme_trading
athena workspace identity set --name "Acme" --logo-light ./light.svg --logo-dark ./dark.svg --workspace acme_trading
athena workspace appearance show --workspace acme_trading
athena workspace appearance set --preset blue --workspace acme_trading      # ink slate blue sky green amber orange brown red custom
athena workspace appearance set --preset custom --accent 'oklch(...)' --charts vivid --workspace acme_trading   # usage only
athena workspace scope show --workspace acme_trading
athena workspace scope set --type client --workspace acme_trading           # no --type clears it
```

`identity show`, `appearance set --preset blue`, and `scope show` ran
and printed JSON. The view scope names one Record Type to switch the
desk by; it is a view filter, never a permission (ADR-0036, Proposed).

### Record Types and Records

```sh
athena record-types list --workspace acme_trading
athena record-types show product --json --workspace acme_trading
athena record-types save --file product.json --dry-run --workspace acme_trading   # prints the plan
athena record-types save --file product.json --workspace acme_trading
athena record-types delete product --yes --workspace acme_trading                 # drops the table
```

A Record Type file, verified:

```json
{
  "key": "product",
  "label": "Product",
  "kind": "master",
  "labelField": "name",
  "fields": [
    {"key": "name", "label": "Name", "type": "Text", "required": true},
    {"key": "notes", "label": "Notes", "type": "Long text"}
  ]
}
```

Use `record-types show <key> --json` on an existing type to see every
attribute. Changes that delete stored values need `--confirm-data-loss`;
always run `--dry-run` first. Records:

```sh
athena records create product --values '{"name":"Sugar"}' --workspace acme_trading
athena records list product [--filter expr] --workspace acme_trading
athena records lookup product tea --workspace acme_trading
athena records submit invoice <id> --revision 1 --workspace acme_trading          # usage only
athena records history product <id> --workspace acme_trading                      # Audit Log rows
athena expressions check|eval|preview <record-type> ...                           # usage only
```

### Import, export, search, attachments

```sh
athena import product --file products.csv --dry-run --workspace acme_trading   # "2 rows are valid; nothing was written"
athena import product --file products.csv --workspace acme_trading              # "created 2 of 2 rows"
athena export product --format csv --workspace acme_trading
athena search tea --workspace acme_trading
athena attachments list|add|get|rm <record-type> <id> ...                       # usage only
```

An invalid import file writes nothing and lists every issue by row and
column. Every row goes through the same write path as the desk, so field
rules, Rules and row Scope apply.

### Users, Roles and the Access Log

```sh
athena user invite alice --owner --workspace acme_trading    # prints a one-time challenge, shown once
athena user list --workspace acme_trading
athena user reset <username> --workspace acme_trading
athena role list --workspace acme_trading
athena role save --file role.json --workspace acme_trading   # usage only
athena access-log --limit 20 --workspace acme_trading
```

Users choose their own passwords with the challenge. Pass the challenge
to the person, never into a chat or a commit.

### Ledger setup and posting

```sh
athena ledger company save --name acme --label "Acme Ltd" --base-currency USD --workspace acme_trading   # usage only
athena ledger currency save --code USD --label "US dollar" --workspace acme_trading                      # usage only
athena ledger period save --company acme --name 2026_01 --label "January 2026" --start 2026-01-01 --end 2026-01-31 --workspace acme_trading   # usage only
athena ledger company list --workspace acme_trading          # verified on the sample
athena post preview invoice <id> --workspace acme_trading    # plans a submit would write, with a hash
athena post submit invoice <id> --revision 1 --preview-hash <hash> --workspace acme_trading
athena post status invoice <id> --workspace acme_trading
athena post log invoice <id> --workspace acme_trading
```

Nothing in the ledger is seeded: jurisdiction, chart of accounts and tax
are yours. Posting is Proposed and not production-ready (ADR-0023).
`athena ledger` with no noun lists every flag; `athena settle` and
`athena stock` have their own usage.

### Jobs, events, audit

```sh
athena jobs list --workspace acme_trading                    # verified
athena jobs show <id> --workspace acme_trading
athena jobs retry <id> --workspace acme_trading
athena events list --workspace acme_trading
athena audit verify --workspace acme_trading                 # verified: "Audit Log verified: 0 rows, head 0:"
```

### Secrets, Rules and files

```sh
athena secrets save --key backups --ref s3/prod-key --workspace acme_trading     # a reference, never a value
athena secrets rotate --key backups --from new.key --workspace acme_trading      # 32-byte key file, kept outside the Workspace
athena rules list --workspace acme_trading
athena rules save <key> --file rule.star --workspace acme_trading                # usage only
athena rules simulate <key> ... --workspace acme_trading                         # rolled-back dry run with a diff
athena files list --workspace acme_trading
```

Secrets are references only. Keep key files outside the Workspace and
out of Git. Rules are Proposed and not production-ready (ADR-0016, 0020).

### Sample data

```sh
athena new "Demo Events" --sample event-management        # a fresh Workspace with the Circle Space company
athena sample update --sample event-management --dry-run --workspace demo_events
```

`sample update` prints `Would update: 0 Record Types to create, 0 to
change, 33 unchanged.` on an unchanged sample Workspace. It refuses
plans that lose data. Take a database dump before running it without
`--dry-run`, and never run it on a real Workspace without one.

### Migrations and shell completion

```sh
athena migrate status --workspace acme_trading          # lists numbered migrations and when applied
athena migrate up --dry-run --workspace acme_trading    # lists pending, writes nothing
athena migrate up --workspace acme_trading
athena migrate                                          # bare: the same as up, for the chosen Workspace
athena migrate --all                                    # up for every Workspace in the home, stops at the first failure
athena completion zsh > ~/.zsh/completions/_athena       # bash and fish also work; usage only for the path
```

## Driving Athena with an AI agent

An agent works well here because the CLI is complete, prints plans before
changes (`--dry-run`), and refuses destructive steps without a flag. The
risk is the same as for any operator: the CLI skips Grants.

### What to give the agent

1. The repository path and the path of the home (for example `~/athena`).
2. This guide, `docs/guides/getting-started.md` and `AGENTS.md`.
3. The output of `athena help`, so it uses real flags and not guesses.
4. The Workspace slug, passed as `--workspace`.
5. A clear statement of which Workspace is a **scratch** one the agent
   may change freely, and which is live and off limits.
6. The MariaDB password only through the `ATHENA_SERVER_PASSWORD`
   environment variable in your own shell, never in the prompt.

### Prompt template

Paste this and fill the brackets:

```text
You are setting up an Athena ERP Workspace with the athena command line.

Context
- Repository: [path to the clone]. Home: [path to the home, for example ~/athena].
- Read docs/guides/cli-and-ai.md, docs/guides/getting-started.md and AGENTS.md first.
- Run `athena help` and use only flags it lists. Do not guess flags.
- Run `athena status` first, and use --workspace [slug] on every command.
  Never use --project.
- Vocabulary: Record Type (a table), Record (a row), Pack, Workspace, Rule
  (Starlark only) and Grant (a permission). Do not use the old terms.
- The CLI acts as the operator and skips Grants, so every change is real.

Goal
[one paragraph: what the Workspace is for and what must exist at the end]

Rules you must follow
- Work only in the Workspace [scratch slug]. If a command would touch any
  other Workspace or database, stop and ask me.
- Before any change that writes, run it with --dry-run (or `show`/`list`)
  first, show me the output, and wait if it deletes data.
- Never print, log, echo or commit a password, an invite or reset
  challenge, a token, a key file, or the contents of any .env or .env.local.
  The database password is in ATHENA_SERVER_PASSWORD in my shell.
- Do not run `record-types delete`, --confirm-data-loss, `sample update`
  without --dry-run, `migrate up` on a Workspace I did not name, or drop
  or dump a database unless I ask in this conversation.
- Do not commit, push or change any file outside [allowed folders].

When done
- Run `athena doctor --workspace [slug]`, `athena migrate status --workspace [slug]`
  and `athena record-types list --workspace [slug]`.
- Report each command you ran, its result, and anything you could not
  verify. Do not claim it is production-ready.
```

### Example prompts

Create a Workspace:

```text
In the home ~/athena, create a Workspace named "Lakeside Cafe", then run
`athena doctor --workspace lakeside_cafe`. Do not start the server. Show me
the commands and their output.
```

Define Record Types:

```text
In the Workspace lakeside_cafe, define Record Types Product (name, price,
category) and Supplier (name, phone). Write each as a JSON file in /tmp,
run `athena record-types save --file ... --dry-run` and show me the plan,
then save them after I say yes. Use `athena record-types show <key> --json`
on an existing Record Type to copy the exact field attributes.
```

Set appearance and identity:

```text
For lakeside_cafe, set the appearance preset to green and the display
name to "Lakeside Cafe". Show `athena workspace appearance show` and
`athena workspace identity show` before and after.
```

Import data:

```text
Import /path/products.csv into the Record Type product in lakeside_cafe.
Run `athena import product --file ... --dry-run` first. If it lists
issues, show them and stop. If it is clean, run the import and then
`athena export product --format csv` to compare the row count.
```

Check posting:

```text
In the Workspace demo_events (a sample Workspace), pick one submitted
invoice with `athena records list invoice`, then run
`athena post status invoice <id>` and `athena post log invoice <id>`
and explain each posting group in plain words. Do not submit or cancel.
```

### Which commands an agent may run
- **Read only, safe to run unasked:** `status`, `list`, `doctor`, `migrate status`, `config list`, `config get` of a non-secret, `version`, `help`, and the list and show verbs of other commands.
- **Changes state, run only when asked, then say what changed:** `init`, `hosts add`, `hosts remove`, `new`, `use`, `run`, `stop`, `backup`, `migrate up`, `migrate --all`, `config set`, `config unset`, record, user and role writes, `import`.
- **Destructive or hard to reverse, needs your approval each time:** `record-types delete`, `sample update` on a real Workspace, `restore`, `drop`, `config migrate`. These three need a terminal and a typed confirmation, so an agent cannot complete them alone. Never pass `--yes` to `drop` or to any command that reaches a database admin account on a server you did not name; `--yes` on `init` only takes the defaults of the questions.
- **Never:** print or paste `.env` contents, pass a password as an argument, use `config get --reveal`, pick a Workspace you did not name when several exist, or run tests against `~/athena`.

### What an agent must never do

- Print or store a password: the MariaDB password, the `administrator`
  password, an invite or reset challenge, session or CSRF tokens, or key
  files. They appear once, on your terminal.
- Read, print or commit `.env.local` or any `.env` file. Only
  `.env.example` is tracked.
- Run destructive commands without a dry run and your approval:
  `record-types delete`, `--confirm-data-loss`, `sample update` without
  `--dry-run`, dropping databases, `migrate up` outside the named
  Workspace.
- Point at a live Workspace without asking. If the slug is not the one
  you named, it must stop.
- Run `git push`, `git reset --hard` or force operations.
- Describe Proposed features as accepted or production-ready.

### Verify the agent's work

```sh
athena doctor --workspace lakeside_cafe                   # five checks; exit 1 on a failure
athena migrate status --workspace lakeside_cafe           # every migration applied
athena record-types list --workspace lakeside_cafe        # the types you expected
athena audit verify --workspace lakeside_cafe             # the Audit Log chain is intact
athena access-log --limit 20 --workspace lakeside_cafe    # who signed in and what changed
athena sample update --sample event-management --dry-run --workspace demo_events   # sample Workspaces only
git status                                                # no stray or secret files
make test                                                 # when the agent changed code
```

`make test` runs the Go and web tests. MariaDB tests run only when
`ATHENA_TEST_DATABASE_URL` is set, or you opt in to your home's server login
with `ATHENA_TEST_USE_HOME=1 make test`, and each creates and drops its own
`test_athena_*` database. Without either, they skip.
