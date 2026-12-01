# Tables have no inner vertical scrollbar

User words: I do not want my table to have a scrollbar (scrolling up and down). For the table, show those exact details there; I do not need to scroll up and down.

Default reading (confirm with the sponsor if it matters): the data table and any nested table (expanded child rows, hub related tables, the context column child list, report tables) must not create their own vertical scroll area. The table grows to its rows and the page is the only vertical scroller. The pager (rows per page) bounds the height. Horizontal scroll for wide tables stays, with the first column pinned, because columns cannot all fit on a phone.

Required:
- Remove fixed heights and `overflow-y: auto|scroll` and `max-height` on table wrappers, expanded child-row panels (the expanded Goods receipt line table with its own scrollbar), the context column lists and the hub related tables; find them by searching web/src for overflow-y, max-h and h-[ in table components.
- Sticky table header may stay sticky against the page scroll (position sticky under the header), not inside an inner scroller.
- Expanded child rows show all their lines inline up to the child page size (default 10 with a "Show all" link that opens the child table), never in a scrolling box.
- Context column: its own content may scroll as one column when taller than the screen (single scroller for the column), but lists inside it do not scroll separately; long lists cap at 5 to 8 rows with "See all".
- Dense row heights stay compact so more rows fit without scrolling; the default page size stays 25.
- Test: no table component renders an element with vertical overflow scroll; browser harness at 375/768/1280/1440 confirms one vertical scrollbar per page.
