# Where the view-scope switcher belongs

Read-only investigation, 2026-12-03. No code changed. Repo: `/Users/iampaulking/projects/duchess/athena-erp`. The record hub worktree (`.worktrees/record-hub-hover`, commit 5a93b2e) was read, not edited.

## 1. Executive summary

**Answer.** Move the switcher out of the sidebar into the **header, as a labelled chip in the right-hand cluster, immediately left of the notifications bell**. On a phone it becomes a one-line "Viewing" strip under the header. Opening it shows a popover (desktop and tablet) or a bottom sheet (phone) with a search box, Recent, "All" and the list. The same chip is the always-visible "you are looking at X" indicator. When a scope is on, lists, Home and Reports also show a small removable chip beside their title and counts.

**What the control is.** It is not navigation, not a mode, and not an account setting. It is a persistent **data filter with workspace-wide reach** (ADR-0036: one predicate ANDed into lists, totals, counts, aggregates, pickers, saved lists and search). Products and platform guidelines put controls of that class in the header or toolbar region, not in the navigation list, and they show an indicator while the filter is on.

**Why the sidebar fails today.**
- The control is a sidebar-accent-at-60% fill on the sidebar with `border-0`. In dark mode that is about oklch 0.13 on 0.085, roughly **1.03:1** (my calculation from the tokens). WCAG 1.4.11 asks for 3:1 for the visual information that identifies a control. It does not meet that in dark mode.
- It sits directly above Search and copies the shape of the Search row and of the Build/View switch (rounded, muted fill, icon plus text), so it reads as another menu row.
- The sidebar already holds the workspace mark, Build/View, Search, Home, Recent, label groups, sub-captions, counts and "Shared" captions. The scope control is one more kind of thing in one component.
- The record hub (ADR-0039) makes it worse. In a hub the primary sidebar collapses to a rail and keeps "the switcher" with Home, shared types and Build entries. The rail has no room for a labelled control.

**Can it stay in the sidebar?** Only on desktop at 1024 px and up, and only with five changes (Section 7). It cannot be one consistent control across desktop, rail, hub rail and phone. I do not recommend it.

**Scores (Section 6, max 45).** C header-right chip 43, D persistent bar 41, B header-left root segment 35, E first crumb 33, F user menu 27, G palette only 25, A sidebar (current) 16. C wins because it is visible on every page and layout and leaves the sidebar, Build/View and the hub sidebar alone. D costs a row of height on every page, so it is used only as the phone form.

**Most important open question** (Section 10): confirm that the Desk word is the scope type's own label ("Client") and never "Scope". `web/src/copy/glossary.ts` already uses "scope" for Grant row scope.

## 2. What exists today (evidence)

