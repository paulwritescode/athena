# Athena context column
**Status:** Implemented for Records 2026-11-30 (cards, properties, activity, row stepping, motion). Charts and the mini-metadata strip are specified here and not built yet. Part of [the desk philosophy](athena-desk-philosophy.md); surfaces and type sizes are defined there.
**Source:** a side-by-side audit of Linear's project and issue windows, light and dark (three screenshots, 2026-11-30), measured as ratios because the captures are scaled. Sizes below are the values Athena adopts, chosen to match those ratios against Linear's published 13/12/11 px working scale.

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
| Card title row | 32 px tall, 12 px left padding, 6 px right padding | Title and actions share one baseline. |
| Card body | 12 px side padding, 12 px bottom | Content lines up under the title's first letter. |
| Property row | min 32 px, 6 px side padding inside a −6 px margin | Linear's rows sit about 35 px apart in the capture. The hover tint reaches the card padding edge; text stays on the 12 px line. |
| Activity line | 20 px line height, 8 px between lines | One sentence per line. |

## Sections, in order
1. **Record card.** List icon and name (12 px medium), the row position ("1 of 25"), step up, step down and close. Under a hairline: the title (15 px semibold, wraps anywhere), the status badge and one muted line ("Updated 7w ago by Amina", full stamp in a tooltip), then the one primary action.
2. **Properties.** Label and value rows. Fields with no value are left out; the card says "Nothing else is filled in yet" when none remain.
3. **Image or Images.** A figure per image field, 4:3, contained, with its alt text as the caption. Not collapsible.
4. **Activity.** The last five lines, "See all" at the far right of the title row opening the record's full history.
5. **Progress (planned).** Mini figures and a breakdown, below.

A section the page has nothing for is absent, not empty. Collapsible cards carry a 12 px chevron right after the title; collapsed state does not persist yet.

## Alignment of icons
- Every icon in the column is 14 px (`size-3.5`), stroke as the Lucide default, `--muted-foreground`. Header icons and row icons use the same size, so a column of icons reads as one rail.
- In Properties the label column is a fixed 120 px, so every value icon starts at the same x. Value text starts 8 px after its icon.
- **One line, always.** A label never wraps and a value never wraps: both are cut with an ellipsis and the whole text is in the tooltip (Linear does the same: "Cloud Solutions Architect — NoSQL Assessm…"). Only a Long text field may wrap, to three lines. Nothing in the column is centred; text, icons and buttons align to the left edge.
- In Activity the icon sits 3 px below the line top, which centres it on the first line's x-height. Text never wraps under the icon.
- Icon-only buttons are 24 px square with a 6 px radius; their icon is still 14 px. Two icon buttons are never closer than 4 px.
- Icons carry meaning by shape. Colour is only for status and destructive states, through the status tokens, always with words.

## Placement of buttons
- Row stepper (up, down) and close: top right of the record card, in that order, ghost icon buttons with tooltips. The position text sits just left of them.
- One primary action per column ("Open record"), its natural width and left-aligned, inside the record card under the title and meta. It never moves.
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

## Charts and minified metadata (planned, not built)
Nothing in Records needs a chart yet, so none exists. When a Record Type exposes aggregates (C6 reports), the column gets one **Progress** card, built like Linear's:
- Two or three figures side by side: an 8 px legend square in a chart token, a 12 px muted label, the figure in 13 px medium tabular.
- Under them, a 6 px segmented bar using `--chart-1` to `--chart-5`, never raw colours, with every segment's figure also in text.
- Optionally a two-segment toggle ("Assignees / Labels" in Linear, for example "By item / By location") that swaps the breakdown rows under the bar. The rows are icon, name, count at the right.
- A sparkline is 24 px high, one series, no axes, with its latest figure in text beside it.
- At most one chart card per column. When there is no data, the card says so in 12 px muted text with a link, as Linear's Milestones does.

**Minified metadata** is a single strip of up to three items, 12 px with 14 px icons and 12 px between items: status, owner, and a date or amount. It appears under the record title, and may appear as the second line of a table row. Everything else stays in Properties.

## Shadow
- Cards: the hairline plus `0 1px 2px oklch(0 0 0 / 4%)` in light (`--context-card-shadow`). In dark there is no shadow; the edge comes from the lighter card surface and the 10% white border.
- The column itself has no shadow and no divider.
- The canvas card around it has no shadow in either theme. Larger shadows stay on floating layers (menus, sheets, dialogs).

## Motion
Per the desk philosophy: transform and opacity only, ease-out to enter, reduced motion honoured by the global rule.
- The panel enters with opacity 0 to 1 and an 8 px slide from the right, 180 ms.
- Selecting another row fades the cards out then in, 120 ms.
- A card collapses by animating its grid row height, 180 ms; its chevron rotates over the same time.
- Hover and colour changes take 120 ms.
- Leaving is immediate. Nothing in the column loops or bounces.

## Not allowed
No divider line between the canvas and the column. No shadow heavier than the one above. No second primary button. No chat parked in the column. No more than one chart card. No tiny text below 11 px.
