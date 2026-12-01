# Two-column sign-in layout with Workspace name above the form

The sign-in page now has two equal columns on one vertical axis from 640 px up. The hairline figure sits alone on the left (240 px from 1024, 160 px below). The right column stacks the 40 px Workspace logo and name in the h1, "Sign in to continue.", then the form (max 400 px, left-aligned). Below 640 px the figure is hidden and the order is name, sentence, form. A failed sign-in also appears under the form, and the offline page and the design-system sign-in row follow the same rule.

Watch for: the two verification commits record vue-tsc clean, vitest 880 passed, and browser screenshots at 375/768/1280/1440 in both themes (possible: not re-run here, taken from the commit messages). The First login screen shares the layout but has no dedicated test (likely, low risk).

**Verdict**: APPROVED

## High-level view

The layout is a CSS grid change in `SignInPage.vue` and `style.css`. The card, border and background stay removed, the figure moves left, and the name block moves into the right column above the form. The scope stays inside auth pages (sign-in, first login, offline) and the design-system doc. The failure message under the form fulfils the brief's "toast plus message under the form". NotFound is unchanged. It renders inside the shell after sign-in, so it is not an auth page.

<details>
<summary>Issues (2)</summary>

1. **First login screen untested** (possible) — the shared layout covers it and the harness run reportedly covered it. Consider a component test for the `complete` screen's structure later; not blocking.
2. **Error box keeps border and fill** (possible) — `.sign-in-state` (page and account errors) still has a border and background. It is an alert, not the form, so it fits the brief; confirm in the screenshots that it looks acceptable.

</details>

<details>
<summary>Details</summary>

### Failure message under the form

`signIn` now stores the toast text in `formMessage` and renders it as a `role="alert"` paragraph under the submit button, cleared at the next attempt. Persistent failures (locked, disabled, database) keep their existing box above the fields. A new test covers the message. The Enter-submit test is kept.

### Offline page

The text block is wrapped in `.offline-text`, and at 640 px and up the page becomes two columns. The selector `.offline-page>.art-figure` depends on `ArtFigure` rendering the `art-figure` class on its root, which `art.css` confirms.

</details>

<details>
<summary>File map</summary>

- `web/src/pages/SignInPage.vue`: two-column structure, 40 px mark, form message
- `web/src/style.css`: grid layout, breakpoints, link alignment, offline columns
- `web/src/pages/OfflinePage.vue`: text wrapper
- `web/src/signInPage.test.ts`: failed-sign-in message test
- `docs/design/athena-design-system.md`: sign-in row updated

Full diff: `git diff cb561d7...HEAD` in the signin-layout worktree.

</details>
