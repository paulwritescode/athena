# Record hover card (quick look at a linked record)

User words: on the right context column we show details like Supplier. Use the shadcn-vue hover card (https://www.shadcn-vue.com/docs/components/hover-card). Hovering a linked record shows quick summary information about it (supplier or any other record shown there). More detail lives elsewhere, so the card has an "Open" button, placed at the top so it is uniform. Use the sync engine properly so hover does not take long to show details. If possible and useful (not always) show a simple line or donut chart in the card. Quick summary only. Reuse everywhere a record that lives elsewhere is quoted, so the user need not navigate away.

Screenshot facts (Payment, dark): the context column lists Supplier "Nairobi Fresh Produce Ltd" and Purchase invoice "PINV-2026-00001" as link rows with a small icon. Today they are plain text.

## Component
- One shared component, `RecordHoverCard`, wraps any linked-record reference (record type key plus record id plus display text). Add the shadcn-vue hover-card with the CLI (pnpm dlx shadcn-vue add hover-card, CI=true, see memory athena-shadcn-add-pnpm-store if the store mismatches).
- Use it in: context column link rows, table cells of Link fields, record form link fields (read view), activity lines that name a record, Home facts, and anywhere else a link value is rendered. Find these places by searching for where link values render; use one renderer, not copies.
- Touch devices have no hover: long-press or tap on the small info icon opens the same card in a popover. Keyboard: card opens on focus of the link and closes on Escape. Open delay 300 ms, close delay 150 ms, 120 to 180 ms fade, reduced motion honoured. Cards must not stack: one open at a time. Cards inside cards do not nest (no link rows inside the card open further cards).

## Card layout (uniform for every record type)
1. Header row: record type icon with its tint, record type name in small muted text, the primary name (human-first field), status badge if the type has a status, and the **Open** button at the top right, same place on every card (Open navigates to the record, with the same behaviour as the context column Open).
2. Up to 5 key facts as label and value pairs. Pick by the same human-first logic as the table columns and the context column (name, status, main amount with currency glyph and NBSP grouping, main date, contact). Never ids, never empty fields.
3. Optional mini chart, only when it adds meaning, picked by the existing chart picker (ChartFor): donut for parts of a whole (for example a supplier's purchases by status), line or area for a real time series with 3 or more points (for example payments over time). Hidden when there is no meaningful data, and no placeholder. Colours from the Appearance chart tokens.
4. Footer line in muted small text: for example "3 purchase invoices, last on 2026-11-10" when derivable from child or back-linked records.
- Width about 320 px, max height with no scroll, G2/G3 corners, hairline border, shadow allowed (floating layer), neutral surface.
- States: loading (skeleton shaped like the card, no layout jump), error ("Could not load. Open instead."), no access (name only plus a note, Open disabled with reason), deleted or missing record.

## Speed (the sync engine)
- First find how the Desk already caches and syncs records and lists (the sync engine, composables such as useSavedLists, useCompanies, row caches and the context column's cached rows). Reuse that store; do not add a parallel cache.
- Serve the card from cache instantly when the record is already known (the linked record's primary name is often already in the list payload or the link-field lookup).
- Prefetch on pointer enter or on focus (before the 300 ms open delay ends), and prefetch the visible link rows of the open context column when idle, limited to a small number.
- Deduplicate in-flight requests per record, keep results with a short TTL, invalidate on writes through the existing sync path, and abort fetches when the pointer leaves.
- Child summaries and charts come from one `AggregateRecords` or a single combined call per card, not many requests. If a new RPC is needed (for example a `GetRecordSummary` returning the key facts and the aggregates in one round trip), add it behind `procedurePolicies` with the same Grant checks as reading the record, and run `make generate`. Never return fields the user cannot read. No Record values in spans.
- Target: card content visible in under 100 ms from cache and under 300 ms uncached on the local server. Add a test that a second hover on the same record issues no request.

## Verify
vue-tsc -b, vitest (open and close timing, one card at a time, cache hit, no-access state, touch fallback), Go tests if an RPC is added, browser harness hovering Supplier and Purchase invoice in the context column in light and dark at 1280 and 375 (touch). Inspect screenshots. Update docs/design (context column doc and design system) and the decision log.
