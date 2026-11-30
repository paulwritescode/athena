# Athena context column
**Status:** Implemented for Records 2026-11-30 (cards, properties, activity, row stepping, motion). The lines chart is built (see Charts); the mini-metadata strip is not. Part of [the desk philosophy](athena-desk-philosophy.md); surfaces and type sizes are defined there.
**Source:** a side-by-side audit of Linear's project and issue windows, light and dark (three screenshots, 2026-11-30), measured as ratios because the captures are scaled. Sizes below are the values Athena adopts, chosen to match those ratios against Linear's published 13/12/11 px working scale.

## Amendment, 2026-12-02: one floating column
The column is **one floating panel from top to bottom**, inset 8 px from the window's top, right and bottom edges, with a 16 px radius (G2) and a hairline. It is **true white** (`--card`) and carries **no drop shadow in light mode** (the canvas around it is porcelain white, so it lifts without one); dark keeps its shadow. Inside, the sections (record, properties, lines chart, images, activity) are separated by hairlines instead of being separate cards, the title bar stays pinned at the top while the body scrolls, and a detail sheet or a second panel shares the height. Where this document says "cards" or "card shadow" below, read "sections" and this amendment.

## What the column is
A page-owned region to the right of the work. It exists only while a page has something to say, only from 1280 px, and never holds the task itself. Below 1280 px the page keeps its own sheet or drawer. It is a stack of hairline cards sitting directly on the canvas, not a second app and not a wall with a divider.

