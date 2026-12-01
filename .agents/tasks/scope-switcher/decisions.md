# Sponsor decisions (2026-12-03, "go with your suggestions")
All recommended answers in report.md section 10 are accepted:
1. Header chip left of the bell is the home of the scope control; phone gets a 40 px "Viewing" strip under the header with a bottom sheet.
2. Never the word "Scope" in View mode; use the scope Record Type's own label (Build mode may say Scope).
3. Closed text is `{Label}: All` (no plural form needed).
4. Can change the scope while in a hub: choosing another record opens its hub, choosing All goes to the scope type's list; chip shows a lock cue.
5. Drop the per-row "Shared" caption in the sidebar; mute shared counts and explain on the page ("Not narrowed by {label}: showing all N").
6. Shortcut Ctrl/Cmd+Shift+K. Recent size 3 per user.
Implement report.md section 9 after the record hub branch has merged to main (step 8 amends ADR-0039). Combine with .agents/tasks/context-chart-fix/brief.md in one workflow.
