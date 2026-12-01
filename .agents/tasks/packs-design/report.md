# Athena Packs and Extensions: design, install, Demo Pack tour and updates

Read-only investigation. No code was changed. Revision 2, 2026-12-03, branch `main` at `166d6cf`. Revision 1 was read on 2026-11-30 at `cb561d7`; its evidence was kept and re-checked where this revision depends on it (latest system migration is still 27, `go.mod` module is still `athena-erp`).

**Status words.** Every decision is marked **Implemented** (true in the repo today), **Proposed** (my recommendation, needs sponsor acceptance, not to be written as settled anywhere) or **Open** (a real choice the sponsor must make; a recommended answer is given). **Sponsor decisions recorded on 2026-12-03** are marked **Decided (sponsor)**: the Frappe mapping (option A) and "support code-carrying apps too" (option C). Even these are not ADR-Accepted; the mechanism for code-carrying apps was not chosen, so it is **Proposed** below. Nothing else is Accepted.

**How to read this revision.** Sections 0 and 15 to 22 are new or rewritten. Sections 1 to 14 keep revision 1 with small edits (marked "rev 2"). Section 23 lists exactly what changed.

---

## 0. Executive summary (one page)

**Pack = app = declarative. Extension = code app. Workspace = site.** (Decided (sponsor): mapping A, plus code-carrying apps.)

| Frappe | Athena | Status |
| --- | --- | --- |
| Frappe Framework | **Athena core** (Go binary, kernel, Desk) | Implemented |
| Bench (the directory plus the installed code) | The Athena **home** plus the `athena` binary that runs in it | Implemented (home); Pack cache and custom binary are new |
| Site | **Workspace** (own database, `athena.yaml`) | Implemented |
| App, declarative part (DocTypes, fixtures, roles, reports) | **Pack** (Record Types, Roles, Rules, saved lists, settings, tour). Installed per Workspace. No Go | Proposed |
| App, code part (Python modules, hooks) | **Extension** (a Go module compiled into the binary; trusted code). Built into the binary at build time, enabled per Workspace | Proposed (mechanism 2) |
| `bench get-app` / `bench --site x install-app` | Pack: `athena pack get` / `athena pack install`. Extension: `athena extension add` plus `athena build` / `athena extension enable` | Proposed |
| `bench update` / `bench migrate` | `athena update` / `athena pack update` / `athena migrate up` | Proposed (migrate Implemented) |

A Pack does **not** house projects. A Workspace houses Packs. A Pack can say `requires.extensions`; a Pack that needs an extension the running binary lacks refuses to install and prints the build command that fixes it.

**Two kinds of app, two trust levels.** Packs are data (JSON plus Starlark through Go host functions); they install at runtime with a plan, need no build and cannot reach SQL. Extensions are Go code: they run with the full access of the Athena process, so they are added only by the person who runs the install, with a typed confirmation, a pinned version and a checksum, and they need a rebuild of the binary. Never run an extension that nobody reviewed.

**Extension mechanism (Proposed, sponsor to confirm, Q17).** Three were weighed (section 16): (1) Go `plugin` shared objects, rejected (no Windows, brittle); **(2) compiled extensions, built into a custom `athena` binary from a module list, chosen as the starting point** (like Caddy plugins built with xcaddy, or apps listed in a bench); (3) a separate "Apps" process layer, kept as the growth path. The API is designed so that everything except in-transaction hooks could later move out of process.

**Packs ship structure only.** Record Types, relationships, Roles, Rules, saved lists, settings and tour steps. Never customer or sample records. A validator (`athena pack validate`, run again by the server at install) refuses record data (section 3.4). Today's `internal/sample` mixes structure and data and must be split (section 4).

**Demo Pack.** Built into the binary, installed by `athena new` (skip with `--no-demo`). One neutral Record Type (`demo_item`), one saved list, a 10-step tour with highlights, next and back, navigation between pages, server-kept progress, and Keep or Delete at the end. It needs no extension and works on the stock binary.

**Updates like Frappe.** An **Updates** page under Build plus bell notices: *New Pack available*, *Upgrade required for X*, *Update available for Athena*, and now *Extension update available*, *Rebuild required*, *Extension incompatible*. Pack buttons plan first, back up, run as journaled jobs and have CLI twins. Core updates are staged and applied on restart. **A custom binary cannot be replaced by the stock release**: the update flow rebuilds with the same extension list at pinned versions, or refuses and says why (section 19).

**What blocks this today (verified).** Module name `athena-erp` is not fetchable and the code an extension needs lives under `internal/` (importable by nobody outside this module); the CLI is `package main` and cannot be imported by a generated main; the server wires hooks, rule functions, job and event handlers, services and policies from fixed literals; `athena_migrations` has one global integer key; Windows does not build; `internal/webui/dist` is gitignored but embedded. Full list: sections 11 and 21.

**Build order.** Demo Pack and install flow first (P0-1, P0-2, P1, P2), then the module rename and release automation (P0-3, P0-4, now needed earlier because extension builds fetch the core as a module), then extension slices X1 to X8, then Packs page and publishing (P3), then updates (P4, with extension-aware slices). Section 12.

**Next decision for the sponsor:** confirm mechanism (2) as the starting point (Q17), then the module path and API package name (Q18, Q19).

---

## 1. Evidence: what the repository does today

### 1.1 Pack vocabulary exists, Pack behaviour does not
- `AGENTS.md` and ADR-0008 (Proposed): Pack = installable bundle of Record Types and relationships; Module = functional area inside a Pack. "Pack composition... and Pack upgrades are not implemented."
- `docs/decisions/decision-log.md`: O-005 "How are Packs versioned, installed, upgraded, and removed?" is Open. Z7 (Decided 2026-11-24): first industry Pack is Event Management (Circle Space). D-007: Athena core seeds no industry Record Types.
- `web/src/pages/PacksPage.vue` is an empty state ("Packs arrive in a later beta"), button disabled.
- `docs/architecture/record-type-and-pack-model.md` lists Pack composition requirements but no manifest.
- `athena_modules` table exists in migration 1 but is a legacy name (`internal/server/legacy_names.go:20`), unused for Packs.

### 1.2 The sample is the only Pack-shaped thing
`internal/sample/sample.go` states: "Until C3 Pack install lands this package is the sample's only route in; converting it to an installable Pack is a recorded follow-up." Layout under `/Users/iampaulking/projects/duchess/athena-erp/sample/event-management/`:

| Path | Content | Structure or data? |
| --- | --- | --- |
| `pack.json` | key, name, description, `viewScope`, `modules[]` with Record Type keys | Structure |
| `record-types/*.json` (35 files) + `lifetimes.json` | Record Type definitions and Z4 retention blocks | Structure |
| `rules/*.star`, `rules/rules.json` | 4 posting Rules, builder Rules, `fixtureLinks` | Structure, but `fixtureLinks` points at seeded records |
| `lists/lists.json` | 15 saved lists | Structure, but some `audience` entries use `@type:ref` seeded records |
| `ledger/masters.json` | 2 currencies, 1 company, 1 branch, 2 departments, 3 cost centres, fiscal year, 12 periods, 1 dimension, 3 UoM families, 5 account types, 31 accounts, 2 determinations, 1 setting | Mostly **data** (Kenya KES, 16% VAT, Circle Space Ltd) |
| `seed/base.json`, `seed/names.json` | 86 records: 8 `dietary_requirement`, 13 `ingredient`, 8 `dish`, 8 `vendor`, 6 `rental_item`, 2 `client`, 2 `event`, 4 `sales_invoice`, 5 `payment` and more; plus a generated guest list | **Data** |

Code path: `athena new --sample event-management` (`cmd/athena/main.go:380-464`) calls `sample.Load` then `applySample` (`cmd/athena/sample.go`) which calls `sample.Apply` (`internal/sample/apply.go`). `Apply` calls `requireEmpty` and returns `ErrNotEmpty` for any Workspace with Record Types or companies. It saves masters first, then Record Types in `saveOrder`, then lifetimes, then derived fields (rollups and actions saved twice), view scope, then `seedWorkspace`. All through kernel services, never SQL.

`internal/sample/update.go` (`Update`, `UpdateReport`, `mergeType`, `forSave`, `planExtras`) already does most of an upgrade engine: plan each Record Type with `PlanRecordTypeSave`, refuse any step that is destructive or needs a backfill (`ErrDataLoss`), support `--dry-run`, keep fields the sample does not know, add only optional new fields. `loadFrom(root fs.FS, dir, name)` takes any `fs.FS`, so reading an external Pack directory needs no new loader seam. **Implemented**, and the right base for the Pack engine.

### 1.3 Facts the design depends on
- **Table names.** `internal/server/record_types.go:225` `recordTypeTableName(key)` = `p_workspace__<key>` always (`workspacePack = "workspace"`). `internal/jobs/disposal.go:136` repeats the string. The key regex cap of 50 comes from the 13-character prefix (`record_types.go:170`). ADR-0009 says `p_<pack>__<key>`, which is not what the code does.
- **Record Type storage.** `athena_records(name PK, label, definition JSON, revision)`. The key is globally unique inside a Workspace. No owner column.
- **Rules** `athena_rules(name PK, module_name, definition)` plus versions and runs (migration 24 and later). **Lists** `athena_lists` unique on `(record_type_key, name)`, `owner` column, `show_on_home` (migration 27). **Roles** `athena_roles` unique on `name`; `athena_grants` per Record Type. None records a Pack owner.
- **Key-value store.** `athena_workspace_options(name PK, value_json, revision, updated_by)` (migration 26). Reused for update state and settings without a new migration.
- **System migrations.** Latest is 27 (`list_show_on_home`) in `server.SystemMigrations()`; `athena migrate status|up [--to N] [--dry-run]` and start-up apply them. So the next number is **28**.
- **Record Type saves** go through the journaled publisher (`athena_record_type_operations`, `saveGroup` compensation, `PlanRecordTypeSave`, `confirm_data_loss`). Pending operations resume at start-up. DDL cannot roll back in MariaDB.
- **Permissions.** `internal/auth/principal.go`: system permissions `build`, `audit`, `files:*`, `rules:*`, `ledger:*`, `stock:*`, `settings:*`, `access:*`, `lists:send`. Every RPC needs an entry in `procedurePolicies` (`internal/server/gate.go`); a missing entry denies and `TestEveryProcedureHasAPolicy` fails.
- **Notifications.** `internal/notifications` has a fixed `Kind` set (`invite_accepted`, `access_changed`, `sign_in_failed`, `account_locked`, `session_ended`, `save_stopped`, `period_closed`); `Write(ctx, tx, recipient, Event)` writes in the producer's transaction. The Desk has `NotificationsPopover.vue` (the bell).
- **Events and jobs.** `internal/events` writes the envelope and its outbox row in the producer transaction; `internal/jobs` leases work with expiry and fencing (ADR-0028, Proposed).
- **Desk anchors available.** `web/src/components/shell/`: `AppSidebar.vue`, `ModeSwitch.vue`, `UserMenu.vue`, `NotificationsPopover.vue`, `BottomNav.vue`, `ContextColumn.vue`, `CommandPalette.vue`. Pages are registered statically in `web/src/pages/registry.ts` (`buildPageKeys()`, `viewStubKeys()`). Routes are pure functions in `web/src/routePaths.ts` (`parseRoutePath`, `buildRoutePath`): `/build/<page>`, `/view`, `/view/<type>[/<record>]`, `/view/-/<stub>`. There is no tour, walkthrough or onboarding code; the only `data-*` attributes in use are `data-slot`, `data-sidebar`, `data-action`, `data-label`, `data-testid` and similar.
- **Per-user storage.** Only `localStorage` keys (`athena-appearance`, `athena-theme`, `athena-session-message`). No server-side per-user preference table exists.
- **Install shape.** `athena init`, `athena new`, `athena run` (`cmd/athena/main.go`). `version = "0.1.0-dev"` is a package var (`main.go:31`); the Makefile has no `-ldflags`. One Workspace runs per user (`internal/workspace/lock.go`, an OS file lock at `<UserConfigDir>/athena/active.lock`). No `.goreleaser*`, no `.github/` directory, no release automation. Remote: `https://github.com/paulwritescode/athena-erp.git`.
- **Backups.** Nothing in the code takes a database dump. `athena sample update` help says "Take a database dump first" (`main.go:244`).

---

## 2. Frappe research and the Athena mapping

