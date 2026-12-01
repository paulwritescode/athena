# Verification record: docs-getting-started

Environment: macOS arm64, MariaDB 11.8.8 throwaway server on 127.0.0.1:3399 (temp datadir, temp HOME, deleted afterwards). The live Gravitus Workspace and `.env.local` were not touched or read.

## Run and passed
- `go build ./cmd/athena`, `GOOS=linux go build`, `GOOS=darwin go build`: ok.
- `GOOS=windows go build ./cmd/athena`: FAILS (`syscall.Flock`, `LOCK_EX`, `LOCK_NB`, `LOCK_UN` undefined in internal/workspace/lock.go). Docs say Windows unsupported, use WSL2.
- `athena help`, `version`, and usage of workspace, ledger, secrets, records, sample, user, post, import: output matches docs.
- `athena init ~/athena --host 127.0.0.1 --port 3399 --user athena` (password via ATHENA_SERVER_PASSWORD): "Home ready"; wrote athena-home.yaml, .env.local, .gitignore.
- `athena new "Plain Demo"`, `athena new "Docs Demo" --sample event-management`: ok; sample seeded 33 Record Types, 31 accounts, 12 periods, 9 Rules, 15 lists, 650 records.
- `athena run --addr 127.0.0.1:3498`: listening, `/healthz` 200. Second run: "Athena is already running ... stop it first".
- Sign-in: POST AuthService/Login as administrator with the database login password: 200; wrong password: 401. No generated password was printed (password was 19 characters).
- `athena doctor`: 4 ok, 1 warn (frontend, binary built without web build), exit 0.
- `athena migrate status`, `workspace identity show`, `workspace appearance set --preset blue`, `workspace scope show`, `record-types list|show|save --dry-run|save`, `import --dry-run`, `import`, `records create|list`, `export`, `search`, `ledger company list`, `user invite alice --owner`, `user list`, `user reset administrator` (prints a challenge), `user set administrator --disable` (refused: cannot be suspended), `jobs list`, `audit verify`, `sample update --dry-run`, `completion zsh`: ok.
- `mariadb-dump --single-transaction --routines --events plain_demo`: wrote 110403 bytes.
- Errors seen verbatim: connection refused on init, `workspace "nope" not found`, already running.
- Link check of README.md, docs/README.md, AGENTS.md and the three guides: no broken relative links.
- `go test ./internal/server -run 'Terms|Vocabulary'`: ok.

## Unverified
- Linux and Windows/WSL2 install commands (apt, dnf, pacman, systemctl, wsl --install); no such machine.
- `mariadb-secure-installation`, narrowed GRANT pattern, special characters in the password inside a DSN.
- Restoring a dump; pnpm store mismatch fix; `corepack enable` with the pinned pnpm; Buf install.
- Whether the old root password still signs in after `user reset administrator` until the challenge is used.
- `make build`, `make test` (not run; no product code changed).
- Commands marked "usage only" in cli-and-ai.md (ledger save, post, rules, secrets, attachments).
