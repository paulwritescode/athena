---
inclusion: always
---

# Athena Desk design rules

The full system is `docs/design/athena-design-system.md`. Read it before any frontend change. The Desk philosophy is `docs/design/athena-desk-philosophy.md`: three regions (sidebar, canvas, page-owned context column), Coursera paper in light mode, and how tables, charts, forms, images, logs, and groups behave. These rules are the minimum and apply to every agent and every task. The design system still governs tokens and components until its shell sections are amended.

- **Who for:** the everyday user (cashier, storekeeper, clerk), not developers or business analysts. A screen must be usable without a manual.
- **MUJI restraint:** neutral surfaces, generous space, one primary action per view, uniform placement of the same action on every page, ornament rarely.
- **Color:** only `--primary`, `--ring`, `--chart-*` and `--sidebar-primary` carry the accent. Header, sidebar, cards and backgrounds stay neutral; never a full-color or black header. Status uses status tokens with words. No hex, `rgb()` or named colors in components. Keep the existing values in `web/src/theme.css`. The default chart palette is "Match accent" (a ramp of the accent); the vivid palette is the second choice; chart colours come only from the chart tokens. Nine named presets (`ink` default, `slate`, `blue`, `sky`, `green`, `amber`, `orange`, `brown`, `red`) plus Custom are chosen per Workspace in Settings → Appearance, applied with `data-accent`.
- **Type:** Satori for h1 and h2 only; Inter for everything else; JetBrains Mono for codes and IDs. Use the tokens in `web/src/typography.css`; tabular numbers in tables. Working size 13 px (nav, body, buttons), 12 px for captions, properties and activity, 11 px micro; h1 is 24 px.
- **Palette and icons:** light is Tailwind gray with true-white canvas and cards; dark is neutral near-black with no blue tint (chrome 0.085, canvas 0.125, cards 0.16, chroma 0). Icons may take the six quiet tint tokens (`--tint-*`), icons only, never text or fills. Corners are G2 (squircle) and G3 for large containers, via `corner-shape`.
- **Build and View:** the switch sits in the sidebar under the Workspace name and, with the word "Build", shows only to holders of the `build` permission; everyone else is always in View. Access, Settings and Setup are in the user menu, which also holds the only theme toggle. Build includes a Labels page; labels are the sidebar's only grouping.
- **Surfaces:** the sidebar is the chrome and the canvas is an inset card lifted off it, in both themes (dark: chrome 0.125, canvas 0.165, cards 0.20). The context column is a stack of hairline cards: `docs/design/athena-context-column.md`.
- **Space and size:** 4 px base, spacing tokens only; controls 36 px desktop, 44 px touch; hairline borders instead of shadows, shadows only on floating layers.
- **Components:** shadcn-vue (Reka UI) primitives added with the CLI, TanStack Table for grids, Lucide icons with words. Every state: rest, hover, focus-visible, pressed, disabled with reason, loading, error, empty.
- **Responsive:** mobile < 640 (bottom nav, dialogs become drawers, lists stay tables on phones: one header row, compact 44 px rows, the first column pinned, sideways scroll inside the table and never the page), tablet 640 to 1023 (icon rail), desktop ≥ 1024 (240 px sidebar). Check at 375, 768, 1280, 1440 in both themes.
- **Motion:** 120 / 180 / 240 ms, ease-out to enter, transform and opacity only, honor reduced motion. Follow `~/.kiro/skills/emilkowalski-motion/SKILL.md`.
- **Hierarchy pass:** follow `~/.kiro/skills/impeccable/SKILL.md` (Operate mode for the Desk, Persuade for public pages).
- **Words:** View mode uses everyday words from `web/src/copy/glossary.ts`; builder words (Record Type, Pack, Rule, Grant) stay in Build mode.
- **Feedback:** Sonner toasts bottom right for results; durable state on the page.
- **Ornament:** hairline figures only through `web/src/art/registry.ts`, at most one per screen, only on sign-in, first-run, empty, 404 and offline screens.
- **Logo:** the Workspace logo and name show in the header, sign-in, tab title and favicon; the Athena mark (`athena-black-logo` on light, `athena-white-logo` on dark) is the fallback. There is no ASCII logo.
