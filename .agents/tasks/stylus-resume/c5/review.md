# C5 party ledger: Desk settle panel (slice 7) and USD 100 fixture with G7 docs (slice 9)

Branch feat/c5-party adds four commits on merge-base 2d9b2cc: e8e9d92 (Desk "Settle against invoices" sheet on Records, `web/src/settle.ts`), 3a8430d (USD 100 golden fixture and G7 docs), 08d39cd (slice 9 checkpoint record) and 40180fd (fixes from the earlier review pass). The sheet prefills company, book, control account, currency, amount and side from the voucher's books entries, asks for the party, and fills a proportional split into editable inputs before Apply. This pass re-checks the earlier CHANGES_REQUESTED findings against the new commits. Suites were not re-run; results are taken from the commit messages and `summary-slice-9.md`. The reviewed delta is `2d9b2cc..HEAD`; `git diff origin/main` also shows unrelated reversals (TS slice 5 files) because the branch is behind main (1064552).

Watch for: (1) the branch must be rebased or merged onto main before merge, and `tasks.md`, `README.md`, `overview.md` and `decision-log.md` will likely conflict (confirmed, branch is behind by the TS slice 5 and F4 work); (2) both open invoices render as "Invoice 01a226c6… · line 1", so a clerk cannot tell two invoices apart (confirmed in the 1440 and 375 screenshots); (3) the default posting date uses the UTC date, which can be yesterday in Nairobi after 21:00 (likely); (4) the fixture's "booked 13,000" is computed in the test, not read from the ledger (confirmed, informational).

**Verdict**: APPROVED

## High-level view
The panel is one DetailSheet inside RecordsPage, opened from a submitted payment or from a Records toolbar button shown only on submittable types. Everything it sends goes through the existing `ApplySettlement` and `ListOpenItems` RPCs. The client-side splitter in `settle.ts` is a preview port of the kernel allocator, and the server remains authoritative.

Slice 9 is now backed by a recorded checkpoint: commit 08d39cd and `summary-slice-9.md` list build, vet, gofmt, the fixture test, `go test -p 4` on posting, ledger and server, `make generate` and the web checks, run on the slice 7 fix tip that contains 3a8430d. The earlier "unrecorded" finding is resolved.

The earlier everyday-words, toolbar, footer and 375 px findings are fixed in 40180fd, and screenshots for both themes at four widths are committed.

<details>
<summary>Issues (4)</summary>

1. **Indistinguishable invoice rows** (confirmed) — open items show only the first 8 characters of the source voucher id plus "line N"; two invoices from the same batch look identical. Show the invoice's date, number or total when available.
2. **UTC default posting date** (likely) — `new Date().toISOString().slice(0, 10)` gives the UTC day. Build the date from local year, month and day.
3. **Merge conflicts expected** (confirmed) — the branch sits on 2d9b2cc while main is at 1064552. Rebase, resolve the docs and `tasks.md` conflicts, and keep the Open line wording that C5 completes at merge.
4. **Fixture is partly self-computed** (confirmed, non-blocking) — the 13,000 booked base is `100 x 130` in the test, and the receivable net of -13,000 follows from the receipt credit of 13,200 plus the FX debit of 200. No invoice posting is read back. Acceptable for G7.7, since slice 8 covers submit.

</details>

<details>
<summary>Details</summary>

## Slice 9 re-verification

The fixture posts a receipt of 13,200 through `engine.Post`, applies USD 100 against an item booked at 130 with a rate of 132 at settlement, and asserts settled base 13,200, gain 200, FX legs (receivable debit 200, fx_gain credit 200) and ledger nets of bank 13,200, receivable -13,000 and fx_gain -200. The numbers are exact and match the brief. The test only seeds a `bank` account in the shared settle setup, which does not change other settlement tests' expectations as far as the diff shows. The receipt is posted directly through the engine rather than a submit, which the summary states as a known limit.

Docs match the implemented behavior. The README line says reverse stays on the CLI and the Desk offers "Settle against invoices" and "Settle". The overview row adds `ledger:close` and replaces the open O-011/O-012 text with the Z2 decision, and the decision-log row records G7.2 to G7.8. Z2 edges are recorded as none. The summary's claim that 3a8430d is patch-identical to 5536799 in the merge worktree was not independently checked.

## Settle panel screenshots (slice 7)

Screenshots were viewed from `.agents/tasks/beta-c5/shots-s7/` (light and dark, 375/768/1280/1440, committed with run logs reporting 0 page errors). At 1440 light, the sheet shows Payment details with a read-only "acme · main · USD" line behind "Change details", the party pickers, open invoices with "Left to pay" and editable amounts (50 and 20 against a payment of 70), the date, the optional reason, and a pinned Split remainder and Settle footer with one primary action. At 375 the sheet becomes a bottom drawer with stacked rows and the full-width Settle pinned at the bottom. At 768 dark the sheet shows "Auto" placeholders for untyped amounts and the footer is pinned. Builder words are gone from the visible state, colors use tokens (no hex or rgb in the diff), and the button carries a disabled reason when `ledger:write` is missing. The evidence requirement is met.

## Open invoice labels

The label is built as the item's voucher type label, `sourceVoucherId.slice(0, 8)`, an ellipsis and the instalment number. With uuid v7 ids from the same minute the first 8 characters are identical, as in the screenshots. For an everyday clerk this is the one real usability gap left. It is not a correctness problem, because the checkbox and amount belong to a specific item id.

## Default posting date

`settleDate` is initialised from `toISOString()`. Between local midnight and 03:00 UTC+3 the default is the previous day, which can land in a closed period and demand a reason. The user can change it, so it is not blocking.

</details>

<details>
<summary>File map</summary>

- `web/src/pages/RecordsPage.vue`: settle sheet, toolbar entry (submittable types only), footer actions
- `web/src/settle.ts`, `web/src/settle.test.ts`: client split preview port and tests
- `web/src/copy/glossary.ts`, `web/src/components/PageSwitch.vue`: everyday words, permission props
- `internal/posting/settlement_test.go`: USD 100 fixture
- `README.md`, `docs/architecture/overview.md`, `docs/decisions/decision-log.md`, `.kiro/specs/athena-beta/tasks.md`: G7 docs and C5 tick
- `.agents/tasks/beta-c5/`: settle-scenario.js, shots-s7 screenshots and logs, summary-slice-9.md

Full diff: `git -C /Users/iampaulking/projects/duchess/athena-erp-c5 diff 2d9b2cc HEAD`

</details>
