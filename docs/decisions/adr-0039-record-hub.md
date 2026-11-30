# ADR-0039: Record hub with a secondary sidebar

- **Status:** Proposed
- **Date:** 2026-12-03
- **Decision owner:** not assigned (awaiting project owner review)
- **Related decisions:** ADR-0036 (view scope), ADR-0037 (rollups and actions), ADR-0038 (hover card)
- **Implementation notes (status only):** route `/view/<type>/<id>[/<related-type>]`, `web/src/components/hub/hubModel.ts`, `HubSidebar.vue`, `web/src/pages/RecordHubPage.vue`, `HubOverview.vue`, `useHubShell.ts`, `useViewScope.enterHub` and `leaveHub`, Settings → Scope. No new RPC. The decision stays Proposed until the sponsor accepts it. Nothing here is called production-ready.

- **Amended by ADR-0040 (Proposed):** the primary rail no longer lists a switcher; the header chip stays in a hub with a lock cue, and choosing another Record opens its hub.
## Context
Each Record Type is its own table, but a person thinks of one customer (or client, or patient) and everything about them: what they ordered, what they owe, what they paid. They should see that in one place without switching pages, and an invoice or payment made there must show in its own list too.

## Options considered
1. **The scope Record's page becomes a hub (chosen).** It reuses the view scope, so every count, list and total already agrees with it.
2. **A `GetRecordHub` RPC.** Rejected: it would repeat the scope predicate and Grants that `ListRecordTypes`, `AggregateRecords` and `ListRecords` already apply.
3. **Tabs only.** Kept for Records of types that are not the scope type.

## Decision (proposed)
- Opening a Record of the view scope type shows its hub: header, summary strip, an Overview, the related list, and a **secondary sidebar** that replicates the primary one for the types the Record reaches (`scope_reach = scoped`): same labels, sub-groups, counts and icons. Opening the hub applies the Record as the view scope without storing the pick; leaving restores the earlier pick.
- The strip shows the total (the rollup's cap field), the paid amount (the rollup field), what is left and, when one page holds every row, how many are late. Every figure takes a field label: what is left takes the label of the stored formula field that reads both the total and the paid field (else "<total> less <paid>"), and the late count takes the label of the live status field's `overdue` choice (else the live days field's label).
- The Overview shows the total by month through `ChartFor`, the unpaid rows nearest to or past their due date, and recent activity: the newest writes to the plan type and the type its rollup counts, with a "Just now" line for each change made in this hub. A type with no live days field shows no due list.
- Saved lists of the types the hub reaches sit under their type in the hub sidebar (as in the primary one) and open inside the hub; the primary sidebar drops them while the hub is open.
- `/view/<scope type>/<id>/<related>` shows the related list only for a type with `scope_reach = scoped`. Any other type named there falls back to the Record itself.
- While in a hub the primary sidebar collapses to the rail and lists only Home, shared types and Build entries (the header chip changes Record, ADR-0040), so no type shows in both. On a phone the bottom navigation gets a scrolling row of the hub's types; on a tablet the hub sidebar is an overlay.
- A Record of a type other types link to, but that is not the scope type, shows its linked types as one-hop tabs.
- New related Records start linked to the hub Record. When a type has several Link fields to the hub's type, a chooser names them and the choice is remembered per person and type in `athena-hub-link:<origin>:<user>:<type>`. A type that reaches the Record only through another reached type (a Link to a type that links to it) can be created in the hub with nothing pre-filled; its pickers already list only what belongs to the Record, because the view scope limits them. A child line is added from its parent, and New says so. After a create or a Record action the strip reloads and a sentence states the effect, built from field labels.
- The scope type is chosen in Settings → Scope from types others link to. With none set, every hub uses tabs.
- Nothing names a type: links, rollups, kinds, labels and actions decide everything.

## Consequences
- No migration and no new procedure.
- Known gaps: related rows open in a local form that is not bookmarkable; recent activity reads the newest rows of two types, not a full audit feed; the "Just now" lines last for the page visit only.
- `genericNames.test.ts` guards the hub files and a workshop fixture (Go and web) passes the same tests as the event shapes.
