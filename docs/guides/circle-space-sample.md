# Circle Space sample Workspace

Status: implemented on `feat/f5-sample` (F5), not yet on `main`. Date: 2026-11-29.

`athena new "Circle Space" --sample event-management` creates a Workspace and fills it with Circle Space Ltd, an invented Kenyan event-management company. Everything is saved through the kernel's own services (Record Types, Records, Ledger, Rules, Lists), the same entry points the CLI and the Desk use. Nothing is written with direct SQL, and nothing is added to the platform shell or to any other Workspace.

## What it holds

- **Pack metadata:** "Event Management" with six modules: Events, Guests and RSVP, Catering, Vendors and Rentals, Inventory, Billing. The metadata lives in `sample/event-management/pack.json`; nothing stores it in the database until C3 Pack install lands (follow-up: convert the sample to an installable Pack).
- **Record Types:** 33, including child lines (event schedule, recipe, menu, seat assignment, order, receipt, issue and invoice lines). Guest and RSVP carry the Z4 lifetime block (guest class, anonymise 90 days on) through the internal `SaveRecordTypeWithLifetime` helper, because the ConnectRPC contract cannot express lifetimes yet.
- **Ledger masters (Z1):** KES base currency, FY 2026 with twelve monthly periods in book `main`, an IFRS for SMEs style chart with M-Pesa, bank and petty cash accounts, an `event` dimension, unit families (kg, l, each) and the `vat_standard_rate` setting as the exact decimal text `"0.16"`.
- **Seed:** two Nairobi events (Zuri Tech product launch at Riverside Garden Pavilion, done; Kamau and Wanjiru wedding reception at Karen Hills Gardens, confirmed), 120 invented guests with invitations, RSVPs, parking passes and seating, two caterers, eight vendors (DJs, MCs, photographer, decorator, sound, band), six rental items with bookings, two purchase orders and goods receipts, one stock issue, four sales invoices, two purchase invoices and five payments (M-Pesa, bank and cash).
- **Posting Rules:** sales invoice, purchase invoice and payment post to the books; goods receipts and the stock issue move stock at weighted average cost. Payments are recorded only; nothing talks to M-Pesa or a bank.

Every seeded figure is exact decimal text: the seed loader refuses a JSON number. Invoice line VAT is worked out from the ledger's `vat_standard_rate` setting at apply time, and the posting Rules only add up what the lines carry. Every guest, client and vendor name is invented.

### Applying twice

A sample applies only to a new, empty Workspace. `--sample` with a name that already exists fails like any `athena new`, and the applier refuses a Workspace that already holds Record Types or ledger masters. There is no `--force`. Two applies of the sample to two fresh Workspaces give the same content apart from ids and timestamps; `TestApplyIsDeterministic` checks it.

### Personal data

The RSVP holds consent before any dietary need or allergy note: in the seed every such answer carries `consent_given` and `consent_on`, and guests who have not answered hold no notes. Guest and RSVP rows carry the Z4 lifetime. Anonymisation itself needs field markers beta does not have, so the disposal job reports those rows as exceptions until markers land (ADR-0033).

## Rules and lists

Builder Rules (condition trees, no Starlark; F4):

| Rule | Record Type | Stops a save when |
| --- | --- | --- |
| A yes needs a diet answer and parking details | RSVP | the answer is yes and the dietary need is empty, or parking is needed with no vehicle registration |
| Expected guests fit the venue | Event | expected guests are more than `venue.capacity` (Link hop plus field compare) |
| The meal choice must not hold the guest's allergen | RSVP | the dietary need equals `meal_choice.allergen` (Link hop plus field compare) |

The seed is saved before these Rules, so its deliberate gaps stay visible: some yes answers have no dietary need, and two nut-allergy guests are booked on the cashew-crusted tilapia. Saving one of those rows again asks for the fix.

Saved lists (Reports page): "RSVP yes, details missing", "Invited, not responded" and "Day-of schedule send". The day-of list ships an audience rule, "Guests who have not responded do not get the day-of schedule" (`response is not invited`), in `sample/event-management/lists/lists.json`. Lists cannot store an audience, so pick it in the send sheet's Audience exclusion builder; `QueueMessages` takes it as `audience_tree`. Nothing sends in beta: rows are queued.

## Reports

