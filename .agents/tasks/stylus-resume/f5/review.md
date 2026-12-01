# Circle Space sample Workspace with signed-link RSVP pages (F5)

Six slices on `feat/f5-sample` add `athena new --sample event-management`, which applies a Kenyan event-management Pack (33 Record Types, KES ledger masters, 2 events, 120 invented guests, invoices, payments, stock) through the kernel's save paths. It also adds builder Rules, saved lists and a reports guide, plus public `/rsvp/{token}` pages on the D3 routes. Links are HMAC-SHA256 signed with the `rsvp_links` secrets key. The one write goes through `recordService.UpdateRecord`. The lifetime setter (`SaveRecordTypeWithLifetime`) is internal only, and the diff has no `proto/`, `gen/` or `web/` changes.

Watch for: Z4 anonymisation is not what the brief's binding addition asked for. The trigger is "90 days after creation", not "90 days after the event ends", and anonymisation reports exceptions until field markers exist (confirmed, disclosed in the guide and `lifetimes.json`). The public handler builds its own lifecycle registry apart from the kernel's (likely).

**Verdict**: APPROVED

## High-level view

The sample lives under `sample/event-management/` and `internal/sample/`. The applier refuses a non-empty Workspace and saves everything through RecordType, Record, Ledger, Rule and List services. Two small internal Kernel methods fill gaps the RPC contract has: `SaveUoMFamily` and `SaveRecordTypeWithLifetime`. Neither has an RPC, a proto field or a `procedurePolicies` entry, and both require the Build or Ledger-write permission.

The RSVP link binds a token to one invitation, one Workspace and one expiry. It verifies in constant time before any read, and all failures give the same 404 page, except expiry, which gives 410. A guest's answer goes through the normal record save with an optimistic revision, so replays cannot overwrite a later answer. Consent is enforced server-side before dietary or health data is stored.

Money is exact decimal text and VAT comes from the ledger `vat_standard_rate` setting. The only literals are Rule fixtures (`116000`), and no eTIMS text appears anywhere. Z4 is carried by the lifetime block, with the limits above.

## Issues (4)

<details>
<summary>Issues (4)</summary>

1. **Z4 trigger differs from the brief** (confirmed, non-blocking) — the brief says anonymise 90 days after the event ends. Retention triggers allow only `created` or `updated` (`attributes.go:176`), so the sample uses creation, and the guide's wording "anonymise 90 days on" does not say so. State "90 days after creation, not event end" in the guide and log an L3 follow-up for an event-end trigger.
2. **Anonymisation is not effective yet** (confirmed, non-blocking) — disposal reports Guest and RSVP rows as exceptions until field markers exist. This is disclosed. Keep it on the follow-up list, and do not describe the sample as Z4-compliant.
3. **Separate lifecycle registry in the public handler** (likely, non-blocking) — `newPublicHandler` registers Rules and durable events on a new registry, so any hook added to `Kernel.Hooks` later would not run for RSVP saves. Share the kernel's registry when practical.
4. **Link is a bearer capability until expiry** (confirmed, by design) — anyone holding the URL can change the answer until the event's start day. Revision checks stop only stale replays. The guide should say so, and links should go only to the invited guest.

</details>

<details>
<summary>Details</summary>

## Internal-only lifetime setter and UoM entry point

`SaveRecordTypeWithLifetime` runs the same journaled `saveOne` path as a normal save under the schema lock. It checks `requireSystem(PermissionBuild)`, refuses a parent save and validates the block. `git diff main --stat` shows no `proto/`, `gen/` or `web/` paths, and the new Kernel methods and the CLI `rsvp link` add no RPC procedure. The `procedurePolicies` rule is therefore not triggered, and the e2e script shows `rsvp link` is operator-only. `cmd/athena` changes (the `--sample` flag, `rsvp.go`) are the master-approved ones, and the README/help agreement test was recorded as passing.

## Z4 retention and consent

The lifetime blocks on `guest` and `rsvp` use `profile: guest-90d`, `retentionTrigger: created`, `disposalAction: anonymise`. See issues 1 and 2. Consent is enforced in `rsvpSubmit`. A dietary option marked `needs_consent`, or any allergy note, is saved only with the consent box. Without it nothing is written and the form asks again. `consent_on` is cleared when consent is withdrawn. The seed carries consent before any dietary or health answer, with invented names.

## Signed RSVP link

```
/rsvp/v<ver>.<invitation uuid>.<expiry unix>.<b64 MAC>
MAC = HMAC-SHA256(key[ver], "athena-rsvp-v1" 0 workspaceID 0 invitation 0 expiry)
```

Tampering with the invitation, expiry or Workspace changes the MAC, and `hmac.Equal` compares it before any read. The version is looked up through `secrets.KeyForVersion`, so revoked versions refuse and retired ones still verify. The domain tag separates it from other key uses. Issuance caps expiry at the end of the event's start day (UTC). With no key directory configured, every link answers "not valid". The tests cover tamper, expiry, rotation and revocation, consent, replay, cross-origin posts, schedule gating and issuance. No request path is logged, and no otel HTTP instrumentation records the token URL. Pages send `noindex`, `no-store`, and robots disallows `/rsvp/`. The Referrer-Policy was deliberately left at same-origin after the walkthrough found that `no-referrer` broke the form post. See issue 4 for the bearer-link nature.

## Registry split in the public handler

The handler constructs `recordService` with a fresh `lifecycle.NewRegistry()`, registering only `registerRules` and `registerDurableEvents`. Today this matches `OpenKernel`, so behavior is the same. See issue 3.

## Exact decimals, VAT and no eTIMS

`seed.go` reads `vat_standard_rate` from the sample's ledger masters and fails if it is absent. The masters store it as an exact decimal string. The only hard-coded money literals are Rule fixture values. A grep for `etims` over `sample/`, `internal/sample` and the guide finds nothing.

## Rules, lists and reports

There are three builder validations (RSVP yes needs diet and parking, headcount against `doc.venue.capacity` through a hop and field compare, and the allergen clash using F4 field compare), plus three lists. The day-of audience excludes non-responders, with RSVP carrying its own guest and event links because lists refuse hops. The guide says per report whether it is a saved list or a Desk/CLI flow. Tests check the wedding shortfall, the event-dimension income and that the RSVP lists add up to 120.

## Test coverage

Results recorded in the commit messages: gofmt and vet clean, affected packages green on MariaDB, and the two-theme browser walkthrough with 0 page errors. The F7 e2e passed 138 of 138. Slice 5's docs-only edits landed after its test run. Not tested: the Z4 disposal run against the sample (it would report exceptions), and the sample's apply-twice determinism claim was not seen in the recorded results beyond the seed tests.

</details>

<details>
<summary>File map</summary>

Full diff: `git -C /Users/iampaulking/projects/duchess/athena-erp-f5 diff main`.

- `sample/event-management/**`: Pack, 33 Record Types, ledger masters, Rules, lists, seed
- `internal/sample/**`: applier, seed, Rules and lists wiring, tests
- `cmd/athena/{main,sample,rsvp}.go`: `--sample` and `rsvp link`
- `internal/server/public_rsvp.go`, `public/*.html`, `public.go`: RSVP routes and templates
- `internal/server/record_type_lifetime.go`, `kernel_uom.go`, `kernel.go`, `access.go`, `request.go`: internal helpers and public actor
- `docs/**`, `README.md`, `scripts/e2e-cli.sh`: guide, ADR-0030 amendment, decision log, e2e
</details>
