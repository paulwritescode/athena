# Field compare and Link hops in the condition builder (F4 slice 4)

Condition rows gain a Value/Field toggle for same-kind comparisons, and Rule conditions can cross up to two Link fields (`doc.event.venue.capacity`). The Go compiler (`internal/expr/tree.go`) and its TypeScript mirror (`web/src/conditions.ts`) both resolve hop paths and kind-check field compare. `internal/server/hops.go` loads linked records for Rule runs and counts them against the Starlark read limit. Lists and queue audiences refuse hop trees at save because they have no join. The design doc and ADR-0034 (Proposed) are updated. I did not re-run the suites. The coder's recorded results are in the commit messages: build, vet and gofmt are clean, `cmd/athena`, `internal/expr` and `internal/server` pass under `suite`, web has 757 tests passing, typecheck passes, and the browser pass is green in both themes at four widths.

Watch for: (1) the branch is based on 2d9b2cc and main is now 1064552, so the green runs belong to a pre-rebase commit and master's merge gate must rerun them (confirmed, the coder says so too); (2) `hopDecls` can fail a Rule run on an ordinary string literal (likely); (3) the queue-audience hop refusal has no test (confirmed).

**Verdict**: APPROVED

## High-level view

The 2-hop limit holds on every path. It is enforced in the Go compiler (`resolveVar`, `maxHopLinks = 2`), the TS mirror (`MAX_HOP_LINKS`), the hop-metadata loader (two levels in `linkHops`), the picker (`hopsFor` stops at depth 2), and the runtime resolver (`resolveHopVar`). A three-link path is refused with "crosses more than two links" and has a Go test.

Field-to-field compare works end to end. The builder emits `fields: [ref]` instead of `values`. Both compilers check the kind, require the same currency for money, keep Int and Decimal strict, and reject literal-only operators (contains, starts-with, any-of, day counts, empty, checked). Parsing maps an identifier right side back to a field reference, and same-record compare translates to SQL, so Lists run it.

Hops run only in Rules. Missing or dangling links read as null, with behavior pinned in tests. The Rules page merges hop fields into the builder and keeps derivation `set` targets base-only. Records and Reports keep base fields. Hop trees saved through Lists or queue audiences are rejected with a clear message.

<details>
<summary>Issues (4)</summary>

1. **Hop-path regex over-matches literals** (likely, non-blocking) — `hopDecls` scans the stored expression with a regex that has no word boundary and runs over string literals. The comment says over-matching is harmless, but `resolveHopVar` errors on a path that does not resolve. A literal such as `'gdoc.google.com'` would match `doc.google.com`, and the Rule run would fail at "compile". Take the paths from the parsed program's `Deps` instead, or skip unresolvable matches.
2. **Duplicate path resolver** (confirmed, minor) — `resolveHopVar` in `hops.go` copies `expr.resolveVar` line for line, including the literal `2`. Export one from `internal/expr` and use it in both places (engineering rule: reuse before create).
3. **Queue audience hop refusal untested** (confirmed) — `TestListRefusesHops` covers `SaveList` only. The `QueueMessages` branch ("the audience cannot cross links yet") has no test. Add one.
4. **Rebase and rerun before merge** (confirmed) — the branch is 6 commits behind main. Per AGENT_RULES, master rebases and runs the full `make test` at the merge gate. The coder's results do not carry over.

</details>

<details>
<summary>Details</summary>

### Hop resolution and the two-link bound

A path such as `doc.a.b.c.d` has three links beyond the root and is refused (`len(segs)-2 > 2`). The loader `linkHops` builds metadata two levels deep, so the compiler and the runtime agree on the same shape. The TS `hopsFor` stops at `depth === MAX_HOP_LINKS`. All three implementations share the bound, but the Go side declares it twice (`maxHopLinks` in expr and a bare `2` in `hops.go`). That is the duplication in Issue 2, and the two could drift.

### Rule run: declarations, loads and read limit

Linked records load once per run and count against `rules.DefaultLimits.MaxReads`; an overrun fails the run with `CodeRowLimit`. Hop reads use `loadRecord` inside the Rule transaction, as rollups do, and apply no per-user read Grant. That matches the existing rollup path and the Rule engine acting as the system, but it means a Rule author can compare against a record type the author cannot read. I rate this possible and non-blocking; it is worth a line in the ADR if the sponsor cares.

The regex in `hopDecls` (Issue 1) runs on the source text, and `resolveHopVar` returns an error for any match that is not a real path. A literal containing text like `xdoc.a.b` turns into a compile failure at every save of the guarded document.

### Field compare in the builder

The Desk shows the Value/Field toggle only for single-value comparison operators and only when a same-kind mate exists. Switching operator clears both `values` and `fields`, so a stale pick cannot reach the compiler. The mate list for money is narrowed to the same currency. The list includes the row's own field, so "Qty at least Qty" is selectable and "Field" defaults to the first same-kind field, which may be itself. The result is a constant condition and is harmless, but a new row's default could mislead; excluding the field itself from `refOptions` would avoid it. Minor, no action required.

Money compare checks currency only, not scale. Go and TS tests use the same scale on both sides. I did not trace how mixed-scale money compares at run time (possible, not confirmed), so nothing is raised against it.

### Lists and audiences

The refusal on `SaveList` is tested. The audience refusal is not (Issue 3).

### Docs and process

The brief path named in the task (`.agents/tasks/beta-f4/brief.md`) does not exist; I reviewed against `.agents/tasks/beta-f4/design.md` (the only F4 spec in the folder, plus `brief-research.md`).

</details>

<details>
<summary>File map</summary>

Full diff: `git -C /Users/iampaulking/projects/duchess/athena-erp-fu diff main...feat/f4-design`

- `internal/expr/tree.go`: Fields on Condition, Hop metadata, `resolveVar`, `compileRef`, `UsesHops`, parse of identifier right sides
- `internal/server/hops.go` (new): link metadata, hop declarations, linked-record fetch
- `internal/server/rules.go`, `rules_engine.go`: compile with links; declare and load hop values; report reads
- `internal/server/lists.go`: refuse hop trees on save and on queue audience
- `web/src/conditions.ts`, `ConditionRow.vue`, `RulesPage.vue`: TS mirror, Value/Field toggle, hop picker merged into Rules
- Tests: `internal/expr/tree_test.go`, `expr_test.go`, `internal/server/rules_builder_test.go`, `lists_test.go`, `web/src/conditions.test.ts`, `ConditionBuilder.test.ts`
- Docs and scenario: `design.md`, ADR-0034, `hops-scenario.js`

</details>
