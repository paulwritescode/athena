# ADR-0036: View scope
- **Status:** Proposed
- **Date:** 2026-12-03
- **Decision owner:** not assigned (awaiting project owner review)
- **Related decisions:** ADR-0014 and ADR-0017 (Grants and row Scope), ADR-0035 (search)
- **Implementation notes (status only):** migration 26 `workspace_options`, `internal/server/view_scope.go`, `WorkspaceService.GetViewScope` and `SetViewScope`, `view_scope_record_id` on six requests, `scope_reach` on `RecordType`, `athena workspace scope show|set`, the sidebar switcher and the Settings Scope section are in. The decision stays Proposed until the sponsor accepts it.
- **Amended by ADR-0040 (Proposed):** the choice is made in a header chip, not a sidebar switcher; types with no path are no longer captioned "Shared" in the sidebar (counts are muted and a page chip says so).
## Context
A Workspace often serves a few parties (for example two clients) and almost every Record belongs to one of them through Link fields. People want to work inside one party by default and see the combined view when they choose. This must not become a second permission system, and the platform must not know any industry name.
## Options considered
1. **A view filter over Link paths, applied by the server (chosen).** The Workspace names one Record Type as its scope type. A request may carry one Record of that type. The server limits each Record Type that reaches the scope type through Link fields (or a child's parent) within 3 links to the Records that reach the chosen Record.
2. **Filtering in the browser.** Rejected: the browser holds one page, so paging, totals, aggregates, saved lists and search would disagree.
3. **Per-party Grants.** Rejected for this batch: it changes who may open what, which needs its own access decision. The view scope only narrows what is shown.
## Decision (proposed)
- Migration 26 creates `athena_workspace_options` (name, JSON value, revision, updater). The first option is `view_scope_type`. Nothing is seeded.
- `SetViewScope` needs `settings:workspace`; `GetViewScope` needs a session. The type must exist and not be a kernel kind. An empty key clears it.
- `view_scope_record_id` on `ListRecords`, `AggregateRecords`, `LookupRecords`, `ListRecordTypes` (record counts), `RunList` and `Search` is ANDed into the same predicate as the row Scope of the caller's Grants; it never widens them. A Record that is not live and of the scope type is refused.
- Paths follow `Link` fields and a child's `parent_id`, at most 3 hops, at most 4 paths per Record Type, OR-ed, never through the scope type or a type twice. The scope type itself is unfiltered (`self`). A type with no path is unfiltered and reported `shared`; `ListRecordTypes` returns `scope_reach` as `self`, `scoped` or `shared` so the Desk can mark shared types. A type whose only route is longer than 3 links is therefore shared.
- `LookupRecords` with `ids` ignores the scope so labels already on screen always resolve; the picker (a query) is limited.
- The last pick is a per-user browser preference (`athena-scope:<origin>:<username>` in localStorage), because the server checks every request anyway.
- Code says "view scope" because Grants already have a row "Scope"; the Desk says "Scope".
## Consequences
- Lists, totals, counts, aggregates, pickers, saved lists and search agree on one predicate.
- Deep or unlinked types show everything in every scope until a Link is added; they are marked Shared.
- The scope is not a security boundary. Anyone with a Grant can switch to All.
## Revisit when
The sponsor wants per-party access (a Grant concern), more than 3 hops, or more than one scope type.
