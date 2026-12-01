# Review brief: C5 slice 8 (open-item creation + ADR-0031 amend)

Worker: w-c1. Branch `feat/c5-party`, commit 24ecb55 on origin/main ca6ad9d.
Scope: posting a receivable/payable control leg on submit creates the open
item(s) in the same transaction (one per instalment; one item when no schedule);
cancel reverses them; through posting control sources. SourceType/SourceID name
the voucher (voucher-scoped identity) + InstalmentNo leg index; item
party_type/party_id copied from the leg's party reference; due date NULL at
creation (plan channel is a follow-up). ADR-0031 amended with the creation rule
(Proposed kept). Files beyond the brief list: lifecycle.go hook + settlement.go
void method (required by the slice per worker; verify neither breaks lane
ownership — posting submit/cancel path was list-to-master per the brief rule).

Verify: worker evidence (full gate green pre-rebase; rebase clean with slice 6
dropped as merged, content byte-identical — verify the carry), creation in-tx
semantics (atomicity, one-per-instalment, single-item default), cancel reversal,
replay idempotency (ErrItemExists), control-account invariant 7.8 tests (submit/
cancel/replay), ADR amendment exactness, Z2 (no sentinels in new code), the two
flagged extra files justified + minimal. Re-run affected through the main-repo
suite by absolute path (or verify reuse).

Verdict line: `Verdict: PASS` or `Verdict: NEEDS_CHANGES`.
Report to master with `say master "C5 SLICE 8 REVIEW: PASS/NEEDS_CHANGES <one line>"`.
Reads only in the detached tree; never merge/push/spawn.
