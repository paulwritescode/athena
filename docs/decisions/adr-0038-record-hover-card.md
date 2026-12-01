# ADR-0038: Record hover card

- **Status:** Proposed
- **Date:** 2026-12-03
- **Decision owner:** not assigned (awaiting project owner review)
- **Related decisions:** ADR-0036 (view scope), ADR-0037 (rollups and actions), ADR-0039 (record hub)
- **Implementation notes (status only):** `RecordService.GetRecordSummary` (`internal/server/record_summary.go`), `getRecordSummary` in `web/src/lookup.ts`, `web/src/components/records/RecordHoverCard.vue`, `RecordCardBody.vue` and `recordSummary.ts`. The decision stays Proposed until the sponsor accepts it. Nothing here is called production-ready.

## Context
A linked value (a name in a table cell or in the context column) hides what it points at. People should see the key facts of the linked Record, and how much is linked to it, without leaving the page. The platform names no industry, so the card must be worked out from field attributes.

## Options considered
1. **One `GetRecordSummary` call (chosen).** The record, plus per related type its count, last date, status split and a monthly series, in one round trip.
2. **`GetRecord` plus one `AggregateRecords` or `ListRecords` per related type.** Rejected: N+1 calls on every hover.
3. **A separate cache module.** Rejected: `web/src/lookup.ts` already holds labels and is dropped by `forgetLabels` on every write.

## Decision (proposed)
- `GetRecordSummary(record_type_key, id)` returns the Record with the same read Grant, row Scope and field redaction as `GetRecord`, and up to four related summaries: types with a Link field to this type (or child lines of it) that the caller may read. Unreadable types are skipped silently; counts use the row Scope predicate `ListRecords` uses. It ignores the view scope. Spans carry the type key only.
- The Desk keeps summaries in `lookup.ts` for 30 s with in-flight sharing and abort; `forgetLabels(type)` also drops that type's summaries.
- The card opens on hover or focus after 300 ms (close 150 ms), shows at most five facts chosen by attribute (status, first money, first date, first contact), a footer worded from the library's label, and a chart only when `chartPicker` finds one. One card at a time, no nested cards; touch shows an info button that opens the same content in a popover. Open leads to the Record, and to its hub for the view scope type.

## Consequences
- One new procedure (`procedurePolicies`: record read). No migration.
- The facts and footer read attributes only; `genericNames.test.ts` and the workshop fixture prove no type is named.