| Fact | Source |
| --- | --- |
| Switcher is a shadcn `Select` trigger: `bg-sidebar-accent/60 h-8 rounded-xl border-0 text-xs`, Layers icon, truncated value. It renders nothing when no scope type is set. The icon-rail form is one icon that cycles through the choices on each press. | `web/src/components/shell/ScopeSwitcher.vue` |
| `ScopeSwitcher` is rendered in the sidebar header under `ModeSwitch`. `ModeSwitch` uses the same `bg-sidebar-accent/60 … rounded-xl` family. Search is the next row. | `AppSidebar.vue` (imports), `ModeSwitch.vue` |
| Dark tokens: `--sidebar: oklch(0.085 0 0)`, `--sidebar-accent: oklch(0.16 0 0)`, `--sidebar-border: oklch(1 0 0 / 8%)`, `--sidebar-ring: oklch(0.5 0 0)`. | `web/src/theme.css` lines 65–68 |
| Contrast: a 60% mix of 0.16 over 0.085 is about 0.13 lightness. For grey, Y is about L cubed, so Y is about 0.0022 against 0.00061. Ratio (0.0022+0.05)/(0.00061+0.05) is about **1.03:1**. | derived |
| The sidebar caption "Shared": `typeItem()` sets `hint = 'Shared'` when a scope Record is selected and `type.scope_reach === 'shared'`. | `AppSidebar.vue`, `typeItem` |
| Phone: no sidebar. `BottomNav.vue` adds a "scope" destination after Home that opens a `BottomDrawer` (`role="menu"`, `menuitemradio`). Its tab label shows the current pick. | `BottomNav.vue` lines 25–26, 67–69, 81–83, 119–124 |
| Header (`DeskTopBar`, `h-11`): sidebar toggle, breadcrumb, then an `ml-auto` cluster with search (phone only), `NotificationsPopover`, `UserMenu`. Below 640 px it shows the mark and workspace name instead of the crumbs. | `DeskTopBar.vue` |
| Breadcrumb is a `nav aria-label="Breadcrumb"`; the last crumb is `aria-current="page"`. | `Crumbs.vue` |
| Scope state is a module-level singleton: `scopeTypeKey`, `choices`, `selectedId`, `selected`, `epoch`, `load`, `select`, `clear`. The pick is stored per user in localStorage (`athena-scope:<origin>:<username>`). A change bumps `epoch`, which re-keys `PageSwitch` and reloads the library. `choices` hold only `{ id, label }`. | `web/src/composables/useViewScope.ts`; `App.vue` lines 73–81, 243 |
| `scope_reach` is `self`, `scoped` or `shared` per Record Type. | ADR-0036 |
| Hub: opening a Record of the scope type applies it as the scope without storing the pick, restores the earlier pick on leaving, collapses the primary sidebar to the rail, and shows a secondary sidebar of `scoped` types. | `.worktrees/record-hub-hover/docs/decisions/adr-0039-record-hub.md`; `web/src/components/hub/hubModel.ts` |
| Design docs place the switcher "under the Build and View switch", give the rail "one icon that steps through the choices", and give phones a "View" destination. They say nothing about contrast or an on-page indicator. | `docs/design/athena-desk-philosophy.md` line 87 |
| Design rules: 36 px controls on desktop, 44 px touch, hairline borders, accent only on `--primary`, `--ring`, `--chart-*`, `--sidebar-primary`; "Filters that are a value stay as chips above the table". | `athena-design.md` steering; `athena-desk-philosophy.md` line 117 |
| The glossary defines `scope` as "Which companies or warehouses an assignment reaches" (Grant row scope). | `web/src/copy/glossary.ts` line 50 |

## 3. What kind of control is it?

1. **Navigation** moves you to a place. Picking a client goes nowhere; the same page shows fewer rows. Not navigation.
2. **Mode** changes what the tool does (Build/View). The scope changes data, not capabilities or vocabulary. Not a mode. It is mode-like in one way: it persists and affects every page, so the indicator rule for modes applies.
3. **Data filter / context** narrows the data that views show. This is the class. It matches the Stripe test/live switch, the Google Cloud project picker and the AWS Region menu.

What follows from the class:
- A `nav` landmark should hold links. A filter is a form control that opens a popup, so it belongs in the `banner` (header), not in the sidebar's navigation list.
- NN/g separates global elements (apply everywhere, constant location) from local ones (sit with the content). The scope applies everywhere, so a stable top-level location fits.
- Heuristic 1 (visibility of system status): a filter that is on must be visible without opening anything. Heuristic 6 (recognition over recall): the person should not have to remember which client is chosen.
- Gestalt similarity: the control looks like Search and Build/View, so people group it with them.

## 4. Research: how other products place it

**Method note.** I fetched and read WCAG 1.4.11, WCAG 2.5.8 and the NN/g heuristics page in this run. The product placements below come from my own knowledge of those products and were **not** re-checked in this run. Verify against current screenshots before quoting outside this repo.

