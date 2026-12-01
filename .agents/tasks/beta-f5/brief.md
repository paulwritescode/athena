# Brief: F5 Circle Space sample Workspace (Muse)

Worktree/branch: assigned by the master at dispatch (fresh tree off latest main).
Lane L4 after F4 merges — master orders the start, do not start early.
Read: tasks.md F5; `.agents/stylus/night-shift-orders.md` F5 (Circle Space spec);
ADR-0030 (public pages); F4 design + ADR-0034 (builder conditions, lists);
Z1 Kenya masters (decision log); `cmd/athena/main.go` newCommand (the `--sample`
flag lands there); D3 public routes in `internal/server`.

What: `athena new "Circle Space" --sample event-management` creates a full
Kenyan event-management test company (Pack "Event Management": Events,
Guests+RSVP, Catering, Vendors+Rentals, Inventory, Billing), managed only
through Athena. Never seeded into the platform shell or other Workspaces.

Hard constraints (Stylus-ordered, binding):
1. No domain data in the platform shell. Sample lives under `sample/
   event-management/` (+ applier package `internal/sample/`), applied ONLY by
   `athena new --sample event-management`, through the kernel's save paths
   (RecordType/Record/Ledger/Rule/List services — the same Go entry points the
   CLI and tests use), NEVER direct SQL.
2. C3 Pack install is not built: ship a sample applier now; convert to an
   installable Pack when C3 lands (record the conversion as a follow-up).
3. Prefilled F4 rules as BUILDER conditions (not Starlark): 'RSVP yes but
   missing diet or parking'; 'invited but not responded' (excluded from the
   day-of schedule send as an audience rule per the F4 design); 'headcount over
   venue capacity' (Link hop doc.event.venue.capacity). 'Allergen clash'
   needs F4 field-to-field compare: use it if merged, else mark PENDING in the
   report and ship the rule without it.
4. Kenyan data: KES books, 16% VAT, M-Pesa/bank/cash payments, Nairobi venues,
   ~120 guests across 2 events (corporate launch + wedding).
5. Public RSVP page per invitation via signed link + event page whose schedule
   shows only to yes-RSVPs, on D3 routes (ADR-0030 constraints hold: fixed
   projections, noindex rules, no Desk breakage).

Acceptance→slice mapping (every line):
- Record Types list (Client … Payment, ~30 incl. child lines) + Pack metadata
  (name, modules) → slice 1.
- `--sample` flag + applier skeleton (services wiring, idempotent apply,
  `--sample` on existing Workspace refuses) → slice 1.
- Kenya ledger masters (Z1) → slice 1 (masters must exist before seed posts).
- Seed: 2 events, ~120 guests (+ states/dietary), caterers/DJs/MCs, rentals,
  stock, invoices/payments → slice 2 (deterministic: fixed seed, same data
  every apply; verifies counts after apply).
- F4 rules prefilled (4 rules per (3)) + F4 lists (RSVP-yes-missing-details
  live list, day-of audience with exclusions) → slice 3.
- Reports (guest list by RSVP, dietary summary, ingredient needs vs stock +
  shortfall list, stock movements, event P&L, unpaid invoices) → slice 4, as
  saved lists/F4 where the kernel supports them, else documented Desk flows
  (say which per report; no parallel report engine).
- Signed-link RSVP page + gated event schedule page → slice 5 (D3 routes;
  signed-link scheme reviewed for tampering/replay; no session needed).
- Docs (README sample section, decision log) + checkpoint browser walkthrough
  (apply → Desk → reports → public pages, both themes) → slice 6.

Slices (report each: say master "F5 SLICE n: PASS/BLOCKED <one line>"; rebase
on main before each PASS):
1. Record Types + Pack metadata + masters + `--sample` skeleton (defined above).
2. Seed data (defined above).
3. Rules + lists (defined above).
4. Reports (defined above).
5. Public pages (defined above).
6. Docs + walkthrough (defined above).

Files: `sample/event-management/` (new) + `internal/sample/` (new) + `--sample`
flag in newCommand + F4/D3 read-only use. Touching `cmd/athena` beyond the flag
needs master's GO (F7 owns the menu; run F7's README-agreement test after the
flag lands). NOT allowed: platform-shell seeding, direct SQL, App.vue, proto
(unless a gap forces it — ask first).

Rules: batch conventions; deterministic apply (N applies of the same sample
give byte-identical Workspace content modulo ids/timestamps — test it);
idempotent CLI (refuse or `--force`, decided in slice 1 and documented); no
Record values in spans; telemetry off unless set. Throwaway DBs + fake HOME.
Full suites/browser only through .agents/bin/suite; package tests direct.
Commit on the assigned branch; never merge/push/spawn.

Checks per slice: gofmt/build/vet, affected or full suite where it applies,
apply-from-scratch test on a fresh Workspace per slice (slice 1+), browser
pass for slices 5–6.

## Stylus additions (2026-11-25 03:23)

- Personal data (Z4, Kenya Data Protection Act 2019): the RSVP page asks consent before saving dietary or health notes, and the sample Guest/RSVP Record Types carry the Z4 lifetime (anonymise 90 days after the event ends) through the C2 lifetime blocks. Seed names are invented, never real people.
- KRA eTIMS e-invoicing stays out (Z1); invoices say so nowhere and pretend nothing.
- Every seeded amount is exact decimal through the kernel (no floats in seed files); VAT lines use the ledger tax setting, not hard-coded 16 % maths in the applier.
- The public RSVP signed link: HMAC with a key from the secrets service (C2), expiry, single invitation scope, constant-time compare; a reviewer checks tampering and replay.