### 2.1 What the sources say (read for this report)
- **Bench.** "A collection of apps and sites. All sites on a Bench share the same configuration, such as the version of apps" ([Frappe Cloud: What are Benches](https://docs.frappe.io/cloud/what-are-benches-and-bench-groups)). It also separates three meanings: Frappe Bench (the directory), `frappe/bench` (the CLI) and Frappe Cloud's Bench (the running container).
- **Site.** Each tenant is a site with its own database, under `sites/<name>` with `site_config.json`, `private/backups`, `public/files`, `locks` ([Sites](https://docs.frappe.io/framework/user/en/basics/sites)). `bench new-site`, `bench use`, `bench --site x migrate`.
- **App.** A Python package with `hooks.py` (metadata, version), `modules.txt`, `patches.txt`, listed in `apps.txt`. Install is two steps: `bench get-app <git url>` then `bench --site x install-app app` ([Apps](https://docs.frappe.io/framework/user/en/guides/basics/apps)).
- **App vs site install.** An app must be on the bench before a site can install it; installing at bench level makes it available to all sites, each site still installs it separately ([thread 144049](https://discuss.frappe.io/t/app-install-in-site-vs-in-bench/144049)).
- **App vs site data.** "The App is the program. The Site is your specific instance's data" ([thread 121556](https://discuss.frappe.io/t/frappe-cloud-confusion-about-benches-sites-and-custom-apps/121556)); you cannot run two versions of one app on one bench. ERPNext "is an app"; sites hold the database and the apps ([thread 50486](https://discuss.frappe.io/t/difficulty-understanding-sites-and-apps-in-erpnext/50486)). In that thread, fields added via Customize Form are stored as Custom Field records and do **not** appear in the app's JSON. That is the Frappe precedent for keeping Workspace customisations apart from Pack-owned definitions (section 7.3).
- **Suites ship structure.** ERPNext's modules (accounts, buying, selling, stock, hr...) are DocTypes plus fixtures. A new site starts with defaults and a setup wizard, not with company data.

### 2.2 How Frappe shows and runs updates (the part to copy)
- **`bench update`** pulls each app (git), installs Python and Node requirements, builds assets, syncs DB schema from DocType JSON and runs patches; flags `--pull`, `--patch`, `--build`, `--requirements`, `--bench`; it backs up first ([bench commands](https://github.com/frappe/bench/blob/develop/docs/commands_and_usage.md); explained in [thread 90327](https://discuss.frappe.io/t/erpnext-patching-updates/90327)). Major versions move by switching git branch (`version-14`), not by a flag.
- **`bench migrate`** runs `before_migrate` hooks, patches, schema sync, fixtures, dashboards, translations, search index, `after_migrate` hooks, and updates the "Installed Applications" versions ([migrate](https://docs.frappe.io/framework/user/en/bench/reference/migrate)). `--skip-failing` exists and is "not recommended for production".
- **Desk notice.** `frappe/utils/change_log.py` `check_for_update()`: for each app, read the repo URL, call the GitHub releases API, ignore prereleases and `develop` branches, classify the change as `major`, `minor` or `patch`, count applicable security advisories, store the result and a set of System Manager users in cache, and `show_update_popup()` shows it to those users only. Responses are cached 6 days (`ttl=6*24*60*60`). System Settings has `disable_system_update_notification` ([source](https://raw.githubusercontent.com/frappe/frappe/develop/frappe/utils/change_log.py)). Users complained about "nag screens" ([thread 46997](https://discuss.frappe.io/t/fyi-how-to-turn-off-update-nag-screens-in-both-v10-and-v11/46997/8)), so opt-out is part of the design.
- **Frappe Cloud.** The bench page shows an **Update Available** banner; **Show Updates** opens a dialog to pick apps (selective updates; Frappe Framework cannot be deselected when updating ERPNext); **Deploy** starts a job visible in the Deploys tab with stages; a failed build can be failed manually; yanked releases are skipped with a message ([Updating a Bench](https://docs.frappe.io/cloud/benches/updating_a_bench)). Updating a site: pick apps, pick sites, "Deploy and Update"; there is downtime while the site updates ([update on private bench](https://docs.frappe.io/cloud/sites/how-to-update-an-app-site-on-a-private-bench)).
- **Safety model on Frappe Cloud.** A regular update builds a new image, creates a new bench and moves the site. Before the move it backs up, takes the site offline, starts it on the new bench; if it fails the site moves back and the status is **Recovered**; if recovery fails, **Fatal** ([Public Bench Update Schedule](https://docs.frappe.io/cloud/public-bench-update-schedule)). Update window 21:00 to 05:00 site time; auto-update cannot be turned off on public benches but can on private ones. "In place updates" skip the image build, skip backups and skip failing patches, so they are less safe ([In Place Updates](https://docs.frappe.io/cloud/in-place-updates)). Releases can also deploy from commit markers (`press-deploy`).
- **Release channels.** Frappe uses git branches (`version-15`, `develop`) and GitHub release tags; prereleases are ignored by the notice.

### 2.3 What carries over and what does not
| Frappe idea | Athena decision |
| --- | --- |
| Check GitHub releases, classify major/minor/patch, show to admins only | Copy (Proposed) |
| Cache 6 days, opt-out setting | Copy with 24 h default (Proposed) |
| Backup before migrate | Copy, required (Proposed) |
| Selective updates (pick apps) | Copy: per-row buttons, "Update all" optional (Proposed) |
| Stages list per deploy | Copy: operation steps (Proposed) |
| Recovered / Fatal statuses | Copy as `Completed`, `Failed` (nothing changed), `Partial` (needs repair), `Restored` (Proposed) |
| Build an image, move site to a new bench | **Do not copy.** Packs are data; no image needed |
| In-place update without backup | **Do not copy.** Backup is mandatory |
| `--skip-failing` patches | **Do not copy.** A step that fails stops the operation |
| Branch switching for majors | Use release tags and a `requires` range instead |
| One app version per bench | **Differs.** Pack version is per Workspace |
| App is code (Python) | **Split (rev 2).** The declarative part is a Pack; the code part is an **Extension** (section 15) |

**Rev 2.** The sponsor confirmed mapping A (Pack = app, Workspace = site, home plus binary = bench, core = framework) on 2026-12-03 and also chose to support code-carrying apps. Frappe's own apps are Python packages, so the closest Frappe parallel to an Extension is an app's code (`hooks.py`, controllers). Section 16 compares how to carry code in Go.

---

## 3. Packaging like a suite: structure only

### 3.1 What a Pack contains (Proposed)
A Pack is a full suite (ERPNext-style) made of: Record Types with their relationships (Link fields, parent and child), lifetimes, Roles with Grants, Rules (Starlark and builder), saved lists, settings (types and defaults), Home tiles (saved lists with `show_on_home`), a tour (optional), and README and licence. It carries **no records**.

Decision table:

| # | Decision | Status |
| --- | --- | --- |
| 3.1a | A Pack is structure only; no records of any kind | Proposed |
| 3.1b | A Pack manifest is `pack.json`, `format: 1`, closed schema (unknown keys refused) | Proposed |
| 3.1c | Pack contents are declarative files plus `.star` Rules; no Go code, no shell hooks, no SQL | Proposed |
| 3.1d | Custom desk **pages** are out of scope for v1. Desk surface a Pack gets is: Record Types appear in the View sidebar under Labels, saved lists with `show_on_home` become Home tiles, the tour. The registry is static (`web/src/pages/registry.ts`) | Proposed |
| 3.1e | Pack Record Type keys stay plain; tables stay `p_workspace__<key>`; Pack ownership is metadata (section 3.3) | Proposed, supersedes ADR-0009 wording; see 11 B4 |

### 3.2 Layout of a Pack repository
```
athena-pack-event-management/          GitHub repo name: athena-pack-<key>, topic: athena-pack
  pack.json                            manifest
  README.md  LICENSE
  record-types/<key>.json              protojson of RecordType (same files as sample/ today)
  record-types/lifetimes.json
  roles/roles.json                     Roles and Grants
  rules/rules.json  rules/*.star
  lists/lists.json                     saved lists (no @type:ref audience entries)
  settings/settings.json               Setting types and default values
  tour/tour.json                       optional guided tour
  defaults/<type>.json                 only for approved exceptions (3.4)
```
Release assets on a GitHub release `vX.Y.Z`: `<key>-X.Y.Z.athenapack` (a gzip tar of the tree, paths always `/`), `<key>-X.Y.Z.sha256`, `<key>-X.Y.Z.sig`. The repository tag alone also installs (`owner/repo@vX.Y.Z` downloads the tag archive), so a plain `git push` plus tag is enough to publish.

### 3.3 Manifest (Proposed)
```json
{
  "format": 1,
  "key": "event-management",
  "name": "Event Management",
  "version": "1.0.0",
  "description": "Events, guests, catering, rentals, purchasing and invoicing.",
  "publisher": "Athena",
  "license": "Apache-2.0",
  "repository": "https://github.com/owner/athena-pack-event-management",
  "requires": {
    "core": ">=0.4.0 <0.6.0",
    "systemMigration": 28,
    "packs": [{ "key": "demo", "range": "^1" }]
  },
  "modules": [{ "key": "events", "name": "Events", "recordTypes": ["client", "venue", "event"] }],
  "viewScope": "client",
  "provides": { "roles": "roles/roles.json", "rules": "rules/rules.json", "lists": "lists/lists.json",
                "settings": "settings/settings.json", "tour": "tour/tour.json" },
  "defaults": [],
  "upgrade": { "notes": "CHANGELOG.md" }
}
```
`modules[]` and `viewScope` reuse what `sample.Pack` already reads (`internal/sample/sample.go`, `Pack`, `Module`). Dependencies use semver ranges; the installer refuses cycles and missing dependencies (a dependency may be a Pack in the cache or an index key).

**Ownership tables (migration 28, Proposed):**
- `athena_packs(key PK, version, source, ref, commit_sha, digest, channel, status, manifest JSON, installed_by, installed_at, updated_at, revision)`. Status: `installed`, `incompatible`, `partial`, `removing`.
- `athena_pack_objects(pack_key, kind, object_key, definition_hash, installed_version, PK(pack_key, kind, object_key))`. Kinds: `record_type`, `role`, `rule`, `list`, `setting`. The stored hash is the Pack's definition at install, used for the three-way compare at upgrade (3.5).
- `athena_pack_operations(id, pack_key, action, from_version, to_version, status, plan JSON, backup_ref, step, error, started_by, started_at, finished_at)`; same pattern as `athena_record_type_operations`, resumed at start-up.
- `athena_tour_progress` (section 5.5).

### 3.4 The no-data validator (Proposed, exceptions need sponsor approval)
`athena pack validate <dir|.athenapack>` is a pure function in a new `internal/pack` package. The server calls the **same function** on every install (never trust the publisher's CI).

Rules:
1. **V1 Closed schema.** Every JSON file is decoded with unknown keys refused. Only the directories in 3.2 are allowed.
2. **V2 Denied paths and keys.** Refuse any `seed/`, `data/`, `demo/`, `records/`, `fixtures/` directory, and any top-level key named `records`, `rows`, `seed`, `values`, `children`, `submit` in any file.
3. **V3 Ledger masters.** Refuse Company, Branch, Department, Cost Centre, Fiscal Year, Period, Currency, Exchange Rate, Account, Determination and Setting **values**. A Pack may carry Setting **types** (label, kind). See exception E5.
4. **V4 No references to data.** Refuse any `@type:ref` value (today `lists/lists.json` audience entries, `rules/rules.json` `fixtureLinks`).
5. **V5 Binary files.** Only PNG, JPEG, WebP or SVG up to 256 KB, only under `README` assets or `tour/`; no executables.
6. **V6 Size.** Total at most 5 MB uncompressed, any one file at most 512 KB.
7. **V7 Personal data heuristics (warn, not refuse).** Email, phone-number and ID-number patterns in any text value.
8. **V8 Rules.** Starlark files must parse; Posting Rules install inactive until named approval (ADR-0016/0020/0023 say they are not production-ready until accepted).
9. **V9 Roles.** A Pack Role may not hold `build`, `access:*` or `settings:security` system permissions unless the manifest lists it under `elevatedRoles` and the install plan shows it (the installer must not grant ownership; AGENTS: "Owners hold no permission outside their Roles").
10. **V10 Defaults.** `defaults/<type>.json` rows are allowed only for Record Types that opt in with `"defaultsAllowed": true`, kind `master` or `setting` only (never `document`, never anything submittable), at most 50 rows per type, 200 per Pack, values text or boolean as in the seed loader.
11. **V11 Anchors.** Tour anchors must be in the core anchor list (5.2).
12. **V12 Identity.** `key` matches `^[a-z][a-z0-9_]{0,19}$`, not `workspace`, `athena`, `demo` unless built in.

**Named exceptions (each needs sponsor approval; recommended answers):**
| ID | Exception | Recommendation |
| --- | --- | --- |
| E1 | Lookup choices such as the 8 `dietary_requirement` rows | Prefer turning them into field `choices` (no rows). Only if they must stay a Record Type: allow under V10 |
| E2 | Roles and Grants | Allow (they are structure) |
| E3 | Setting types plus default values | Allow values for non-financial Settings only |
| E4 | UoM families (mass, length) | Allow families and base units, not conversions to items |
| E5 | The 5 Account Types | Allow as definitions (normal balance), not Accounts |
| E6 | Chart of accounts, tax rates, fiscal year, company | **Not in a Pack.** A separate **ledger template** the user picks in the Ledger setup wizard (Open, section 13 Q5). D-007 and Z1 say jurisdiction stays open |

### 3.5 Install and upgrade merge rules (Proposed)
Install = the existing `sample.Update` algorithm run on a Workspace that lacks the types: plan every save first, refuse destructive or backfill steps, save base definitions in `saveOrder`, then derived fields, then Roles, lists, Rules, settings, then record ownership rows. Differences from today's `Apply`: no `requireEmpty`, no masters, no seed.

Per object at upgrade, compare three hashes: Pack-at-install (`athena_pack_objects`), current in the Workspace, new in the Pack.
- current == installed hash: replace with the new Pack version (through `PlanRecordTypeSave`, optional new fields only, as `mergeType` does).
- current != installed hash (the Workspace customised it): **customised**. Show the diff; default is keep the Workspace version and add only non-conflicting new fields; `--take-pack` is needed to overwrite. This is the Frappe "Custom Field is not in the app JSON" behaviour.
- Pack removed an object: never deleted by upgrade; marked `orphaned` (data-loss rule).
- Name collision with an object the Workspace created (same Record Type key, same Role name, same list name): the install plan stops with "name conflict"; no auto-rename.

### 3.6 Uninstall (Proposed)
`athena pack uninstall <key>` plans first. Refuse while another Pack depends on it. A Record Type with Records is **not** dropped: the choice is "keep as Workspace-owned" (detach: ownership rows deleted, types stay) or "delete with its data" (needs `confirm_data_loss`, counts shown, backup first). Rules, lists and Roles of the Pack are removed unless in use. Ledger rows are immutable, so a Pack whose types posted to the ledger can only detach.

---

## 4. Splitting the sample: structure Pack plus optional demo-data bundle

### 4.1 Decisions
| # | Decision | Status |
| --- | --- | --- |
| 4a | `sample/event-management/` becomes `packs/event-management/` (structure only, passes the validator). A second directory `demos/event-management/` holds `seed/`, the ledger masters and the data-bound parts | Proposed |
| 4b | `athena new --sample <name>` stays as an alias for `--pack <name> --demo-data`, applies only to a **new empty Workspace**, and prints that the data is demo data. `requireEmpty` stays; the "is not empty" refusal is unchanged | Proposed |
| 4c | Demo data is never loadable into a Workspace with real data (`athena demo load` refuses unless the Workspace was created with `--demo-data`, recorded in `athena_workspace_options` key `demo_data`) | Proposed |
| 4d | Demo data is not removable record by record, because submitted documents post immutable ledger rows. "Remove demo data" means delete the whole demo Workspace, not clean it | Proposed |
| 4e | The sample may be dropped entirely later; the Pack is the product, the bundle is a convenience for demonstrations | Open (Q4) |

### 4.2 The exact split (from the file reading)
| Today | Moves to |
| --- | --- |
| `pack.json`, `record-types/*`, `lifetimes.json` | Pack (unchanged, plus `format`, `version`, `requires`) |
| `rules/*.star`, builder Rules in `rules.json` | Pack. Remove `fixtureLinks`; see 4.3 |
| `lists/lists.json` 15 lists | Pack, after removing any `audience` entry that uses `@type:ref`; the demo bundle re-adds those lists as overrides |
| `ledger/masters.json` | **Demo bundle**: company, branch, departments, cost centres, fiscal year, periods, accounts, currencies. Exceptions E4/E5 could move the 3 UoM families and 5 Account Types into the Pack |
| `seed/base.json`, `seed/names.json`, `seed_run.go`, `seed_guests.go`, `derived.go` seeding | Demo bundle (`internal/demodata`) |
| `Report`, `Counts` for seeding | Demo bundle |

### 4.3 Hard problem: Rules whose fixtures need records
`rules.json` carries `fixtureLinks` ("FIXTURE_CLIENT": "client:zuri") because a Rule's `fixtures()` replay needs linked records that exist. A Pack with no records cannot satisfy that.

Options:
1. Skip fixture replay at Pack install and activate Rules inactive until the user activates them (breaks the "named approval after a plan diff" safeguard).
2. **Recommended (Proposed):** at install, run fixtures in a **rolled-back transaction** against synthetic stub records the engine creates for exactly the Record Types the fixture links, then rolls back. No record survives. Needs a new `RuleService` capability (slice P1-6). Until it exists, Pack Rules install as inactive.
3. Keep fixtures out of Packs. Rejected: loses the safety net.

---

## 5. Demo Pack with a guided tour

### 5.1 Contents and how it ships (Proposed)
- Key `demo`, built into the binary with `//go:embed` (as `sample/sampledata.go` does), so it works offline with no network.
- Installed by `athena new` into every new Workspace; `--no-demo` skips it. For an existing Workspace: `athena pack install demo`.
- Carries: one Record Type `demo_item` (kind master, fields `name`, `note`, `status` choice, label "Demo item"), one saved list "Demo items" (`show_on_home`), one Label for the sidebar, and `tour/tour.json`. No Roles, no Rules, no ledger.
- **Demo content decision.** No records ship (rule 3.1a). The tour step that shows a list is empty-state friendly: it says "This list is empty. Add three example items to see how it works", with one button, **Add three example items** (needs the `create` Grant on `demo_item`). The records are created through `RecordService` as ordinary Records of `demo_item`, marked by a `demo` boolean field defaulting true. They live only in the Demo Pack's table, so uninstalling the Demo Pack deletes them (plan lists "3 demo items"). Recommended over alternatives:
  - *A. Tour only on the user's own types.* Fails on a clean install (no list to show).
  - *B. Ship three example rows.* Violates the no-data rule.
  - *C (recommended). Own tiny type plus user-triggered temporary rows.* **Proposed.**

### 5.2 How highlights attach to Desk elements (Proposed)
No CSS class selectors. A single **anchor registry**:
- `web/src/tour/anchors.ts` exports a typed list of anchor names, e.g. `home.tiles`, `sidebar.nav`, `sidebar.mode-switch`, `list.table`, `record.form`, `context.column`, `topbar.bell`, `usermenu.settings`, `build.record-types`, `labels.list`, `bottomnav.more`.
- A tiny Vue directive `v-tour-anchor="'home.tiles'"` writes `data-tour-anchor="home.tiles"` on the element. Components that own the element add it (`AppSidebar.vue`, `ModeSwitch.vue`, `UserMenu.vue`, `NotificationsPopover.vue`, `BottomNav.vue`, `ContextColumn.vue`, the pages).
- The manifest references **names only**. Go and TypeScript share one list through a JSON file, `internal/pack/testdata/tour_anchors.json`, exactly like the existing shared `internal/server/testdata/field_rules.json` pattern. A Go test (validator refuses unknown anchor) and a Vitest test (every listed anchor is rendered by a mount test of its component) both read it.
- Lookup at runtime: `document.querySelector('[data-tour-anchor="…"]')`, retried for up to 1.5 s after navigation (pages load lazily), then the step's `onMissing` fallback.

### 5.3 Step definition format in the manifest (Proposed)
`tour/tour.json`:
```json
{
  "format": 1,
  "id": "welcome",
  "version": 1,
  "title": "Take the tour",
  "steps": [
    {
      "id": "home",
      "title": "This is Home",
      "body": "Your saved lists and totals show up here.",
      "route": { "page": "home" },
      "anchor": { "desktop": "home.tiles", "mobile": "home.tiles" },
      "placement": "bottom",
      "requires": { "permission": null },
      "onMissing": "center",
      "interactive": false
    }
  ],
  "finish": { "title": "That's the tour", "body": "Keep the Demo Pack for practice, or delete it." }
}
```
Fields: `route` is **symbolic**, one of `{page:"home"}`, `{page:"list", recordType:"demo_item"|"$first"}`, `{page:"record", recordType:"demo_item"|"$first", record:"$first"}`, `{page:"build", key:"<buildPageKey>"}`, `{page:"settings"}`. The client turns it into a path with `buildRoutePath` and checks it with `parseRoutePath` (`web/src/routePaths.ts`). Raw URLs are refused by the validator. `requires.permission` is a system permission (for `build` steps). `onMissing` is `center` (centred card, no highlight), `skip`. Copy follows `web/src/copy/glossary.ts` for View steps; builder words are allowed on Build steps only (a Vitest lint reads the file).

### 5.4 Navigation and restoring the user's place (Proposed)
- On start, store `returnTo` (pathname plus search) in `sessionStorage` key `athena-tour-return`. Tour navigation uses the Desk's own router functions (push).
- Each step: navigate to its symbolic route, wait for the anchor, scroll it into view (`block: "center"`, honouring `scroll-margin`), show the card.
- Build steps need the `build` permission. Users without it have those steps filtered out, and the counter recomputes ("1 of 7"). The standard administrator sees "1 of 10".
- If the user navigates away manually, the card stays and shows "Go back to this step" instead of forcing navigation.
- On finish, skip or close: go back to `returnTo` unless the user chooses "Stay here". The browser Back button leaves the tour page and shows the paused chip; step state is not derived from the URL.
- The tour never changes Workspace data except the opt-in "Add three example items".

### 5.5 Progress storage on the server (Proposed)
No per-user preference store exists, so add `athena_tour_progress(user_id, pack_key, tour_id, tour_version, step_id, status, updated_at, completed_at, revision)` with PK `(user_id, pack_key, tour_id)`; status `in_progress`, `completed`, `skipped`. RPCs on a new `PackService`: `GetTourProgress`, `SetTourProgress`, policy `policySession`, user id taken from the session principal, never from the request. A new `tour_version` makes the Desk offer "What's new in the tour" instead of forcing a replay. Risk: how the root `administrator` (ADR-0018) is keyed (it may have no `athena_users` row); verify in slice P2-2 and key by the session subject if needed.

### 5.6 Keyboard, screen reader, reduced motion, phone (Proposed)
- **Keyboard.** The card is a non-modal region (`role="dialog"`, `aria-modal="false"`, `aria-labelledby` the title, `aria-describedby` the body). Focus moves to the card heading on each step. `Right Arrow` or `Enter` = Next, `Left Arrow` = Back, `Esc` = pause (offers Skip tour). Tab cycles Back, Next, Skip; the page behind is inert while a non-interactive step is shown.
- **Screen reader.** A visually hidden `aria-live="polite"` region announces "Step 3 of 10, Lists". The highlighted element gets `aria-describedby` pointing at the card body for the duration of the step. The scrim is `aria-hidden`.
- **Reduced motion.** Under `prefers-reduced-motion: reduce` there is no fade and no scroll animation (`behavior: "auto"`). Otherwise the ring cross-fades at 120 ms ease-out using opacity only (the design rule allows transform and opacity only, so the ring does not animate size).
- **Phone (< 640 px).** The card is a bottom sheet (reuse `BottomDrawer.vue`), the anchor is scrolled above it (`scroll-margin-bottom` equal to sheet height), the counter and Next stay in thumb reach, targets 44 px. Steps give a `mobile` anchor (for example `bottomnav.more`); on the tablet icon rail, when the anchor is not rendered, `onMissing: "center"` applies.
- **Look.** Ring uses `--ring`; card is a hairline card on neutral surfaces; one primary action per view (Next). No hex colours.

### 5.7 Skipping, restarting, finishing (Proposed)
- Every step has "Skip tour" (menu). Status becomes `skipped`; the user menu keeps "Take the tour" and the Settings page has a "Guided tour" row. CLI: `athena tour reset --user <name>`.
- Final panel (after step 10, counter stays "10 of 10"): primary **Keep the Demo Pack**, secondary **Delete the Demo Pack**. Delete opens `ConfirmDialog` with the uninstall plan (what goes: `demo_item` type, N demo items, the list, the tour) and needs the Pack manage permission (section 8.6). Without it, the user sees only Done and "Ask a builder to remove it."
- After deletion the tour is gone; "Install the Demo Pack again" is on the Packs page and `athena pack install demo`.

### 5.8 The ten steps (Proposed)
| # | Title | Route | Anchor | What it says |
| --- | --- | --- | --- | --- |
| 1 | Home | `home` | `home.tiles` | Home shows the lists and totals you pinned |
| 2 | The sidebar | `home` | `sidebar.nav` | Pages are grouped by labels |
| 3 | A list | `list demo_item` (or first type) | `list.table` | Search, sort, columns; empty-state button for three example items |
| 4 | A record | `record $first` | `record.form` | Fill the form, save, see the revision |
| 5 | The side column | `record $first` | `context.column` | History, actions and related records |
| 6 | The bell | `home` | `topbar.bell` | Notices and Updates arrive here |
| 7 | Build mode | `build overview` (needs `build`) | `sidebar.mode-switch` | Switch to Build to change how Athena works |
| 8 | Record Types | `build record-types` | `build.record-types` | A Record Type defines one table of Records |
| 9 | Labels | `build labels` | `labels.list` | Labels group the sidebar |
| 10 | Settings and Packs | `settings` | `usermenu.settings` | Look, sign-in and the Updates page live here; finish panel follows |

---

## 6. Distribution and install commands

### 6.1 Core install (all Proposed; none works today)
| OS | Command | Needs |
| --- | --- | --- |
| macOS | `brew install paulwritescode/athena/athena` | tap repo `homebrew-athena`, formula from GoReleaser `brews:` |
| macOS, Linux | `curl -fsSL https://github.com/paulwritescode/athena-erp/releases/latest/download/install.sh \| sh` | installer script that downloads the archive for `uname -sm`, checks sha256 and signature, installs to `~/.local/bin/athena` |
| Linux | same curl command; `.deb` and `.rpm` through nfpm later | |
| Windows | `irm https://github.com/paulwritescode/athena-erp/releases/latest/download/install.ps1 \| iex` (PowerShell), later `scoop` or `winget` | needs B2 and B3 fixed first |
| Any (developer) | `go install github.com/paulwritescode/athena-erp/cmd/athena@v0.4.0` | needs B1 (module rename) and B6 (UI in the tag) |

The routes above install the **stock** binary. A binary with Extensions is built locally with `athena build` (section 18.3) and lives in the home; Homebrew and the installers never overwrite it. All of them need a MariaDB server with a user that can create databases (`docs/guides/getting-started.md`); the installer must say so. First run: `athena init`, `athena new "Acme"`, `athena run`.

### 6.2 Pack install (Proposed)
```
athena pack get github.com/owner/athena-pack-event-management@v1.0.0     # into <home>/packs (bench get-app)
athena pack install event-management --workspace acme [--dry-run] [--yes]   # install-app
athena pack install owner/athena-pack-x@v1.0.0
athena pack install ./athena-pack-x          # a local directory
athena pack install ./x-1.0.0.athenapack
athena pack list [--available] [--workspace slug] | show <key> | verify <key>
athena pack new <key> | validate <dir> | build <dir> | uninstall <key> [--dry-run]
athena demo load event-management            # only into a --demo-data Workspace
```
Publishing one Pack alone: `git tag v1.0.0 && git push --tags`, then `gh release create v1.0.0 key-1.0.0.athenapack *.sha256 *.sig`. A CI workflow template (`pack new` scaffolds `.github/workflows/release.yml`) runs `athena pack validate`, `build`, signs and publishes. The Athena repository itself is never pushed as a Pack.

### 6.3 Where things live
- **Home** (`athena-home.yaml`): `packs/<key>/<version>/` cache plus `packs/index.json`, shared by all Workspaces (the bench's `apps` directory).
- **Workspace** (`athena.yaml`): add `packs:` list (key, version, digest) as a readable mirror of `athena_packs`; the database is the source of truth. This keeps the Workspace folder committable to Git without Pack code (the Pack source is referenced by repo and tag).

---

## 7. The Workspace-to-Pack lifecycle (Proposed)

```
discover  ->  get (cache)  ->  validate  ->  plan (dry run)  ->  approve  ->  backup  ->  apply  ->  verify  ->  audit/outbox/notify
   index/URL    <home>/packs     V1..V12      diff + data loss     named        dump       journaled    post-check
                                                                   approval                job
```
States of a Pack in a Workspace: `available` (in index, not installed), `cached`, `installed`, `update-available`, `upgrade-required` (the Pack's `requires.core` no longer holds), `incompatible` (rev 2: also when a required Extension is missing, disabled in this Workspace or out of range, section 15), `partial`, `removing`.

1. **Create Workspace** (`athena new`): core installs, `demo` Pack installs (unless `--no-demo`), tour starts at first sign-in of the administrator.
2. **Install a Pack**: plan shows Record Types to create, Roles, Rules (and that Posting Rules start inactive), lists, settings, dependencies, and the no-data validator result.
3. **Use**: the Pack's objects are ordinary Workspace objects. The kernel does not care who owns them; ownership rows only drive upgrade and uninstall.
4. **Customise**: edits make an object `customised` (hash differs). Keep working; upgrades will show the conflict.
5. **Upgrade**: section 3.5. **Uninstall**: section 3.6.
6. **Move between Workspaces**: Packs are in the home cache; installing elsewhere is another `install`. Data never travels with a Pack.
7. **Key decisions**: Pack version per Workspace (**Proposed**); a Workspace may pin a Pack version and skip an update (**Proposed**); two Workspaces in one home may run different versions of one Pack (**Proposed**, differs from Frappe benches).

---

## 8. Updates like Frappe

### 8.1 What the user sees (Proposed)
- **Updates page** under Build (new registry entry, shown with the Pack manage permission or `system:update`), plus a bell notice (`NotificationsPopover.vue`) with a count. One row per item:

| Notice | Shown when | Button | What the button does |
| --- | --- | --- | --- |
| New Pack available | Index lists a Pack not installed that is marked `recommended` or matches installed dependencies | **Install** | Opens the plan dialog, then installs |
| Update available for `<Pack>` | A newer compatible version exists | **Update** | Plan dialog, then upgrade |
| Upgrade required for `<Pack>` | The Pack's `requires.core` excludes the running core, or a dependent Pack needs a newer version | **Upgrade** | Same as Update, shown with a stronger notice |
| Update available for Athena | A newer core release exists | **Download and prepare** then **Restart to update** | Stages the binary (8.7) |
| New Workspace template available | Index lists a Workspace template (a `bundle` Pack that only depends on other Packs) | **Copy command** | Prints `athena new "<name>" --template <ref>`; the Desk does not create Workspaces (11 B11) |

- Each row shows current version, new version, change class (patch, minor, major like Frappe), release notes link, security-fix count, and a **channel** chip (`stable` or `beta`).
- **Plan dialog.** The dry run result in plain words: "Adds 3 Record Types, changes 2 (new optional fields), 1 customised by you (kept), nothing deleted", with the per-step list the existing `PlanRecordTypeSave` returns. If any step is destructive or needs a backfill, the dialog shows it and the button is disabled with the reason (the existing `ErrDataLoss` rule). Major core updates need typing the Workspace name.
- **Progress.** After Confirm, the dialog shows the stages like Frappe Cloud's Deploys tab: Download, Verify, Plan, Backup, Apply (one line per object), Check, Done. It reads `GetPackOperation` every second; closing the dialog does not stop the job.
- Final statuses: `Completed`, `Failed` (nothing changed), `Partial` (needs repair), `Restored`.

### 8.2 The same actions on the CLI (Proposed)
```
athena update check [--json]                 # core and Packs; prints what the Desk would show
athena update                                # core: download, verify, stage; prints how to apply
athena update apply                          # applies a staged core update (stops, swaps, restarts)
athena pack update <key> [--to v] [--dry-run] [--yes] [--workspace slug]     # fetch + plan + apply
athena pack update --all --dry-run
athena migrate status|up                     # Implemented; platform tables only
athena update --all                          # core + Packs + migrate, like `bench update`
```
Mapping to bench: `bench update --pull` is `athena pack get`/`update check`; `bench migrate` is `athena pack update` (Pack objects) plus `athena migrate up` (platform tables); `bench update` is `athena update --all`.

### 8.3 Safety (Proposed)
- **Permission.** New system permissions `packs:manage` (install, upgrade, uninstall, check now) and `system:update` (stage and apply core). Added to `SystemPermissions` in `internal/auth/principal.go` and to every new procedure in `procedurePolicies`. The root `administrator` bypasses gates (ADR-0018). Plain `build` holders do not get either by default.
- **Audit.** One audit-chain event per operation (`pack.install`, `pack.upgrade`, `pack.uninstall`, `core.update.staged`, `core.update.applied`) with actor, from and to version, digest and plan hash; never secrets.
- **Journal, job, outbox.** The operation row in `athena_pack_operations` is created in a transaction with its first outbox event; the work runs as an `internal/jobs` job (lease and fencing) so a restart resumes it; completion writes the final status, the audit event and `pack.installed`/`pack.upgraded` outbox events in one transaction. Subscribers (notifications) react after commit.
- **Locking.** Pack operations take the same schema lock that Record Type saves use (`sqlConn`), one operation per Workspace at a time.
- **Order inside an upgrade.** Roles and settings last, Record Types in `saveOrder`, Rules after types, lists after Rules; each Record Type save keeps its own journal and compensation.

### 8.4 Backup before migrate, rollback (Proposed)
- Before any Pack upgrade or core update that will migrate, take a backup: `mariadb-dump --single-transaction` of the Workspace database to `<workspace>/backups/pre-<op>-<timestamp>.sql.gz`. The password goes in through the environment (`MYSQL_PWD`) or a temporary defaults file with mode 0600, never on argv or into logs. `athena doctor` checks the tool exists (also on Windows: `mariadb-dump.exe`). PostgreSQL would use `pg_dump` and stays untested (ADR-0019).
- No backup tool or no space: the operation refuses. Override is `--no-backup` on the CLI only, never in the Desk, and it is audited.
- **Rollback story.** MariaDB DDL cannot roll back. Therefore: (1) planning refuses destructive steps; (2) each Record Type save has its own compensation (`saveGroup`); (3) a failed operation ends `Failed` if nothing changed, or `Partial` with the list of steps done; (4) `athena pack repair <key>` re-runs the target idempotently (converges); (5) restore is by loading the dump into a **new** database (`athena workspace restore --from file --as <slug>`, to be built) and never over the live one. Frappe Cloud's "Recovered" works by moving the site back to the old bench; Athena has no second bench, so recovery is repair or restore.
- Core updates also snapshot `athena_migrations` state so `athena migrate status` shows what the new binary applied. Migrations are forward-only; a downgraded binary refuses a database with migrations it does not know (confirm in slice P4-6).

### 8.5 How updates are found (Proposed)
- **Source.** A static `index.json` published as a release asset of the Athena repository and of each Pack repository, fetched from `https://github.com/<owner>/<repo>/releases/latest/download/index.json`. This avoids the GitHub REST API, whose unauthenticated limit is 60 requests an hour per IP; Frappe uses the API with a 6-day cache. A central registry index is **Open** (Q9). Pack repositories are also checkable through the GitHub releases API with `If-None-Match` (ETag) as a fallback.
- **Cadence.** At server start plus every 24 hours with ±2 h jitter, from the server only (the browser never calls GitHub). "Check now" in the Updates page, rate-limited to once a minute. Results cached in `athena_workspace_options` key `updates` (last checked, ETag, found items).
- **Offline.** A failed check is silent: keep the last result, show "Last checked 3 days ago". Never block start-up, sign-in or any page. Honour `Retry-After` and back off exponentially to a daily maximum.
- **Opt-in and opt-out.** `ATHENA_UPDATE_CHECK=off` (environment) and a Settings switch "Check for updates" (`updates.check`). Default: **on for core and the Packs installed in the Workspace**, off for "discover new Packs" until the sponsor decides (Open, Q8). The request sends only `User-Agent: athena/<version> (<os>/<arch>)`; no Workspace name, no ids. Disclose this in the Settings text.
- **Prereleases and yanks.** Ignore prereleases unless the Workspace channel is `beta` (Frappe does the same in `parse_latest_non_beta_release`). A `yanked` list in the index hides a release, as Frappe Cloud does.
- **Classification.** major, minor, patch by semver, like Frappe's `updates` dict. Patch: quiet row. Minor: row plus bell. Major: row, bell, plan dialog with typed confirmation.
- **Who sees it.** Holders of `packs:manage` or `system:update` only (Frappe: System Managers only).

### 8.6 Signing and trust (Proposed)
- **Core and official Packs.** Ed25519 signatures (Go standard library `crypto/ed25519`) over the sha256 manifest; the public key is pinned in the binary. Release signing key held by the sponsor; a key rotation list ships in the index.
- **Third-party Packs.** Unsigned is allowed with a visible "Unverified publisher" warning, publisher and repository shown, and a typed confirmation. The install records `commit_sha` and `digest`; an upgrade whose tag now resolves to a different commit is refused ("tag was moved").
- **Packs contain Starlark Rules, which are code.** They run in the resource-guarded host (ADR-0020), cannot reach SQL, and Posting Rules start inactive until a named person approves after the fixture diff. The plan lists every Rule and Role before install.
- **Open:** Sigstore keyless signing instead of a pinned key (Q10).

### 8.7 Core update while the server runs (Proposed)
_Rev 2: this section describes the **stock** binary. For a home with a custom binary (Extensions) the stock archive is never used; see section 19 for "Rebuild and prepare"._

The server must not replace its own binary: on Windows a running executable cannot be deleted or overwritten (it can be renamed; see Go issue [#21997](https://github.com/golang/go/issues/21997)), on every OS the running process keeps the old code until restart, and package managers own their files.

Recommended mechanism, **stage then apply on restart**:
1. **Stage.** On "Download and prepare" the server downloads the archive for its OS and arch, verifies sha256 and signature, unpacks to `<UserConfigDir>/athena/updates/<version>/athena[.exe]` and records `pending_core_update` in `athena_workspace_options`. Nothing in the running install changes. The Desk shows "Version X is ready. Restart to update."
2. **Back up** every Workspace on the Backup step (8.4) before the swap.
3. **Apply** by `athena update apply` or the Desk's **Restart to update**. The Desk button asks the server to shut down gracefully (SIGTERM path already used in `main.go`) and exit with code 75. A small supervisor performs the swap and starts the new binary.
4. **Supervisor.** `athena run` becomes a tiny parent that starts `athena serve` as a child, releases and re-takes the installation lock around the swap, and on exit code 75 swaps the file and starts the child from the new path. The parent keeps running old code until the next full restart, which is acceptable because it only spawns and swaps (kept minimal). Users who run under launchd, systemd or a Windows service skip the parent: `Restart=always` or `KeepAlive` restarts the new binary after the swap, and `athena update apply` performs the swap while the service is stopped.
5. **Migrations.** The new binary applies system migrations at start-up (current behaviour). Because migrations run forward only, step 2 is not optional.
6. **Never fight the package manager.** `athena update` detects the install method from the executable path: under Homebrew's prefix it prints `brew upgrade athena`; in `GOBIN` or `GOPATH/bin` it prints the `go install ...@vX` line; in `~/.local/bin` (curl installer) or `%LOCALAPPDATA%\Programs\Athena` (PowerShell installer) it self-swaps.

Per OS:
| OS | Swap | Supervisor | Notes |
| --- | --- | --- | --- |
| macOS | `rename(2)` of the new file over the old (safe, the old inode lives on); clear the quarantine attribute for downloaded binaries; code-signing and notarisation are Open (Q11) | `athena run` parent, or a `launchd` agent with `KeepAlive` | Homebrew installs update through brew |
| Linux | `rename(2)` over the old file | `athena run` parent, or `systemd --user` unit with `Restart=always` | Check `noexec` mounts and that `~/.local/bin` is writable |
| Windows | Rename running `athena.exe` to `athena.old.exe`, then move the new file in; retry 5 times at 200 ms because antivirus can hold a handle; delete `.old` on next start | `athena run` parent (the parent renames itself away), or a Windows service with recovery actions | Needs B2 and B3. `.env.local` mode 0600 has no effect on Windows; document ACL use |

---

## 9. Trust model summary (Proposed)
_Rev 2: two tiers. Packs (items 1 to 7) are sandboxed data. Extensions (section 18.6) are trusted Go code with full process access; they are added only by an operator with a typed confirmation, a pinned version and checksum, and are never run unreviewed._

1. Packs are data, not Go code, so a Pack cannot run native code or reach SQL.
2. Install is a plan the user approves; destructive or backfill steps are refused (existing rule).
3. Rules from a Pack run in the existing Starlark guard; Posting Rules inactive until approved.
4. Provenance: repository, tag, commit SHA, digest, signature status stored per install.
5. Core and Pack checks are server-side and opt-out; nothing in a request identifies a Workspace.
6. Everything is audited; nothing prints a DSN, password, token or Challenge (AGENTS rule).
7. Sign-in is still local only and the server stays on loopback; the Updates page must not be offered over a hosted deployment until the access model is accepted.

---

## 10. Proposed ADR outline (ADR-0040 "Packs" and ADR-0041 "Extensions", status Proposed; rev 2: ADR-0038 and ADR-0039 already exist)
1. Context: O-005, D-007, Z7, sample converts to Pack (internal/sample header), Frappe mapping.
2. Decision: vocabulary (Pack, Pack cache, Workspace template, demo-data bundle); structure only; manifest `format 1`; ownership tables (migration 28); table names unchanged and the ADR-0009 `p_<pack>__` wording amended; install and upgrade use `PlanRecordTypeSave`; three-way merge; uninstall rules.
3. Validator V1 to V12 and the named exceptions E1 to E6 (sponsor approval column).
4. Demo Pack and tour (anchor registry, step format, progress table).
5. Distribution (releases, Homebrew, curl, PowerShell, go install) and commands.
6. Updates (index, cadence, opt-out, channels, permissions `packs:manage`, `system:update`, audit, job, outbox, backup, rollback) and the core update mechanism.
7. Trust (signing, unverified publishers, Rules).
8. Consequences: Windows build, module rename, `--sample` alias, docs to update (README, `docs/README.md`, `docs/architecture/overview.md`, `docs/architecture/record-type-and-pack-model.md`, decision log O-005, `docs/guides/circle-space-sample.md`).
9. Status and not production-ready statement until accepted.
10. Open choices carried from section 13.
11. ADR-0041 (Extensions) covers sections 15 to 19: mechanism (2) and the growth path to an Apps layer, manifest and API version, seams, migration table, trust and the missing-extension rule.

---

## 11. What blocks the plan (code reading) and the fix proposed

| ID | Where | Problem | Exact fix (Proposed) |
| --- | --- | --- | --- |
| B1 | `go.mod` line 1 `module athena-erp`; 806 `.go` files import `"athena-erp/..."`; `proto/athena/v1/*.proto` `option go_package = "athena-erp/gen/athena/v1;athenav1"`; generated files in `gen/` | `go install` and Pack-adjacent tooling cannot fetch a module named `athena-erp`; no dot in first path element | `go mod edit -module github.com/paulwritescode/athena-erp`, rewrite every import with a scripted `sed` over `*.go`, change `go_package` in the protos, run `make generate` (needs Buf). One mechanical commit while no other branches are open |
| B2 | `internal/workspace/lock.go:50,52,82` | `syscall.Flock`, `LOCK_EX`, `LOCK_NB`, `EWOULDBLOCK`: `GOOS=windows go build ./cmd/athena` fails here (verified) | Split into `lock_unix.go` (`//go:build !windows`, current code) and `lock_windows.go` using `golang.org/x/sys/windows.LockFileEx` with `LOCKFILE_EXCLUSIVE_LOCK\|LOCKFILE_FAIL_IMMEDIATELY`; map `ERROR_LOCK_VIOLATION` to the "already running" message. `golang.org/x/sys` is an indirect dependency today; make it direct |
| B3 | `cmd/athena/doctor.go:182-183` `syscall.Statfs` | Does not exist on Windows | `doctor_disk_unix.go` and `doctor_disk_windows.go` (`windows.GetDiskFreeSpaceEx`) behind one `freeDiskBytes(path)` function |
| B4 | `internal/server/record_types.go:225` `recordTypeTableName` and `internal/jobs/disposal.go:136` hard-code `p_workspace__` | ADR-0009 says `p_<pack>__<key>`; code never uses the pack name; the 50-character key cap exists because of the 13-character prefix | Keep tables as they are (renaming tables is destructive). Record Pack ownership in `athena_pack_objects`. Export one `server.RecordTypeTable(key)` and make `disposal.go` use it. Amend the ADR-0009 wording in the new ADR |
| B5 | `athena_records`, `athena_rules`, `athena_lists`, `athena_roles`, `athena_workspace_options` have no owner column | Upgrade and uninstall cannot know what a Pack owns | New migration 28 `packs` in `server.SystemMigrations()` creating `athena_packs`, `athena_pack_objects`, `athena_pack_operations`, `athena_tour_progress`; never edit applied ones |
| B6 | `.gitignore` lines 3-4 ignore `internal/webui/dist/*`; `internal/webui/ui.go` `//go:embed all:dist`; working tree shows ` D internal/webui/dist/.gitkeep` (uncommitted, not mine) | A module download has no Desk; `go install` builds a binary whose UI returns "frontend assets are unavailable" (`ui.go`) | Release workflow: build the Desk, commit `internal/webui/dist` on a detached release commit, tag that commit. `main` keeps ignoring dist. Release archives from GoReleaser are built on that commit too |
| B7 | `internal/sample/sample.go` `loadFrom` requires `seed/base.json` (`loadSeed` errors if missing), `loadMasters` requires masters; `Apply` calls `seedWorkspace`; `rules.json` `fixtureLinks`; `lists.json` `@type:ref` audience | Structure and data cannot be loaded apart | New `internal/pack` (structure loader, validator, engine: moved `Load` minus seed, `saveOrder`, `mergeType`, `Update` logic). `internal/sample` becomes the demo-data applier on top (`internal/demodata`). Keep `sample.Report` for the CLI text until it is renamed |
| B8 | `internal/sample/apply.go` `requireEmpty` / `ErrNotEmpty` | Pack install must work on a non-empty Workspace | Keep `requireEmpty` for demo data only; the Pack engine never calls it |
| B9 | `sample/sampledata.go` `//go:embed all:event-management`; `Known()` list; `cmd/athena/main.go` `--sample` text | Only one embedded sample; no external Pack path | Embed `packs/` and `demos/`; external Packs read through `fs.FS` (`loadFrom` already takes any `fs.FS`, `os.DirFS` or a tar reader) |
| B10 | `cmd/athena/main.go:31` `version = "0.1.0-dev"`; `Makefile` has no `-ldflags`; no `.goreleaser`, no `.github` | Updates need the real version; no release automation | `-ldflags "-X main.version=$(VERSION)"` in the Makefile and GoReleaser; fall back to `runtime/debug.ReadBuildInfo` for `go install` |
| B11 | `internal/workspace/lock.go` one Workspace per user; `athena new` needs the home server login | The Desk cannot safely create or switch Workspaces; a core update must release the lock | Desk shows "Copy command" for Workspace templates. `athena update apply` releases and re-acquires the lock around the swap |
| B12 | No dump tooling anywhere (`main.go:244` only advises) | Backup before migrate impossible | New `internal/backup` calling `mariadb-dump` with `exec.CommandContext`, password via environment; `athena doctor` checks it |
| B13 | `rules.json` `fixtureLinks` | Fixture replay needs real records | Rolled-back stub records, section 4.3 |
| B14 | `internal/notifications` fixed `Kind` set; recipients by Role holders | New notice kinds needed | Add `pack_available`, `pack_update`, `pack_upgrade_required`, `core_update`, `operation_finished`; recipients: users holding the permission |
| B15 | `internal/auth/principal.go` `SystemPermissions` | No permission for Packs or updates | Add `packs:manage`, `system:update`; entries in `procedurePolicies`; `TestEveryProcedureHasAPolicy` guards |
| B16 | `proto/athena/v1/` has no Pack service; the contract rule says all API is ConnectRPC | New RPCs needed | `proto/athena/v1/packs.proto`: `PackService` (`ListPacks`, `GetPack`, `PlanPackInstall`, `InstallPack`, `PlanPackUpdate`, `UpdatePack`, `UninstallPack`, `GetPackOperation`, `GetUpdates`, `CheckUpdates`, `GetTourProgress`, `SetTourProgress`); `make generate` |
| B17 | `web/src/pages/registry.ts` static pages | No data-defined pages | Out of scope for v1 (3.1d); add `updates` and `packs` entries only |
| B18 | `web/src/pages/PacksPage.vue` placeholder text "Packs arrive in a later beta" | Misleading once Packs work | Rebuild around the Pack list and Updates |
| B19 | `internal/server/terms_test.go` enforces the vocabulary in source files | Frappe words ("bench", "site", "app") must not leak into source or UI | Use only Pack, Workspace, home; the Frappe mapping lives in docs |
| B20 | `scripts/e2e-*.sh`, `Makefile`, `stop-athena.sh` are POSIX | No Windows test path | Document Windows as build-and-smoke only first; add a Go-based smoke test later |
| B21 | `docs/guides/circle-space-sample.md`, README, `AGENTS.md` mention `--sample` | Docs drift after the split | Update in the same slices (AGENTS rule: keep docs current) |


Rev 2: extension blockers B22 to B33 are in section 21.

---

## 12. Slice plan and build order

Rules for every slice: small, own commit, verified with the project's commands (`make test` runs Go and web tests; `go build ./...`, `go vet ./...`; `pnpm --dir web run typecheck`; `make generate` after proto edits and no diff after). `.agents/tasks/` plans stay out of source folders.

### P0 Make Athena installable and portable (do first; no feature risk)
- **P0-1** Build info and version: `-ldflags` in Makefile, `debug.ReadBuildInfo` fallback. Files: `Makefile`, `cmd/athena/main.go`. Verify `bin/athena version`. Risk: low.
- **P0-2** Windows lock and disk functions (B2, B3). Files: `internal/workspace/lock_unix.go`, `lock_windows.go`, `cmd/athena/doctor_disk_*.go`, `go.mod`. Verify `GOOS=windows go build ./cmd/athena`, `GOOS=linux`, `GOOS=darwin`, `go test ./internal/workspace ./cmd/athena`. Risk: file-lock semantics differ (test with two processes).
- **P0-3** Module rename (B1). Files: everything, protos, `gen/`. Verify `go build ./...`, `make generate` no diff, `make test`. Risk: highest merge-conflict risk; land when worktrees are idle.
- **P0-4** Release automation: GoReleaser config, GitHub Actions workflow (build the Desk, commit dist to release commit, archives for darwin/linux/windows on amd64 and arm64, checksums, signatures), `install.sh`, `install.ps1`, Homebrew tap. Verify with `goreleaser release --snapshot --clean` and a clean-machine run of both scripts. Risk: needs repo secrets, sponsor holds the signing key.

### P1 Pack engine (structure only), install the Demo Pack
- **P1-1** `internal/pack`: manifest types (`format 1`), `Load(fs.FS)` structure loader moved from `internal/sample`, validator V1 to V12. Tests: positive (event-management structure), negative (each rule with a failing fixture). Verify `go test ./internal/pack`.
- **P1-2** Migration 28 (`athena_packs`, `athena_pack_objects`, `athena_pack_operations`, `athena_tour_progress`). Verify `go test ./internal/server -run SysMigrations`, `athena migrate status`. Risk: never edit applied migrations.
- **P1-3** Install and plan engine: move `Update`, `mergeType`, `planExtras` logic into `internal/pack`; add Roles, lists, Rules, settings; ownership rows; journaled operation row. `sample.Update` delegates. Verify `go test ./internal/pack ./internal/sample` against MariaDB (`ATHENA_TEST_DATABASE_URL`).
- **P1-4** Split the sample (section 4): create `packs/event-management/` and `demos/event-management/`, `internal/demodata`, `--sample` alias, fixture stubs (4.3) or inactive Rules, update `terms_test`, docs. Verify the Pack passes the validator, `athena new --sample event-management` result equals today's counts (86 seeded records plus guests), `make test`. Risk: the fixture-stub work; fall back to inactive Rules.
- **P1-5** CLI: `athena pack list|get|install|uninstall|validate|new|build|show` and `athena demo load`. Verify `scripts/e2e-cli.sh` extended, `go test ./cmd/athena` (help tests, `completion`).
- **P1-6** Demo Pack content (embedded, `demo_item`, list, Label) and install at `athena new` with `--no-demo`. Verify `athena new x` shows the Demo Pack installed; `athena pack uninstall demo --dry-run`.

### P2 Guided tour (the visible feature)
- **P2-1** `PackService` proto and handlers for list, plan, install, uninstall, tour progress; `procedurePolicies`; permissions `packs:manage`. Verify `make generate`, `TestEveryProcedureHasAPolicy`.
- **P2-2** Tour progress storage and RPCs; check the root administrator key. Verify Go tests with two users.
- **P2-3** Anchor registry, directive, shared `tour_anchors.json`, anchors added to shell components; Vitest mount tests. Verify `pnpm --dir web run test`, typecheck.
- **P2-4** Tour runner component: card, counter, Next/Back/Skip, symbolic route navigation, anchor wait, return-to, permission filtering. Verify unit tests (`routePaths`, step filtering).
- **P2-5** Accessibility, reduced motion, phone sheet, motion tokens; checked at 375, 768, 1280, 1440 in both themes (design rule). Verify Vitest plus manual screenshots; follow the impeccable and emilkowalski-motion skills.
- **P2-6** Finish panel with Keep and Delete (plan dialog), "Add three example items", Settings row and user-menu entry, `athena tour reset`. Verify an end-to-end run on a throwaway Workspace.

### P3 Packs page and publishing
- **P3-1** Packs page (installed list, install from path or repo, plan dialog, progress). Verify web tests.
- **P3-2** Pack scaffolding and release template (`pack new`, `pack build`, sign, `.github` workflow). Verify building and installing a scratch Pack from a local `.athenapack` and from a tag in a test repository.
- **P3-3** Docs: ADR-0038 (Proposed), decision log (O-005 stays Open until accepted), architecture overview, README, `docs/README.md`, `docs/guides`.

### P4 Updates
- **P4-1** Update checker (`internal/updates`): index fetch, cache, jitter, backoff, opt-out, classification, tests with an `httptest` server. Verify `go test ./internal/updates`.
- **P4-2** Notices and Updates page (bell kinds, rows, badges).
- **P4-3** Pack upgrade and update (three-way merge, customised objects, typed confirm, job and outbox, audit).
- **P4-4** Backup and restore (`internal/backup`, doctor check, `workspace restore`).
- **P4-5** Core update staging and verify (signature, install-method detection).
- **P4-6** Supervisor and apply (`athena run` parent, exit 75, per-OS swap); downgrade refusal. Verify on macOS, Linux and a Windows machine; this slice cannot be fully verified in CI without a Windows runner.
- **P4-7** `athena update`, `athena pack update`, `athena update --all`; e2e script.

**Build order (rev 1, superseded by section 22): P0-1, P0-2, P1-1 to P1-6, P2-1 to P2-6, P0-3 and P0-4 (before the first public release, when branches are quiet), P3, P4.** Rev 2 order: same, then extension slices X1 to X8 after P0-3 and P0-4, then P3, P4 (section 22). The Demo Pack and install flow come first; the module rename and release automation are needed only when something is published, so they are scheduled right before it unless the sponsor wants the public install commands sooner (then do P0-3 and P0-4 first).

---

## 13. Open questions for the sponsor (each with a recommended answer)

| # | Question | Recommended answer |
| --- | --- | --- |
| Q1 | Approve the structure-only rule and exceptions E1 to E5? | Yes. E1: convert lookups to field choices. E2 to E5 allowed |
| Q2 | Table names: keep `p_workspace__<key>` and track ownership in metadata, amending ADR-0009? | Yes; renaming tables is a destructive migration for no user benefit |
| Q3 | Should the Demo Pack carry the tiny `demo_item` type and a user-triggered "Add three example items"? | Yes (option C in 5.1) |
| Q4 | Keep the Circle Space demo data at all? | Keep as `athena new --sample` only, for demonstrations and tests |
| Q5 | Chart of accounts, tax, fiscal year: ship as a "ledger template" chosen in Ledger setup, outside the Pack? | Yes; jurisdiction stays the sponsor's decision (Z1/D-007) |
| Q6 | Name for Workspace starters: "Workspace template" (a bundle Pack that depends on others)? | Yes; created only from the CLI at first |
| Q7 | Per-Workspace Pack versions (differs from Frappe benches)? | Yes |
| Q8 | Update checks on by default? Discover-new-Packs on by default? | Core and installed Packs on; discover off until a registry exists; clear disclosure and a Settings switch |
| Q9 | Registry: GitHub topic `athena-pack` plus per-repo release `index.json`, or one central index repository? | Start with per-repo indexes and an official index in the Athena repository; central registry later |
| Q10 | Signing: pinned Ed25519 key or Sigstore keyless? | Pinned Ed25519 for core and official Packs now; Sigstore later for third parties |
| Q11 | Apple notarisation and Windows code signing budget? | Defer; document the quarantine attribute and SmartScreen warning at first |
| Q12 | Auto-apply of patch updates? | No in beta; notice only |
| Q13 | Domain for `install.sh` and `install.ps1`, or serve from GitHub releases? | GitHub releases first; a vanity domain later |
| Q14 | Who is the Homebrew tap owner and is MariaDB required in the installer text? | Tap `paulwritescode/homebrew-athena`; yes, say MariaDB is required |
| Q15 | Is uninstall-with-data allowed in the Desk? | Only detach in the Desk; delete-with-data CLI only with backup |
| Q16 | Window of updates: quiet-hours scheduling like Frappe Cloud's 21:00 to 05:00? | Not in beta; add "apply tonight" only when scheduling jobs are accepted |
| Q17 | **Confirm mechanism (2), compiled extensions in a custom binary, as the starting point for code-carrying apps** (not chosen by the sponsor; used here as the default) | Yes. Keep (3) as the growth path (section 16) |
| Q18 | Call code apps **Extensions** (and keep Pack for declarative)? | Yes; "app" alone is ambiguous between the two |
| Q19 | Public API package `extension/` (with `extension/entry`, `extension/exttest`) and module path `github.com/paulwritescode/athena-erp`? The path is permanent once published | Yes; confirm the GitHub owner and repo name before P0-3 |
| Q20 | Extension compiled per home, enabled per Workspace (like `bench get-app` then `install-app`)? | Yes |
| Q21 | A Workspace that has an extension enabled refuses to start on a binary that lacks it? | Yes (a skipped payment hook is a ledger risk); `disabled` plus missing only warns |
| Q22 | Desk never adds, builds or updates extensions in API 1; it lists, enables, disables and shows notices? | Yes; a Desk rebuild later behind Q25 |
| Q23 | Semver range library for Pack and Extension manifests (the repo has none; `x/mod/semver` has no ranges) | `github.com/Masterminds/semver/v3` if its licence and upkeep check out in slice X2 (not verified here) |
| Q24 | Extension CLI commands as `athena ext <key> <command>` (prefix) instead of top-level? | Prefix, so no shadowing of core commands |
| Q25 | Desk-driven rebuild and "Rebuild and prepare" from the web? | Not in beta; CLI only |
| Q26 | Official extensions and a pinned signing key for them at launch? | None at launch; ship `examples/athena-ext-example`; pin a key when the first official extension exists |

---

## 14. Where the revision 2 material is
Sections 15 to 22 (concept map v2, mechanisms, extension model, build and install, updates, publishing, blockers, slices) follow, then the change list (23) and sources (24). Revision 1 had its sources here as section 14.

---

## 15. Concept map v2 (rev 2; Decided (sponsor) for the mapping, Proposed for the Extension name and behaviour)

| Frappe term | Athena term | What it is | Installed where | Runs as | Status |
| --- | --- | --- | --- | --- | --- |
| Framework | **Athena core** | Kernel, API, Desk, CLI, Starlark host | The binary | Process | Implemented |
| (Python module of an app) | **Extension** | A Go module with an `extension.json`, compiled into the binary. Trusted code | In the binary of one home; enabled per Workspace | Inside the Athena process, full access | Proposed |
| App (declarative data) | **Pack** | JSON definitions plus `.star` Rules, no Go | Per Workspace, from `<home>/packs` cache | Kernel data; Rules in the Starlark guard | Proposed |
| Site | **Workspace** | One database plus `athena.yaml`; has Packs installed and Extensions enabled | `<home>/<slug>` | One Workspace per user process (`internal/workspace/lock.go`) | Implemented |
| Bench | **home** | Directory with the server login, Workspaces, Pack cache, `bin/` custom binary, `athena.extensions.lock` | A directory | | Implemented (home) |

Two apps, one rule of thumb: **if it can be said in JSON and Starlark it is a Pack; if it needs Go it is an Extension.** An Extension may ship with Packs in the same repository (its Pack depends on it), but each is published and versioned alone.

**Where Frappe and Athena match, and differ (rev 2).** In Frappe one app version lives on the bench and each site installs it (thread 144049). Extension follows that exactly: one version per binary (per home), enabled per Workspace (`athena extension enable`). Packs differ on purpose: the version is per Workspace (section 7, Q7).

**Pack `requires.extensions` (Proposed).** Manifest fragment:
```json
"requires": {
  "core": ">=0.4.0 <0.6.0",
  "extensions": [
    { "key": "acme-mpesa", "range": ">=1.2 <2",
      "provides": ["hook:acme-mpesa/confirm-payment", "function:ext.acme_mpesa.format_msisdn"] }
  ]
}
```
Install-time check (in `PlanPackInstall`, before any write; also in `athena pack install --dry-run`):
1. Look each key up in the running binary's extension registry (section 17.1) and in the Workspace's `athena_extensions` row.
2. Version must satisfy `range`; every name in `provides` must exist in that extension's manifest capabilities.
3. The extension must be **enabled in this Workspace**. Compiled-in but not enabled gives: "Enable it with `athena extension enable acme-mpesa --workspace acme`" (the Desk shows the same text and, for holders of the permission, a button that enables it, because enabling needs no rebuild).
4. If the binary lacks it, the install stops with nothing written:

```
Cannot install Pack "event-payments" 1.0.0.
It needs extension "acme-mpesa" (>=1.2 <2). This Athena (stock 0.5.0) does not include it.

Build a copy that does, then run the install again:
  athena extension add github.com/acme/athena-ext-mpesa@v1.2.0
  athena build
Nothing was installed. See: athena extension show acme-mpesa
```
Validator rules added (rev 2): **V13** `requires.extensions` is a closed schema (key, range, provides). **V14** every `ext.<key>.<fn>` call in a Pack's `.star` files must appear under that extension's `provides` (a static scan of identifiers; a missed dynamic reference fails at activation, not silently). A Pack with no extension needs nothing special; the Demo Pack has none.

---

## 16. Mechanisms for code-carrying apps, evaluated (rev 2)

| | (1) Go `plugin` (shared objects loaded at run time) | **(2) Compiled extensions** (custom binary from a module list) | (3) Apps layer (separate processes) |
| --- | --- | --- | --- |
| How | `go build -buildmode=plugin`, `plugin.Open` | `athena build` generates a main that blank-imports each extension; its `init` calls `extension.Register` | Each app is its own program; the core talks to it over a local ConnectRPC socket, supervised like `athena run` |
| Install without rebuild | Yes | **No** (rebuild, then restart) | Yes (start a process) |
| Windows | **No** (the `plugin` package supports Linux, macOS and FreeBSD only) | **Yes** (plain `go build`) | Yes |
| Version coupling | Plugin and host must be built with the identical toolchain, flags and dependency versions or loading fails | Compile-time: Go's type checker proves compatibility | Wire protocol versioned |
| In-transaction hooks (a hook sees the open `*sql.Tx`, as `lifecycle.Hook` does) | Yes | **Yes** | **No**: a transaction cannot cross a process boundary |
| Isolation, crash safety | None | None (a panic is the core's panic; Register wraps hooks in `recover`) | **Good** (process, later OS sandbox) |
| Startup and ops | Simple | Simplest: one file, one process | More moving parts, supervision, ports, auth between processes |
| Supply-chain risk | Same, harder to review (opaque `.so`) | Reviewable: source in the Go module cache; checksums in go.sum and the lock file | Reviewable, plus can run with fewer rights |
| Build needs Go on the user's machine | Yes | **Yes** for custom builds only; stock users need nothing | No |
| Fit with Athena today | Poor | **Good**: `lifecycle.Registry`, `events.Handler`, `jobs.Handler`, `store.Migration`, the command table already are Go values to register | Large new surface (RPC schema for each seam) |

**Decision (Proposed): start with (2).** Reasons: it is the only one that keeps in-transaction hooks (the posting and Record Type hook story in `docs/architecture/record-type-and-pack-model.md` needs them) and it works on all three OSes. Caddy ships the same pattern: `xcaddy build --with <module>[@version]` writes a main that imports the modules and runs `go build`, passing `GOOS`/`GOARCH` through; its README advises building manually for custom pipelines ([xcaddy](https://github.com/caddyserver/xcaddy)).

**Designed to grow into (3) (Proposed).** Rules for the extension API so that later a capability can move out of process without breaking extension authors:
- Group capabilities into **in-process only** (`Hooks`, which receive a transaction) and **portable** (`Functions`, `Consumers`, `Jobs`, `Services`, `Commands`, `Checks`). Portable ones take and return plain values (bytes, JSON-able structs, protobuf), never `*sql.Tx` or core pointers.
- Every portable handler gets a `context.Context` and an `athena.Env` interface (read Records with the caller's Grants, write through `RecordService` rules, emit an event); `Env` is an interface the core can later implement over RPC.
- The manifest names every capability, so a future runner knows what to route where.
- The manifest has a `runtime` field, value `"compiled"` in v1. An `"app"` runtime (a process) is reserved and refused in API 1.

Mechanism (1) is rejected: no Windows, and the Go docs warn it needs matching builds everywhere. Open question Q17 asks the sponsor to confirm (2).

---

## 17. Extension model (rev 2; Proposed)

### 17.1 The seams in the code today, and what must be added

I read each seam. "Exists" means a Go value that already works as a registration point; "Add" means the work an extension needs.

| Capability | What exists now (verified) | What must be added |
| --- | --- | --- |
| **Record Type and document hooks** | `internal/lifecycle/lifecycle.go`: `type Hook func(ctx, *Event) error`; `Registry.On(name Name, recordType string, hook Hook)`; `Registry.Fire`. `registerRules(hooks, db)` (`internal/server/rules_engine.go:77`) registers the Rule engine for every name in `lifecycle.Order`. **But** the registry is built inside `mountRPC` (`internal/server/server.go:233`), a local variable, so nothing outside can add to it. The Go hook **generator** AGENTS.md mentions is not implemented (`docs/architecture/record-type-and-pack-model.md`, lines 41 to 45: "The source generator... not implemented") | A package-level `extension` registry the server reads: after `registerRules`, loop the enabled extensions' hooks into `hooks.On(...)`. Expose a stable facade `extension.Event` (copying `Name`, `RecordType`, `RecordID`, `Actor`, `Doc.Set/Values`, `Tx` as a small `Tx` interface) so extensions never import `internal/lifecycle`. The generator is not needed: an extension names the Record Type key in code. A later generator may emit extension skeletons |
| **Host functions for Starlark Rules** | `internal/rules/builtins.go` `(*state).predeclared(t Type)` builds a fixed `starlark.StringDict` (`fail`, `warn`, `require`, `decimal`, `money`, `allocate`, `round`, `div`, `log`, and `get/find/exists` when `t.Reads()`, `set` when `t.Writes()`). `Host` interface (`rules.go:421`): `Get`, `Find`, `Set`, `Currency`. No extension point | `rules.RegisterFunction(name string, f Function, types ...Type)` stored in a registry that `predeclared` merges under a namespaced struct `ext.<key>.<fn>`. v1 allows only **pure** functions (no I/O, no clock, no random): a posting Rule's `fixtures()` replay must be deterministic (ADR-0016/0020/0023). The function receives starlark-converted plain values and returns one; a per-run call counter and the existing step and time limits (`Limits`) apply. Network calls belong in jobs, not Rules |
| **Event consumers** | `internal/events/dispatch.go`: `type Handler func(ctx, *sql.Tx, Envelope) error`; `Dispatcher{Handlers map[string]Handler}`. `server.go:140` hard-codes `map[string]events.Handler{events.ConsumerWorkflows: ...}`. `events.Subscription` already has a `Pack` field and `Declare()` stores it | `WorkerOptions.EventHandlers` merged from the registry; consumer names namespaced `ext.<key>.<name>`; `Declare` called at enable time with `Pack` left empty and a new `extension` column or the key stored in `Pack` (decide in slice X3). Event types an extension produces are namespaced `<key>.<type>` (the events doc says "Packs add their own under their name") |
| **Jobs** | `internal/jobs/runner.go`: `type Handler func(ctx, *sql.Tx, Job) (map[string]any, error)`; `Runner{Handlers map[string]Handler}`; `defaultJobHandlers(db)` (`internal/server/workers.go:140`) plus `handlers[jobs.KindSweepUploads] = ...` added inline in `server.go` | Merge registry jobs; kinds namespaced `ext.<key>.<kind>`; scheduled occurrences already exist (`internal/jobs/occurrences.go`) and are reused. Handlers must be idempotent (existing rule) |
| **ConnectRPC services** | `mountRPC` (`server.go:223`) calls `athenav1connect.Register<X>ServiceHandler(rpcServer, ...)` for 14 services. `procedurePolicies` (`gate.go:47`) is a package-level map; `gateInterceptor` denies any procedure without an entry; `TestEveryProcedureHasAPolicy` guards the generated services | `extension.Service{ Path string; Handler http.Handler; Policies map[string]Policy }`. The server mounts it on the same `rpcServer`/mux (same origin, same interceptors, same rate limiter, same audit of denials) and adds the policies to a **copy** of the table at start-up; a missing policy for any of the service's procedures refuses to start (fail closed). Service path must start with `<key-as-package>.v1.`. Policy kinds are the existing four; `policyPublic` needs the manifest to list the procedure under `publicProcedures`, and the Desk Extensions page shows it. An exported test helper `exttest.CheckPolicies(t, ext)` mirrors `TestEveryProcedureHasAPolicy`. The contract rule "ConnectRPC/Protobuf only, no parallel JSON endpoints" holds: raw HTTP routes are refused in API 1 |
| **System migrations** | `store.Migration{Version int, Name, Up func(ctx, Execer) error}`; `store.Up`; `SystemMigrations()` is called at four sites (`internal/server/kernel.go:58`, `server.go:114`, `sysmigrations.go:1292`, `1303`). `athena_migrations(version INT PRIMARY KEY, name, applied_at)` (`internal/store/mariadb.go:87`) is one global number space | A **separate table** `athena_extension_migrations(extension VARCHAR(40), version INT, name, applied_at, PRIMARY KEY(extension, version))` (new core migration, number 29 if the Pack tables take 28; number at implementation time), a second runner call `store.UpExtension(ctx, db, dialect, key, migrations, opts)` reusing `store.Up`'s locking, and `athena migrate status|up` listing both. Extension numbers start at 1 per extension, so two extensions never collide and the core's numbers are never consumed. Tables an extension creates must be named `x_<key_underscored>__<name>` (like `p_workspace__<key>`); a post-apply check compares `information_schema` before and after and marks the extension `failed` if any other table appeared or any core table changed (DDL cannot roll back, so detection, not prevention, plus the test helper `exttest.RunMigrations` in the author's CI). Applied migrations are never edited, as for core |
| **CLI subcommands** | `cmd/athena/main.go` `allCommands()` returns a literal `[]cliCommand{name, short, usage, run}` of 36 entries; `cliCommand` is unexported in `package main`; the help text, interactive menu and `completion` read this table | Move the table and `run` into an importable package (`extension/entry` backed by `internal/cli`), keep `cmd/athena/main.go` as a three-line caller. Extensions add commands through `extension.Command{Name, Short, Usage, Run}`, reached as `athena ext <key> <name> [args]` (a prefix, so an extension can never shadow or be shadowed by a core command). They appear in help, the menu and completions (the table is the source) |
| **Permissions** | `auth.SystemPermissions` in `internal/auth/principal.go:96` is a fixed slice | `extension.Permission{Name: "<key>:<name>"}` appended at start-up to the unioned list; Roles can then hold it. Names outside the extension's own key prefix are refused |
| **Doctor checks** | `cmd/athena/doctor.go`: `runDoctorChecks`, one `doctorCheck` per function | Core adds the extension checks (17.5). Extensions may add `extension.Check{Name, Run}` (read-only, with a time limit) |
| **Desk (web)** | Static page registry `web/src/pages/registry.ts`; `internal/webui` embeds a prebuilt `dist` | **Extensions add no Vue code in API 1.** The dist is built once with the core release, and a custom `athena build` does not rebuild it. An extension reaches the Desk only through data (Record Types, lists, Packs, notices) and the generic Extensions page. Custom Desk pages stay out of scope (same as 3.1d) |
| **Telemetry** | OpenTelemetry is optional and keeps Record values out of spans (AGENTS.md) | Extensions get `athena.Env.Tracer()`; the same rule is in the extension rules: never put Record values or credentials into spans or logs |

### 17.2 The Go registration seam (Proposed API sketch, API version 1.0)

Package `github.com/paulwritescode/athena-erp/extension` (section 21 B25 for the path). The author writes only this:

```go
package mpesa

import (
	_ "embed"
	"github.com/paulwritescode/athena-erp/extension"
)

//go:embed extension.json
var manifest []byte // the same file the builder reads; binary and file cannot diverge

func init() {
	extension.Register(extension.MustManifest(manifest), extension.Capabilities{
		Hooks:      []extension.Hook{{Event: extension.BeforeSubmit, RecordType: "sales_invoice", Run: confirmPayment}},
		Functions:  []extension.Function{{Name: "format_msisdn", Pure: true, Run: formatMSISDN}},
		Consumers:  []extension.Consumer{{Name: "settle", EventType: "payment.submitted", Run: settle}},
		Jobs:       []extension.Job{{Kind: "poll-statements", Run: pollStatements}},
		Services:   []extension.Service{mpesaService()}, // generated ConnectRPC handler plus policies
		Migrations: migrations,                          // embedded 0001_init.sql, ...
		Commands:   []extension.Command{{Name: "ping", Short: "Test the gateway.", Run: ping}},
		Permissions: []string{"mpesa:send"},
	})
}
```
- `Register` only records (it runs in `init`, where it cannot return an error). It never touches the network or the database. Duplicates (same key twice, two extensions claiming one function name, a capability outside the extension's own namespace) are collected and reported by `extension.Validate()`, which the entry point calls before anything starts.
- Every `Run` is wrapped by the core in `recover`: a panic becomes an error returned to the caller (a failed hook rolls its transaction back, which is what an error does today). A hook that runs longer than a limit is not interrupted (Go cannot kill a goroutine), so the docs say hooks must respect `ctx`.
- Interfaces are plain functions and structs, not a large interface to implement (engineering rule: no interface with a single implementation). The test seam is `extension/exttest` (a fake `Env`, a Workspace on `ATHENA_TEST_DATABASE_URL`).

### 17.3 Manifest and versioning (Proposed)

`extension.json` at the module root, `format: 1`, closed schema. Chosen over Go constants because `athena extension add` must read it **before compiling** (to refuse an incompatible extension at add time, not at link time) and because a repository host can show it. It is embedded with `go:embed` so the compiled copy equals the file.

```json
{
  "format": 1,
  "key": "acme-mpesa",
  "name": "M-Pesa gateway",
  "version": "1.2.0",
  "module": "github.com/acme/athena-ext-mpesa",
  "publisher": "Acme Ltd",
  "license": "Apache-2.0",
  "repository": "https://github.com/acme/athena-ext-mpesa",
  "runtime": "compiled",
  "requires": {
    "coreApi": ">=1.0 <2",
    "extensions": []
  },
  "capabilities": {
    "hooks": ["acme-mpesa/confirm-payment"],
    "functions": ["ext.acme_mpesa.format_msisdn"],
    "consumers": ["ext.acme-mpesa.settle"],
    "jobs": ["ext.acme-mpesa.poll-statements"],
    "services": ["acmempesa.v1.GatewayService"],
    "commands": ["ping"],
    "permissions": ["acme-mpesa:send"],
    "publicProcedures": [],
    "tables": ["x_acme_mpesa__*"]
  },
  "migrations": { "count": 3 }
}
```
- **Key** `^[a-z][a-z0-9-]{1,38}$`, unique, not a core name; the `key` must equal `module`'s last path element minus `athena-ext-` for a repository named by the convention.
- **Version** is the module's semantic version (the git tag `vX.Y.Z`); `extension.json` `version` must equal the tag, checked by `athena extension add` and by the extension's release workflow.
- **Core API version.** The core exports `extension.APIVersion = "1.0.0"` (a constant in the public package, not the core release number). Rules: patch = no API change; minor = additive (new optional capability fields, new facade methods); major = a break. Compatibility = `requires.coreApi` range contains `APIVersion`. Until the sponsor freezes the API, it is `0.y.z` and compatibility is an exact `0.y` match (any 0.y minor may break). The check runs three times: (a) `athena extension add` reads `extension.json` from the module zip and compares with the API version of the core it will be built against; (b) `athena build` repeats it before compiling; (c) the binary's `Validate()` repeats it at start-up and refuses to start a Workspace on a mismatch with a message naming both versions (guards against a hand-built binary).
- **Go module compatibility.** The extension's `go.mod` requires the core module at a minimum version. `athena build` fixes the core version (default: the version of the athena that runs the build) and lets `go mod tidy` fail with a readable message if an extension needs a newer core.
- **Extension dependencies on other extensions** (`requires.extensions`): allowed, cycle-free, same range syntax as Packs; `Validate()` orders registration and migrations by dependency.
- A semver range parser is needed for Pack and Extension manifests (`golang.org/x/mod/semver` has no ranges). Neither `Masterminds/semver` nor `x/mod` is a direct dependency today (`go.mod`); the choice of a small maintained range library is part of slice X2 (Q23).

### 17.4 Lifecycle and migration ownership (Proposed)

States of an extension in one Workspace (`athena_extensions.status`): `available` (compiled in, not enabled), `enabled`, `disabled`, `failed` (a migration or init failed), `incompatible`, `missing` (the Workspace has it enabled, the running binary does not), `retired`.

1. **enable** (`athena extension enable <key> --workspace x`, or the Desk button for `build` plus the extension permission holders): plan first (migrations to run, tables it will create, permissions, event subscriptions, hooks), audit event `extension.enable`, run its migrations in order, `Declare` its subscriptions, write the row. Idempotent and resumable like the Record Type journal (a pending row resumes at start-up).
2. **Ordering.** Core migrations first (as today at start-up, `server.go:114`), then extension migrations in dependency order, then extension init, then workers start. A core migration never depends on an extension.
3. **Ownership.** Core never edits an extension table. An extension never edits a core table or a Pack table; it reads Records only through `Env` (the caller's Grants and row Scope apply) and writes Records only through `RecordService` paths so Rules, audit and the ledger invariants still run. Raw SQL is for its own `x_<key>__*` tables. This is a rule enforced by review, by `exttest`, and by the table-diff check in 17.1; it cannot be enforced by the language, which is part of why extensions are trusted code.
4. **disable** stops hooks, consumers, jobs, services and commands for the Workspace (checked per call against the loaded set), keeps the tables, keeps data.
5. **Uninstall.** An extension cannot be removed from a running process. The path is: `disable` in each Workspace, then `athena extension retire <key> --workspace x --yes` (shows the `x_<key>__*` tables and their row counts; a database dump is demanded first through the backup step; never drops tables; marks `retired`), then `athena extension remove <key>` (edits the lock) and `athena build`. Dropping the tables is a separate, manual and audited `athena extension drop-data <key> --confirm-data-loss`, CLI only.
6. **Missing from the build (the dangerous case).** Start-up compares `athena_extensions` rows against the registry:
   - `enabled` in the database and absent from the binary: **refuse to start that Workspace**, with the message "This Workspace uses extension acme-mpesa 1.2.0, which this Athena build does not include. Build one that does: `athena build`, or run the custom binary at `<home>/bin/athena`. To stop using it: `athena extension disable acme-mpesa` with the build that has it." Refusing beats starting with half the hooks missing (a payment hook silently skipped is a ledger risk).
   - `disabled` and absent: start, warn in the log and in `athena doctor`.
   - `retired` and absent: fine; `doctor` notes leftover tables and offers the `drop-data` hint.
   - any installed Pack requiring a missing extension: Pack marked `incompatible` (section 7 state) and its Rules inactive.
   - `athena doctor` reports all of the above **without starting** the server and lists the `x_*` tables that no registered extension owns (orphan data).
7. **Downgrade.** An extension migration number the binary does not know (a newer extension was run before) refuses start, as core migrations do (confirm in X4).

### 17.5 Safety rails that are part of the API (Proposed)
- Hooks run **inside** the document transaction. Consequence stated in the author docs: do not call the network, sleep or wait on locks in a hook; use an event consumer or a job (portable, out of the transaction).
- `Env.Records` applies the actor's Grants; background jobs run as a named system actor listed in the audit, never as the root `administrator`.
- No access to secrets except through `internal/secrets` references via `Env.Secret(ref)` (references only, ADR-0033); never log them.
- An extension that registers a hook for a Record Type kind `Ledger` or `Balance` is refused (those are kernel-only, `RecordService` refuses writes).
- Extension code is not covered by Starlark limits. Docs say so.

---

## 18. Build and install (rev 2; Proposed)

### 18.1 Commands
```
athena extension add <go-module>[@version] [--yes]     # resolve, read extension.json, show review screen, record in lock; does not build
athena extension remove <key>                          # edit lock (refuses while enabled in any Workspace of this home)
athena extension list [--workspace slug] [--json]      # lock, binary, and Workspace status side by side
athena extension show <key>                            # manifest, capabilities, tables, checksums, trust status
athena extension enable|disable|retire <key> --workspace slug
athena extension verify                                # lock vs go.sum vs running binary
athena extension new <key>                             # scaffold (go.mod, extension.json, extension.go, CI, tests)
athena build [--with <module>[@version]]... [--core vX.Y.Z] [--output path] [--os o --arch a] [--verify]
```
`athena build --with m@v` is `extension add` plus a build in one step (same review screen, same confirmation); it mirrors xcaddy's `--with`. Without `--with` it builds from the lock.

### 18.2 What `athena build` does
1. Read `<home>/athena.extensions.lock`. Check a Go toolchain: `go version` at least the core's `go` directive (the core module says `go 1.26.0`). If missing, print the install line for the OS (below) and stop. Stock users never need Go.
2. Resolve the core module version to build against (default: the version of the running athena; `--core` overrides) and read its `extension.APIVersion` from the module zip; refuse any extension whose `coreApi` range excludes it, listing which.
3. Create `<home>/build/<digest>/` with a generated `go.mod` (`module athena-custom`, `go <core's>`, `require` for the core and each extension at the **locked** versions, never `latest`) and `go.sum` from the lock, and a generated `main.go`:
   ```go
   package main
   import (
   	"github.com/paulwritescode/athena-erp/extension/entry"
   	_ "github.com/acme/athena-ext-mpesa"
   )
   func main() { entry.Main() }
   ```
   `entry.Main` is today's `cmd/athena` (`main.go`, `run`, `allCommands`) moved into an importable package (B22). The generated main sits in its own module because Go forbids importing `internal/` packages from another module; the core exposes only `extension` and `extension/entry`.
4. Run `go mod verify`, then `CGO_ENABLED=0 GOFLAGS=-mod=readonly go build -trimpath -buildvcs=false -ldflags "-s -w -X <entry>.version=<core>+ext.<digest8>" -o <home>/bin/athena[.exe]`. `CGO_ENABLED=0` works for the core today (verified: `CGO_ENABLED=0 go build ./cmd/athena` succeeds), so no C compiler is needed on any OS. Cross-builds pass `GOOS`/`GOARCH` through.
5. **The Desk comes with the core module.** `internal/webui` embeds `all:dist`, and `dist` is gitignored, so a module download has no Desk today (B6). The core release tag must point at a commit that contains `dist` (release plan in B6); then step 3's `go build` embeds it. Without that, a custom binary would serve "frontend assets are unavailable" (`internal/webui/ui.go`). This is a hard prerequisite for X6.
6. Write the new binary to `athena.new`, run `<new> version` and `<new> extension self-check` (registry validates, no database), rename over `<home>/bin/athena` (on Windows: rename the old to `athena.old.exe` first, as in 8.7), update the lock's `binary` block (os, arch, sha256, Go version, built at).

Go toolchain install, to print and to put in docs: macOS `brew install go`; Windows `winget install GoLang.Go`; Debian and Ubuntu `sudo apt install golang-go` (may be too old for `go 1.26`; then the tarball from go.dev/dl); Fedora `sudo dnf install golang`. `GOTOOLCHAIN=auto` (the Go default) downloads the toolchain a `go` line needs, so a slightly old Go can still build; `athena build` records the toolchain used.

### 18.3 Stock binary versus custom build
| Install route | What you get | Extensions |
| --- | --- | --- |
| Homebrew `brew install paulwritescode/athena/athena`, curl or PowerShell installer, release archive | **Stock** binary (core only) | None |
| `go install github.com/paulwritescode/athena-erp/cmd/athena@vX` | Stock binary with the Desk (needs B1, B6) | None |
| `athena build` | **Custom** binary at `<home>/bin/athena[.exe]` | The lock's list |

Rules (Proposed):
- The stock binary and the custom binary are the same program; the custom one has extra `init` registrations. One home has at most one custom binary.
- When stock `athena run` starts in a home with a lock file and `<home>/bin/athena`, it **delegates**: if the custom binary's core version equals its own, it runs it (Unix `execve`; Windows starts it as a child, forwards signals, returns its exit code). If the versions differ (Homebrew upgraded the stock binary), it stops: "This home uses a custom build for 0.5.0; run `athena build` to rebuild it for 0.6.0." This solves "which athena is on my PATH" without asking users to edit PATH.
- `athena doctor` prints `binary: stock` or `binary: custom, extensions: acme-mpesa 1.2.0`, the sha256, and whether it equals the lock.
- Homebrew and the installers never touch `<home>/bin` or the lock. Updating stock by `brew upgrade` leaves the custom build stale until `athena build`; the Updates page says so (section 19).

### 18.4 Per-OS notes
- **macOS.** Go's linker signs `darwin/arm64` executables ad hoc, so a locally built binary runs; confirm on an arm64 machine in slice X6 (not verified here). A locally built file has no quarantine attribute, unlike a downloaded archive. Homebrew installs Go with `brew install go`.
- **Linux.** Same build; install location `~/.local/bin` for stock, `<home>/bin` for custom. Mount `noexec` on the home breaks the custom binary; `doctor` checks.
- **Windows.** Requires B2 and B3 (Windows build fails today at `internal/workspace/lock.go`). Replace of a running `athena.exe` uses the rename dance. Paths with spaces are passed as separate arguments (no shell). Windows Defender may scan a new unsigned binary; document it. Run in PowerShell: `athena extension add ...; athena build`.
- **Git on PATH.** Go fetches modules over HTTPS through the module proxy (`proxy.golang.org`) and does not need `git` unless a module is private or uses `GOPRIVATE`; say so and let `athena build` pass `GOPRIVATE`, `GOFLAGS`, `GONOSUMDB` through only if set by the user.

### 18.5 Lock file `athena.extensions.lock` (Proposed)
JSON, in the home, committed to the user's own repository if they keep the home in Git. The only place the extension list lives, so `add` and `remove` edit it and `build` reads it.
```json
{
  "format": 1,
  "core": { "module": "github.com/paulwritescode/athena-erp", "version": "v0.5.0", "h1": "h1:...", "apiVersion": "1.0.0" },
  "toolchain": "go1.27.1",
  "extensions": [
    { "key": "acme-mpesa", "module": "github.com/acme/athena-ext-mpesa", "version": "v1.2.0",
      "h1": "h1:...", "goModH1": "h1:...", "commit": "9f2c...", "coreApi": ">=1.0 <2",
      "sumdb": "verified", "tagSignature": "none",
      "approvedBy": "paul", "approvedAt": "2026-12-03T10:00:00Z", "reviewed": false }
  ],
  "goSumSha256": "...",
  "binary": { "os": "darwin", "arch": "arm64", "sha256": "...", "builtAt": "2026-12-03T10:05:00Z" }
}
```
- `h1` values are the Go module checksums (the same ones in `go.sum`); `go mod verify` and the Go checksum database (`sum.golang.org`, left on) check them. `athena build` refuses a version whose `h1` differs from the lock, and `athena extension add` refuses an existing version whose content changed ("tag was moved", same rule as Packs in 8.6).
- **Reproducible build** (Proposed): same lock, same Go toolchain, same OS and arch, `-trimpath -buildvcs=false`, `CGO_ENABLED=0`, no build-time timestamp inside the binary (it is in the lock only). `athena build --verify` rebuilds to a temporary path and compares the sha256 with `binary.sha256`; a mismatch is reported, not fixed.
- Removing the lock file does not change running binaries; `athena build` without one builds stock.

### 18.6 Trust (Proposed). Extensions run with full process access
Facts that drive the design: an extension is in the same process as the kernel, can read the database password in the process environment, every Workspace file, every session, and can run programs. No sandbox in Go can stop that. Go does not run third-party code at `go build` (no install scripts), except `cgo` and `//go:generate` (not run by build); but the code runs at the first `init()` after the binary starts. So the protection is **before the binary exists**:

1. **Explicit confirmation.** `extension add` and `build --with` print a review screen: module path, version, publisher and repository, licence, requested API, every capability (hooks on which Record Types, services, public procedures, permissions, tables), the result of the Go checksum database check, the git tag signature status, and a static dependency scan (`go list -deps`) flagging imports of `os/exec`, `net`, `unsafe`, `syscall`, `plugin`, `crypto/tls` as information, not as proof. Confirmation is typing the module path. `--yes` skips the prompt only when the module and version already appear in the lock with `approvedBy` set (so CI can rebuild).
2. **Pinned version and checksum.** No `latest` in the lock. Updates are explicit (section 19) and show a diff of capabilities and of the source (`athena extension diff <key> <from> <to>` prints `git diff`-equivalent from the module cache).
3. **Review path.** `athena extension vendor <key>` copies the source into `<home>/extensions-src/<key>/` for reading before approval.
4. **Signatures where possible.** The sum database proves everybody gets the same bytes, not who wrote them. In addition: (a) verify a signed git tag if the repository has one (`git verify-tag`, SSH or GPG, optional); (b) for **official** extensions, an Ed25519 signature over `SHA256SUMS` with the key pinned in the binary (the same mechanism as official Packs, 8.6); (c) third-party publishers: `athena extension trust <publisher> --key <pubkey>` adds a key to `<home>/trust.json`; an extension signed by a trusted key is marked "Publisher verified". Unsigned is allowed with the label "Unverified publisher" and the typed confirmation. Sigstore keyless is the later option (Q10).
5. **Visible warning.** CLI: the review screen and `extension list` mark each extension "runs with full access". Desk: the Extensions page (Build) carries a fixed notice, "Extensions are code that runs as part of Athena with full access to your data and this computer. Only enable ones you trust", and the enable dialog repeats it with the publisher status.
6. **Packs stay sandboxed.** Declarative plus Starlark through Go host functions (ADR-0020), no SQL, Posting Rules inactive until approved. The trust summary (section 9) now has two tiers.
7. **Never run untrusted code without review.** `athena build` refuses a module whose lock entry has no `approvedBy`. The Desk never adds, builds or updates an extension in API 1: it shows, enables, disables.
8. The server stays on loopback until the access model is accepted; extension management is not offered over a hosted deployment (same rule as Updates).

---

## 19. Updates, extended to Extensions (rev 2; Proposed)

Extends section 8. New rows on the Updates page and bell (kinds added in B14: `extension_update`, `rebuild_required`, `extension_incompatible`, `extension_missing`):

| Notice | Shown when | Action in the Desk | CLI |
| --- | --- | --- | --- |
| **Extension update available** | A newer version of a locked extension exists whose `coreApi` range contains the **running** API version | Shows version, change class, notes, capability diff, "Rebuild required". Button **Copy command** (`athena extension update acme-mpesa && athena build`) | `athena extension update <key> [--to v]` (review screen again, edits lock), then `athena build` |
| **Rebuild required** | The lock differs from the running binary (an extension was added or updated but not built), or stock Athena was upgraded while the home has a custom build | **Copy command** `athena build` | `athena build` |
| **Extension incompatible with Athena X** | The newest version of an extension excludes the API version of a pending core update | Blocks the core update row with the list of extensions and the reason | `athena update check` prints it |
| **Extension missing from this build** | Section 17.4 case 6 | Banner on every page for admins, and the Workspace does not start (so the Desk is not reached; the CLI says it) | `athena doctor` |
| **New Extension available** | Never auto-suggested in API 1 (code is never recommended by an index) | none | `athena extension add` |

**Index.** The same `index.json` mechanism as Packs (8.5) with `kind: "extension"`, per-release `coreApi` range, `yanked`, and a `securityFixes` count. Same cadence, opt-out and privacy rules; one request per locked extension repository, only for extensions in the lock.

**Why the Desk does not rebuild in API 1.** A rebuild needs a Go toolchain, network access to fetch third-party source, and replacement of the running binary. Running that from the web process would let a signed-in user trigger the compile of third-party code. Doing it in the CLI keeps the review screen, the typed confirmation and the human in front of the terminal. A Desk-driven rebuild (stage into `updates/` like a core update) is a later slice behind Q25.

**Interaction with the staged core update (8.7), rewritten for custom binaries:**
1. **Detect.** The updater reads the lock. No extensions: nothing changes, the stock archive path of 8.7 applies.
2. **Custom binary present.** The stock release archive is never used. "Download and prepare" becomes "Rebuild and prepare": (a) read the new core's `APIVersion` (index field `apiVersion`, repeated from the tag's `extension/version.go`); (b) for each locked extension check `coreApi` against it; (c) if all pass, run the section 18.2 build in the background (CLI: foreground) with the **same extension versions** and the new core version into `<UserConfigDir>/athena/updates/<core-version>/athena[.exe]`, verify with `--verify`'s self-check, record `pending_core_update` with `custom: true` and the lock digest; (d) apply with the same restart-and-swap supervisor as 8.7 (swap `<home>/bin/athena`, not the stock path).
3. **Incompatible extension.** Stage nothing. Message: "Athena 0.6.0 uses extension API 2.0. acme-mpesa 1.2.0 supports API 1.x. A newer acme-mpesa (2.0.0) supports it: `athena extension update acme-mpesa --to v2.0.0`. Until then, stay on Athena 0.5.x (`athena update pin 0.5`)." If no compatible version exists yet: say so, name the repository to ask, and leave the core update visible but disabled with the reason.
4. **No Go toolchain.** Refuse with the install line (18.2) and say the home keeps working on the current version. Never silently fall back to the stock binary: that would drop the extensions and the start-up check would then refuse the Workspace.
5. **Package-manager installs.** `brew upgrade athena` updates the stock binary only. On next `athena run` the stock binary sees the version mismatch (18.3) and stops with "run `athena build`". The Updates page tells Homebrew users this once an extension lock exists.
6. **Migrations and backup** are unchanged: backup first (8.4), core migrations, then extension migrations (17.4). An extension update that adds migrations shows "Adds N migrations (tables: ...)" in the review and plan.
7. **Rollback.** The previous custom binary is kept as `<home>/bin/athena.prev` with its lock copy `athena.extensions.lock.prev`; `athena build --rollback` swaps back if no newer migration was applied; otherwise restore from backup (8.4).
8. `athena update --all` = core (rebuilt if custom) + Packs + migrate; extensions update only with `--extensions` (never implicit, because new code is a trust decision).

---

## 20. Publishing a Pack and an Extension to GitHub (rev 2; Proposed)

Neither is the Athena repository. Each is its own repository, versioned with `vX.Y.Z` tags, installable by one command that works the same on macOS, Linux and Windows (PowerShell uses the same `athena` command; only getting Athena and Go differs).

### 20.1 Pack repository (declarative; see also 3.2 and 6.2)
```
athena-pack-event-payments/       topic: athena-pack
  pack.json  README.md  LICENSE
  record-types/  roles/  rules/  lists/  settings/  tour/
  .github/workflows/release.yml   # athena pack validate, build, sign, gh release
```
`pack.json` includes `requires.extensions` when needed (section 15). Release `v1.0.0` assets: `event-payments-1.0.0.athenapack`, `.sha256`, `.sig`. Install:
```
athena pack install github.com/owner/athena-pack-event-payments@v1.0.0 --workspace acme
```
Works on all OSes with athena installed. No Go needed, no build.

### 20.2 Extension repository (code)
```
athena-ext-mpesa/                 topic: athena-extension
  go.mod
  extension.json                  # manifest (17.3)
  extension.go                    # init() calls extension.Register (17.2)
  hooks.go  jobs.go  service.go  commands.go
  migrations/0001_init.sql        # embedded; tables x_acme_mpesa__*
  proto/acmempesa/v1/*.proto  gen/   # only if it adds a service
  testdata/  extension_test.go    # uses extension/exttest
  README.md  LICENSE  SECURITY.md
  packs/                          # optional: Packs that need this extension (published as their own Packs)
  .github/workflows/release.yml
```
`go.mod`:
```
module github.com/acme/athena-ext-mpesa

go 1.26.0

require github.com/paulwritescode/athena-erp v0.5.0
```
Only the public packages `extension` and `extension/exttest` may be imported; the CI runs `athena extension verify-source .` (a vet that fails on any import of the core's `internal/`, which Go would reject anyway, and on `plugin`, `unsafe`, direct `os/exec`, `net/http` servers, unless the manifest says why).

Release `v1.2.0`: a git tag is enough for `go get` (the module proxy serves tags). Assets for trust: `extension.json`, `SHA256SUMS`, `SHA256SUMS.sig` (publisher key), release notes with the capability diff. The workflow: `go vet`, `go test`, `athena extension verify-source`, check `extension.json` `version` equals the tag, build against the lowest and highest supported core, attach assets.

User install, per OS (the three lines are the whole job):
```
athena extension add github.com/acme/athena-ext-mpesa@v1.2.0     # review screen, type the module path to confirm
athena build                                                      # needs Go (brew install go | winget install GoLang.Go | apt/dnf)
athena extension enable acme-mpesa --workspace acme               # runs its migrations, starts its hooks
```
One-line form: `athena build --with github.com/acme/athena-ext-mpesa@v1.2.0`. In PowerShell the commands are identical; `athena build` writes `athena.exe`.

### 20.3 Demo Pack interaction
The Demo Pack is built into the stock binary, has no `requires.extensions` and installs with `athena new`. It never needs a custom build. Its tour does not mention extensions in API 1. If an extension-backed Pack is installed without the extension, the Packs page shows the section 15 message and the Demo Pack is unaffected. The Extensions page shows "None in this build" on a stock install.

---

## 21. New blockers found in the code for extensions (rev 2)

Continues the table in section 11 (B1 to B21).

| ID | Where | Problem | Fix (Proposed) |
| --- | --- | --- | --- |
| B22 | `cmd/athena/main.go`: `package main` holds `run`, `allCommands`, `cliCommand`, `version` | A generated main in another module cannot import `package main` | Move to `internal/cli` and expose `extension/entry.Main()`; `cmd/athena/main.go` becomes `entry.Main()`. The 57 `.go` files in `cmd/athena` (tests included) move or stay as command files of `internal/cli`; one mechanical commit, `go test ./...` unchanged |
| B23 | `go.mod` `module athena-erp`; every internal package under `internal/` | External modules cannot fetch the module (no dot in first element, B1) and **cannot import `internal/...` at all** (Go rule). Extension authors would have nothing to import | The public API package. See B25 |
| B24 | `server.go:233` `hooks := lifecycle.NewRegistry()` (local); `server.go:140` literal event handler map; `workers.go:140` `defaultJobHandlers`; `gate.go:47` `procedurePolicies` package var; `rules/builtins.go` `predeclared` closed dict; `auth/principal.go:96` fixed `SystemPermissions` | No registration seam | Section 17.1: one `internal/extensions` registry read at start-up by each of these sites; each site gets a test with a fake extension. No change when the registry is empty |
| B25 | No public package exists (`pkg/` absent; verified) | What to expose, what to call it | **Proposed `extension/`** (not `pkg/athena`): it reads as `extension.Register` in author code, and `pkg/` is not used in this repository. Exposes: `APIVersion`; `Manifest`, `MustManifest`; `Register`, `Validate`; `Capabilities` and the capability structs; `Event`, `Document`, `Tx` facades; `Env` (`Records`, `Emit`, `Secret`, `Logger`, `Tracer`); `Policy` constructors; `Permission`; error helpers. Subpackages `extension/entry` (only for generated mains) and `extension/exttest`. Everything else stays under `internal/`; no type from `internal/` appears in a public signature (so internal refactors do not break authors) |
| B26 | `athena_migrations(version INT PRIMARY KEY)` (`internal/store/mariadb.go:87`) | One global number space; an extension would burn or collide with core numbers | `athena_extension_migrations (extension, version)`; `store.UpExtension` (section 17.1). Next core migration number after Packs (28) is 29 |
| B27 | `SystemMigrations()` called at `kernel.go:58`, `server.go:114`, `sysmigrations.go:1292` and `1303` | Four call sites would each need extension awareness | Add `server.AllMigrations(registry)`; keep `SystemMigrations()` as the core list; `athena migrate status|up` and the kernel open path call the combined function |
| B28 | `.gitignore` ignores `internal/webui/dist/*` | A custom build from the module download has no Desk | Same as B6, now a hard prerequisite of X6: the release tag commit contains `dist` |
| B29 | `internal/server/terms_test.go` forbids old vocabulary in source | The word "plugin" and Frappe words in UI | Use only Extension, Pack, Workspace, home in code and UI; "plugin" only in docs comparing mechanisms. Add "Extension" to the vocabulary section of AGENTS.md and ADR-0008's follow-up |
| B30 | `AGENTS.md` and `docs/architecture/record-type-and-pack-model.md` say Go hooks come from a generator that is "not implemented", and "Go behavior = trusted compiled hooks and platform invariants" | The Extension is the first actual implementation of "trusted compiled hooks" and contradicts nothing, but docs must say so | New ADR-0041 "Extensions" (Proposed) and an edit to the model doc; the generator stays open and may later emit Extension skeletons |
| B31 | ADR numbers: `docs/decisions/` already has ADR-0036 to ADR-0039 | Revision 1 proposed **ADR-0038** for Packs; that number is taken (hover card) | Packs becomes **ADR-0040**, Extensions **ADR-0041** (check the highest number again before writing) |
| B32 | Doctor, `athena migrate`, `athena workspace` assume one binary kind | Must show stock or custom and extension state | `doctor` checks listed in 17.4 and 18.3; tests in `cmd/athena/doctor_test.go` style |
| B33 | `internal/workspace/lock.go` one-Workspace lock | Delegation from stock to custom binary must run exactly once and not hold the lock itself | The stock binary delegates **before** taking the lock |

---

## 22. Slice plan additions for Extensions (rev 2) and revised order

Same rules as section 12 (own commit; `make test`, `go build ./...`, `go vet ./...`, `pnpm --dir web run typecheck`; `make generate` leaves no diff). Extension slices begin only after the Demo Pack and install flow work.

- **X1 Importable CLI (B22).** Move `cmd/athena` logic into `internal/cli`, add `extension/entry.Main()`, `cmd/athena/main.go` calls it. Verify `go test ./cmd/athena ./internal/cli`, `bin/athena help` identical (diff before and after), `scripts/e2e-cli.sh`. Risk: low, mechanical.
- **X2 Public API and registry.** `extension/` (types, `Register`, `Validate`, `APIVersion`, manifest parse, semver range via the library chosen in Q23), `internal/extensions` registry, `extension/exttest`. Tests: duplicates, namespaces, compatibility, dependency order, recover wrapper. Verify `go test ./extension/... ./internal/extensions`.
- **X3 Core seams (B24, B26, B27).** Injectable hooks, rule functions (`ext.<key>.<fn>`, pure only), event handlers, jobs, services plus policies (fail closed), permissions; migration 29 (`athena_extensions`, `athena_extension_migrations`); `store.UpExtension`; `AllMigrations`. A fixture extension in `extension/exttest/fixture` exercises each seam. Verify `go test ./internal/... ./extension/...` against MariaDB (`ATHENA_TEST_DATABASE_URL`), `TestEveryProcedureHasAPolicy` still passes, nothing changes with no extension.
- **X4 Start-up behaviour and doctor (17.4).** Compatibility check, record, enable and disable, missing-extension refusal, orphan-table report, `Pack requires.extensions` check in the Pack engine (and V13, V14). Verify tests for each state, `athena doctor` output, Pack install refusal text.
- **X5 CLI `athena extension ...` and the lock file.** add, remove, list, show, enable, disable, retire, verify, new, trust, vendor, diff; review screen; typed confirmation; static import scan. Verify `go test ./cmd/athena`, help and completion tests, `scripts/e2e-cli.sh` extended.
- **X6 `athena build`.** Needs P0-3 (rename), P0-4 (release commit containing `dist`, B28) and P0-2 (Windows). Generated main, build, verify, stock-to-custom delegation, Windows rename and spawn path. Verify an end-to-end build with the fixture extension via `replace` on macOS and Linux, and a smoke build and run on Windows (cannot be fully proven in CI without a Windows runner).
- **X7 Desk Extensions page (read-only plus enable/disable)** and notices (`extension_update`, `rebuild_required`, `extension_incompatible`, `extension_missing`); `ExtensionService` proto (or inside `PackService`), `procedurePolicies`, permission `extensions:manage`. Verify `make generate` no diff, Vitest, typecheck, 375/768/1280/1440 in both themes.
- **X8 Docs and example.** ADR-0041 (Proposed), ADR-0040 for Packs, decision log (new O- rows), `docs/architecture/overview.md`, `record-type-and-pack-model.md`, README, AGENTS.md vocabulary, an author guide `docs/guides/writing-an-extension.md`, and a sample repository layout under `examples/athena-ext-example` (its own `go.mod`, so `go test ./...` in the core stays unchanged). Verify docs build commands copy-paste on a clean clone.
- **P4 additions (updates).** **P4-8** extension entries in the update checker and index (`kind: extension`, `coreApi`). **P4-9** `athena extension update`, `rebuild_required` detection, `athena build --rollback`, `.prev` files. **P4-10** "Rebuild and prepare" for core updates with a custom binary (19, steps 2 to 4). **P4-11** (later, behind Q25) Desk-driven rebuild.

**Revised build order (rev 2):** P0-1, P0-2, **P1-1 to P1-6** (Pack engine and Demo Pack install), **P2-1 to P2-6** (tour), **P0-3 (module rename), P0-4 (release automation, `dist` in the tag)**, **X1 to X8**, P3, P4 (P4-1 to P4-7, then P4-8 to P4-10). The Demo Pack and install flow still come first. P0-3 and P0-4 move ahead of the extension slices (in revision 1 they waited for the first public release) because X6 builds from the core as a fetched module, and because an extension author's `go.mod` needs the public module path. If the sponsor wants public install commands sooner, P0-3 and P0-4 can move even earlier; the extension slices do not block anything in P1 or P2.

---

## 23. What changed from the previous report version

1. **Header and status.** Revision 2, date 2026-12-03, base `166d6cf`. New status word "Decided (sponsor)" for mapping A and "support code-carrying apps" (C). The note that the report was written from scratch is replaced.
2. **Section 0 rewritten.** One page: Pack = app = declarative, Extension = code app, Workspace = site; mechanism (2) stated as Proposed; trust tiers; updates with rebuild; build order and next decision.
3. **New sections 15 to 22:** concept map v2 with `requires.extensions` and the install-time check and message (15); three mechanisms compared (16); extension model with the real seams found in code, API sketch, manifest, versioning, migration ownership, lifecycle, uninstall and missing-from-build handling (17); build and install with `athena extension ...`, `athena build --with`, stock versus custom, per-OS notes, `athena.extensions.lock`, reproducible builds and the trust model (18); updates for extensions and the staged core update with a custom binary (19); publishing a Pack and an Extension, layouts, `go.mod`, manifest, assets, per-OS commands, Demo Pack interaction (20); new blockers B22 to B33 (21); extension slices X1 to X8, P4-8 to P4-11, revised order (22).
4. **Corrected from revision 1.** The Packs ADR number is **0040**, not 0038 (ADR-0038 and ADR-0039 exist). Section 10 updated. 
5. **Edits in sections 1 to 14.** 2.3 gets a confirmation paragraph; 6.1 notes custom builds are not installed by Homebrew; 7 states Pack `requires.extensions` states; 8.7 points to section 19 for custom binaries; 9 has two trust tiers; 10 ADR numbers; 11 points to section 21; 12 build order points to section 22; 13 adds Q17 to Q26; 14 is now a pointer and sources moved to section 24.
6. **Validator.** V13 and V14 added (extension requirements and `ext.*` calls).
7. **Open questions.** Q17 (confirm mechanism 2), Q18 to Q26 added with recommended answers.
8. **Unchanged evidence.** The Frappe research, the sample split, the Demo Pack tour design, the update safety model, and blockers B1 to B21 are kept as they were, except the ADR number.

---

## 24. Sources
Frappe (fetched, read as data): [What are Benches](https://docs.frappe.io/cloud/what-are-benches-and-bench-groups), [Sites](https://docs.frappe.io/framework/user/en/basics/sites), [Apps](https://docs.frappe.io/framework/user/en/guides/basics/apps), [bench migrate](https://docs.frappe.io/framework/user/en/bench/reference/migrate), [bench commands](https://github.com/frappe/bench/blob/develop/docs/commands_and_usage.md), [Updating a Bench](https://docs.frappe.io/cloud/benches/updating_a_bench), [Update an app or site on a private bench](https://docs.frappe.io/cloud/sites/how-to-update-an-app-site-on-a-private-bench), [Public Bench Update Schedule](https://docs.frappe.io/cloud/public-bench-update-schedule), [In Place Updates](https://docs.frappe.io/cloud/in-place-updates), [`change_log.py`](https://raw.githubusercontent.com/frappe/frappe/develop/frappe/utils/change_log.py), threads [121556](https://discuss.frappe.io/t/frappe-cloud-confusion-about-benches-sites-and-custom-apps/121556), [144049](https://discuss.frappe.io/t/app-install-in-site-vs-in-bench/144049), [50486](https://discuss.frappe.io/t/difficulty-understanding-sites-and-apps-in-erpnext/50486), [90327](https://discuss.frappe.io/t/erpnext-patching-updates/90327), [46997](https://discuss.frappe.io/t/fyi-how-to-turn-off-update-nag-screens-in-both-v10-and-v11/46997/8). Rev 2 additions: [xcaddy README](https://github.com/caddyserver/xcaddy) (build Caddy with `--with <module>[@version]`, generated main, pass-through of `GOOS`/`GOARCH`), [Go `plugin` package source](https://github.com/golang/go/blob/master/src/plugin/plugin.go) (supported only on Linux, FreeBSD and macOS; needs identical toolchain, flags and dependencies). Windows executable replacement: [Go issue 21997](https://github.com/golang/go/issues/21997). Content was rephrased for compliance with licensing restrictions.

Not verified: the exact in-desk wording of Frappe's update popup (the code builds it from release data; I read the logic, not a rendered screen), and GitHub's current rate-limit numbers (stated from memory; check before relying on them).

Repository evidence: `internal/sample/{sample,apply,update}.go`, `sample/sampledata.go`, `sample/event-management/**`, `internal/server/{record_types,sysmigrations,gate,view_scope}.go`, `internal/jobs/disposal.go`, `internal/workspace/{lock,create,workspace}.go`, `cmd/athena/{main,doctor,migrate,sample}.go`, `internal/notifications/`, `internal/auth/principal.go`, `internal/webui/ui.go`, `web/src/routePaths.ts`, `web/src/pages/{registry.ts,PacksPage.vue}`, `web/src/components/shell/`, `docs/decisions/decision-log.md`, `docs/architecture/record-type-and-pack-model.md`, `AGENTS.md`, `.gitignore`, `Makefile`, `go.mod`, `buf.gen.yaml`. One command was run: `GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/athena` (failed in `internal/workspace/lock.go`, as reported).
