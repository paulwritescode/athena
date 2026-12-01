# Home stat card facts on one line (add to the header chip and chart fix workflow)

User words: the info on these stat cards must be on the same line. We are only showing, no need to over explain. Say things like "30 yes, 10 with plus-ones" on one line, comma separated. If there are many facts, cycle (shuffle) between them. Do not grow the stat card height to fit this information.

Screenshot facts (Home, 4 tiles, light): each card shows icon and name, a big number, then up to two small lines ("50 sent" and "50 with plus-ones allowed", "30 yes" and "10 with plus-ones"), so tiles with two facts are taller than tiles with none or one ("Seat assignment" has none).

Required:
- Every stat card has the same fixed height, whether it shows 0, 1 or many facts. Reserve one line of small text for facts on every tile.
- Facts render as one line of short comma-separated phrases: "30 yes, 10 with plus-ones". Drop explanatory words: "50 sent" not "50 sent out", "10 plus-ones" style where clear. Keep the phrase builder in web/src/pages/homeData.ts, with tests, and shorten the labels there.
- If the phrases do not fit the width, show as many whole phrases as fit and rotate the rest: cross-fade to the next group every 4 seconds, 120 ms opacity only, paused on hover or focus, no rotation under reduced motion (show the first group, full list in the tooltip and as screen-reader text). Never truncate a number mid-phrase, never wrap to a second line.
- Tooltip or the card's accessible description lists all facts.
- Check 375, 768, 1280 and 1440 px in both themes; all four tiles are equal height in each.
