# Review: C10 slice 2 provider inbox (r-c10s2)

Verdict: PASS

Tree: `../athena-erp-c10-s2-r`, detached at 47dd6e4, clean at inspection
(`git status --porcelain` empty before `.env.local` was copied in for tests).
Slice commit 47dd6e4 touches exactly 4 files: `internal/integrations/inbox.go`,
`internal/integrations/verify_test.go`, `internal/secrets/keys.go`,
`internal/secrets/secrets_test.go`.

1. HMAC real — `Verify` checks HMAC-SHA256 with `subtle.ConstantTimeCompare`;
   `DefaultRotationWindow` is 72h; the previous key (active-1) is tried only
   when `active.Version > 1` and the active row is younger than the window, and
   a revoked/missing previous version fails closed. Ran `TestIngestKeyWindow`
   (PASS): active v2 verifies, previous v1 verifies inside the window, and
   after aging the active row past a 1h window the previous key is rejected
   while the active key still verifies. Claims are validated, not trusted:
   `validateClaims` requires non-empty merchant/identity strings and a present
   amount; rejects covered by `TestIngestRejects` (PASS). No merchant registry
   lookup — shape-only per the beta scope, documented in code.
2. Dedupe real — `Ingest` claims `events.Claim(tx, provider-inbox, provider,
   eventID)` on the PK `(consumer, event_id, effect_key)`; a duplicate key
   returns the same Operation_ID with `duplicate=true` and records nothing new.
   The claim key carries no key/signature material, so it is key-independent.
   Ran `TestIngest` (double delivery collapses to one `athena_events` row) and
   `TestDedupeIgnoresTheKey` (same event under another key collapses) — PASS.
3. Operation_ID deterministic — `MapOperationID` is pure
   `"inbox-"+hex(sha256(provider\x00eventID))`: no randomness, no clock.
   Ran `TestMapOperationID` (deterministic, distinct, fits 140 chars) — PASS.
4. Evidence — each accepted delivery emits `provider.received` with the mapped
   Operation_ID, subject `provider:eventID`, and payload
   `{provider, provider_event_id, key_version}`; `TestIngest` reads the row
   back. Raw-body archive is deferred to migration 25 per the file comment and
   ADR-0035. No mark-paid path by construction: the package holds only
   `Verify`/`Ingest`/`MapOperationID`; grep for paid/mark-paid hits only the
   stating comment.
5. Secrets — `ActiveVersionInfo` returns the highest active row with its
   creation time; `KeyForVersion` resolves the ref, enforces the provider,
   refuses revoked versions and allows retired ones. Ran
   `TestActiveVersionInfo`/`TestKeyForVersion` — PASS. No key material in
   errors/spans: `Verify` errors name provider/event only, claims errors name
   fields only, `FileProvider.Key` errors name the locator only, and the
   ingest span carries provider/operation_id/duplicate/outcome only;
   `TestIngestRejects` asserts errors contain neither body nor signature.
6. Carry — `git diff 54430ee..47dd6e4` on the 4 slice files is empty; the only
   README delta is main-side (innodb note). Worker's affected green at 54430ee
   is in `suite.jsonl` (exit 0, clean, 276s). Reran affected at 47dd6e4 through
   the main-repo suite: `cmd/athena`, `internal/integrations`,
   `internal/secrets` all ok (232s/40s/107s), exit 0.
7. Scope — the 4 files above only. No migration 25 file (absent from
   `sysmigrations.go` and the tree — still held), no proto/server/CLI/Desk in
   the diff. `gofmt -l cmd internal` empty, `go build ./...` and
   `go vet` on both packages clean; `make generate` trivially stable (no
   `.proto` in diff); web untouched.

Skipped: nothing. Browser pass not applicable (no Desk in this slice).