| Product | Control | Place | Class | Lesson for Athena |
| --- | --- | --- | --- | --- |
| Linear | Workspace menu; Team and other filters | Workspace at the top of the sidebar. Filters are chips in the view header. | Tenant vs filter | A tenant that rarely changes sits in the sidebar. Filters that change often are chips in the view header. The scope is a frequent filter. |
| Notion | Workspace switcher | Top of the sidebar | Tenant | A tenant, not a filter. |
| Slack | Workspace rail | Far-left rail | Tenant | A tenant gets its own column. Athena's scope is inside one workspace. |
| GitHub | Org / repo context | Header, as a path "org / repo" | Context | Context shown as a path in the header. This is option E. |
| Stripe | Account switcher; Test mode toggle | Account menu top-left; test mode toggle top right with a strong banner when on | Tenant and mode | An unmistakable second cue when the non-default state is on. |
| Google Cloud | Project picker | Top bar, after the logo | Context filter | A labelled button naming the current project, opening a searchable dialog with Recent. Closest match for 2 to 500 Records. |
| AWS Console | Region menu, account menu | Top bar, right | Context filter | Global data filter at the right of the global bar, labelled with its value. |
| Shopify | Store switcher | Top-left of the admin bar | Tenant | Header, labelled with the name. |
| Xero | Organisation switcher | Top-left of the header | Tenant | Header, searchable list. |
| QuickBooks | Company switcher | Header | Tenant | Header, since it applies to everything. |
| Salesforce | App launcher and app name | Header, top-left | Context | App context in the header. |
| Odoo | Company switcher | Top-right systray, shown only when the user may use more than one company | Context filter | Right-hand header cluster, hidden when there is nothing to switch. Matches option C. |
| ERPNext / Frappe | Company as a default and per-report filter | Report filter bar, no global header control | Local filter | Frappe repeats the filter on each report. Athena's scope is global, so repeating it per page would be worse. |
| Dynamics 365 | Company picker | Header, top right, shows the company | Context | Header right, labelled with the current legal entity. |

**Pattern.** Every product that treats the choice as global puts it in the header and labels it with its current value. Sidebar placement appears only for tenant switches that change rarely. Where a non-default state must not be missed (Stripe test mode), the product adds a second, stronger cue.

## 5. Principles and standards used

