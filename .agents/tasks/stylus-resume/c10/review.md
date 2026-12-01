# C10 integration surface: attachments, search, comments, import, provider inbox archive, IntegrationService

Four commits on `feat/c10-integrations` (f77b02f, 529b307, aec4ed9, 6f1e04b) add migration 25, Property 26 rapid tests, the attachment, search, comment and import packages, an 11-procedure `IntegrationService` with gate policies, the `athena inbox|attachments|search|import|export` CLI, and the docs. Slices 1 and 2 are already on main. The review diffed `origin/main...HEAD` (merge base ca6ad9d), because the branch is 20 commits behind main and a two-dot diff would show main's newer work as reversals. The coder's results were read from commit messages and no suite was re-run.

Watch for: the branch is not rebased and a trial merge conflicts in `internal/server/gate.go` (confirmed); every recorded green run is on the old base ca6ad9d (confirmed); the slice 6 browser pass in both themes was not done and the commit message does not say so (confirmed); search returns fewer hits than the limit for narrow readers (confirmed, by design).

**Verdict**: APPROVED

## High-level view

Migration 25 adds four tables (provider inbox archive, attachments, search index, comments) as the next contiguous version after main's 24 and seeds nothing. Property 26 tests HMAC verification, redelivery dedupe, Operation_ID mapping and the 72-hour key window as rapid properties.

Attachments reuse the B9 `PutImage` path, so only PNG, JPEG and WebP can be attached. ADR-0035 records this. Search goes through a new store dialect method with a MariaDB fulltext implementation and a Postgres counterpart. Hits are filtered per Record through the caller's read permission, and indexing leaves out fields above permission level 0, links, images, checkboxes and Money.

The gate entries sit at the end of `procedurePolicies`, as the rules require. Destructive deletes are listed in `destructiveProcedures`, and the inbox listing needs `build`. The Desk panel on `RecordsPage` is deliberately not built because the brief gates it on a master GO. The only web change is the generated `integrations_pb.ts`.

<details>
<summary>Issues (4)</summary>

1. **Unrebased branch, gate.go conflict** (confirmed) — `git merge-tree` against origin/main conflicts in `internal/server/gate.go`. Master should rebase, keep both sides' entries at the end of the map, regenerate, and run the full `make test` merge gate. The coder's greens are on base ca6ad9d, not on the merged result.
2. **Slice 6 browser pass missing and unreported** (confirmed) — The brief's checkpoint asks for a browser pass of inbox and attachments in both themes. The commit message lists only a web build, a targeted Go test and a stale-base full suite, and does not list the pass as skipped. No Desk surface exists to screenshot, so no screenshot evidence is possible. Master should record the pass as deferred until the RecordsPage panel lands under GO.
3. **Search returns short pages** (confirmed) — `integrations.Search` takes `limit` candidates from the index, then drops unreadable ones, so a reader with a narrow Scope can get fewer hits than exist. The doc comment states this. Either accept it or over-fetch and loop before the Desk uses it.
4. **Index failures are log-only** (likely) — `indexRecord` and `unindexRecord` log and swallow errors after commit. A failed unindex leaves a stale row, which the read filter hides. A failed index leaves a Record unsearchable until `athena search reindex`. Mention the reindex path in operator docs if it is not there.

</details>

<details>
<summary>Details</summary>

### Branch base and the gate.go conflict

The branch point is ca6ad9d and origin/main is at 1064552. `sysmigrations.go`, `cmd/athena/main.go`, the architecture overview and the beta `tasks.md` auto-merge. `gate.go` conflicts because the worker's appended `IntegrationService` entries sit at the same end-of-map position as the newer main entries. The rules say master resolves gate.go conflicts at merge, so this does not block the branch itself. Re-running gofmt matters here: the worker's gate.go diff realigns the whole policy map, which makes the conflict larger than it needs to be.

Migration 25 has no collision on main, which tops out at 24. `.agents/stylus/migrations.md` reserves 25 for C10.

### Search permission model

`Search` is `policySession`, with the handler filtering. Each candidate hit goes through `recordAccess.allowed`, which checks the principal's Grant for the Record Type and then confirms the live row exists. A Record Type that is missing, or an access error, drops the hit, so it fails closed. Indexing excludes fields with a permission level above 0, which keeps snippets from showing what a field-level reader could not see. The span for search carries counts and outcome only, never the query text.

### Provider inbox archive and secrets

The verified raw body, signature (with the `sha256=` prefix trimmed), key version and Operation_ID are written to `athena_provider_inbox` in the same transaction as the bus event and inbox row. A `(provider, provider_event_id)` unique key backs the dedupe. `ListProviderEvents` omits the body and requires `build`. The archive error message names the provider and event id, not key material. The inbox has no mark-paid path. The README line moved from planned prose back to command syntax, as the brief's checklist asked.

### Test evidence recorded

Slice 3 recorded affected-green runs. Slice 5 recorded `make generate` twice with equal md5, gofmt clean, build, vet, web typecheck, and a full `make test` through `affected` (724 web tests). Slice 6 recorded a web build, a targeted Go test, and the full suite at aec4ed9. Slice 4 recorded only "affected: ok", with no counts. None of these runs is on the current main.

</details>

<details>
<summary>File map</summary>

Full diff: `git -C /Users/iampaulking/projects/duchess/athena-erp-c2 diff origin/main...HEAD`

- `internal/integrations/{attachments,comments,import,search}.go` and tests: new domain code
- `internal/integrations/inbox.go`, `inbox_test.go`: archive insert, Property 26
- `internal/jobs/uploads.go` and test: abandoned-upload sweep
- `internal/server/integrations*.go` and test: service, transfer, index hooks
- `internal/server/{gate,kernel,records,server,workers,sysmigrations}.go`: policies, wiring, migration 25
- `internal/store/{store,mariadb,postgres}.go`: Search dialect
- `proto/athena/v1/integrations.proto`, `gen/…`, `web/src/gen/…`: generated contract
- `cmd/athena/{inbox,attachments,search,main}.go`, `inbox_test.go`: CLI
- ADR-0035, decision log, overview, AGENTS.md, README, beta tasks.md: docs

</details>
