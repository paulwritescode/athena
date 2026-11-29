package sample

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/server"
)

func str(v string) *athenav1.FieldValue {
	return &athenav1.FieldValue{Kind: &athenav1.FieldValue_StringValue{StringValue: v}}
}

func count(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	n, err := strconv.Atoi(scalar(t, db, query))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// listRun runs a saved list by name and returns how many records it holds.
func listRun(t *testing.T, k *server.Kernel, ctx context.Context, name string) (id string, matched int) {
	t.Helper()
	for _, recordType := range []string{"rsvp", "sales_invoice", "vendor_booking", "rental_booking"} {
		listed, err := k.Lists.ListLists(ctx, &athenav1.ListListsRequest{RecordTypeKey: recordType})
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range listed.GetLists() {
			if l.GetName() != name {
				continue
			}
			token := ""
			for {
				res, err := k.Lists.RunList(ctx, &athenav1.RunListRequest{Id: l.GetId(), PageSize: 200, PageToken: token})
				if err != nil {
					t.Fatal(err)
				}
				matched += len(res.GetRecords())
				if token = res.GetNextPageToken(); token == "" {
					return l.GetId(), matched
				}
			}
		}
	}
	t.Fatalf("list %q is not saved", name)
	return "", 0
}

func TestSampleRulesAndLists(t *testing.T) {
	k, ctx, db, _ := applied(t)
	s, err := Load(EventManagement)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("builder Rules are enabled and compiled", func(t *testing.T) {
		got, err := k.Rules.ListRules(ctx, &athenav1.ListRulesRequest{})
		if err != nil {
			t.Fatal(err)
		}
		builder := map[string]bool{}
		for _, r := range got.GetRules() {
			d := r.GetDefinition()
			if !d.GetEnabled() {
				t.Errorf("Rule %s is not enabled", d.GetKey())
			}
			if d.GetConditionTree() != "" {
				builder[d.GetKey()] = true
				if d.GetSource() != "" || d.GetConditionExpr() == "" {
					t.Errorf("builder Rule %s must hold a tree and its compiled expression, no Starlark", d.GetKey())
				}
			}
		}
		for _, key := range []string{"rsvp_yes_complete", "event_within_capacity", "rsvp_no_allergen_clash"} {
			if !builder[key] {
				t.Errorf("builder Rule %s is missing", key)
			}
		}
	})

	t.Run("missing details list matches the data", func(t *testing.T) {
		want := count(t, db, `SELECT COUNT(*) FROM p_workspace__rsvp WHERE response = 'yes' AND (dietary IS NULL OR (needs_parking = 1 AND (vehicle_registration IS NULL OR vehicle_registration = '')))`)
		if want == 0 {
			t.Fatal("the seed leaves no yes answer incomplete, so the list has nothing to show")
		}
		if _, got := listRun(t, k, ctx, "RSVP yes, details missing"); got != want {
			t.Fatalf("list shows %d, the data holds %d", got, want)
		}
	})

	t.Run("invited but not responded", func(t *testing.T) {
		want := count(t, db, `SELECT COUNT(*) FROM p_workspace__rsvp WHERE response = 'invited'`)
		if _, got := listRun(t, k, ctx, "Invited, not responded"); got != want || want == 0 {
			t.Fatalf("list shows %d, the data holds %d", got, want)
		}
	})

	t.Run("day-of send excludes guests who have not responded", func(t *testing.T) {
		var audience *ListAudience
		for _, l := range s.Lists {
			if l.Name == "Day-of schedule send" {
				audience = l.Audience
			}
		}
		if audience == nil {
			t.Fatal("the day-of list ships no audience rule")
		}
		id, matched := listRun(t, k, ctx, "Day-of schedule send")
		invited := count(t, db, `SELECT COUNT(*) FROM p_workspace__rsvp WHERE response = 'invited'`)
		res, err := k.Lists.QueueMessages(ctx, &athenav1.QueueMessagesRequest{Id: id, Channel: "message", AudienceTree: string(audience.Tree), DryRun: true, MaxRecipients: 500})
		if err != nil {
			t.Fatalf("queue dry run: %v", err)
		}
		if int(res.GetExcluded()) != invited || int(res.GetTotal()) != matched {
			t.Fatalf("dry run: total %d excluded %d, want total %d excluded %d", res.GetTotal(), res.GetExcluded(), matched, invited)
		}
	})

	t.Run("a yes without a dietary answer is refused", func(t *testing.T) {
		id := scalar(t, db, `SELECT id FROM p_workspace__rsvp WHERE response = 'invited' LIMIT 1`)
		_, err := k.Records.UpdateRecord(ctx, &athenav1.UpdateRecordRequest{RecordTypeKey: "rsvp", Id: id, ExpectedRevision: 1, Values: map[string]*athenav1.FieldValue{"response": str("yes")}})
		if err == nil || !strings.Contains(err.Error(), "Choose a dietary need") {
			t.Fatalf("err = %v, want the dietary message", err)
		}
	})

	t.Run("expected guests over the venue capacity are refused", func(t *testing.T) {
		id := scalar(t, db, `SELECT id FROM p_workspace__event WHERE name LIKE 'Kamau%'`)
		_, err := k.Records.UpdateRecord(ctx, &athenav1.UpdateRecordRequest{RecordTypeKey: "event", Id: id, ExpectedRevision: 1, Values: map[string]*athenav1.FieldValue{"expected_guests": str("121")}})
		if err == nil || !strings.Contains(err.Error(), "more than the venue holds") {
			t.Fatalf("err = %v, want the capacity message", err)
		}
		if _, err := k.Records.UpdateRecord(ctx, &athenav1.UpdateRecordRequest{RecordTypeKey: "event", Id: id, ExpectedRevision: 1, Values: map[string]*athenav1.FieldValue{"expected_guests": str("120")}}); err != nil {
			t.Fatalf("a full house of 120 must pass: %v", err)
		}
	})

	t.Run("a meal with the guest's allergen is refused", func(t *testing.T) {
		var clash, rev string
		err := db.QueryRow(`SELECT r.id, r.revision FROM p_workspace__rsvp r JOIN p_workspace__dietary_requirement d ON d.id = r.dietary
			JOIN p_workspace__dish m ON m.id = r.meal_choice WHERE d.name = 'Nut allergy' AND m.name = 'Cashew-crusted tilapia' LIMIT 1`).Scan(&clash, &rev)
		if err != nil {
			t.Fatalf("find a nut-allergy RSVP on the cashew dish: %v", err)
		}
		revision, _ := strconv.ParseInt(rev, 10, 64)
		// The seed holds a clash on purpose, so an unrelated save of that
		// row is stopped until the dish is changed.
		_, err = k.Records.UpdateRecord(ctx, &athenav1.UpdateRecordRequest{RecordTypeKey: "rsvp", Id: clash, ExpectedRevision: revision, Values: map[string]*athenav1.FieldValue{"plus_ones": str("2")}})
		if err == nil || !strings.Contains(err.Error(), "allergic") {
			t.Fatalf("err = %v, want the allergen message", err)
		}
		safe := scalar(t, db, `SELECT id FROM p_workspace__dish WHERE name = 'Grilled tilapia'`)
		if _, err := k.Records.UpdateRecord(ctx, &athenav1.UpdateRecordRequest{RecordTypeKey: "rsvp", Id: clash, ExpectedRevision: revision, Values: map[string]*athenav1.FieldValue{"meal_choice": str(safe)}}); err != nil {
			t.Fatalf("moving the guest to the nut-free dish must pass: %v", err)
		}
	})
}
