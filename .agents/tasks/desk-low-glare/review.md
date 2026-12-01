# Low-glare palette and squircle geometry for the Desk

Six commits on `desk-low-glare` replace the light palette with the 14 specified tokens, collapse corners into five radius tokens drawn as one squircle family, flatten elevation to `--shadow-popover` on floating layers, make sidebar icons plain ink, add a hover cue to hover card triggers, and remove inner vertical table scrollers. ADR-0043, a decision-log row, design docs and the changelog are updated. I did not re-run suites; the commits record vue-tsc clean and vitest 1075 passed, and the low-glare browser harness passing on both fixtures in light and dark at 375/768/1280/1440.

Watch for: no blocking issues. `--squircle-stroke-width` is declared but no rule uses it (confirmed). Dialogs, drawers, toasts and error states were not covered by the harness (confirmed from FEAT-005 findings). The sticky table header was dropped on all viewports (confirmed).

**Verdict**: APPROVED

## High-level view

The token source is `web/src/theme.css`. Every light value matches the brief exactly (hex, `--squircle-n: 4`, `--squircle-smoothness: 0.72`, five radii, both shadows). Semantic tokens such as `--background`, `--card` and `--border` now alias them. `--squircle-k: 2` is added because CSS `superellipse(k)` takes log2(n). A test checks that relation, and the smoothness token is documented as having no CSS equivalent. Dark keeps its own values.

A grep of `web/src` finds no `rounded-sm|md|lg|xl|…|full`, no `border-radius` outside the radius tokens, and no `box-shadow` or `shadow-*` apart from `shadow-popover`. The `tokens.test.ts` guard covers the same classes, with fixtures that prove it trips. Shadow use is restricted to floating layers (dialog, sheet, drawer, popover, menus, hover card, bottom nav, bulk bar).

Table frames use `overflow-x-auto` with no max-height, and a guard test exists (`tableScroll.test.ts`). The only remaining `overflow-y` containers are the page main, the context column, overlays and `CommandList`, which are not tables. Sidebar icons are plain `text-ink-muted`, the tint helpers remain only for the context column, tables and the Home page. The hover card trigger has a pointer cursor, a dotted underline at rest, and a solid underline with `bg-hover` on hover.

<details>
<summary>Issues (5)</summary>

1. **Unused stroke token (confirmed)** — `--squircle-stroke-width` is defined but referenced by no rule; borders rely on Tailwind's default 1px. Either use it in the card, input and table border rules or state in the ADR that it is declarative.
2. **Visual coverage gap (confirmed)** — The harness did not cover toasts, error states, dialogs or drawers beyond the palette. Spot-check these before release.
3. **Sticky header removed (confirmed)** — The `DataTable` header no longer sticks on any viewport, because a sideways scroller would pin it to the frame. This is a recorded trade-off, but long tables lose their column labels while scrolling. Revisit with a page-level sticky approach.
4. **Ink preset seed mismatch (likely)** — `PRESET_ACCENTS.ink` in `appearance.ts` still holds the old navy oklch, so the Custom picker seed for ink differs from the CSS value `--ink-primary`. Align it, and drop the test skips added for ink.
5. **No-access hover card state (possible)** — The acceptance text asks for a tooltip reason on a no-access trigger. No such state exists in the component, so none was added. Confirm that is acceptable.

</details>

<details>
<summary>Details</summary>

### Contrast gaps recorded rather than fixed

The user's tokens fail WCAG 2.x in three places: `--ink-faint` text (3.25:1 at best), and `--border-hairline` and `--border-strong` as control edges (1.25 and 1.49 on white). The commits pin these failures in `lowGlareTokens.test.ts` and record them as open question O-013 with the nearest passing values. Keeping the exact tokens follows the brief, and the sponsor decision is surfaced.

### Focus ring

Glow `box-shadow` focus rings became 2 px offset outlines. Light `--ring` is `var(--primary)`, so the `ink` preset gets 16.7:1 and each other preset gets a measured 3:1 check. The test uses hex approximations of the oklch primaries.

### Pre-existing oddity

`.record-choice.chosen{background:var(--border)eef}` in `style.css` is invalid CSS, but it predates this change and is out of scope.

</details>

<details>
<summary>File map</summary>

Tokens: `web/src/theme.css`, `web/src/style.css`. Guards and tests: `lowGlareTokens.test.ts`, `tokens.test.ts`, `tableScroll.test.ts`, `appearance.test.ts`, `RecordHoverCard.test.ts`. About 100 component, page and `ui/**` files swept to the radius and shadow tokens. Tables: `DataTable.vue`, `ChildRecords.vue`, `RecordContext.vue`, `LabelsPage.vue`. Sidebar and hover card: `AppSidebar.vue`, `HubSidebar.vue`, `BottomNav.vue`, `RecordHoverCard.vue`. Docs: ADR-0043, `decision-log.md`, `docs/README.md`, three design docs, the steering file, `CHANGELOG.md`. Full diff: `git diff main...HEAD` in the worktree.

</details>
