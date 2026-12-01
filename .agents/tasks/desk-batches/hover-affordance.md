# Hover affordance for record references (follow-up to the record hover card)

User words: where the hover card can open, the cursor must change to a pointer so people know they can hover. If it can be hovered on, it needs a colour or a look that says "I can hover on this".

Screenshot facts (light): the hover card (Supplier, Nairobi Fresh Produce Ltd, Open button, key facts, footer "8 ingredient, last on 29 Nov 2026") works, but the trigger in the context column row ("Nairobi Fresh Produce Ltd" with a small card icon) looks like plain text. The card also renders over the column's bar-list amounts, which clip ("KSh 1 56").

Required (RecordHoverCard trigger, one place, applies everywhere it is used):
- cursor: pointer on every trigger (context column rows, table link cells, activity names, hub and Home facts). Keep pointer on the whole row cell, not just the text.
- Visible cue at rest: the reference text uses the link treatment from the design system (semantic token, for example `--foreground` with a hairline dotted underline at 1 px offset 2 px, or `text-primary`-free neutral underline), plus hover state (underline solid, background tint `--accent`, 120 ms) and focus-visible ring. Do not use colour alone: the underline and the record-type icon carry the cue. Touch: the small info icon beside the reference (hover cards cannot hover on touch), at least 44 px tap area.
- The cue must be the same for every record reference so people learn it once; a reference to a record the user cannot open (no access) keeps cursor default and no underline, with the reason in its tooltip.
- Both themes, contrast 3:1 for the underline and ring. Reduced motion: no transition.
- Test: trigger has the pointer cursor class and the underline token; no-access trigger does not.
