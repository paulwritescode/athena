# Next batch: client scope and invoice payments

Start only after workflow wf_7e49e9188796a9d0 (desk-labels-page) is merged. New worktree off main.
All open questions were answered "go with your suggestions".

## A. Scope (client) view
- A Workspace names one Record Type as its scope (sample: Client). Setting lives in Build/Settings. Nothing hard-coded to Client.
- Switcher at the top of the sidebar next to the workspace name: "All" plus each scope record. Default is the last one used, stored per user.
- With a scope record selected, lists, Home tiles and charts, reports, saved lists, counts and search show only records that reach that scope record. Follow link fields automatically, directly or through parents, up to 3 hops (Guest -> Event -> Client, Invoice line -> Invoice -> Client). The scope type's own list shows all.
- Types with no path to the scope stay visible in every scope and are marked shared.
- New records made under a selected scope pre-fill the scope link.
- View filter only. No per-client Grants in this batch.

## B. Invoice payments (sales invoice first, same mechanism for purchase invoice)
- Payments are records linked one-to-one to an invoice: amount, date, method (choice list: Cash, M-Pesa, Bank transfer, Cheque, editable), reference. The payment list is the trail.
- Derived, never typed: paid so far, remaining, days to due or days overdue, status (Unpaid, Part paid, Paid, Overdue). Recalculate when a payment is added or cancelled.
- Overdue = due date passed and remaining > 0. Status badge, an Overdue saved list and a Home tile.
- "Receive payment" action on the invoice (same place on every invoice and in the context column): form with amount (prefilled with remaining), method, date, reference. Saves the payment, updates the invoice, posts through existing posting rules. Overpayment refused.
- Cancel or refund a payment returns the invoice to part paid or unpaid (cancel mirrors posting as a reversal).
- Context column shows paid, remaining, due in N days, and the short payment list.
- Build a general mechanism: a Record Type "action" that opens a form and creates a linked record. Not sample-pack-only. Check first how the existing Payment Record Type and the Settle button relate to invoices.
- Athena stays generic: the sample pack carries invoice-specific types, the platform carries actions and derived fields.

## Verify
vue-tsc -b, vitest, Go tests for server/cmd/appearance/auth/posting, browser harness. Update docs and ADR status (Proposed) in the same change.

## C. Charts chosen by data shape (added later)
User words: line graphs must make sense; e.g. for a status or share breakdown a pie or donut is better. No generic graphs. Build an arsenal of chart types; the best one for the data is always chosen automatically.
- A chart picker (pure function with tests) takes the data shape and returns a chart type. Shapes: time series (line or area), parts of a whole with 2 to 6 categories (donut), many categories (ranked bar list, top N plus "other"), two measures over categories (grouped bar), progress against a target or total (progress bar or gauge, e.g. paid vs remaining on an invoice), single number with trend (sparkline), distribution of a numeric field (histogram), few values (just a number, no chart).
- Line charts only for real time series with enough points (3 or more). Never a line for categories or a single point.
- Home tiles, record context column and Reports all use the picker. Show nothing rather than a meaningless chart.
- Fix: context-column bar lists must label rows by the record name (item or line label), not the unit (the Goods receipt line screenshot shows "kg" and "l" as labels).
- Chart colours follow the Appearance setting only (see batch 1).

## D. Context column keeps its shell when the record changes (added later)
User words: with the right context column open, clicking another record must only change the details shown. Do not reopen or reload the whole column.
- Keep ContextColumn/ContextCard mounted while it is open; swap only the record content. No enter animation, no remount, no scroll jump on record change (key only the inner content if a fade is wanted, 120 ms opacity at most).
- Show the previous content until the new record loads, then replace it, with no empty or skeleton flash for cached rows.
- Stepper arrows, row click, and keyboard nav all behave the same. Test in vitest that the column element is not remounted, and in the browser harness.

## C2. Context column child summary must add up (added later, applies to section C)
User words: instead of these progress-style bars, a better donut or line graph that makes sense, something that adds up.
Screenshot facts (Goods receipt, dark): the child summary is titled "Goods receipt line by unit cost", total "KES 2,260", six bars labelled only "kg" and "l" (the unit), values 780, 520, 320, 210, 130, 90. Two defects: the labels are units not item names, and unit costs summed do not match the parent's Total value (26 390.00), so the figure means nothing.
- Replace the bar rows in the context column with a donut (parts of a whole) when the lines are shares of a total. Centre shows the total with its currency glyph. A short legend lists up to 5 lines (item name, value, share %), the rest grouped as "other".
- Pick the measure that adds up: prefer the line's own amount field (line total, or quantity times unit price or cost when both exist) over a unit price. The donut total must equal the parent's total field when the parent has one; if it cannot be made to match, show no chart rather than a wrong one.
- Label slices by the line's human name (item, product, description), never the unit or an id. Reuse the human-first column logic.
- Over time data (for example payments received by date) uses a line or area chart with a running total, only with 3 or more points.
- No progress bars as the default summary. A progress bar is allowed only for a single paid-versus-total value.
- Colours follow the Appearance chart tokens in both themes.
