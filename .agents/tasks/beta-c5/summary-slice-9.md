# C5 slice 9 summary: USD 100 fixture and G7 docs (7.7-7.9)

Commit 3a8430d on feat/c5-party. It is patch-identical to 5536799 staged in athena-erp-merge26: the two diffs match apart from index lines.

The checkpoint was run on the slice 7 fix tip, which contains 3a8430d, on 2026-11-29:
- `go build ./...` ok; `go vet ./...` ok; `gofmt -l cmd internal` printed nothing.
- `go test -count=1 -run TestUSD100ReceiptFixture -v ./internal/posting` PASS (Bank 13,200, Receivable -13,000, FX gain -200).
- `go test -count=1 -p 4 ./internal/posting/... ./internal/ledger/... ./internal/server/...` all ok (posting 64.5s, ledger 28.2s, server 228.6s).
- `make generate` exit 0, no diff under proto or the generated code.
- Web: vue-tsc clean, vitest 76 files / 749 tests pass, vite build ok, `internal/webui/dist/.gitkeep` restored.

Z2 edges: none touched. The fixture posts into open periods and a named book only. Hard-closed periods and unnamed books stay refused, as before.

Known limit (review note): the receipt side is posted through `engine.Post`, not through a submit. Slice 8 covers the submit lifecycle.
