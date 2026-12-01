# Desk labels page, shell moves, number formatting and ASCII logo removal

Eleven commits on feat/desk-labels-page (fe79e0d..3a482cd) cover the 10 plan items: chart default back to Match, ASCII logo and CLI banner removed, borderless two-column auth, the Build/View switch moved into the sidebar, Administer pages and the Athena logo in the user menu, a Build Labels page, a Label column and filter with type-ahead, Home stat facts, grouped numbers and currency glyphs, and docs. Checked from the diff and the recorded FEAT-001..005 evidence; suites were not re-run. The earlier work (latest-first activity, slate-50 and gray palette, Apple corners, auto-picked company, context-column sheets, labels as the only sidebar grouping) is in the base and not touched here.

Watch for: partial scope on "Label column on every table" (possible, non-blocking); split commit leaves a broken intermediate state (confirmed, non-blocking).

**Verdict**: APPROVED

## High-level view

Shell: ModeSwitch now renders in AppSidebar only when `canBuild` is true, and is removed from DeskTopBar. Non-builders see no toggle at any width, and the phone user-menu switch is gated by `canBuildDesk`. Access, Settings and Setup are filtered out of the sidebar and appear under "Administer" in the user menu (desktop dropdown and phone drawer), permission-gated through `visibleBuildEntries`. The theme toggle is gone from the header, and "Powered by Athena" carries the theme-matched mark.

Labels: LabelsPage is a Build-gated registry entry that saves through the existing `group_label` field on Record Types. Standalone empty labels are not supported, and this is stated in the docs and the page. Record Types gains a Label column and filter. Sidebar sub-groupings (captions, Reports for saved lists) show only when a label holds more than one sub-kind.

Type-ahead: DataTableSearch completes from values in the rows on screen, and filter popovers have a find box. Home tiles show up to two small facts. The context column groups numbers with no-break spaces and shows a currency glyph for Money fields. The ASCII logo, its CLI banner, tools/asciilogo and its doc are gone. Chart default is Match, and no hardcoded colours were found in charts, Home or Overview.

<details>
<summary>Issues (4)</summary>

1. **Intermediate commit does not build** — 8b97001 deletes AsciiLogo files while the pages that import them are fixed in 990a818, and both carry the same subject (confirmed). Squash or reorder if bisect matters; harmless at HEAD.
2. **Type-ahead source is on-screen rows only** — suggestions come from at most 500 loaded rows on the current page, so values on other pages are not offered (confirmed). Fine for now; say so in the docs or add a server suggest later.
3. **Label column limited to Record Types table** — the request says every table; other tables (Records, Home, Jobs) have no Label column (likely). Confirm with the user that Record Types is the intended scope.
4. **Home fact query fan-out** — one count query per enum choice for the top 4 tiles, with the choice value interpolated into the filter string (likely). Many-choice enums cost many requests; failures are swallowed so it degrades quietly. Cap the choice count or use grouped counts later.

</details>

<details>
<summary>Details</summary>

### Build/View switch and Administer entries

AppSidebar emits `setMode` into `route.setMode` and renders `<ModeSwitch v-if="canBuild">`. In the icon rail it collapses to one button with a tooltip. App.vue still forces a non-builder back to View on a build route. The segments and the Search row share the rounded-xl family. Administer entries are built in UserMenu from `systemPermissions`, so a root administrator, who can build, sees all three, and a non-builder sees only what their grants allow. No concern with the gating.

### Type-ahead and the Label filter

The filter popover find box only narrows the options and Enter toggles the first match. Label filter options come from `existingLabels` plus a "No label" choice, so users never type a label out. The search box implements the combobox roles and arrow keys. Suggestions are limited as described in Issues 2.

### Home facts and money formatting

`formatNumber` works on decimal strings and never uses floats. `contextFact` takes the glyph from the field's currency, else a `currency` value on the record, else shows no glyph. Keep that fallback in mind for Money fields without a currency. Home facts use `includeTotal` with `pageSize 1`.

### Commits and the main checkout

Subjects have no commas. The only colon is the `type(scope):` prefix the repo convention requires. The main checkout's pre-existing modified and untracked files are unchanged: HEAD is still fe79e0d, and the only new untracked path is `.agents/tasks/desk-labels/`, which belongs to this task.

</details>

<details>
<summary>File map</summary>

Full diff: `git -C ../athena-erp-desk diff fe79e0d..HEAD`. Shell: AppSidebar, ModeSwitch, UserMenu, DeskTopBar, App.vue. Labels: LabelsPage, groupLabels, registry, RecordTypesPage, recordTypeList. Tables: DataTable, DataTableSearch, dataTableSearch. Home and context: HomePage, homeData, numberFormat, RecordsPage, RecordContext. Auth and cleanup: SignInPage, style.css, art/*, cmd/athena, tools/asciilogo, appearance (web and Go). Docs: AGENTS.md, steering, design docs.

</details>
