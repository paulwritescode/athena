# Sidebar icons are monochrome; colour stays elsewhere

User words: the sidebar icons should not have colour. On the other places (context menus, the context column, cards and so on) the colours can stay.

Screenshot facts (light): sidebar rows (Home, Payment, Supplier, Goods receipt, Client, Purchase invoice, Sales invoice and so on) each have a different tint (blue, green, teal, purple) from recordTypeVisuals.

Required:
- In the sidebar (primary sidebar, hub secondary sidebar, rail, recent list, and the phone bottom nav and its group drawer) icons use `currentColor` through semantic tokens only: `--sidebar-foreground` at rest (muted), full foreground on hover and for the active row. No per-type tint.
- Keep the per-type tint everywhere else: context column and context card headers, hover card header, table link cells, Home tiles, Labels page, Reports and activity. Keep one source (`recordTypeVisuals.ts`) and give it a `tinted` versus `plain` rendering option instead of two icon maps.
- Active row keeps its fill and weight so the current page is still obvious without colour. Dark theme contrast at least 3:1 for icons.
- Update docs (athena-design.md steering, design system, desk philosophy) where they say the sidebar uses vivid tints, and tests that assert tint classes in sidebar components.