Athena has no report engine and this sample does not add one. Each report below is either a saved list the applier creates or a documented flow over what the Desk and CLI already show.

| Report | How | Seed result |
| --- | --- | --- |
| Guest list by RSVP | Saved lists "Guest list: yes", "Guest list: no", "Guest list: maybe" and "Invited, not responded" | The four lists add up to 120 guests |
| Dietary summary | Saved list "Dietary needs (consent given)"; sort by the Dietary need column to group | Only answers with consent appear |
| Ingredient needs vs stock, shortfall list | Documented flow (the kernel has no join over menus, recipes and stock): for each dish on the event's menu, multiply each recipe line by the menu's servings, add up by ingredient, then compare with `athena stock balance --company circle_space --book main` | Wedding: short 6 kg of tilapia (20 kg needed, 14 kg in stock) and 1 kg of beef (5 kg needed, 4 kg in stock) |
| Stock movements | Documented flow: `athena stock ledger --company circle_space --book main` lists every receipt and issue with quantity and value | One row per receipt line (two receipts) and per issue line (one issue to the launch) |
| Event P&L | Saved lists per event: "Launch: sales invoices", "Launch: vendor bookings", "Launch: rental bookings" and the Wedding set. Income and food-cost ledger lines carry the `event` dimension, so a later ledger report by dimension can total them; Athena has no such report yet | Launch income 635,000.00 and wedding income 495,000.00, net of VAT |
| Unpaid invoices | Documented flow: `athena settle open-items --company circle_space --book main --party-type client --party-id <client id>`; the saved list "Invoices due before the wedding" lists the invoices to check | Launch balance 154,200.00 and wedding catering 242,200.00 are open |

The shortfall and unpaid figures are checked by `internal/sample` tests (`TestSampleReports`, `TestSeedContents`).

## Public RSVP pages

Each invitation gets a signed link to a public page where the guest answers yes, no or maybe, says how many guests come along, picks a dietary need, adds allergy notes and asks for parking. The page asks for consent before it saves a dietary need marked as health data or any health note. The event page shows the date and venue to everyone with the link, and the schedule only once the answer is yes. The pages are never indexed or cached.

```sh
athena secrets save --key rsvp_links --ref rsvp_links --workspace circle_space
athena secrets rotate --key rsvp_links --from rsvp.key --key-dir ~/athena-keys --workspace circle_space
ATHENA_SECRETS_DIR=~/athena-keys athena run --workspace circle_space
athena rsvp link <invitation-id> --key-dir ~/athena-keys --workspace circle_space
```

`rsvp.key` holds 32 random bytes and stays outside the Workspace. The link expires at the end of the event's start day unless `--expires` names an earlier day, so links can only be issued for events still to come. The seed's dates are fixed for determinism: the launch (22 October 2026) is over, and once the wedding (12 December 2026) has passed no seeded invitation can get a link. The scheme and its tamper, replay and revocation rules are in the ADR-0030 amendment of 2026-11-29. Like the rest of sign-in, these pages are for loopback use until hosting is decided (O-008).

## Checkpoint walkthrough

`.agents/tasks/beta-f5/walkthrough-scenario.js` runs through the shared browser harness, once per theme: it creates a throwaway home, runs `athena new --sample event-management`, registers and rotates the `rsvp_links` key, issues a link for a wedding guest who has not answered, starts `athena run` on the sample Workspace, signs in as its administrator, and screenshots the RSVP and sales invoice records, Reports, Rules and Ledger setup at 1280 and 375 px. It then opens the public event page (no schedule yet), the RSVP form, a yes with a health-data dietary need and no consent (refused), the same with consent (saved), the event page with its schedule, and a tampered link (refused, noindex). Run on 2026-11-29: both themes passed with no page errors.

Known Desk gaps the walkthrough shows: RSVP and Invitation rows read "Untitled" in the list because a Link field cannot be a label field, and the Reports page opens on the first Record Type (Caterer), so the sample's lists show once you pick RSVP or open the RSVP records, where they appear as chips.

## Follow-ups

- Convert the sample to an installable Pack when C3 lands.
- Let a Link field (the guest) label a Record such as an RSVP or Invitation, so the Desk stops showing "Untitled".
- Signed-link review for hosted use (O-008) before any guest outside the machine opens a link.
- Ledger report by dimension (event P&L) and a menu-needs report: kernel features, not sample work.
