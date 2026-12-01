# Athena desk philosophy

**Status:** Accepted 2026-11-29. This document states how the Desk should feel and how its three regions divide the work. It does not restyle the app. The tokens, components, and current shell remain in `athena-design-system.md`.
**Applies to:** every Desk page (dashboard, tables, charts, forms, images, and logs). Public storefronts and course catalogues stay secondary.
**Who we design for:** the person doing the work: a cashier, a storekeeper, a clerk, a teacher, a farm hand. The same person named in the design system.

The live Desk is a two-column shell: `web/src/components/shell/AppSidebar.vue` plus `SidebarInset` in `web/src/App.vue`. Detail opens as an overlay sheet (design system §16). This philosophy adds a third region, the context column, and says when that sheet stays a sheet. MUJI restraint still holds: one primary action, status in words, color never the only meaning, no nested decorative cards, everyday words in View mode.

## 1. What each reference supplies

**Linear supplies the instrument.** Three regions. Left: navigation. Center: the work. Right: a page-owned context column that appears only when that page has something to show (properties, a selected row, a log, an image, a chart’s numbers). The Desk decides how work is done. Speed, keyboard, and small interaction quality matter because people live here all day.

**Coursera supplies the light canvas.** In light mode the center is paper: white, calm, one reading width for narrative, generous figures, sections that read like modules. Coursera’s chrome, table density, and learner-facing course layout stay off operational screens.

**Athena keeps its job.** The Desk is tables, charts, and forms for the person doing the work. Linear’s inbox game, playful reward loops, and developer-tracker vocabulary stay out.

```mermaid
flowchart LR
  sidebar[Left sidebar]
  canvas[Center canvas]
  context[Right context column]
  sidebar --> canvas
  canvas --> context
  context -.->|"absent when the page has nothing to say"| canvas
```

## 2. Source: Linear, captured

