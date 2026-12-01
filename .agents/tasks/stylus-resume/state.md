# Stylus resume: state (orient only, no code changed)
main = origin/main = 1064552 (20 pre-existing uncommitted changes in main worktree, untouched).
Behind/ahead are relative to origin/main.

| Lane | Worktree / branch | Head | Behind | Ahead | Uncommitted |
| --- | --- | --- | --- | --- | --- |
| C10 | athena-erp-c2 feat/c10-integrations | f77b02f (slice 3) | 20 | 1 | 14 files: attachments/comments (slice 4 WIP), store/*.go, ADR-0035 |
| C10 staged | athena-erp-merge25 (detached) | ec4289a (slice 3 rebased) | 0 | 1 | untracked internal/auth/testdata/ |
| C5 | athena-erp-c5 feat/c5-party | 3a8430d (slice 9) | 6 | 1 | 6: web settle.ts/test, RecordsPage, PageSwitch, glossary, deleted dist/.gitkeep |
| C5 staged | athena-erp-merge26 (detached) | 5536799 (slice 9 rebased) | 0 | 1 | clean |
| C7 | athena-erp-c7 feat/c7-stock | 945a75f (slice 9b) | 0 | 3 (s9, s10, s9b) | clean |
| C7 s9 backend | athena-erp-c7-s9-r (detached) | dcb6c8f | 18 | 1 | clean |
| F7 | athena-erp-f7 feat/f7-cli | 90e6a51 (slice 3) | 18 | 1 | clean |
| F4 | athena-erp-fu feat/f4-design | 37ca8f5 | 2 | 6 | 7: internal/expr/tree.go, server lists/rules/hops WIP |
| F5 | athena-erp-f5 feat/f5-sample | 0897792 | 1 | 0 | untracked internal/sample/, sample/, record_type_lifetime*.go |

Notes
- Merge-ready candidates: merge25 and merge26 are 0 behind main (fast-forward ready), pending their gates/review state. C7 is 0 behind with 3 commits.
- Dirty lanes (C10, C5, F4, F5) hold uncommitted work; do not discard.
- tasks.md still has C10, F4, F5, F7 unticked.
- Migrations: 22 (secrets) merged; 23 F4 lists, 24 F4 rules, 25 C10 are reserved in migrations.md.

Environment
- MariaDB NOT reachable: /tmp/mysql.sock missing; `brew services` shows mariadb@11.8 "none" (stopped). Fix: `brew services start mariadb@11.8`.
- .env.local has ATHENA_DATABASE_URL (athena_app@127.0.0.1:3306/athena_erp) and no ATHENA_TEST_DATABASE_URL; tests fall back to ATHENA_DATABASE_URL, so they work once MariaDB is up. Fresh worktrees need .env.local copied.
- pnpm: use CI=true and the shared CACHE_DIR=/Users/iampaulking/projects/duchess/athena-erp/.cache; restore internal/webui/dist/.gitkeep after web builds (c5 currently has it deleted).
