# Review brief: TS slice 5 (auth redundant-Up fix + cmd shared-DSN + -p 4 shootout)

Worker: w-ts. Branch `feat/test-speed`, tip 22e29dd (c921d84 auth + 95426a3
cmd + 22e29dd numbers) on origin/main fd21f66.
Scope: (5a) auth: redundant per-iteration Up dropped (ownerDB+challenge) —
profiled 81.1s alone (owner property 70.6s), zero testdb.New sites, zero
timers, Now-seam already used, so NO clock injection (verify this negative:
no sleep/poll left unaddressed without reason); after-run 79.8s green.
(5b) cmd: shared-DSN conversion (TestMain + sweep + cheap hashing + shared
migrate + sharedDSNEnv + Shared cfg accessor, ~20 sites; keepers migrate/
doctor-fresh/ledger-connector/5 workspace tests with why-comments); after-run
44.2s green (keepers ~5s each, converted <=0.36s). -p 4 FULL retry GREEN 513s
wall vs -p 2 836s (39% win; auth 464s pole, server 272s, files 138s, cmd 123s,
secrets 99s; web 717 green). 7-min target NOT met (next: files/secrets).

NOT in this slice: Makefile GO_TEST_P change (needs Stylus order; expect a
follow-up). Verify no Makefile/go.mod change in these commits.

Verify: auth fix minimal + correct (no behavior change, same oracles), cmd
conversion real (keepers hold, no test weakened — diff test bodies), numbers
match suite logs, measure.md accurate, no production file touched (test-only).
Re-run affected through the main-repo suite by absolute path (or verify reuse).
Full-suite confirmation rides the merge gate.

Verdict line: `Verdict: PASS` or `Verdict: NEEDS_CHANGES`.
Report to master with `say master "TS SLICE 5 REVIEW: PASS/NEEDS_CHANGES <one line>"`.
Reads only in the detached tree; never merge/push/spawn.
