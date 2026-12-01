# Record hub: one place for everything about a client (or any scope record)

User intent (their words, condensed): the ERP must be intelligent and consolidate information that belongs together, not just list tables. From a client, goods or any place that mentions money I should be able to create an invoice or payment right there, and the record then also appears in the invoicing table. On that same page I should see the effect: "you had 10 000, you paid 5 000, now 5 000 remaining". I see my client, their quotations, what they owe, payment details and payment history, each its own table, all from one central place without switching places. Opening a client (for example /view/client/<id>) shows the client's details at the top and all the related things (invoicing, receipts, reports, everything). A second sidebar on the left, a replica of the primary sidebar with labels and sub-labels, shows only that client's records. When it opens the primary sidebar auto-collapses. Must be general: works for any project type, event management is only the example.

Prerequisite: merged work ADR-0036 (view scope, `view_scope_record_id`, link paths up to 3 hops, shared types), ADR-0037 (rollups, record actions, Receive payment), chart picker. Gravitus now has the scope set to `client`. Reuse them. Do not hard-code Client, Invoice or Payment in platform code.

## 1. Record hub page (the route /view/<type>/<id>)
- Header: the record's identity (name, status, key facts, logo or icon), the one primary action, and a compact summary strip of money facts when the type has rollups or amounts reaching it (for example Billed, Paid, Remaining, Overdue). Money facts come from rollups and AggregateRecords over the scope paths, never typed.
- Body: the selected related type shown as a real table filtered to this record (the existing DataTable and filters, scoped with `view_scope_record_id`). A hub landing view (Overview) shows the summary strip, a chart picked by ChartFor (for example billed vs paid over time, or parts of a whole), upcoming and overdue items, and recent activity for the scope record.
- Related tables are discovered from Link paths (types reaching the scope record within 3 hops), grouped by label and sub-group exactly as the primary sidebar groups them. Shared types (no path) are not listed.
- URL: /view/<type>/<id>/<related-type-key> for the open related table, so the page can be bookmarked and the back button works.

## 2. Secondary sidebar (hub sidebar)
- A replica of the primary sidebar structure (labels, sub-captions Records / Documents / Lines / Reports, counts, icons) showing only record types that reach this scope record, with counts for this record only.
- Opens on the left next to the primary sidebar when the hub is open. The primary sidebar auto-collapses to the icon rail. It restores to its prior state when the user leaves the hub.
- No duplicates across the two sidebars. Primary sidebar while in a hub shows only: Home, a switcher to other scope records (record B and "All records" combined), and the types that do not reach the scope record (shared types) and Build entries. Anything shown in the hub sidebar is not repeated in the primary.
- Outside the hub: the primary sidebar shows everything as today, honouring the global scope switcher.
- Phone: the hub sidebar becomes a horizontal scrolling group row or a drawer; one level at a time. Tablet: icon rail plus hub sidebar overlay.
- Same focus, keyboard and reduced-motion behaviour as the primary sidebar. Edge handle collapses the hub sidebar.

## 3. Create from where you are (contextual creation)
- Any related table in a hub, and any money fact, offers the type's New action with the scope link and the parent link pre-filled (an invoice from a client or from goods; a payment from an invoice via the Receive payment record action).
- A created record appears at once in the hub table and in its own full table (same record, one source). Use the existing sync and cache invalidation; no duplicate rows.
- Generic rule: a Record Type that links to the scope record (directly or by path) can be created in-context with the links pre-filled. Types not reaching it are not offered.
- Platform needs "creatable-from" derived from Link fields, not a per-type setting. If ambiguity (several link fields to the scope), ask which one (small chooser) and remember the choice.

## 4. Effect shown after the action ("you had 10 000, paid 5 000, 5 000 remaining")
- After a record action or create that changes a rollup, show a toast and update the summary strip with the new values and the delta (previous value then new value, using the NBSP grouped money format and currency glyph). The context column and hub strip refresh from the same sync path. Sentence form in the toast: "Paid 5 000. 5 000 remaining." built from rollup labels, not hard-coded words; in sample pack data these come from the rollup field labels.
- Keep a short "what changed" line in the activity feed.

## 5. Other entry points
- Hover card (see .agents/tasks/record-hover-card/brief.md) has an "Open hub" form of its Open button when the type is a scope type.
- The context column of a record shows "Open <type>" as before, and for scope types opens the hub.
- Settings gets a toggle to choose the scope Record Type (today CLI only), listing Record Types that other types link to. Clearing it removes the switcher and hubs go back to plain record pages.
- Hubs apply to every Record Type that other types link to, not only the scope type, but the sidebar replica opens only for the active scope type in this batch; other types show the related tables as tabs inside the record page. Record this as decided in the plan.

## Open points for the planner to resolve by reading code (do not guess)
- Where the route /view/<type>/<id> is handled today and how the context column Open works.
- How much of AggregateRecords and rollups already gives Billed/Paid/Remaining without new RPCs.
- Whether a `GetRecordHub` RPC (related types, counts, summary in one call) is justified or the Desk composes existing calls.
- Interaction with the global scope switcher: if the user is in the hub of client A, the global scope equals A; leaving the hub restores the previous global scope (decide and document).

## Verify
vue-tsc -b, vitest, Go tests for any RPC, browser harness on the Gravitus-like sample Workspace: open a client, see hub, the secondary sidebar, primary collapsed with no duplicates, create an invoice from the hub, see it in Sales invoice, receive a payment and see "paid 5 000, 5 000 remaining", back to the general view. 375, 768, 1280, 1440, light and dark; inspect screenshots. Update docs (desk philosophy, context column, design system), decision log (Proposed ADR for the record hub).
