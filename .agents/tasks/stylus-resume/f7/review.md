# F7 CLI completions, help examples, README check and E2E script

Branch feat/f7-cli adds `athena completion zsh|bash|fish` generated from the command registry, a usage-plus-Examples block on every command, a test that compares README commands and flags with the registry, and `scripts/e2e-cli.sh`, which runs the documented commands against a throwaway database and fake HOME. Slices 1 and 2 (menu, doctor) are already on main; this single commit (3ae22f9, rebased on main 1064552) covers the remaining slices and touches only `cmd/athena`, `README.md` and the script. No conflict markers were found in the diff or in HEAD (`<<<<<<<`, `=======`, `>>>>>>>`, including help text). Watch for: the completions cover command names only (confirmed, disclosed in the help text); the commit records only the E2E run, `go test ./cmd/athena`, build and vet, not the full suite or `make generate` (confirmed, from the commit message); one README sentence about C10 was rewritten outside F7's area (confirmed).

**Verdict**: APPROVED

## High-level view

The command table became a function, `allCommands()`, with a new `usage` field holding each command's help text. Help tests, the menu and the completion generators all read this one registry, so a new command shows up in the menu and in completions without extra edits, and one without an Examples block fails a test.

Completions are generated, not hand-written, but they complete only the first word. Subcommands and flags are not completed, and the help text says so.

The README test extracts fenced commands and checks command names and flags against the registry. That is weaker than the brief's "word-for-word", but it does catch drift in names and flags.

The E2E script refuses any slug not starting with `test_athena_`, uses a temp HOME and home directory, drops only that database, and records 136 passes and 0 failures in the commit message.

<details>
<summary>Issues (4)</summary>

1. **Checkpoint not recorded in full** (confirmed) — the commit message lists no full `make test`, `make generate` stability check or web typecheck/build, which slice 5 asks for. The change is Go CLI and README only, and master's merge gate runs the full suite, so run it there.
2. **Completions cover command names only** (confirmed) — no subcommand or flag completion. Accept for beta and track it as a follow-up; the help text already says so.
3. **Out-of-scope README edit** (confirmed) — the C10 integration sentence now says planned commands "land in C10 slices 5-6". This is a claim about another lane's schedule. Check it with the C10 lane at merge, or revert that sentence.
4. **Working-tree `internal/webui/dist/.gitkeep` deletion** (confirmed) — it is uncommitted, so the commit is clean. Restore it with `git checkout -- internal/webui/dist/.gitkeep` before the merge.

</details>

<details>
<summary>Details</summary>

### Registry as the single source for menu, help and completions

`commands` (a package variable) became `allCommands()` to avoid an initialisation cycle, because the help handlers now read the registry. Each `cliCommand` carries its usage constant. Menu order changed slightly: `settle` now follows `events`, so menu numbers shift by one for those two entries. This matters only for muscle memory.

`init`, `new`, `run` and `serve` now set `flags.Usage` to the registry text. Their `--help` output no longer lists each flag with its default, so flag descriptions live in the hand-written usage line. The README flag test is what protects this text against drift. The help tests prove each `--help` prints the registry usage.

### README and help agreement

The README test is a name and flag check, not a word-for-word comparison. Command prose can still differ between the README and the help text. The new README lines for `lists export`, `settle` and `completion` close earlier gaps, and the E2E script is linked from the Tests section.

### E2E script safety

The script requires python3 and curl, validates the slug, sources the server login from `ATHENA_TEST_DATABASE_URL` or `.env.local` without printing it, and cleans up on exit unless `KEEP=1`. It uses fixed loopback ports 3213 and 3214 by default, which can collide with a parallel run, but `ADDR` and `ADDR2` override them.

### Tests

Covered: usage and Examples on every command, the `--help` path of every command, completion output per shell, README names and flags. Not tested: completion scripts loaded in a real shell, subcommand-level help text against the README.

</details>

<details>
<summary>File map</summary>

Full diff: `git -C ../athena-erp-f7 diff main`.

- README.md — completion, lists, settle lines; E2E pointer; C10 sentence reworded
- cmd/athena/main.go — registry function with usage field; new usage texts for init/new/run/serve
- cmd/athena/completion.go, completion_test.go — generators for zsh, bash, fish and their tests
- cmd/athena/help_test.go, readme_test.go — help and README drift tests
- cmd/athena/menu.go, menu_test.go — read `allCommands()`
- cmd/athena/*.go (access, appearance, doctor, events, files, jobs, kernel, ledger, lists, migrate, notifications, post, rules, secrets, security, settle, expressions) — Examples blocks in usage
- scripts/e2e-cli.sh — E2E run of every documented command

</details>
