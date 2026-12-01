# Realtime awareness and tidy activity text

User words: when I update a record, the UI must show the change in real time. I should not have to refresh manually. We need realtime awareness.

Screenshot facts (Guest, light, context column open on record 1 "Kiprop Muriithi"): activity shows "paulkinyatti changed Type from regular to crew" and "changed Notes from Welcome all to Welcome allWelcome allWelcome all..." repeated for about 25 lines, running down the whole column and past the bottom. The table row's Type and the quick-count pills (Regular 44, VIP 3, Crew 3, All 50) are the places that must show the new value without a reload.

## A. Realtime
- First find what exists: how the Desk caches and syncs (the sync engine, lookup.ts, record and list caches, epoch re-keying), the events and outbox (ADR-0028, `internal/events`), and whether any push channel (SSE, WebSocket, long poll) exists in `internal/server`. Record findings in the plan.
- Own edits: after a save, update the open record, the table row, the context column, hover and hub summaries, quick-count pills, totals, Home tiles and charts at once from the save response (optimistic update, then reconcile with the server revision), without a page or list reload. Conflicts (revision mismatch) keep the existing conflict toast.
- Other users' edits and background changes (rules, posting, jobs, imports): add a server push channel over the same origin that carries small change notices only (record type key, record id, new revision, change kind, and the scope record ids it reaches), never Record values. Prefer Server-Sent Events over the ConnectRPC server stream if the existing stack supports one cleanly; decide by reading code and ConnectRPC streaming support, record the decision. It must reconnect with backoff and resume from the last event id, fall back to polling at a slow interval when blocked, and pause when the tab is hidden then catch up on return.
- The notice is produced from the existing event envelope after commit (outbox), so every write path (RecordService, posting, jobs, imports, actions) is covered by one source. Fan out per Workspace to signed-in sessions, filtering by what the session may read (same Grant and row-scope checks as ListRecords; a notice for a record the user cannot see is not sent or is sent without detail).
- Client behaviour: on a notice, invalidate and refetch only affected cache entries (that record, visible list pages for that type, counts, aggregates, hover summaries), debounced and deduplicated. Never refetch unchanged data. A visible row whose values changed flashes a subtle 120 ms highlight (opacity or background tint only, not under reduced motion). Rows added or removed by others appear and disappear with a small "N new" or in-place update that does not shift what the user is reading (no jumping while scrolling or editing). Do not overwrite a field the user is currently editing in a form; show a "changed by someone else" notice with Reload and Keep mine.
- Sign-out, permission change and Workspace switch close the channel. Respect one Workspace per user.
- Telemetry: no Record values in spans or logs. Channel health in `athena doctor`.
- Docs and ADR (Proposed): realtime change notices; amend ADR-0028 if needed. State plainly that it is local and loopback-only until hosted use is accepted.

## B. Activity text must not overflow
- The activity line summarising a text change must never print a whole long value. Show the field name and a clipped before and after (about 40 characters each with an ellipsis, collapsing whitespace), or "edited Notes" when either value is long. Full diff on click or in the See all view, wrapped and scrollable, capped in height.
- Merge repeated identical or adjacent edits by the same user within a minute into one line.
- The activity list in the context column is capped (last 5, See all for the rest), never taller than the column.
- Find where the "Welcome allWelcome all..." value comes from (a field concatenating its own value on edit, or the diff builder repeating text) and fix the cause if it is a bug in saving or in the diff, with a test.

## Verify
vue-tsc -b, vitest (cache invalidation, no refetch of unchanged data, edit-in-progress protection), Go tests for the channel (auth filter, resume, no values), browser harness with two sessions: edit in one and see the row, pills, context column and Home update in the other within a second, in both themes; inspect screenshots.
