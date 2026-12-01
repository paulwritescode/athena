package sample

import (
	"context"
	"fmt"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/server"
)

// SeedEventManagement is the Circle Space seed: two events, about 120
// guests with invitations and RSVPs, catering, vendors, rentals, stock,
// invoices and payments, all saved through RecordService so validation,
// hooks and posting run exactly as for a person. Fixed data and fixed
// generation formulas make every apply produce the same content, apart from
// ids and timestamps. It checks its own counts before it returns.
func seedWorkspace(ctx context.Context, k *server.Kernel, s *Sample) (Counts, int, int, error) {
	sd := &seeder{k: k, ctx: ctx, m: s.Masters, ids: map[string]string{}, counts: Counts{}}
	sd.ruleSet = s.Rules
	if err := sd.readVAT(); err != nil {
		return nil, 0, 0, err
	}
	for _, r := range s.Seed.Records {
		if err := sd.apply(r); err != nil {
			return sd.counts, sd.rules, sd.lists, err
		}
	}
	if err := sd.guests(s.Seed.Names); err != nil {
		return sd.counts, sd.rules, sd.lists, fmt.Errorf("guests: %w", err)
	}
	if err := sd.verify(); err != nil {
		return sd.counts, sd.rules, sd.lists, err
	}
	// Builder Rules and lists come last: the seed itself is not held to
	// them, and the lists have records to show from the first minute.
	if err := sd.saveBuilderRules(s.Rules); err != nil {
		return sd.counts, sd.rules, sd.lists, err
	}
	if err := sd.saveLists(s.Lists); err != nil {
		return sd.counts, sd.rules, sd.lists, err
	}
	return sd.counts, sd.rules, sd.lists, nil
}

// verify lists every seeded Record Type and checks the stored count equals
// what the seed created, and that the headline figures hold.
func (s *seeder) verify() error {
	for key, want := range s.counts {
		got, err := s.stored(key)
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("seed check: %s holds %d records, the seed created %d", key, got, want)
		}
	}
	if s.counts["event"] != 2 || s.counts["guest"] != guestTotal || s.counts["rsvp"] != guestTotal {
		return fmt.Errorf("seed check: want 2 events and %d guests with RSVPs, got %d events, %d guests, %d RSVPs", guestTotal, s.counts["event"], s.counts["guest"], s.counts["rsvp"])
	}
	return nil
}

// stored counts one Record Type's records, following the paging cursor. A
// child type lists by parent, so its count is summed over its parents.
func (s *seeder) stored(key string) (int, error) {
	types, err := s.k.RecordTypes.ListRecordTypes(s.ctx, &athenav1.ListRecordTypesRequest{})
	if err != nil {
		return 0, err
	}
	for _, t := range types.GetRecordTypes() {
		if t.GetKey() == key {
			return int(t.GetRecordCount()), nil
		}
	}
	return 0, fmt.Errorf("seed check: Record Type %q is not saved", key)
}
