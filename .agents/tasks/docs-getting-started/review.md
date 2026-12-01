# Review: docs-getting-started
Verdict: APPROVED. No blockers.

Evidence checked against the diff 166d6cf...HEAD (4 commits, 7 files, all under README.md, CHANGELOG.md, docs/ and AGENTS.md).
- Administrator password: getting-started.md matches `EnsureRoot` in internal/auth/service.go and ADR-0018. It is the database login password, 12 to 256 characters and not "administrator", otherwise a random password printed once. It is hashed at creation and unaffected by later MariaDB rotation. The guide explains how to change it (Change password in the user menu, or `athena user reset`) and warns against committing it. The 12/256 bounds match password.go.
- Windows: verification.md records `GOOS=windows go build` failing on syscall.Flock, and the docs say Windows is unsupported and point to WSL2. This matches the real build result.
- Verification: verification.md and the commit bodies list what ran against a throwaway MariaDB and what is unverified (Linux and WSL2 installs, restore, narrowed GRANT, secure-installation). Unverified items are marked in the guides.
- `--workspace` is used throughout. `--project` appears only as a prohibition. No secrets seen.
- docs/README.md lists both new guides plus the operations reference. AGENTS.md links both. CHANGELOG has an Unreleased section.
- Commits are Conventional Commits with subject only, no extra colons or commas.
