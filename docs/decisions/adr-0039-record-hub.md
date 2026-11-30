# ADR-0039: Record hub with a secondary sidebar

- **Status:** Proposed
- **Date:** 2026-12-03
- **Decision owner:** not assigned (awaiting project owner review)
- **Related decisions:** ADR-0036 (view scope), ADR-0037 (rollups and actions), ADR-0038 (hover card)
- **Implementation notes (status only):** route `/view/<type>/<id>[/<related-type>]`, `web/src/components/hub/hubModel.ts`, `HubSidebar.vue`, `web/src/pages/RecordHubPage.vue`, `useViewScope.enterHub` and `leaveHub`, Settings → Scope. No new RPC. The decision stays Proposed until the sponsor accepts it. Nothing here is called production-ready.

## Context
Each Record Type is its own table, but a person thinks of one customer (or client, or patient) and everything about them: what they ordered, what they owe, what they paid. They should see that in one place without switching pages, and an invoice or payment made there must show in its own list too.

## Options considered
1. **The scope Record's page becomes a hub (chosen).** It reuses the view scope, so every count, list and total already agrees with it.
2. **A `GetRecordHub` RPC.** Rejected: it would repeat the scope predicate and Grants that `ListRecordTypes`, `AggregateRecords` and `ListRecords` already apply.
3. **Tabs only.** Kept for Records of types that are not the scope type.

## Decision (proposed)
- Opening a Record of the view scope type shows its hub: header, summary strip (total, paid, remaining, overdue from rollup attributes), the related list, and a **secondary sidebar** that replicates the primary one for the types the Record reaches (`scope_reach = scoped`): same labels, sub-groups, counts and icons. Opening the hub applies the Record as the view scope without storing the pick; leaving restores the earlier pick.
- While in a hub the primary sidebar collapses to the rail and lists only Home, the switcher (other Records and All), shared types and Build entries, so no type shows in both. On a phone the bottom navigation gets a scrolling row of the hub's types; on a tablet the hub sidebar is an overlay.
- A Record of a type other types link to, but that is not the scope type, shows its linked types as one-hop tabs.
- New related Records start linked to the hub Record. After a create or a Record action the strip reloads and a sentence states the effect, built from field labels.
- The scope type is chosen in Settings → Scope from types others link to. With none set, every hub uses tabs.
- Nothing names a type: links, rollups, kinds, labels and actions decide everything.

## Consequences
- No migration and no new procedure.
- Known gaps: no chooser for several link fields, no overview chart or activity feed, related rows open in a local form that is not bookmarkable, saved lists of hub types are hidden from both sidebars.
- `genericNames.test.ts` guards the hub files and a workshop fixture (Go and web) passes the same tests as the event shapes.
