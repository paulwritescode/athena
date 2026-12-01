# Review: desk scope chip, donut and Home facts, realtime, phone tables

**Verdict**: APPROVED

Scope: `git diff 166d6cf..HEAD` in the desk-scope-chip-realtime-tables worktree (7 commits), FEAT-001 to FEAT-005 findings, commit messages, plan.md. Suites were not re-run; evidence below is the coder's recorded runs (vue-tsc clean, vitest 1033 passed, go tests ok, make generate no diff, full harness exit 0 in light and dark at 375/768/1280/1440 on the event sample and workshop fixture).

## Requirements check

- Scope switcher is a header chip, not in the sidebar: met. `ScopeSwitcher.vue` is deleted and has no remaining references. `ScopeChip.vue` sits in `DeskTopBar` (phone strip below 640 px), is labelled "{Label}: All", and measured 3.98:1 light and 4.72:1 dark on the header. The hub keeps it with a lock cue (ADR-0040, Proposed).
- Context column donut, nothing clipped: met. Additive categories are grouped to the top 5 plus Other before the picker runs. `DonutChart` has a wrapping legend with the full amount, and `ProgressBar` is deleted. Slices differ under the match and vivid palettes. Screenshots were opened at 1280 and 1440. The column only exists from 1280 px, so there is no phone case.
- Home stat facts on one line with equal-height tiles: met. `StatFacts.vue` shows one reserved line, rotates groups, and carries the full text in a tooltip and sr-only text. Harness checked equal tile height at 4 widths in both themes.
- Realtime without refresh, Grants and row scope respected, no values in notices: met. `internal/realtime` reads only seq, type, id, revision, action and source, never `changes`. `noticeFilter.visible` applies `principal.Can(type, read)` plus `authorizeRecord`. The session is re-checked every 30 s. Both procedures have policies. Go tests cover cross-user delivery, no Grant, row scope, resume, field set and revoked session. The harness measured the row at 384-428 ms and Home at about 320 ms through an in-page fetch that bypasses the Desk cache.
- Activity text tidy: met. The cause was proven to be stored data (Go and vitest round-trip tests pass first), so only presentation changed through `activityText.ts`: clipped, merged, capped at 5.
- Phone lists stay tables: met. The stacked layout is removed. The first column is pinned, there is no page-level sideways scroll, and cell values equal desktop values. The stock cells show a total or 0, and the columns drop for non-stocked types. The old "tables become stacked rows" rule is reversed in steering, the design system and AGENTS.md.

## Observations (not blocking)

1. Delete notices go to every holder of the type-level read Grant because a deleted row cannot be scope-checked. This leaks a Record id (no values) to row-scoped users outside the row's scope. It is documented in the plan and ADR-0041. Confidence: confirmed. Action: keep it in the ADR's open questions.
2. The filter runs `authorizeRecord` once per notice per stream. A bulk import fans out to N queries per open session. Confidence: likely. The 200-change cap bounds a single message, not the query count. Action: watch it before hosted use.
3. In `StatFacts.vue`, fit is estimated at 6.6 px per character, so a single long phrase can still truncate at 375 px (full text stays in the tooltip). Confidence: confirmed (coder's own note).
4. Evidence gaps: the hover card after a remote edit has unit coverage only; the stock columns were never seen with bins in a screenshot; the chip word "All clients" change was not harness-rerun, though the final full harness (9164662) passed. Confidence: confirmed. Low risk.
5. Phone toolbar wraps search, Filters and Settle onto separate lines when the search is long. This is cosmetic and was noted by the coder.
6. The late fix moving `AggregateRecords` and `UnreadCount` out of the write rate class is correct and tested. It was found because live refreshes exhausted the 60/min write budget.

No blocking issues. Docs (ADR-0040, ADR-0041, ADR-0028 note, decision log, AGENTS.md) were updated alongside the code, with Proposed status kept.
