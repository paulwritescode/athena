# ADR-0043: Low-glare light palette, one squircle family and flat elevation
- **Status:** Proposed
- **Date:** 2026-12-03
- **Decision owner:** not assigned (awaiting project owner review)
- **Related decisions:** ADR-0036 to ADR-0040 (Desk surfaces, hub and scope chip, noted), `docs/design/athena-design-system.md`, `docs/design/athena-desk-philosophy.md`
- **Implementation notes (status only):** `web/src/theme.css` (14 sponsor tokens plus `--squircle-*`, radius and shadow tokens at the top of `:root`), `web/src/style.css` (Tailwind `@theme` radius and shadow mapping, `--corner-squircle`, focus outlines), `web/src/components/ui/**` and every page swept to `rounded-card|control|badge|checkbox|pill`, tables that grow to their rows, plain sidebar icons and the hover card cue. Guards: `web/src/lowGlareTokens.test.ts`, `web/src/tokens.test.ts` (geometry and elevation guard), `web/src/components/tableScroll.test.ts`. No migration, no API change. Nothing here is called production-ready.
## Context
The light theme used a true-white canvas and tinted grays, about 25 hand-written radii, G2 and G3 corner families, card shadows and a faint focus glow. The sponsor asked for one low-glare light palette, per-component superellipse corners with a matched hairline, and no heavy drop shadows, across every page, table, drawer, dialog and control. Dark stays as it is, apart from geometry, shadows, plain sidebar icons and the hover cue.
## Options considered
1. **Tokens first, then a sweep (chosen).** Declare the sponsor's tokens once, map the existing semantic tokens (`--background`, `--card`, `--border` and the rest) onto them, clear Tailwind's radius and shadow scales so only the five radii and one shadow compile, then sweep components and add a guard test.
2. **Rename every component to the new tokens directly.** Larger diff and breaks the shadcn-vue update path, with the same result on screen.
3. **Keep G2 and G3 and only recolour.** Does not meet the per-component squircle request.
## Decision (proposed)
- **Palette.** Exact sponsor hex values for surfaces, borders and ink. Light `--background` and `--sidebar` are `--bg-canvas`; `--card` and `--popover` are `--surface-primary`; `--secondary`, `--muted`, table headers, toolbars and input fills are `--surface-subtle`; `--accent` and the selected sidebar row are `--surface-active`; hover is `--surface-hover` (`hover:bg-hover`); placeholders are `--ink-faint`. Dark tokens are not re-coloured, except `--context-card-shadow`, which becomes `--shadow-none` because the user asked for no heavy shadows.
- **"Primary buttons" reading.** The brief lists primary buttons under `--surface-primary` and also uses `--ink-primary` as the dark primary CTA fill. Resolution: the default CTA is the Ink preset (`--ink-primary` fill, `--ink-on-dark` text); secondary and outline buttons are `--surface-primary` with a hairline; the other accent presets keep their accent fill.
- **Geometry.** `--radius-card` 18, `--radius-control` 11, `--radius-badge` 8, `--radius-checkbox` 6, `--radius-pill`. Corners use `corner-shape: superellipse(2)`. CSS `superellipse(k)` takes k = log2(n), so the sponsor's n = 4 is k = 2 (`--squircle-k`; a test checks `2 ** k === n`). `--squircle-smoothness: 0.72` has no CSS equivalent and is documentation only. Borders use a 1 px stroke (`--squircle-stroke-width`) and follow the contour in Chromium; elsewhere the plain `border-radius` applies.
- **Elevation.** `--shadow-popover` only, on floating layers (popovers, menus, select, hover card, tooltip, command dialog, sheets, drawers, dialogs, toasts, the phone bottom bar, the hub sidebar and the bulk bar). Cards, buttons, inputs, tabs and switches are flat. Focus is a 2 px outline with a 2 px offset (`--ring`, which is `--primary` in light so each preset reaches 3:1, and `--destructive` when invalid) in place of the glow.
- **Tables.** A table frame grows to its rows and only the page scrolls vertically; a wide table scrolls sideways inside its frame. The sticky header was dropped because a sideways scroller would stick it to the frame.
- **Sidebar and hover.** Sidebar icons are `--ink-muted`; tints stay elsewhere. A hover card trigger shows a pointer, a dotted underline and a hover fill.
## Contrast report (WCAG 2.x relative luminance; token values unchanged)
| Pair | on canvas | on white | on subtle | on active | on hover | Need | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `--ink-primary` | 15.68 | 16.68 | 15.84 | 14.87 | 15.14 | 4.5 | pass |
| `--ink-secondary` | 8.37 | 8.90 | 8.45 | 7.93 | 8.08 | 4.5 | pass |
| `--ink-muted` | 4.81 | 5.12 | 4.86 | 4.56 | 4.65 | 4.5 (icons 3) | pass, thin margin on active |
| `--ink-faint` | 3.05 | 3.25 | 3.08 | 2.89 | 2.95 | 4.5 | **fail** |
| `--ink-on-dark` on `--ink-primary` | 16.68 | | | | | 4.5 | pass |
| `--border-hairline` | 1.18 | 1.25 | 1.19 | 1.11 | 1.14 | 3 for control edges | **fail** |
| `--border-strong` | 1.40 | 1.49 | 1.41 | 1.33 | 1.35 | 3 for control edges | **fail** |
| `--border-subtle` | 1.10 | 1.17 | 1.11 | 1.05 | 1.06 | decorative | exempt |
Failing pairs and the nearest passing values, for the sponsor:
- **`--ink-faint` as text (3.25 at best on white).** The nearest passing colour on all five surfaces is `--ink-muted` (#6e6e6a, 4.56 on active); a faint darker than muted would erase the hierarchy. Default: `--ink-faint` only for placeholders, inactive counts and disabled text (disabled and inactive text is exempt from SC 1.4.3). Hints and captions that carry meaning use `--ink-muted`.
- **Hairline and strong borders as control edges (SC 1.4.11 asks 3:1).** Card, table and divider hairlines are decorative and stay as given. Input, select and checkbox edges use `--border-hairline`, with `--border-strong` on hover and focus, plus a `--surface-subtle` fill and a visible label; this is still under 3:1. The nearest passing edge is about #8a8a85 (3.47 on white, 3.26 on canvas, 3.09 on active). The scope chip already uses `--control-edge` as precedent.

The sponsor decides whether to darken control edges and placeholder text. This stays an open question (O-013).
## Consequences
Every light surface is warmer and dimmer than before, and no control or card has a drop shadow. Utility classes `rounded-md`, `rounded-xl` and `shadow-lg` no longer compile; a guard test fails any radius, shadow or colour outside the tokens. Browsers without `corner-shape` show circular corners with the same radii. Tests: the guards named above plus `appearance.test.ts` (forced-light preview mirror).
## Revisit when
The sponsor answers the contrast question (O-013), a browser ships a `corner-shape` smoothness control that `--squircle-smoothness` can feed, or hosted use needs a formal WCAG audit.
