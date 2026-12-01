# Review brief: C10 slice 3 (migration 25 + Property 26)

Worker: w-c2. Branch `feat/c10-integrations`, commit f77b02f on origin/main ca6ad9d.
Scope: migration 25 (integrations tables: provider inbox, attachments, search
index, comments — verify tables match ADR-0035) + Property 26 rapid properties
in inbox_test.go (Req 15.1/15.2/15.3: HMAC verify, dedupe, Operation_ID mapping)
+ ADR-0035 note. No proto/web changes.

Verify: worker evidence (affected green pre-commit on identical content:
cmd/athena 294s, integrations 76s, server 286s; rebase onto C5s6+C7s8 main
clean + disjoint + byte-identical + build/vet re-green — verify the carry),
migration 25 applies cleanly on the full 1..25 chain (versions contiguous, no
gaps; seeds nothing), Property 26 genuine (real rapid properties, meaningful
iterations, fail-before plausible for HMAC/dedupe/mapping edges), ADR note
accurate, no writer-yet note honest (slice-5 decision recorded). Re-run
affected through the main-repo suite by absolute path (or verify reuse).

Verdict line: `Verdict: PASS` or `Verdict: NEEDS_CHANGES`.
Report to master with `say master "C10 SLICE 3 REVIEW: PASS/NEEDS_CHANGES <one line>"`.
Reads only in the detached tree; never merge/push/spawn.
