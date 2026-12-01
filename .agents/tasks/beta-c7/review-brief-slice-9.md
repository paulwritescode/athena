# Review brief: C7 slice 9 backend (stock RPC/CLI/Desk, NO RecordsPage)

Worker: w-c7. Branch `feat/c7-stock`, commit dcb6c8f on origin/main fd21f66.
SPLIT per Stylus ruling 2026-11-25: this review covers the backend ONLY (19
files: stock.proto + generate-twice, server/stock.go + gate entries,
cmd/athena/stock.go incl. release as 6th verb, StockCheckPage.vue in the
operate nav via registry, api.ts append). The RecordsPage stock-columns touch
is slice 9b AFTER F4s2 merges — expect NO RecordsPage.vue changes here.

Stylus review notes: (1) internal/auth/principal.go changed — verify it ONLY
adds the stock permissions, no change to existing checks. (2) gate.go — every
new procedure has a policy (TestEveryProcedureHasAPolicy must pass).

Verify: worker evidence (affected green on identical content: server 197s,
stock 58s, cmd 214s, zero FAILs; web typecheck/tests/build green; rebase onto
fd21f66 replayed files byte-identical with 3 keep-both anchor resolutions —
verify the resolutions), generate-twice stable, 7 RPCs live + gated, CLI verbs
live (incl. release justification), StockCheckPage renders (routes/registry, no
App.vue touch), api.ts append-only (F4s2 rebase must stay mechanical).
Re-run affected + browser through the main-repo suite by absolute path (or
verify reuse).

Verdict line: `Verdict: PASS` or `Verdict: NEEDS_CHANGES`.
Report to master with `say master "C7 SLICE 9 REVIEW: PASS/NEEDS_CHANGES <one line>"`.
Reads only in the detached tree; never merge/push/spawn.
