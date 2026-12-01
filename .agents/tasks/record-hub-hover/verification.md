# Verification: record hover card and record hub (branch record-hub-hover)

## Browser harness (run, not skipped)
`.agents/bin/suite -- .agents/bin/browser .agents/tasks/record-hub-hover/harness.js --shots .../shots` from the worktree.
- Run 1 (before fix): exit 0, 0 page errors.
- Run 2 (after fix, harness now also asserts exactly one hover card per hover): exit 0, 124 ok lines, 0 page errors.
- Covered on the event sample: hover cards (Supplier, Purchase invoice, linked Event), client hub with secondary sidebar, collapsed primary, no duplicate entries, invoice created from the hub shows in Sales invoice, payment shows "Paid so far KSh 154 200. Remaining KSh 0.", leaving the hub restores the normal sidebar.
- Same hub, sidebar and hover checks on the workshop fixture (Customer, Job, Part, Bill, Payment).
- Screenshots at 375, 768, 1280, 1440 in light and dark in `shots/`. I opened event-hover-light, event-hub-light-1280, event-hub-dark-375, event-hub-effect-light and the post-fix hover shot. The others were not viewed one by one; the harness measured them (asserts only, no pixel review).

## Defect found and fixed (commit 0b09872)
The same record in two table rows (two invoices of one Event) opened two stacked hover cards, because the "one open card" key was record-based. The key is now per component instance. Test added; harness asserts one card.

## Observations not fixed (left for the sponsor)
- Breadcrumb in the hub shows a truncated id (`01a22d04...`) instead of the record name.
- Hover footer reads "70 guest" (singular label, no plural form in the library).
- At 375 the hub's edit-form action bar (Delete, Cancel, Save) sits right above the bottom nav and crowds it.

## Checks
- `vue-tsc -b`: clean.
- vitest: 106 files, 992 tests passed.
- go test ./internal/server ./cmd/athena ./internal/sample ./internal/posting ./internal/auth ./internal/appearance: all ok (DSN read by the test setup; I did not source .env.local).

## Docs
ADR-0038 and ADR-0039 are Proposed. Decision log, docs/README.md, AGENTS.md and README.md reference them. Nothing is called production-ready.
Nothing pushed. The main checkout's uncommitted files were not touched. The harness and shots live untracked in the main checkout's `.agents/tasks/record-hub-hover/`.
