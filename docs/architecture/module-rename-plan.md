# Module rename plan (written only, not performed)

Status: Proposed. Run only when no other workflow has an open worktree (desk-low-glare, cli-redesign and this one must be merged).

Facts (counted in the athena-init-wizard worktree, 2026-12-01): `go.mod` line 1 is `module athena-erp`; 285 `.go` files (generated `gen/` included) contain `"athena-erp/`; the 14 `proto/athena/v1/*.proto` files carry `option go_package = "athena-erp/gen/athena/v1;athenav1"`; `web/package.json` is named `athena-erp-web` (an npm name, not the Go path). Re-count with grep at execution time.

Choice: a bare `athena` path cannot be fetched by `go install` (the first path element needs a dot). Use `github.com/paulwritescode/athena` and rename the GitHub repository `athena-erp` to `athena` (GitHub redirects the old URL). The binary name `athena` does not change. Sponsor question Q-MOD: confirm the owner and repo name; the path is permanent once a release is published.

Steps, one commit each, on a fresh branch from main:
1. `git grep -l '"athena-erp/' -- '*.go' | xargs sed -i '' 's#"athena-erp/#"github.com/paulwritescode/athena/#g'` (GNU sed: drop the `''`).
2. `go mod edit -module github.com/paulwritescode/athena`.
3. In `proto/athena/v1/*.proto` replace `athena-erp/gen/athena/v1` with `github.com/paulwritescode/athena/gen/athena/v1`.
4. `make generate` (needs Buf and `pnpm install` for protoc-gen-es). Expect `gen/` to change in import lines only; `web/src/gen` must show no diff.
5. `go build ./... && go vet ./... && make test`.
6. Update text mentions: `git remote set-url origin https://github.com/paulwritescode/athena.git`, README clone line, `docs/guides/getting-started.md` clone line, `.agents/tasks/packs-design/report.md` references stay as history.
7. Add `go install github.com/paulwritescode/athena/cmd/athena@<tag>` to the install docs only after P0-4 (release with the built Desk, packs report B6) exists.
Rollback: the commit is mechanical; `git revert` it and the repo rename.
