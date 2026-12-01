# Tables stay tables on phones

User words: in mobile view, items that are in table view must be minified enough to still appear as a table, not the card view in the screenshot. They must show their details correctly and accurately. It needs to be a table for sure.

Screenshot facts (Payment list, 375 px, dark): rows render as stacked cards. Each card shows #, then Status, Direction and Method as label-over-value pairs, then "On hand" and "Available" with no values (empty or cut). Only 3 or 4 fields show per row and the values for the last two fields are missing. Each row takes about 260 px, so 5 rows fill the screen.

## Required
- Reverses the design rule "tables become stacked rows" below 640 px. Update athena-design.md, the design system doc and AGENTS.md to say: lists stay tables on phones.
- Below 640 px the DataTable keeps real table semantics and a single header row. Compact density: row height about 40 to 44 px (touch target stays 44 px for the row tap area), 12 px type, tighter cell padding (8 px), short header labels, truncation with ellipsis.
- Columns by priority: the first human column (name or title) stays pinned and always visible, then status, then the key amount or date, then the rest. Columns that do not fit scroll horizontally inside the table with the first column pinned (sticky) and a fade edge hint. The user can still reorder or hide columns with Columns.
- No empty cells that were filled on desktop: find why "On hand" and "Available" show no values on mobile (labels without values in the card layout) and make the table show them accurately. Add a test that every desktop column value renders on the phone layout.
- Selection checkbox column hidden below 640 unless select mode is on (Settle). Expand arrow for child rows stays.
- Tap a row opens the detail as a drawer (context column does not fit). Row tap must not scroll the table sideways.
- Quick-count pills, Filters, Settle and search stay above the table in one wrapped toolbar, compact.
- Total row and pager stay, compact.
- Any other place that switches to card or stacked layout under 640 px (search for the stacked-rows code and CSS) follows the same rule.

## Verify
vue-tsc -b, vitest, browser harness at 375 and 390 and 768 in light and dark, on Payment, Sales invoice, Guest and a list with many columns; inspect screenshots. Check no page-level horizontal scroll.
