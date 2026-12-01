# Review brief: F4 remainder train (slices 3 + 2, 11 commits)

Worker: w-fu. Branch `feat/f4-design`, tip 14053ff on origin/main 05e222b.
Stack (bottom-up): ddd2cd4 lists:send permission, 6f1eeca QueueMessages +
audience rule, c975df9 dry_run preview, 6a0e4e3 + 2c7782a lists Desk UI on
Reports + tests/fix, ea12941 + 42f13a3 + eaaec1a + d4508eb docs/migration-tests/
webfix, f9ba401 design note (F3 owns dialog embed), 14053ff slice 2 (Advanced
filter + saved-list chips on RecordsPage.vue).

Slice 2 owns RecordsPage.vue until merge (Stylus GO); FieldSettingsDialog
untouched (F3s2's, merged). F3s2's merged builder component is used read-only.

Verify: worker evidence (Go affected expr/lists/server ok on the full tree;
web 728/728 + typecheck + build; browser exit 0, 0 page errors, 3+2 eye-checked
shots in /tmp/f4s2-shots + /tmp/f4s3-shots), lists:send gate + procedurePolicies
entry + Roles UI, QueueMessages counts/envelope/audience accounting, dry_run
semantics, Reports UI states + PDF button, RecordsPage embed (filter chips,
builder popover, chip behavior), no F2/F3-surface regressions. Run the FULL
make test through the main-repo suite by absolute path (reviewer re-gates per
the slice-1 pattern).

Verdict line: `Verdict: PASS` or `Verdict: NEEDS_CHANGES`.
Report to master with `say master "F4 TRAIN REVIEW: PASS/NEEDS_CHANGES <one line>"`.
Reads only in the detached tree; never merge/push/spawn.