- **NN/g heuristics 1, 4 and 6** (fetched). Heuristic 4 includes Jakob's Law: people expect the context control where other products put it.
- **NN/g on global vs local navigation and persistent context** (recalled).
- **Apple HIG and Material 3** (recalled): destinations go in the sidebar or tab bar. Filters and scope go in the toolbar or top app bar, or as chips under it.
- **Gestalt proximity and similarity.**
- **Progressive disclosure:** the closed chip shows one fact. The popover shows search, Recent and the list.
- **Fitts's law and F-pattern:** the top edge is scanned on every page. The right cluster is a fixed position; a chip placed after the crumbs would move as crumb length changes.
- **WCAG 2.2** (1.4.11 and 2.5.8 fetched): 3:1 for visual information that identifies a control, and for state indicators; 4.5:1 for text (1.4.3); focus visible (2.4.7); targets at least 24×24 CSS px (Athena's 36 and 44 px targets exceed it).
- **Landmarks:** header (`banner`) holds the chip. The popup is a `dialog` with a `listbox`, not a `nav`.
- **Mobile:** a bottom sheet for the list, a persistent strip for the current value.

## 6. Placement comparison

Nine criteria scored 0 to 5, max 45: (1) visible on every page incl. phone and hub; (2) does not crowd the sidebar; (3) no collision with Build/View, Search or hub sidebar; (4) scales from 2 to 500 Records; (5) unmistakable "currently viewing X"; (6) contrast achievable in both themes; (7) keyboard and screen reader semantics; (8) works at 375, 768, 1024+; (9) shows scope on the hub.

| | Placement | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | Total |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | Top of sidebar (current) | 2 | 0 | 1 | 2 | 2 | 3 | 3 | 2 | 1 | **16** |
| B | Header left, root segment before the breadcrumb | 4 | 5 | 5 | 4 | 4 | 4 | 3 | 2 | 4 | **35** |
| C | Header right chip beside the bell | 5 | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 4 | **43** |
| D | Persistent "viewing" bar above content | 5 | 5 | 5 | 4 | 5 | 5 | 4 | 4 | 4 | **41** |
| E | First breadcrumb crumb | 4 | 5 | 5 | 3 | 3 | 4 | 2 | 2 | 5 | **33** |
| F | User menu | 1 | 5 | 5 | 2 | 1 | 4 | 4 | 3 | 2 | **27** |
| G | Command palette only | 0 | 5 | 5 | 4 | 0 | 5 | 3 | 3 | 0 | **25** |

Scores are my judgement from the evidence above, not measured. Why:

- **A.** The rail (640–1023) cannot show a label. A phone has no sidebar, so it relies on the bottom nav. In a hub the control must live in a rail with no room. A contrast fix is possible, the rest is not.
- **B.** Good place for a path. But the sidebar toggle sits left of the crumbs and crumb length varies, so the chip moves. Truncating crumbs on small screens would push it out.
- **C.** Fixed position at every depth. Odoo, AWS and Dynamics use the same slot. Costs about 140–200 px of header width. At 640–767 px the crumbs truncate first, which the design system already says ("the current crumb truncates first").
- **D.** Strongest cue and good on phone, but it takes a row of height on every desktop page for what one chip does. Use it only as the phone form.
- **E.** The scope is not a parent of Home, Reports or Settings, so a crumb would mislead, and the crumbs are a `nav` landmark. It does fit inside the hub (Workspace › Client › Page), so the hub keeps the client name in its crumbs.
- **F.** The user menu holds account, mode on phone, theme and sign out. Hiding the filter there fails heuristic 1.
- **G.** Useful for experts (heuristic 7), invisible to everyone else. Add it as a second route, not the home.

## 7. Could the sidebar keep it?

Only with all of these:
1. A bordered control with 3:1 edge contrast in both themes (about oklch 0.5 on dark, 0.62 on light), and a shape unlike Search and the nav rows.
2. An always-visible caption ("Viewing client"), not only an `aria-label`.
3. A separate design for the 640–1023 rail and the hub rail, which cannot hold a label.
4. A separate phone route (the bottom nav destination that exists now).
5. An indicator on the page, because the sidebar can be collapsed.

Items 3 and 4 mean three homes for one control, and the sidebar still holds seven kinds of thing. Achievable on desktop only, not as one consistent control.

## 8. Recommended design

### 8.1 Words

- The control names the scope type by its own label, read from the Record Type (`recordTypes.find(type => type.name === scopeTypeKey)?.label`, as `AppSidebar.vue` does for `scopeTypeLabel`). Nothing is hard-coded to "Client".
- Do not use the word **Scope** in View mode. The glossary already gives "scope" another meaning (Grants). The code keeps `viewScope`. ADR-0036's line "the Desk says 'Scope'" should be amended. Build mode may keep "Scope" for the Settings section.
- Closed, none picked: `{Label}: All`, for example `Client: All`. This avoids a plural form (see question 5).
- Closed, picked: `{Label}: Kamau and Wanjiru Wedding Committee`, truncated, with a tooltip holding the full name.
- Popover heading: `Viewing`. Search placeholder: `Find a {label lower-case}`. First row: `All`. Footer: `{n} in total`.
- Page chip: `{Record label} ×`, the remove button named `Show all`. Example in the Client case: `Kamau and Wanjiru Wedding Committee ×`.
- Shared line on a page: `Not narrowed by {label lower-case}: showing all {n}`.

### 8.2 Closed state

A 32 px pill (`h-8`) in the 44 px header: Layers icon, caption (`Client`, 11 px muted), value (13 px medium), chevron. Width 120 to 220 px.
- **None picked:** transparent fill, edge `--control-edge`, value "All".
- **Picked:** fill `--accent`, plus a 6 px `--primary` dot before the icon. The accent is the only colour and it carries the "on" cue. The dot is not the only cue, because the value text changes from "All" to the Record's name.

### 8.3 Open state

Desktop and tablet: shadcn `Popover` with `Command` (both are in `web/src/components/ui`), 320 px wide, anchored under the chip.

```
┌────────────────────────────────┐
│ Viewing                        │
│ [ Find a client…             ] │
│ Recent                         │
│   ○ Kamau and Wanjiru Wedding… │
│   ○ Njeri Birthday             │
│ ────────────────────────────── │
│   ● All                        │
│   ○ Kamau and Wanjiru Wedd…    │
│   ○ Mwangi Corporate           │
│ ────────────────────────────── │
│ 3 in total                     │
└────────────────────────────────┘
```

- The search box shows from 8 choices up (progressive disclosure). Recent holds the last 3 picks per user, stored with a key beside the existing pick (`athena-scope-recent:<origin>:<username>`).
- 500 Records: `choices` is already one array loaded by `useViewScope.load`; a client-side `Command` filter handles 500. If the scope type ever grows into the thousands, switch the filter to a server query through `LookupRecords` (the scope type itself is unfiltered, so a query works). That is later work.
- Phone: the same content in the existing `BottomDrawer`, rows 44 px.

### 8.4 Active-filter indicator on pages

With a scope on, the header of each list, Home and Reports shows a chip next to the count: `[Layers] Kamau and Wanjiru Wedding Committee ×`. `×` calls `viewScope.select('')`. This follows the existing rule that value filters are chips above the table. On a `shared` type the chip is replaced by the line from 8.1. On the scope type's own list (`self`) it is omitted.

### 8.5 States

| State | Treatment |
| --- | --- |
| Rest | As 8.2. |
| Hover | `--accent` at 60%, pointer cursor. |
| Focus-visible | 2 px `--ring` outline, 2 px offset, at least 3:1 against the header. |
| Pressed / open | `--accent` fill, chevron turns 180° in 120 ms (transform only, honours reduced motion). |
| Disabled with reason | Not used for the plain control. In a hub, the chip shows a lock icon and the tooltip `This page shows {record} only`; opening it is still allowed (question 4). |
| Loading | A 140×32 `Skeleton` while `load()` runs. After a pick, a spinner in the icon slot until `epoch` changes and the library reloads. |
| Error | If the scope or its Records fail to load, the chip says `Couldn't load {label lower-case}s`, the popover offers Retry, and a Sonner toast reports it. The stored pick is kept, not cleared. |
| Empty | No scope type set: nothing renders. Scope type set with no Records: `No {label lower-case} yet`, with a create link when the person may create. |

### 8.6 Tokens and contrast

New tokens in `web/src/theme.css`, no hex:

| Token | Light | Dark | Why |
| --- | --- | --- | --- |
| `--control-edge` | `oklch(0.62 0 0)` | `oklch(0.5 0 0)` | Light on white: Y about 0.24, ratio about 3.6:1. Dark on a 0.165 canvas: Y about 0.125 against 0.0045, ratio about 3.2:1. Both clear 1.4.11. |

Value text uses `--foreground`. Caption uses `--muted-foreground`; check it reaches 4.5:1 at 11 px in dark, and fall back to `--foreground` at 70% if not. These ratios are calculated from lightness values. The coder checks the final pairs with a contrast tool in both themes.

### 8.7 Wireframes

```
Desktop ≥1024 (header 44 px)
┌───────────────────────────────────────────────────────────────────────────┐
│ ▣  Home › Reports › Sales     [◫ Client  Kamau and Wanjiru W… ▾]  🔔  (U) │
└───────────────────────────────────────────────────────────────────────────┘
 sidebar: mark · Build|View · Search · Home · Recent · groups (no scope row)
 canvas : Sales invoices  12   [◫ Kamau and Wanjiru Wedding Committee ×]  [+ New]

Tablet 640–1023 (icon rail)
┌──────────────────────────────────────────────────────────────┐
│ ▣  Reports › Sales        [◫ Kamau and Wanj… ▾]   🔔   (U)   │
└──────────────────────────────────────────────────────────────┘
 rail: icons only, scope icon removed

Phone <640
┌─────────────────────────────────┐
│ ◧ Gravitus          🔍  🔔  (U) │  header 44 px
├─────────────────────────────────┤
│ ◫ Client: Kamau and Wanj…    ▾  │  strip 40 px, opens bottom sheet
├─────────────────────────────────┤
│ page                            │
├─────────────────────────────────┤
│ Home   Records   …              │  bottom nav, scope tab removed
└─────────────────────────────────┘
```

- ≥1024: caption plus value. 640–1023: icon plus value, caption in the accessible name; the crumbs truncate before the chip, which never goes under 120 px. <640: the strip, which also frees a bottom-nav slot.
- Hub: the chip stays and shows the hub's Record with the lock cue. Crumbs read `Workspace › Client › Kamau…`. The hub's rail no longer has to carry a switcher.

### 8.8 Keyboard and screen readers

- The chip is a `<button aria-haspopup="dialog" aria-expanded>` named `Viewing client: Kamau and Wanjiru Wedding Committee. Change.` or `Viewing all clients. Change.` (built from the type label).
- The popup is a `dialog` holding a `listbox`: `role="option"`, `aria-selected`, arrow keys, type to search, Esc closes and returns focus to the chip.
- The page chip's remove button is named `Show all`.
- Shortcut: **Ctrl/⌘ + Shift + K** opens the popover (the palette stays on Ctrl/⌘ K; `CommandPalette.vue` handles that key at line 19). The tooltip and the palette show it.
- Palette commands: `Change {label}` and `Show all {label}`.
- A polite live region says `Now viewing Kamau and Wanjiru Wedding Committee` or `Now viewing all`, alongside the toast.

### 8.9 The "Shared" marker

Today each shared sidebar row gets the caption "Shared" while a scope is on. That adds text to the busiest component, and the word does not say what it is shared with.

Recommendation: **remove the per-row caption.** The count on a shared row becomes muted, with an `aria-label` and tooltip `Not narrowed by {label}: all {n}`. The explanation shows on the page (8.1, 8.4), where the person needs it. If the sponsor wants a mark in the sidebar, use a 12 px icon, not text.

### 8.10 Build/View

`ModeSwitch` stays in the sidebar, since it changes the sidebar's own contents. With the scope control gone, the sidebar header is the mark, Build/View and Search, and the lookalike pills disappear.

## 9. Implementation plan (for a later coding step)

1. **Token.** Add `--control-edge` to `web/src/theme.css` (light and dark). Verify: `pnpm --dir web exec vue-tsc --noEmit` is clean.
2. **State.** `web/src/composables/useViewScope.ts`: add `recent` (3 ids per user, same storage helpers). Add tests next to the existing scope tests. Verify: `pnpm --dir web exec vitest run`.
3. **New controls.** Create `web/src/components/shell/ScopeChip.vue` (header pill, popover, phone strip, bottom sheet) and `ScopeFilterChip.vue` (page chip). Delete `ScopeSwitcher.vue` in the same change. Reuse `Popover`, `Command` and `BottomDrawer`.
4. **Header.** `DeskTopBar.vue`: render `ScopeChip` before `NotificationsPopover` (≥640 px) and the strip under the header (<640 px). Update `DeskTopBar.test.ts`.
5. **Sidebar and bottom nav.** `AppSidebar.vue`: remove the import and the switcher row, drop the `'Shared'` hint from `typeItem`, mute shared counts with an `aria-label`. `BottomNav.vue`: remove the `scope` destination, `scopeOpen`, `pickScope` and the drawer.
6. **Pages.** Add `ScopeFilterChip` and the "Not narrowed" line to the list header, Home and Reports (locate their headers in `web/src/pages/` and `web/src/components/records/` before editing).
7. **Palette and shortcut.** `CommandPalette.vue` and `App.vue`: the two commands and Ctrl/⌘+Shift+K.
8. **Hub.** After the record hub branch merges, drop the switcher from the hub rail and show the locked chip. This amends ADR-0039. Coordinate with the workflow that owns that branch.
9. **Docs.** New ADR-0040 from `docs/decisions/adr-template.md` (status Proposed). Amend ADR-0036 (the "Desk says Scope" line and the sidebar-switcher note), `docs/design/athena-desk-philosophy.md` line 87 and the Breadcrumb section, `docs/design/athena-design-system.md` §15, `docs/decisions/decision-log.md`, `docs/README.md`, and the "View scope" paragraph of `AGENTS.md`. Add the new phrases to `web/src/copy/glossary.ts` and leave the Grant "scope" entry alone.
10. **Checks.** `make test`, `pnpm --dir web exec vue-tsc --noEmit`, then a browser pass at 375, 768, 1280 and 1440 px in both themes: chip readable in dark, popover keyboard flow, hub, a shared type.

Files to change: `web/src/theme.css`, `web/src/composables/useViewScope.ts` and its test, `web/src/components/shell/{ScopeChip.vue (new), ScopeFilterChip.vue (new), ScopeSwitcher.vue (delete), DeskTopBar.vue, DeskTopBar.test.ts, AppSidebar.vue, BottomNav.vue, CommandPalette.vue}`, `web/src/App.vue`, the list, Home and Reports page headers, `web/src/copy/glossary.ts`, and the docs in step 9.

## 10. Open questions for the sponsor

1. **Header chip beside the bell as the home?** Recommended: yes.
2. **The word "Scope" in View mode?** Recommended: never. Use the type's label. Keep "Scope" in Build only.
3. **Phone form: a strip under the header or a chip in it?** Recommended: the 40 px strip. A labelled chip does not fit the 375 px header beside the mark, search, bell and avatar.
4. **Can the person change the scope while in a hub?** Recommended: yes. Choosing another record opens its hub, choosing All goes to the scope type's list. The chip shows the lock cue to say the page fixes the view.
5. **Plural wording ("All clients").** The Record Type has a label but no plural. Recommended: use `{Label}: All` now (no plural needed), and add an optional `plural_label` later only if the sponsor wants "All clients".
6. **Drop the per-row "Shared" caption?** Recommended: yes, and explain on the page.
7. **Shortcut.** Recommended: Ctrl/⌘+Shift+K.
8. **Recent size.** Recommended: 3 per user, stored in the browser beside the existing pick.

## 11. Risks

- Header width at 640–767 px: chip and crumbs compete. Mitigation: icon plus value, crumbs truncate first.
- The hub branch changes the sidebar in parallel, so merge order matters (step 8).
- Contrast ratios are hand-derived from tokens. A tool check in both themes is part of step 10.
- Product placements in Section 4 were not re-verified (method note).

## 12. Sources

Read in this run:
- WCAG 2.2, 1.4.11 Non-text Contrast: https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast.html
- WCAG 2.2, 2.5.8 Target Size (Minimum): https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html
- NN/g, 10 Usability Heuristics: https://www.nngroup.com/articles/ten-usability-heuristics/

Repo files read: `docs/decisions/adr-0036-view-scope.md`; `docs/design/athena-desk-philosophy.md` and `athena-design-system.md` (targeted sections via search); `web/src/components/shell/{ScopeSwitcher,ModeSwitch,DeskTopBar,Crumbs,BottomNav,AppSidebar}.vue`; `web/src/composables/useViewScope.ts`; `web/src/App.vue` (scope lines); `web/src/theme.css` (sidebar tokens); `web/src/copy/glossary.ts`; in the hub worktree, `docs/decisions/adr-0038-record-hover-card.md`, `adr-0039-record-hub.md` and `web/src/components/hub/hubModel.ts`.
Not read in full: `docs/design/athena-context-column.md` and `web/src/components/shell/UserMenu.vue`. They do not hold the scope control, and no conclusion here relies on them.

Cited from knowledge, not fetched in this run (verify before external use):
- NN/g on global vs local navigation, persistent context and mode switchers.
- Apple Human Interface Guidelines (sidebars, toolbars, tab bars); Material Design 3 (navigation drawer, top app bar, chips).
- WCAG 1.4.3 and 2.4.7; WAI-ARIA landmark regions (`navigation`, `banner`).
- Gestalt proximity and similarity; Fitts's law; the F-pattern (NN/g eye-tracking studies).
- Product placements: Linear, Notion, Slack, GitHub, Stripe, Google Cloud, AWS Console, Shopify, Xero, QuickBooks, Salesforce, Odoo, ERPNext/Frappe, Dynamics 365.