Source: [Behind The Scenes Of Linear's INSANE Design](https://www.youtube.com/watch?v=icRjQePEa_A) (Enrico Tartarotti, about 25 Nov 2026), with Andreas Eldh, Yann-Edern Gillet, and Adrien Griveau. Thomas, a founder, is discussed for the sync engine.

These notes are the record of what was said. Section 3 turns the parts Athena adopts into Desk rules.

### 2.1 Opinion is the product

Linear is a tool that tells you how to work. Due dates exist, live in a submenu, and stay hidden until set, because a date on everything creates pressure and bad prioritization. One assignee per issue. One lead on a project and on an initiative. Multiple assignees were requested and refused. Project updates use a small comment-sized field, with no templates. Free text is only for what the system cannot already know, plus a health picker: on track, at risk, off track, so a manager scanning tens or hundreds of projects knows where to look. A one-line box produces a short message. A tall box produces an essay. The box is the policy.

### 2.2 Built for the person doing the work

Classic trackers were top-down: staff report in so a manager can watch them. Linear’s old tagline was an issue tracker you enjoy using. Quality on the small task matters as much as the large feature, because the base is what people touch every day.

### 2.3 Customers, then a point of view

They stay close to customers and still refuse requests that would make the product worse. A generic generated tracker can look complete in two minutes and still have no opinion. Fit the tool to the use. A habit tracker can be playful: sound, a map, a tower. Linear stays a work tool. Fun is allowed only where it does not block the work. Clearing more than five inbox items can surface a snake game that is deliberately hard, so you lose fast and return to work. That perk is recorded here and stays out of Athena.

### 2.4 Thousands of small things, and a few structural blocks

- Submenus keep a safe triangle so a diagonal path to a lower item does not close the menu (the pattern known from Amazon). They spent half an hour to an hour on that one animation.
- Menus grow out of the trigger, in the direction they open (down-right or down-left), from the pointer.
- Collapsing the sidebar animates the icon to the new state. Team chevrons are slightly heavier than the team row. Collapse shows a drag-to-resize hint that disappears on click. A keyboard shortcut does the same.
- Tooltips sit on almost every icon, from the start. The first hover waits about a second. The next tooltip in the same pass is instant, because the intent is now to inspect the options, matching the operating system. Ambiguous icons, and icons used constantly in the sidebar, use a shorter delay.
- The label menu opens with the filter field focused. Typing filters. Arrow keys move. Already-selected labels group at the top. Toggling one leaves it where it is while the menu is open, so a mistoggle can be undone in place. Close and reopen, and the new selection joins the top group. The same rule runs in reverse.
- A meeting-note list can become issues without leaving the page, then one issue can be handed to the agent. The person stays in context.
- Designers iterate in Figma. Some problems, including code review, were built as five live directions and tried, then one was chosen.

### 2.5 Feeling respected

When the tool honors the instinct of the person doing the action, it feels as if someone thought about that click. Small fixes are celebrated inside the company. People stay for the daily details. Quality is the business, practiced continuously, and included in the work from the start.

### 2.6 Speed is the sync engine

Most web apps click, ask the server, then paint. Linear keeps the workspace in the browser or desktop app. Clicks read local data. Writes apply locally and sync in the background to the rest of the team. Thomas had built sync engines before (a multiplayer game, a gaming startup, Groupon restaurant deals, Uber) and spent months on this before features. A pen whose ink appears a second later is unusable. Keyboard actions and the UI share that one data flow, so the product feels cohesive. Speed is a structural block.

### 2.7 Animate only what teaches

Dragging an issue into a status animates so you see where it landed. Dragging a color swatch onto another uses motion so you know you are dropping into a bucket. When everything moves, the meaningful motion disappears. Choosing what stays still matters as much as choosing what moves.

### 2.8 Theme from three numbers

Accent, background, and contrast. Math derives about 80 to 90 colors. Before that redesign, every theme was 98 hand-set variables. People may make the tool feel personal. The math keeps it readable.

### 2.9 How they keep the bar

Early Linear only had what the team needed to build Linear. The product grew with the company. Under 20 to 30 people, issues and projects came first. Weekly quality sessions: every engineer ships one quality fix. At the start a fix was hard to find. After about two years the eye is trained. Anyone with a strong conviction can push a change. Internal use produced so much feedback they opened a separate channel so the main channel would stay usable. They kept the feedback coming. The minimum had to be usable, and better than the tools they were leaving.

### 2.10 Agents, and making machine work readable

A single chat box is a poor daily tool: slow, one thread, far from a pen. They tried agents at the bottom left (where changelog and settings sit) and inside the sidebar (initiatives, projects, teams, inbox, each with waiting, in progress, or done). They shipped a toolbar of tabs so several threads can run and the person can move back and forth. When an agent edits a document, the change is visible: show it, summarize it, queue messages, suggest the next piece of work.

Because most code is now written by agents, opening a raw diff is a weak default. They tried to show a whole change on one screen, then needed file navigation and landed near a tabbed review. The control that submits a review was moved many times. People do not read the whole file and submit at the end.

A hackathon produced Guides: changes grouped into human sections you can scroll, in theme order, ahead of an alphabetical file list. Even smaller models summarize a change well enough to read the story and judge intent first. Implementation talk comes after. Generated files and tests inflate a change, so the title shows the meaningful size, with an icon that says this count is the part worth reading. Activating it reveals the rest. That icon went through many iterations and landed in the sidebar. The sum of these small decisions is the product. Quality comes from the amount of exploration.

## 3. The three columns

### 3.1 Left, the map

Persistent on desktop. Workspace, search, inbox, then groups with quiet captions. The design system §15 already groups Build, Operate, and Administer, and groups View by Pack. Collapse to icons with tooltips. The selected row is a neutral tint. The collapse control shows that the sidebar can be dragged, then gets out of the way, and the icon animates to the collapsed state. Group chevrons are slightly heavier than the rows they open. The sidebar selection and the canvas title name the same place. When the Workspace sets a scope type (ADR-0036, Proposed), a labelled chip in the header, left of the bell, reads "{Label}: All" or the chosen Record and opens a searchable popover with the last three picks (ADR-0040, Proposed); phones get a 40 px "Viewing" strip under the header with a bottom sheet. The sidebar carries no scope control; counts of types the choice does not narrow are muted.

### 3.2 Center, the work

The task lives here. A list is a list. A table is a table. A chart is a chart. A form is a form. The work sits on the canvas, with caption headings and hairlines between groups. On a list or table page, selecting a row keeps the row visible and fills the right column. The canvas stays undimmed.

Coursera’s lesson column is the model when the canvas is reading: a dashboard introduction, a record’s narrative, a posted document, an image with a caption. Those use a paper column, 65 to 72 characters, with more space above a heading than below it. Tables and charts use the full center width.

Light mode paper is white and warm-neutral, the calm of a course page. Dark mode stays the existing ink theme.

### 3.3 Right, the context column

A fixed region on wide screens, 320 to 400 px, full height, a hairline against the canvas, no dim overlay. It is page-owned. Each screen declares what belongs there. When the page has nothing to say, the column is absent and the canvas widens. It is part of the page, beside the work.

What may appear there:

- Properties: status, owner, dates that have been set, labels, links. Empty optional fields stay hidden until set.
- The selected row’s summary while the table remains in the center.
- The log for that record.
- Image metadata and a large preview while a gallery stays in the center.
- Chart controls: range, series, and the figures behind the plot.
- A short guide to what changed, ahead of the raw journal.
- Help that would otherwise sit under every field.

Temporary edits that must be finished or cancelled (confirm delete, a dirty short form, a picker) still use the sheet or dialog in design system §7 and §16. On tablet the context column becomes a right sheet. On a phone it becomes the bottom drawer in §13. Three columns appear only at 1280 px and wider. From 1024 to 1279 px the Desk keeps the sidebar and the canvas, and the context column opens as a sheet.

## 4. ERP surfaces

### 4.1 Tables

The shared `DataTable` (design system §21) stays the center. Density follows the work: about 40 px rows on desktop, sticky header, hairline rows, one primary column, status in words, tabular numbers, selection and bulk actions in the toolbar. The right column is the selected row: name, status, owner, the two or three facts that matter, a thumbnail when there is an image, and the latest log lines. Opening the full record is a deliberate action. Filters that are a value stay as chips above the table. Filters that configure the view may live in the right column on wide screens. Empty, loading, and error stay inside the table frame.

### 4.2 Charts

One chart, or a small set, sits in the canvas. The title is a sentence about the work (“Sales this month”), with one muted line that says what the picture is for. Axes and series use the chart tokens. When the right column is open, series, totals, and range live there, and the plot stays clear. Hover or tap shows the value. Motion runs when a filter changes the shape, so the eye sees what moved. On a phone, one series shows at a time (§13). A dashboard is this canvas: the charts and the tables they summarize, grouped by the question they answer (money, stock, people), with a caption and space between groups.

### 4.3 Forms

The form is the canvas, in one or two columns, sections with headings, required unmarked, optional labeled, errors under the field. One section is comfortable in view. The primary action is obvious. Rare fields (a priority date, an extra reference, an internal note) stay behind “Add detail” until they have a value. The right column holds owner, status, last change, attachments, and the validation summary for a long form. Save stays on the form, in the sticky footer on long forms, with the fields. One person is responsible for a document. Other people can follow. The owner field is a single person.

### 4.4 Images

In a table, a 32 px tile in the primary column, or no image. On a record, an image is a figure: contained, captioned, shown at its own proportion. When the image is the thing being checked (a receipt, a product photo, a farm record), it is large enough to inspect. Otherwise it stays subordinate to the fields. A gallery is a grid in the center. Selecting one puts the large image and its facts in the right column: who added it, when, which record, replace, download. A fuller inspection enlarges inside the column or a dialog. The list stays put. Several images group as a strip or a grid with a count.

### 4.5 Logs

A log is a context object. One line: who, what they did, to what, when, in everyday words (“Amina recorded this invoice”, “Today 1:36 PM”). Group by Today and Earlier, as the notification inbox does. Newest first. Beyond a few lines, the rest collapse under “Earlier activity”. Expanding one line shows the field diff in the column. Request ids, rule traces, and job output sit behind that line, in mono. Journal, approvals, job runs, sign-in events, and rule failures share one activity list with a quiet filter: All, Changes, Approvals, System. The human sentence leads. For a large change (posting, an import, a rule that rewrote many fields), a short guide comes first: a few named sections of what changed, then the lines. The clerk can judge the action before reading every field. This is the Guides idea applied to an audit.

### 4.6 Grouping

Group by how someone looks for the work. Sidebar groups follow §15, collapse, and remember their open state per person. Inside a page, caption headings and hairlines separate groups. Related records group by relationship (customer, lines, payments), each group a short list. Dashboard blocks group by question. Properties in the right column group into Status, People, Dates, and Links. An empty group is omitted. Long lists (lines, ledger lines, log lines) collapse, and the collapsed group still shows its summary: count, total, and health where health applies. Health (on track, needs attention, stopped) is for jobs, periods, and projects a manager scans.

## 5. Rules

1. One responsible person on a record, project, or job. Others can follow.
2. Dates that drive urgency stay unset and invisible until someone chooses them. Accounting dates that are the record (invoice date, period) stay visible, because they are the work.
3. Notes and status updates are a short field. A long explanation is a document, opened on purpose.
4. A field earns its place. Hidden until set is a finished design.
5. Every icon-only control has a tooltip. The first wait is about a second. Further tooltips in the same pass are instant. Ambiguous icons show sooner.
6. Menus and popovers grow from the control, in the direction they open. Submenus tolerate a diagonal path.
7. A picker that shows selected items leaves the row you just toggled in place until the picker is reopened.
8. Motion shows where something went, or confirms a drop. Reduced motion is honored. The durations in the design system §6 still apply.
9. A save, a status change, and a row selection paint immediately. The server confirms in the background. On failure, the row returns and the reason stays on the page, with a toast only as a second notice. This is the pen applied to the Desk. It does not require a full workspace sync engine in order to be the rule.
10. Light theme: paper canvas, quiet gray separation, one accent for the action and the chart. A workspace accent stays inside the existing preset math (design system §2 and §18).
11. Small fixes to tables, focus, tooltips, empty logs, and column behavior are product work, practiced on a recurring cadence.

## 6. Later amendments to the design system

This file is the philosophy. A later pass can amend the design system to match it:

- §3 widths and §3.1: context column at 1280 px and wider. Tables keep the full center width. Reading blocks stay 65 to 72 characters.
- §7 app shell and §16 detail panels: the persistent context column beside the work, and the overlay sheet for confirmations and dirty short edits.
- §18 light preview: the paper canvas inside the three regions.
- New subsections for images (§4.4), logs (§4.5), and dashboard grouping (§4.6).

## Surfaces, type and location (audit of Linear, 2026-11-30)
Source: Linear's project and issue windows in light and dark (three screenshots). Sizes are ratios from scaled captures, set against Linear's published working scale of 13, 12 and 11 px.

### Surfaces: which layer is the offset and which is the colour
Linear has three layers, in this order from the window edge inward: the **chrome** (sidebar and the frame around the canvas), the **canvas** (an inset card with a `--radius-card` corner and a hairline, 8 px from the top, right and bottom edges), and **cards** inside the canvas or the context column. The canvas is always lifted off the chrome.
| Layer | Light | Dark |
| --- | --- | --- |
| Chrome (`--sidebar`) | `--bg-canvas` #f8f8f5, the same warm alabaster as the canvas | oklch 0.125, the darkest layer |
| Canvas (`--background`) | `--bg-canvas` #f8f8f5 | oklch 0.165, one step above chrome |
| Cards (`--card`) | `--surface-primary` #ffffff with a hairline | oklch 0.20, one step above canvas |
| Floating (`--popover`) | `--surface-primary` with `--shadow-popover` | oklch 0.21 |
Athena had dark reversed: the sidebar was lighter (0.21) than the canvas (0.141). Corrected 2026-11-30. In both themes a higher layer is nearer the user: dark gets lighter as it comes forward, light gets whiter. The sidebar uses the `inset` variant so the canvas is a card on the chrome, one viewport tall, scrolling inside. The top bar lives inside the canvas card.

### Type scale
The desk works at 13 px, one step under the previous 14 px, because Linear's sidebar, tabs, breadcrumb and body all sit at 13 and its properties and activity at 12.
| Token | Size | Use |
| --- | --- | --- |
| micro | 11/1.35 | Counts on dense rows, keyboard hints |
| caption, small | 12/1.4 | Properties, activity, card titles (medium), captions, meta |
| body-sm, base | 13/1.5 | Navigation, breadcrumb, table cells, inputs, buttons |
| content | 15 | Record title in the column; long-form reading text |
| display-sm (h1) | 24, Satori | One page title |
`text-sm` in components follows body-sm (13 px). Nothing in the desk drops below 11 px.

### Breadcrumb
The top bar always says where you are: "Build > Settings", or "Records > Guest > New record". 44 px tall, 13 px text, 14 px icons. Parents are muted and highlight on hover; separators are chevrons at half strength; the last crumb is foreground and medium weight, with its icon in the accent token (`--primary` at 80%), so the line follows the Workspace preset and is neutral in Ink. The current crumb truncates first. Search lives in the sidebar from 640 px; the top bar carries only the location and the right-hand controls.

The scope chip sits at the right end of the bar, before the bell: a 32 px pill, 12 px text, outline `--control-edge` (3:1 against the header in both themes), icon, `{Label}: {value}` and a chevron. In a hub it shows a lock in place of the icon. Pages that list Records show a small page chip while a Record is chosen ("Showing X only" or "Not narrowed by X: showing all N"). See ADR-0040.
### Where each part is specified
The right column: [athena-context-column.md](athena-context-column.md).

### Tables (2026-11-30)
- **People first.** A table never leads with a Record ID and never shows one as a value. A Link that can only resolve to an ID shows nothing, and a Link column that holds nothing else drops out of the table. The primary column is the label field, else the first field that reads as a name (a person, a title).
- **Quick metrics.** A strip above the table shows "All 120" and one pill per saved list with its count ("Dietary needs (consent given) 42"). A Record Type with no saved lists shows one pill per choice of its first small choice field. A pill applies that list; the one applied reads as pressed. The server counts them (`ListRecords` with `include_total`), and they recount after a write. Neutral colours only.
- **Density.** Rows are 36 to 40 px with one line of text; headers 36 px. The updated time is not a second line in the first column.
- **Footer.** It shows the real total ("of 120") now that the server returns it.

**What Frappe DataTable offers, and where Athena stands**
| Frappe feature | Athena |
| --- | --- |
| Format any column (badges, links, images) | Done: status badges, image thumbnails, linked record names |
| Resize columns | Done, remembered per person |
| Row selection and bulk actions | Done |
| Remove or hide columns | Done (Columns menu) |
| Search and filters | Done on the server: search box, status filter, Advanced filter, saved lists |
| Paging for large data | Done by keyset paging with a real total. Rows are fetched 25 to 200 at a time instead of virtual scrolling, so the page never holds more than 200 rows |
| Reorder columns | Done (drag a header) |
| Freeze columns | Planned: needs measured sticky offsets for the select and number cells |
| Keyboard navigation, copy cells | Done (arrows, Home, End, Ctrl or Cmd+C); range selection is planned |
| Total row | Done: exact page totals for number and money columns |
| Dynamic row height | Done: Compact and Comfortable densities |
| Inline filter row, fuzzy match, number ranges ("50000:60000") | Planned: needs a per-column filter that compiles to the server expression language |
| Sort by column, custom sort value | Planned: needs an `order_by` on `ListRecords`; paging is by Record ID today, so sorting must be added server side first |
| Inline editing, custom cell editors | Planned: needs an update path that carries the revision and the field rules |
| Tree rows | Planned: tree Record Types exist on the server |

### Palette: low-glare light, neutral near-black dark (2026-12-03)
Light is a **low-glare alabaster** set of 14 tokens declared at the top of `web/src/theme.css` (ADR-0043, Proposed): `--bg-canvas` #f8f8f5 (canvas and sidebar), `--surface-primary` #ffffff (table cards, the context column, dialogs, popovers), `--surface-subtle` #f9f9f8 (toolbars, table headers, nested strips, input fills), `--surface-active` #f2f2ee (selected row, active nav item), `--surface-hover` #f4f4f1 (hover, as `hover:bg-hover`), borders `--border-hairline` #e6e6e2, `--border-subtle` #ededea, `--border-strong` #d4d4ce (hover and focus edge of a control), ink `--ink-primary` #1e1e1d, `--ink-secondary` #4a4a46, `--ink-muted` #6e6e6a (captions, sidebar icons), `--ink-faint` #8f8f8a (placeholders, inactive counts) and `--ink-on-dark` #ffffff. Only white surfaces are true white; the page itself is never pure white. The shadcn tokens (`--background`, `--card`, `--border`, `--muted-foreground` and the rest) are mapped onto these, so components keep reading semantic tokens. The default accent is Ink: `--primary` is `--ink-primary` with `--ink-on-dark` text, and the other presets keep their accent fill. Secondary and outline buttons are `--surface-primary` with a hairline.

Dark takes the darkest values the depth order allows and carries **no blue tint**: every dark surface and text colour has chroma 0. Chrome oklch 0.085, canvas 0.125, cards 0.16, floating 0.18, hover and secondary fills 0.22, muted text 0.708, foreground 0.985. Gray's own dark steps (gray-950 and up) read blue-grey on screen, so dark keeps gray's lightness steps and drops its hue. The accent presets are unchanged; Ink's light accent is gray-900.

### Icon tints (2026-11-30, sidebar icons made plain 2026-12-03)
Icons outside the sidebar carry a quiet hue so a list reads at a glance. The hues are a fixed set of six tint tokens in `theme.css` (`--tint-blue`, `-teal`, `-green`, `-amber`, `-violet`, `-rose`). They colour **icons only**, never text, fills or status, and always sit beside words, so the accent rule for text and surfaces is untouched.
**The sidebar carries no colour.** Icons in the primary sidebar, the hub sidebar, the recent list and the phone navigation drawer are `--ink-muted` (4.8:1 on the canvas) and turn `--ink-primary` on the active row. Tints stay in the context column, hover card, tables, Home tiles, the command palette and the Record Types page.
| Where | Tint |
| --- | --- |
| Record Type kind (breadcrumb, context header, tables) | document blue, master teal, child lines violet, setting amber |
| Saved lists | rose |
| Property type (context column) | date amber, number and money teal, link blue, choice violet, checkbox green, email and phone rose, text muted |
| Activity | created and submitted green, changed blue, cancelled amber, deleted rose |
**Hover cue.** A linked value that opens a hover card shows the pointer cursor, a dotted underline in `--ink-muted` and, on hover, a solid underline and a `--surface-hover` fill. Text with no Record behind it (no id, or inside a card) is a plain span with none of these.
### Corners: one squircle family (2026-12-03)
A plain `border-radius` turns a straight edge into a circle at once, which shows as a faint hitch. Athena draws every rounded box as a **superellipse** (`|x/a|^n + |y/b|^n = 1`, n = 4) with `corner-shape`, so the edge eases into the bend. There is one family; the old G2 and G3 pair is gone.
| Token | Value | Used for |
| --- | --- | --- |
| `--radius-card` (`rounded-card`) | 18 px | Large panels: the canvas card, table cards, the context column, dialogs, drawers, sheets, popovers |
| `--radius-control` (`rounded-control`) | 11 px | Inputs, textareas, buttons, selects and dropdown triggers, menu items, list rows, sub-cards, the Build and View switch |
| `--radius-badge` (`rounded-badge`) | 8 px | Badges, status pills, counters, tags, key hints, tab triggers |
| `--radius-checkbox` (`rounded-checkbox`) | 6 px | Row and multi-select checkboxes (a squircle, not a circle) |
| `--radius-pill` (`rounded-pill`) | 999 px | Capsules, avatars, radios, switches: drawn round, never squircled |
- **Exponent.** CSS `superellipse(k)` reads k as log2(n), so n = 4 is `--squircle-k: 2` and `corner-shape: superellipse(2)` (`--corner-squircle`). A test checks `2 ** k === n`. `--squircle-smoothness: 0.72` is kept as a design-intent value for a future SVG or `clip-path` fallback; CSS has no matching property and no rule reads it.
- **Matched hairline.** Every bordered component draws a `--squircle-stroke-width` (1 px) border; in Chromium the border follows the contour.
- **Only these radii.** The Tailwind radius scale is cleared (`--radius-*: initial`), so `rounded-md`, `rounded-xl` and friends no longer compile. `web/src/tokens.test.ts` fails any other radius.
- **Concentric.** A shape inside another uses the outer radius minus the gap, so the curves run parallel.
- **Fallback.** One rule in `web/src/style.css` sets `corner-shape` on every box under `@supports (corner-shape: squircle)`. Browsers without it show the same `border-radius` with a circular corner. No layout depends on the curve.
### Tables, second pass (2026-11-30)
Added to the Frappe list above: **Reorder columns** (drag a header; remembered per browser; "Reset column order" in the Columns menu), **Row height** (Compact or Comfortable in the Columns menu), **Keyboard** (arrows, Home and End move between rows; Enter opens or selects), **Copy** (Ctrl or Cmd+C copies the focused row, or every ticked row, as tab-separated text), and a **Total row** (exact sums of number and money columns over the rows on the page, labelled "Total on this page"). Still planned: freeze columns, inline filter row, sort, inline editing, tree rows.

### Tables: children and trees (2026-11-30)
A Record Type that has child Record Types (an Event and its schedule items, an invoice and its lines) or is a tree (rows with branches) shows a chevron at the start of every row. Opening a row shows its related rows underneath, in a compact table of the child type's human fields: names, never IDs, linked records by name, numbers right-aligned. The count sits beside the child type's name; 50 rows show, with "Showing 50 of N" and a pointer to the full list. Right and Left arrows open and close the focused row. Children load only when the row opens. A tree Record Type lists "<Type> under this one". Child rows are read only here; they are opened and edited from their own list.

### Build and View belong to builders (2026-12-01)
The Build and View switch, the word "Build" in the breadcrumb, "Build mode" under the Workspace name and the Preview-as control exist only for people who hold the `build` permission (the developer and the administrator). Everyone else is always in View and never sees either word. The pages their other permissions open (Ledger, Access, Files, Rules) are listed under **Manage** in the same sidebar, in plain places; while on one, the sidebar offers "Back to records" and the breadcrumb starts at "Records". A person with no role that grants records sees a page that says so and what to do ("Ask an administrator to assign you a role"), not an empty desk.

### Home (2026-12-01)
Home is the first thing in View, at the bare `/view` address: the Workspace at a glance as a **bento grid**. Tiles are hairline cards with no shadow, 12 px apart, spanning a 12-column grid (3 across for figures at 1280 px and up, then 7 and 5, then 4 and 4 and 4; they stack on narrow screens).
- **Figures:** the four lists that hold the most records, each a large tabular number that opens the list.
- **Records by list:** horizontal bars, the eight biggest lists, in `--chart-1`.
- **Donuts:** up to two choice fields (two to six choices) on the biggest lists, such as "Guest by type" or "Invitation by status". Each slice is named with its count and share in text beside the ring; choices with no records are left out.
- **Saved lists:** up to six, each with today's count, opening that list on its page.
- **Recently opened:** the last lists the person opened.
Every figure comes from the server (`ListRecords` with a total). Chart colours are the chart tokens only. A tile with nothing to say says so in one line. Planned: money tiles and trends over time, which need server-side totals and dates (the reports work, C6).

### Labels group the sidebar (2026-12-01, labels only 2026-12-02)
A **label** is a short name ("Chickens", "Cows", "Front desk") the person who creates a Record Type may give it, at creation or later in its editor. **Labels are the only grouping in the View sidebar and the phone navigation.** Each label holds its Record Types and, under them, the saved lists of those types; child lines sit under their owner's label unless they carry their own. Whatever has no label sits under "Records" ("Other" once labels exist). There are no separate "Saved lists", "Related records" or "Settings" sections. Labels are free text, at most 40 characters, picked from the ones already in use or typed new, and sorted by name. A label changes only the navigation: it is stored with the definition, never touches the table, and costs a revision like a description change. The Circle Space sample ships Events, Guests, Catering, Vendors and rentals, and Billing and stock.

### Record Type icons (2026-12-02)
A Record Type's icon and quiet tint come from its words (key and label, plurals included), first match wins, in `web/src/pages/recordTypeVisuals.ts`; one that matches nothing takes the icon of its kind. Lines under a document ("Sales invoice line") always read as lines (an ordered list, violet) so they never look like the document itself.
| Domain | Tint | Icons |
| --- | --- | --- |
| Money | green | invoice (receipt with text), payment (banknote), order (cart), bill and expense (receipt), tax (percent), price (tag), budget (wallet), account (bank) |
| People | blue | guest, attendee, member, student, contact (people), employee and staff (person), client and customer (building), supplier (shop), vendor (handshake) |
| Food | amber | caterer and recipe (chef hat), dish, menu and meal (cutlery), dietary and ingredient (wheat) |
| Stock | teal | goods receipt (package ticked), stock, inventory and warehouse (boxes), product and item (package), rental (armchair) |
| Events | violet | event (calendar), booking and schedule (calendar clock), venue, location, branch and room (pin), parking (car), seating (armchair), invitation (mail), RSVP (mail ticked) |
Fallback by kind: master a card, document a page, child a stack, setting a dial. An explicit icon chosen by the person who builds the Record Type is planned.
### Detail sheets live in the context column (2026-12-01)
On desktop (1280 px and up) every detail sheet (access users, jobs, rules, files, ledger masters, books entries, field settings, the settlement form) opens as a card in the right context column instead of a drawer over the page, so the list stays in view. A wide sheet asks the column for 34 rem instead of 24. From 640 to 1279 px it is still the right sheet with a dim overlay, and on phones it is still the bottom drawer, unchanged. One component, `DetailSheet`, picks the home.

### Forms pick the company (2026-12-01)
A form that names a company never asks you to type it: it starts on the Workspace's company, shown by name, and offers a list when there are several. People who work with the books or stock can read the company list; others type it. The Stock check and settlement forms do this.

### The phone navigation follows the sidebar (2026-12-01)
Home, then each label as one destination (a label with one list goes straight there; one with several opens a drawer of its lists, with counts), then Records or Other, Work queue and Count. With more than four destinations the bar swipes sideways and the next one peeks in at the edge; there is no More button. Build pages swipe the same way.

### Light surfaces, vivid colour, charts, the sidebar edge (2026-12-02)
**Light surfaces.** Superseded 2026-12-03 by the low-glare palette in the Palette section: canvas and sidebar `--bg-canvas`, cards `--surface-primary`, selected `--surface-active`, hover `--surface-hover`. The context column has no shadow in light.

**Vivid colour, true values.** Icon tints, status colours, accent presets and charts use Tailwind's true hues instead of muted ones (light surfaces and neutral text now follow the low-glare palette). Tints and charts are the 500 steps in light and the 400 steps in dark (blue, emerald or teal, amber, violet, rose). Status: success green-600, warning amber-500, info blue-500. Accent presets: blue-600, sky-700, green-700, amber-700, orange-700 and red-600 (the darker steps keep white text above 4.5:1); in dark the 400 steps. The default chart palette is **Vivid** (blue, emerald, amber, violet, rose); Match accent, Neutral, Earth, Ocean, Forest and Custom stay available in Settings, Appearance.

**Who sets the appearance.** The Instance Owner holds `settings:appearance` and `settings:workspace`, so the person who owns the Workspace can set its accent, charts, name and logo without being a builder. System Roles are refreshed to their definition at start-up.

**Charts that choose themselves.** Home and the context column show a chart only when it has something to say.
- *Line charts* (a smooth curve, a soft area, round axis ticks, a crosshair and a readout on hover): Home looks at the Record Types with date fields, prefers money (a total over time) and then the biggest lists, asks the server for daily points over the last year (`AggregateRecords`), and chooses the grain that fits: days up to a month, weeks up to five months, months beyond. Gaps become zero. A chart needs three points and some movement or it is not drawn. Beside it, the latest figure and how it compares with the period before ("Up 12% on the week before").
- *Donuts* show how one choice field splits a list; legends name every slice with its count and share.
- *Bars* rank lists by size.
- *In the context column*, a record with lines under it (an invoice and its lines) gets a chart of them: a line over time when the lines carry three or more dates, otherwise bars of the biggest lines, with the total beside the title.
Chart colours are the chart tokens only; every figure is also written as text.

**The sidebar edge.** The sidebar has no Collapse button at its foot. A panel button at the left of the top bar (and Ctrl or Cmd+B) collapses and expands it. The seam between the sidebar and the canvas is a handle: hovering shows a grip and a label ("Collapse sidebar, drag or click"); one click toggles; dragging toward the sidebar collapses it and dragging away opens it.

### The shell, Labels and sign-in (2026-12-03)
**Mode switch.** Build and View sit in the sidebar directly under the Workspace name, above search, small and with the same rounding as the search field. Only holders of `build` see them. The sidebar's logo block has no border or background.
**Administer lives in the user menu.** Access, Settings and Setup moved from the sidebar to the menu under the signed-in person at the top right of the header. The theme toggle exists only there; the top bar no longer carries one. The menu footer reads "Powered by" followed by the Athena mark scaled to the line, then "Athena".
**Labels.** Labels are the sidebar's only grouping. Build has a Labels page (and sidebar entry) to see, create, rename and manage them. A label exists only through the Record Types that carry it, so standalone empty labels are not supported. Under each label the sidebar adds sub-captions (Reports, Invoices, Records and so on) that split its items by what they are, in 12 px text.
**Numbers in the context column.** A number field shows with a `#` and thin grouping (`10 000`). A money field shows its currency glyph or code (`$`, `KSh`, `USD`, the one specified) with the same grouping, so figures stay readable.
**Type-ahead everywhere.** Every table search and filter suggests values as you type, in a drop-down of the ones that start with the characters typed (labels, choices, linked records). Nobody has to type a full value. Record Types and other tables have a Label column and filter.
**Sign-in and the other auth pages.** No box and no background colour: the page itself is the form. The hairline figure is on the left and the form on the right. Pressing Enter in the user name or password field signs in. There is no ASCII logo.
### Hover card and record hub (2026-12-03)
A linked value opens a small card on hover or focus: up to five facts, a footer such as "3 lines, last on 25 Nov 2026" and a chart only when the data has a shape. One card at a time; touch gets an info button. Opening a Record of the scope type shows a hub: a summary strip, related lists and a secondary sidebar that repeats the primary one's labels, sub-groups, counts and icons for that Record's types. The primary sidebar collapses to the rail and drops those types. Both read attributes and never type names. See ADR-0038 and ADR-0039 (Proposed).
