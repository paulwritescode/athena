# Stock service, stock columns on Records and submit/cancel wiring (C7 slices 9, 9b, 10, 11 plus review fixes)

Branch `feat/c7-stock` (5 commits over origin/main) adds `StockService` with 7 gated RPCs, an `athena stock` CLI and a Stock check desk page (slice 9), On hand and Available columns on Records (9b), docs sync (10), and stock movements in the voucher submit and cancel transactions (11). Commit 5e7e4ad fixes the first-pass findings: the approval hash now covers stock moves, Records loads a page of stock columns in one batched `ListBins` call, and ADR-0032 records `stock:read` as independent of the item Grant. This pass reviews the tree including that fix commit; an earlier pass of this document predated it and its findings 1, 2, 3, 4 and 6 are resolved.

Watch for: (1) `PreviewPosting` still returns no stock moves, so the approver sees only the hash for a stock-only voucher (confirmed, non-blocking); (2) the lifecycle seam is wired, not dead.

**Verdict**: APPROVED

## High-level view

Posting Rules declare stock moves as data. Submit plans each move (negative stock for valued items refused), appends the value legs, posts once and writes the stock rows under the same posting group. Cancel plans the stock mirror first, so a cancel blocked by later issues refuses before anything is written. The seam is live: `postVoucher` calls `postWithStock` and `reverseVoucher` calls `reverseWithStock`, and the tests drive submit, cancel, rollback and replay through `RecordService`.

The approval hash is now `hashNamedPlans`, used by both `PreviewPosting` (ledger.go) and submit (lifecycle.go). It folds canonicalised stock moves (decimals trimmed, so 5.0 equals 5) into the ledger plan hash, and leaves the hash unchanged when no stock is present. A test shows a changed quantity and a dropped move both change it.

Records fetch stock for a whole page with one paged `ListBins({itemIds})` call, capped at 500 ids server-side and batched 200 client-side, with stale answers discarded. Evidence is recorded: the fix commit lists suite exit 0, 22 Go packages, 742 web tests, vue-tsc, gofmt and generate-twice clean, and the rebase conflict resolutions for slices 9 and 9b. I did not re-run suites.

## Issues (3)

1. **Preview shows no stock moves** (confirmed, non-blocking) — `PreviewPosting` lists only ledger legs, so a stock-only voucher previews as an empty plan with a hash. Add a stock move list to `PostingPlan` in a later slice.
2. **Stock columns requested for non-item Record Types** (confirmed, non-blocking) — the one-call fetch is cheap, but it still runs for Customer-like tables and shows `0`. Limit to item types when item classification is available.
3. **Stock check page is Build mode only** (possible, non-blocking) — a storekeeper in View mode gets the columns but not the page. Confirm intent against "design for the everyday user".

<details>
<summary>Details</summary>

## Lifecycle wiring in `stock_lifecycle.go`

`postWithStock` rejects a Rule that moves the same item, place and lot twice, plans every move under the bin lock, appends legs, posts once, then applies stock rows with the group id. A full replay writes nothing; a partial replay is an integrity error. Stock accounts pass through `createVoucherItems` because it only acts on control-role accounts. Preview and fixture replay skip ledger validation for stock-only plans (no legs until submit prices them), guarded by `len(Lines) > 0 || len(stock) == 0` in ledger.go.

The slice 11 exception covered the posting submit/cancel files. The diff also edits `internal/rules/rules.go`, `ledger.go` and `rules.go`; the fix commit now lists these files for master, which meets the brief's requirement.

## Approval hash

Stock quantities are inputs to pricing, so hashing the moves protects the priced legs that only exist at submit. The residual gap is visibility: `PostingPlan` has no stock field, so the approver cannot see what the hash covers.

## Permissions

All 7 procedures have `procedurePolicies` entries (`stock:read` for lists, `stock:write` for reserve, release, rebuild, check). Balances are gated by `stock:read` alone; ADR-0032 now says so (Proposed).

## Desk and design rules

`StockCheckPage` is registered through `registry.ts`, uses shadcn components, `PageHeader`, Sonner toasts, and no hex or named colours. `App.vue` is untouched and `api.ts` is append-only. Slice 11 records a browser pass at four widths in both themes; the fix commit changes only the fetch, not the output.

</details>

<details>
<summary>File map</summary>

- `proto/athena/v1/stock.proto`, `gen/**/stock*`, `web/src/gen/.../stock_pb.ts`: StockService contract, `item_ids` filter
- `internal/server/stock.go`, `gate.go`, `server.go`: handlers, policies, mount
- `internal/stock/query.go`, `stock.go`, `bins.go`: list readers
- `cmd/athena/stock.go`, `main.go`, tests: stock CLI
- `internal/server/stock_lifecycle.go` (+ test), `lifecycle.go`, `ledger.go`, `rules.go`, `rules_engine.go`: submit/cancel wiring, hash
- `internal/rules/rules.go`, `posting_test.go`: `stock` plan key
- `internal/auth/principal.go`: stock:read, stock:write
- `web/src/pages/StockCheckPage.vue`, `registry.ts`, `types.ts`, `api.ts`, `PageSwitch.vue`: desk page
- `web/src/pages/RecordsPage.vue`, `stockBalances.ts`, `recordColumns.ts`, `decimals.ts`, `useSession.ts` (+ tests): columns
- docs, README, ADR-0032, decision log, tasks.md: status sync

Full diff: `git -C /Users/iampaulking/projects/duchess/athena-erp-c7 diff origin/main`

</details>
