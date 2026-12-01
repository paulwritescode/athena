# Sign-in and auth page layout

User words: arrange things correctly. The project name (Gravitus, with its logo) goes on the right column at the top. The hairline figure goes on the left. Plan it perfectly.

Screenshot facts (1024 px wide, light): left column holds the lock hairline, with the logo tile, "Gravitus" and "Sign in to continue." stacked under it. Right column holds only the form. The left block sits low and is not aligned with the form.

## Target layout (desktop, 1024 and up)
- Two equal columns, both vertically centred on the same axis, no card, no border, no background.
- Left column: the hairline figure only (registry key for sign-in, one per screen), centred in its column, sized so it does not dominate (about 200 to 240 px).
- Right column, top to bottom, left-aligned on one edge with the inputs:
  1. Workspace logo (small, about 40 px, no tile border or background) beside the Workspace name in the Satori h1.
  2. "Sign in to continue." in muted text.
  3. Username, Password, keep-me-signed-in, Sign in button (the one primary action), then the invite and reset link.
- Form width about 360 to 400 px. Gaps from the 4 px spacing tokens (name block to form 24 px, fields 16 px).
- Same layout for the First login / reset screen and any other auth page (set-up, offline and not-found keep their own figure placement but follow the same two-column rule on desktop).

## Tablet and phone
- 640 to 1023: same two columns, figure smaller (about 160 px).
- Below 640: one column. Order: logo and name, "Sign in to continue.", form. The hairline figure is hidden or sits small above the name. No horizontal scroll at 375.

## Details
- Fallback when the Workspace has no logo: Athena mark (black on light, white on dark).
- Tab title and favicon unchanged.
- Enter in either field signs in (already working, keep a test).
- Keep keep-me-signed-in as a checkbox with its words ("Keep me signed in on this device") and the hint text, tighter spacing.
- States: loading on the button, error as a toast plus a message under the form, disabled with reason.
- Both themes, 375, 768, 1280, 1440. Inspect the screenshots.

## Verify
vue-tsc -b, vitest, browser harness screenshots in light and dark, view them. Update docs/design (athena-design-system.md sign-in section) if it describes the layout.
