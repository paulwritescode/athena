package server

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
)

func requireLifetime(t *testing.T, what string, got Lifetime) {
	t.Helper()
	if !reflect.DeepEqual(got, guestLifetime()) {
		t.Fatalf("%s lifetime = %+v, want %+v", what, got, guestLifetime())
	}
}

// guestLifetime is the Z4 block the Circle Space sample carries on its
// Guest and RSVP types: guest rows anonymise 90 days after creation.
func guestLifetime() Lifetime {
	return Lifetime{Profile: "guest-90d", RetentionTrigger: "created", RetentionClass: "guest", DisposalAction: "anonymise"}
}

func guestTypeRequest() *athenav1.SaveRecordTypeRequest {
	return &athenav1.SaveRecordTypeRequest{RecordType: &athenav1.RecordType{
		Key:   "guest",
		Label: "Guest",
		Fields: []*athenav1.RecordTypeField{
			{Key: "full_name", Label: "Full name", Type: "Text", Required: true},
		},
	}}
}

// TestSaveRecordTypeWithLifetimeStoresTheBlock proves a fresh Guest type
// saved with the Z4 block carries it in its stored definition and in the
// journaled operation, at revision 1.
func TestSaveRecordTypeWithLifetimeStoresTheBlock(t *testing.T) {
	db := sharedDatabase(t)
	kernel := &Kernel{db: db}
	res, err := kernel.SaveRecordTypeWithLifetime(context.Background(), guestTypeRequest(), guestLifetime())
	if err != nil {
		t.Fatalf("save with lifetime: %v", err)
	}
	if res.GetRecordType().GetRevision() != 1 {
		t.Fatalf("revision = %d, want 1", res.GetRecordType().GetRevision())
	}
	stored, revision, err := loadRecordType(context.Background(), db, "guest")
	if err != nil || stored == nil {
		t.Fatalf("load stored definition: %v", err)
	}
	if revision != 1 {
		t.Fatalf("stored revision = %d, want 1", revision)
	}
	requireLifetime(t, "stored", stored.Lifetime)
	var payload []byte
	err = db.QueryRow(`SELECT definition FROM athena_record_type_operations WHERE record_type_name = ? ORDER BY id LIMIT 1`, "guest").Scan(&payload)
	if err != nil {
		t.Fatalf("load journal row: %v", err)
	}
	var journaled recordTypeDefinition
	if err := json.Unmarshal(payload, &journaled); err != nil {
		t.Fatalf("unmarshal journaled definition: %v", err)
	}
	requireLifetime(t, "journaled", journaled.Lifetime)
}

// TestSaveRecordTypeWithLifetimeSurvivesResave proves a later plain save,
// which cannot express the block, carries it forward and bumps the revision.
func TestSaveRecordTypeWithLifetimeSurvivesResave(t *testing.T) {
	db := sharedDatabase(t)
	kernel := &Kernel{db: db}
	ctx := context.Background()
	if _, err := kernel.SaveRecordTypeWithLifetime(ctx, guestTypeRequest(), guestLifetime()); err != nil {
		t.Fatalf("save with lifetime: %v", err)
	}
	types := recordTypeService{db: db}
	req := guestTypeRequest()
	req.RecordType.Description = "one invited person"
	req.ExpectedRevision = 1
	res, err := types.SaveRecordType(ctx, req)
	if err != nil {
		t.Fatalf("plain resave: %v", err)
	}
	if res.GetRecordType().GetRevision() != 2 {
		t.Fatalf("revision = %d, want 2", res.GetRecordType().GetRevision())
	}
	stored, _, err := loadRecordType(ctx, db, "guest")
	if err != nil || stored == nil {
		t.Fatalf("load stored definition: %v", err)
	}
	requireLifetime(t, "after resave", stored.Lifetime)
}

func TestSaveRecordTypeWithLifetimeRefusals(t *testing.T) {
	db := sharedDatabase(t)
	kernel := &Kernel{db: db}
	ctx := context.Background()
	if _, err := kernel.SaveRecordTypeWithLifetime(ctx, guestTypeRequest(), Lifetime{}); err == nil {
		t.Fatal("an empty block was accepted")
	}
	bad := guestLifetime()
	bad.RetentionClass = "forever"
	if _, err := kernel.SaveRecordTypeWithLifetime(ctx, guestTypeRequest(), bad); err == nil {
		t.Fatal("an unknown retention class was accepted")
	}
	pair := guestTypeRequest()
	pair.Parent = &athenav1.RecordType{Key: "event"}
	if _, err := kernel.SaveRecordTypeWithLifetime(ctx, pair, guestLifetime()); err == nil {
		t.Fatal("a pair save was accepted")
	}
	if _, err := kernel.SaveRecordTypeWithLifetime(ctx, &athenav1.SaveRecordTypeRequest{}, guestLifetime()); err == nil {
		t.Fatal("a missing Record Type was accepted")
	}
}
