# Implementation Plan

Worktree: /Users/iampaulking/projects/duchess/athena-erp-desk (branch feat/desk-labels-page). Per-feature detail is in features/FEAT-00N.json, shared context in context.json (same directory). Commit after each numbered item below, subject only, no commas or colons.

- [ ] 1. FEAT-001 cleanup and defaults. Chart palette default back to match (web/src/appearance.ts, AppearanceSection.vue, internal/appearance/colors.go and tests) with an audit for hardcoded chart colours; remove AsciiLogo (web/src/art/*, four pages, registry, art.css), the CLI banner (cmd/athena/main.go, tests) and tools/asciilogo; borderless two-column auth pages with Enter-to-sign-in (web/src/style.css, SignInPage.vue).
      Verify: `go test ./internal/appearance/... ./cmd/athena/...`, `CI=true pnpm --dir web exec vue-tsc -b`, `CI=true pnpm --dir web run test`, browser harness sign-in with Enter.
- [ ] 2. FEAT-002 shell. Mode switch into the sidebar under the workspace name (builders only), borderless header mark, uniform radius, administer entries (Access, Settings, Setup) into UserMenu.vue, theme toggle removed from DeskTopBar.vue, Athena logo in Powered by Athena, sub-captions under label groups in AppSidebar.vue viewSections.
      Verify: vue-tsc, vitest, browser harness at 375/768/1280/1440 both themes, builder and non-builder accounts.
- [ ] 3. FEAT-003 labels. groupLabels.ts plan helpers with tests, LabelsPage.vue, registry key labels (group build, gate build, Tag icon, Page union), Label column and filter on Record Types, type-ahead in DataTable filter popovers and DataTableSearch.
      Verify: vue-tsc, vitest, browser harness create/rename/manage/delete label. Standalone empty labels are not supported (group_label lives on Record Types); state this in the final report.
- [ ] 4. FEAT-004 home facts and number formatting. statFacts in homeData.ts using listRecords includeTotal pageSize 1, HomePage.vue tiles, new web/src/numberFormat.ts with tests, ContextFact glyph in RecordContext.vue and contextFacts in RecordsPage.vue.
      Verify: vue-tsc, vitest, browser harness.
- [ ] 5. FEAT-005 docs. athena-desk-philosophy.md, athena-context-column.md, .kiro/steering/athena-design.md, athena-design-system.md, AGENTS.md, docs/README.md.
      Verify: vitest and `go test ./internal/server -run Terms`.
- [ ] 6. Convergence: run full `make test` equivalents (`go test ./...`, `CI=true pnpm --dir web run test`, vue-tsc -b, `CI=true pnpm --dir web run build`), fix seams, then review.

## Digest

Verified by reading (not run): scripts in web/package.json are build (vite build), typecheck (vue-tsc --noEmit -p tsconfig.app.json) and test (vitest run); Makefile `test` runs `go test ./...` then web tests. Tests were not run today, so baseline pass status is unknown; coders run them before editing.
- web/src/appearance.ts: CHART_PALETTES line ~95 (vivid first), `root.dataset.charts = choice.chartPalette || 'vivid'` line ~309; test web/src/appearance.test.ts line ~190.
- web/src/components/settings/AppearanceSection.vue: `ref('vivid')` line 46, fallback line 101.
- internal/appearance/colors.go: ChartPalettes line 141, Resolve default line ~164; test internal/appearance/colors_test.go.
- cmd/athena/main.go: asciiMark/usageBanner/versionBanner lines 129-156; tests cmd/athena/main_test.go assert only the banner, so removal is safe.
- AsciiLogo users: SignInPage, OfflinePage, NotFoundPage, SetupPage; files in web/src/art; tools/asciilogo/main.go; docs/design/ascii-logo.md.
- web/src/style.css lines 320-334: .sign-in, .sign-in-card, .sign-in-state.
- web/src/pages/registry.ts: PageEntry shape, pageEntries, visibleBuildEntries (line 179); web/src/types.ts line 3 Page union; AppSidebar.vue manageEntries line 61, viewSections computed, header line ~192; UserMenu.vue; DeskTopBar.vue (theme toggle, ModeSwitch).
- web/src/components/record-types/groupLabels.ts (existingLabels, groupByLabel) with groupLabels.test.ts; LabelPicker.vue; web/src/api.ts saveRecordType line 246.
- web/src/pages/homeData.ts (rankedByRecords, choiceCharts, totalRecords, greeting) with homeData.test.ts; HomePage.vue; RecordContext.vue ContextFact line 17; RecordsPage.vue contextFacts line 649.
