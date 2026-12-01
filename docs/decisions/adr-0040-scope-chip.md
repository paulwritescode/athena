# ADR-0040: The scope control becomes a header chip
- **Status:** Proposed
- **Date:** 2026-12-04
- **Decision owner:** not assigned (awaiting project owner review)
- **Related decisions:** ADR-0036 (view scope, amended), ADR-0039 (record hub, amended)
- **Implementation notes (status only):** `web/src/components/shell/ScopeChip.vue`, `ScopeFilterChip.vue`, `scopeChipText.ts`, `useViewScope` (`recent`, `typeLabel`, `pickerOpen`), `--control-edge` in `web/src/theme.css`, `DeskTopBar.vue`, `useHubShell.ts` (`hubMove`). No new RPC and no migration. The decision stays Proposed until the sponsor accepts it. Nothing here is called production-ready.
## Context
The view scope switcher sat in the sidebar header, between the Build and View switch and Search. It looked like another menu row, was nearly invisible in dark mode, and shared a small space with the mode switch, search and the hub's collapsed rail. People could not tell that it changes what every list shows. On phones it was one more destination in the bottom bar. Standards that apply: a global filter that changes every page belongs where it is always visible and is not part of navigation (a persistent header control, as with a workspace or project picker); it needs a visible label and a state that reads without opening it; a non-text control edge needs 3:1 contrast with its background (WCAG 1.4.11); and it must work by keyboard.
## Options considered
1. **A labelled chip in the header, left of the bell (chosen).** Always visible, outside the navigation, reads as a state ("Event: All").
2. **Keep it in the sidebar with a stronger label.** Still competes with the mode switch and search, and disappears when the sidebar collapses or overlays.
3. **A control in each page header.** Repeats the control and hides the fact that the choice is global.
## Decision (proposed)
- From 640 px the header carries a pill left of the notification bell. Closed it reads `{Label}: All` or `{Label}: {chosen Record}`, with the scope type's own label. It has a 1 px outline in the new `--control-edge` token (3:1 against the header in both themes). It opens a popover with search (`Command`), All, the last three picks (kept per person and origin in `athena-scope-recent:<origin>:<user>`, explicit picks only) and the other Records. Below 640 px a 40 px "Viewing" strip sits under the header and opens a bottom sheet with the same choices.
- The sidebar switcher and the phone navigation's scope destination are removed. The sidebar's "Shared" caption is removed; a count of a type the chosen Record does not narrow is muted and its accessible name says it is not narrowed.
- Ctrl/Cmd+Shift+K opens the picker, and the palette has "Change {label}", "Show all {label}" and a command per recent pick. Ctrl/Cmd+K still opens the palette only.
- A page chip (`ScopeFilterChip`) on a Record list, Home and Reports shows while a Record is chosen: "Showing {Record} only", or "Not narrowed by {Record}: showing all N" on a list the Record does not reach. Pressing it opens the picker.
- **Amends ADR-0039:** while a hub is open the chip stays in the header with a lock cue (the page belongs to that Record). Choosing another Record opens its hub; All leaves for the scope type's list. The hub's primary rail lists Home, shared types and Build entries only.
- **Amends ADR-0036:** the server contract and the filter are unchanged; only where the choice is made, and how reach is shown, change. View mode never uses the word "Scope"; Build keeps it in Settings.
## Consequences
Everyone sees what they are viewing on every page, and the sidebar and bottom bar lose one row each. The header has one more control, which on narrow tablets (640 to 800 px) truncates the label to 16 rem. Existing stored picks keep working. Tests: `useViewScope.test.ts`, `DeskTopBar.test.ts`, `scopeChipText.test.ts`.
## Revisit when
Users still miss the chip in the browser harness or in sponsor review, or a Workspace needs more than one scope type.
