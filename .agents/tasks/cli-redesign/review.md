# Review: cli-redesign (pass 2, 43242b8..HEAD)

**Verdict**: APPROVED

Both blocking findings from the prior pass are fixed in e9d8b00: CHANGELOG Unreleased now has the Added entry for the new commands, flags and ADR-0042, plus Changed and Deprecated entries. The stale "make run gives the server a Files directory" line now says `athena run`.

## Sponsor requirements checked
- Home discovery order (--home, ATHENA_HOME, walk up, ~/athena) is in `internal/workspace/locate.go`. An explicit --home or ATHENA_HOME without a home file errors and never falls through.
- Workspace order (-w, current folder, ATHENA_WORKSPACE, .current, only Workspace) is in `ChooseWorkspace`. TestChooseWorkspace covers it.
- Config precedence has TestConfigPrecedenceMatrix and related tests.
- `athena serve` and ATHENA_DATABASE_URL are deprecated with warnings and not removed.
- `make run`, `stop` and `restart` print a pointer and exit 1. `scripts/stop-athena.sh` is deleted.
- ADR-0042 is Proposed. The decision log, docs/README, README, getting-started, cli-and-ai, operations-reference, AGENTS.md, CHANGELOG, .gitignore and .env.example are updated.
- Evidence in commit messages: vet, build, go test and make test pass. e2e-install passes 29/0 and e2e-cli passes 175/0. The Windows build fails only in lock.go, which the docs state is unsupported. Restore, drop and db shell were not hand-verified, and the docs mark them so. They have unit tests.

## Non-blocking
1. `athena doctor --addr` does not read `server.addr` from config.
2. `ReadActive` takes a brief shared flock, so it could make a concurrent Acquire report "already running".