## Geometry
| Part | Value | Why |
| --- | --- | --- |
| Column width | 384 px (`--context-column-width: 24rem`) | Linear's column is about 27% of its window (275 of 1024 px in the capture, about 380 px at the app's real scale). At 1440 px that is 384, which still leaves tables 700 px. Labels and values need the room to stay on one line. |
| Column padding | 8 px all round | Cards sit 8 px from the canvas edge, as the canvas sits 8 px from the window. |
| Gap between cards | 8 px | One step of the spacing scale; never a divider line. |
| Card radius | 8 px (`rounded-lg`) | One step tighter than the 12 px canvas card it sits on. |
| Card edge | 1 px `--border`, `--card` fill | Hairline, no heavier border. |
| Card title row | 32 px tall (the record card's title bar is 36 px), 12 px left padding, 6 px right padding | Title and actions share one baseline. |
| Card body | 12 px side padding, 10 px bottom | Content lines up under the title's first letter. Spacing stays tight: 8 px between cards, 6 px between activity lines, 30 px property rows. |
| Property row | min 30 px, 6 px side padding inside a −6 px margin | Linear's rows sit about 35 px apart in the capture. The hover tint reaches the card padding edge; text stays on the 12 px line. |
| Activity line | 20 px line height, 8 px between lines | One sentence per line. |

## Sections, in order
Information is grouped by what a person does with it: the thing and its facts together, then what happened to it.
1. **The record card.** The **title bar** (36 px) says where you are and holds every control, in the same place on every record: list icon and name (12 px medium), the row position ("1 of 25"), step up, step down, the one primary action **Open** (a 24 px filled button, right of the steppers), then close. Under a hairline: the record's name (15 px semibold), its status badge, and its **Properties** (collapsible, label and value rows). The name and its properties are one card; nothing about who edited sits between them.
   The same card holds the **Record actions slot** under the status badge (ADR-0037, Proposed): a Record Type's actions, such as "Receive payment", as secondary buttons. An action shows only while its visible condition holds and is disabled with its reason (for example "This invoice is fully paid.") while its disabled condition holds. It opens a short dialog (a drawer on narrow screens) with the few fields that are not fixed, and the result is a toast. The same buttons sit in the record page header.
1a. **Payments.** For a Record Type with a capped rollup field, a card after the record card: the status badge, when it falls due ("Due in 5 days", "3 days overdue", in the destructive colour with the words), a two-slice donut of paid and remaining (not a progress bar) with the percent paid in the centre, a legend with each full amount, the total in money form, and up to five recent payments. Everything is chosen by field attributes (rollup, cap field, live Number and Enum), never by field names.
2. **Image or Images.** A figure per image field, 4:3, contained, with its alt text as the caption. Not collapsible.
3. **Activity.** Who last edited comes first as one muted line ("Last edited 4h ago by Amina"), then the last five events. "See all" at the far right of the title row opens the record's full history.
4. **Progress (planned).** Mini figures and a breakdown, below.

A section the page has nothing for is absent, not empty. Collapsible parts carry a 12 px chevron right after the title; collapsed state does not persist yet.

## Alignment of icons
- Every icon in the column is 14 px (`size-3.5`), stroke as the Lucide default, `--muted-foreground`. Header icons and row icons use the same size, so a column of icons reads as one rail.
- In Properties the label column is as wide as the longest label (6.5 to 11 rem), so every value icon starts at the same x. Value text starts 8 px after its icon.
- **One line, always.** A label never wraps and a value never wraps: both are cut with an ellipsis and the whole text is in the tooltip (Linear does the same: "Cloud Solutions Architect — NoSQL Assessm…"). Only a Long text field may wrap, to three lines. Nothing in the column is centred; text, icons and buttons align to the left edge.
- In Activity the icon sits 3 px below the line top, which centres it on the first line's x-height. Text never wraps under the icon.
- Icon-only buttons are 24 px square with a 6 px radius; their icon is still 14 px. Two icon buttons are never closer than 4 px.
- Icons carry meaning by shape. Colour is only for status and destructive states, through the status tokens, always with words.

## Placement of buttons
- Everything that acts on the record lives in the title bar, left to right: position text, step up, step down, **Open** (the one primary action, filled, 24 px tall), close. The bar is the same on every record, so Open is always in the same place.
- Section actions (a "+", "See all"): top right of that card's title row. "See all" is 12 px muted text, not a button outline.
- Copy: appears on row hover or focus at the right of a property row, 20 px, 12 px icon. It confirms with a toast.
- Destructive actions are never in the column. They stay on the record.

## Text
| Use | Size and weight | Colour |
| --- | --- | --- |
| Card title | 12 medium | `--foreground` at 80% |
| Property label | 12 | `--muted-foreground` |
| Property value | 12 | `--foreground` |
| Record title | 15 semibold | `--foreground` |
| Meta, captions, empty text | 12 | `--muted-foreground` |
| Activity actor | 12 medium | `--foreground` |
| Activity verb and time | 12 | `--muted-foreground` |
| Counts, position | 12 tabular | `--muted-foreground` |

## Activity: how much to say
Linear's activity reads like a log written for a person: icon, "luna changed the due date from Sep 23 to Oct 23 · 7w ago", all in one 12 px line, the actor a shade brighter than the rest.
- Each line holds actor, verb phrase, object, and a relative time. Nothing else.
- A change to one field names the old and new value inline ("changed Dietary need from Vegan to Halal"). Two or more fields collapse to "changed 3 fields", which opens to the list.
- Relative time: `just now`, `5m ago`, `3h ago`, `18d ago` up to a month, `7w ago` in the second month, `3mo ago`, `1y ago`. The full stamp is the tooltip.
- No avatars, no absolute dates, no day grouping in the card, no raw ids or request ids. Those belong to the full history on the record.
- Five lines at most. The icon says the kind: plus (created), pencil (changed), check (submitted), undo (cancelled), bin (deleted).

## Charts (2026-12-03, Proposed)
A Record Type with child lines gets one chart card, built by `components/records/contextChart.ts` and drawn by `ChartFor.vue` (see the design system, section 2.5):
- It charts only a measure that adds up: a line amount, else quantity times a unit price or cost. A unit price alone is never charted.
- The lines must add up to the parent's own total field. When they do not, or when more lines exist than were loaded, no chart shows. A parent with no total field has nothing to contradict, so its lines chart.
- Parts of the whole draw a donut, never bars: the top five parts and "Other" (muted grey), grouped before the chart is chosen, so eight lines still make a donut. The total and its currency glyph sit in the centre. Each legend row shows the name (truncated, full name in its title), the full amount and the share; rows wrap so an amount is never clipped at the 24 rem column, its minimum width or the phone drawer. A hairline gap in the card colour separates slices, and hovering or focusing a legend row lights its slice. Slices are named by the first human column of the line (the label field, a linked name, then text), never the unit or an id; the same name sums into one slice.
- Lines with three or more dates draw a running total as an area. Fewer dates fall back to the parts view.
- Every figure is grouped (10 000) and carries the currency glyph when the measure is money. Colours are `--chart-*` only.
- At most one chart card per column. With nothing worth drawing the card is left out.

## Shadow
White cards on the white canvas need a drop shadow to read as cards, and dark cards need one to lift off the canvas, so both themes carry it (`--context-card-shadow`):
- Light: `0 1px 2px` and `0 6px 16px -4px`, both in gray-900 at 6% and 10%, plus the hairline. Cards stay pure white (`oklch(1 0 0)`).
- Dark: `0 1px 2px` at 40% black and `0 8px 20px -6px` at 50% black, plus the 10% white hairline.
- The column itself has no shadow and no divider. The canvas card around it has none either. Floating layers (menus, sheets, dialogs) keep their own larger shadows.

## Motion
Per the desk philosophy: transform and opacity only, ease-out to enter, reduced motion honoured by the global rule.
- The panel enters with opacity 0 to 1 and an 8 px slide from the right, 180 ms.
- Selecting another row changes only what the column shows: the column stays mounted, the last record stays until the next one has loaded (a row on another page is fetched), and the content inside fades from 35% to full opacity in 120 ms. There is no empty frame between two records.
- A card collapses by animating its grid row height, 180 ms; its chevron rotates over the same time.
- Hover and colour changes take 120 ms.
- Leaving is immediate. Nothing in the column loops or bounces.

## Not allowed
No divider line between the canvas and the column. No shadow heavier than the one above. No second primary button. No chat parked in the column. No more than one chart card. No tiny text below 11 px.

## Numbers and money (2026-12-03)
In properties, a number field is written with a `#` mark and thin grouping (`10 000`). A money field is written with its currency glyph or code (`$`, `KSh`, `USD`, the one the field specifies) and the same grouping. Figures stay tabular, so columns of them line up.

## Linked values (2026-12-03)
A fact that links to another Record shows the hover card of ADR-0038 on hover or focus. Its Open button reads "Open hub" for the view scope type.
