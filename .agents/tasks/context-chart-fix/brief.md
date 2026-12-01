# Context column chart fix (follow-up to ChartFor and the child summary)

User words: we said no progress bars. A single donut chart or a line graph is better. Make sure all the information is visible and nothing is clipped (in the screenshot the amount is not fully shown). If using a donut, use varying colours to show the differences.

Screenshot facts (Goods receipt, dark, context column about 24rem): the child summary titled "Goods receipt line by quantity times unit cost", total "KSh 26 390", still renders horizontal bars. Rows: Chicken, Beef, Basmati rice, Potatoes, Wheat flour, Cooking oil, Tomatoes, Other. The values are clipped on the right: "KSh 10 40", "KSh 7 020", "KSh 2 520", "KSh 2 000", "KSh 1 300", "KSh 1 280". The bars are one colour.

## Required
- Replace the bar rows with a donut (parts of a whole) with the total and currency glyph in the centre, and a legend below. The legend lists name, full amount and share % per row, up to 6 rows plus "Other". Nothing clipped or ellipsized in amounts; names may truncate with a title, amounts never. Legend rows wrap to two lines rather than cut the amount (name on the first line when the column is narrow).
- Slices use distinct colours from --chart-1..5 then a muted tone for Other. Make adjacent slices distinguishable in both themes (add a hairline gap between slices; the legend swatch matches the slice). Colours follow the Appearance chart palette (match, vivid, neutral and the rest); with `match` (single accent) the palette must still vary by lightness or hue steps so slices differ. Verify with palette "match" and "vivid" in both themes.
- Hover or focus on a legend row highlights its slice and vice versa; slices have accessible names and values; no colour-only meaning (legend text carries the numbers).
- Use ChartFor so line or area is chosen for real time series (3 or more points). Progress-bar style rows are removed from the context column summary everywhere; a progress bar remains only for a single paid-versus-total value if one is still wanted (the donut with two slices, paid and remaining, is preferred).
- Find why the amounts clip (fixed width on the value cell or overflow hidden in the old BarList) and fix the cause. Test at 24rem and at the minimum column width, and in the phone drawer.
- Apply the same chart to the record hover card and the hub summary where they show the same child summary, so the three agree.

## Verify
vue-tsc -b, vitest (legend never truncates amounts, slice count and Other grouping, palette distinctness), browser harness screenshots in both themes, inspected.
