// Property tests for provider event verification (batch-2 15.3,
// Property 26): a webhook verifies its signature, merchant, amount and
// identity before anything is recorded; a redelivered event maps to its
// first sighting's Operation_ID and records nothing new; after a key
// rotation the previous key verifies only inside the window while
// dedupe stays key-independent. The example coverage lives in
// verify_test.go, whose migrate and sign helpers these tests reuse.
package integrations_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"athena-erp/internal/integrations"
	"athena-erp/internal/secrets"
	"athena-erp/internal/store"

	"pgregory.net/rapid"
)

// cleanInboxTables empties every table an ingest touches so each
// property iteration starts with no evidence.
func cleanInboxTables(t *rapid.T, db *sql.DB) {
	for _, table := range []string{"athena_events", "athena_outbox", "athena_inbox", "athena_secret_refs", "athena_key_versions"} {
		if _, err := db.Exec(`DELETE FROM ` + table); err != nil {
			t.Fatal(err)
		}
	}
}

// saveKeyV1 registers keyName with one active version holding material.
func saveKeyV1(t *rapid.T, db *sql.DB, p *secrets.FileProvider, root, keyName string, material []byte) {
	ctx := context.Background()
	if _, err := secrets.SaveRef(ctx, db, keyName, p.Name(), keyName); err != nil {
		t.Fatalf("save ref: %v", err)
	}
	if err := secrets.AddVersion(ctx, db, keyName, 1); err != nil {
		t.Fatalf("add version: %v", err)
	}
	full := filepath.Join(root, keyName, "v1")
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, material, 0o600); err != nil {
		t.Fatal(err)
	}
}

// rowCount returns the row count of table.
func rowCount(t *rapid.T, db *sql.DB, table string) int {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// drawClaims draws merchant, amount and identity claims as a webhook
// body map. Amount is a string or a JSON number, both accepted.
func drawClaims(t *rapid.T) map[string]any {
	var amount any
	if rapid.IntRange(0, 1).Draw(t, "amount_kind") == 0 {
		amount = fmt.Sprintf("%d.%02d", rapid.IntRange(0, 999999).Draw(t, "amount_major"), rapid.IntRange(0, 99).Draw(t, "amount_minor"))
	} else {
		amount = float64(rapid.IntRange(1, 100000).Draw(t, "amount_cents")) / 100
	}
	return map[string]any{
		"merchant": rapid.StringMatching(`[a-z0-9-]{1,20}`).Draw(t, "merchant"),
		"amount":   amount,
		"identity": rapid.StringMatching(`[a-z0-9-]{1,20}`).Draw(t, "identity"),
	}
}

// TestProviderVerificationProperty checks Property 26 over drawn
// providers, events, keys, bodies and tamperings: an intact signed
// webhook verifies under either signature encoding, while any
// tampering with the body, the signature, the signing key or the
// merchant/amount/identity claims is rejected before anything is
// recorded, and the rejection names the provider and event without
// carrying request material.
//
// Feature: athena-batch-2, Property 26: Provider event verification.
func TestProviderVerificationProperty(t *testing.T) {
	db := migrate(t)
	root := t.TempDir()
	p := secrets.NewFileProvider(root)
	iter := 0
	rapid.Check(t, func(t *rapid.T) {
		ctx := context.Background()
		cleanInboxTables(t, db)
		iter++
		provider := rapid.StringMatching(`[a-z0-9-]{1,36}`).Draw(t, "provider")
		eventID := rapid.StringMatching(`[a-z0-9-]{1,200}`).Draw(t, "event")
		keyName := fmt.Sprintf("prop-verify-%d", iter)
		key := rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "key")
		saveKeyV1(t, db, p, root, keyName, key)
		claims := drawClaims(t)
		tamper := rapid.IntRange(0, 7).Draw(t, "tamper")
		signingKey := key
		switch tamper {
		case 3:
			delete(claims, "merchant")
		case 4:
			claims["identity"] = ""
		case 5:
			claims["amount"] = nil
		case 6:
			signingKey = rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "wrong_key")
			if bytes.Equal(signingKey, key) {
				signingKey[0] ^= 0x01
			}
		}
		body, err := json.Marshal(claims)
		if err != nil {
			t.Fatal(err)
		}
		// The tampered-claim bodies sign validly on purpose: rejection
		// must come from the claim check, not the signature.
		sig := sign(signingKey, body)
		presented := body
		switch tamper {
		case 1:
			flipped := append([]byte(nil), body...)
			flipped[rapid.IntRange(0, len(flipped)-1).Draw(t, "flip_at")] ^= 0x01
			presented = flipped
		case 2:
			raw, err := hex.DecodeString(sig)
			if err != nil {
				t.Fatal(err)
			}
			raw[0] ^= 0x01
			sig = hex.EncodeToString(raw)
		case 7:
			sig = "sha256=" + sig
		}
		req := integrations.IngestRequest{Provider: provider, EventID: eventID, KeyName: keyName, Body: presented, Signature: sig}
		inbox := &integrations.Inbox{Secrets: p}
		if tamper == 0 || tamper == 7 {
			version, err := inbox.Verify(ctx, db, req)
			if err != nil {
				t.Fatalf("tamper %d: verify: %v", tamper, err)
			}
			if version != 1 {
				t.Fatalf("tamper %d: version = %d, want 1", tamper, version)
			}
			opID, duplicate, err := inbox.Ingest(ctx, db, store.MariaDB{}, req)
			if err != nil {
				t.Fatalf("tamper %d: ingest: %v", tamper, err)
			}
			if duplicate {
				t.Fatalf("tamper %d: first ingest reports duplicate", tamper)
			}
			if want := integrations.MapOperationID(provider, eventID); opID != want {
				t.Fatalf("tamper %d: operation id %q, want %q", tamper, opID, want)
			}
			for _, table := range []string{"athena_events", "athena_outbox", "athena_inbox"} {
				if n := rowCount(t, db, table); n != 1 {
					t.Fatalf("tamper %d: %s holds %d rows, want 1", tamper, table, n)
				}
			}
			return
		}
		_, verifyErr := inbox.Verify(ctx, db, req)
		if verifyErr == nil {
			t.Fatalf("tamper %d: verify succeeded, want rejection", tamper)
		}
		if _, _, ingestErr := inbox.Ingest(ctx, db, store.MariaDB{}, req); ingestErr == nil {
			t.Fatalf("tamper %d: ingest succeeded, want rejection", tamper)
		} else if verifyErr.Error() != ingestErr.Error() {
			// Ingest rejects through Verify, so both errors agree.
			t.Fatalf("tamper %d: verify error %q, ingest error %q", tamper, verifyErr, ingestErr)
		}
		switch tamper {
		case 3, 4, 5:
			if !strings.Contains(verifyErr.Error(), "claim") {
				t.Fatalf("tamper %d: verify error %v names no claim", tamper, verifyErr)
			}
		case 2, 6:
			if !strings.Contains(verifyErr.Error(), "no valid signature") {
				t.Fatalf("tamper %d: verify error %v is not a signature rejection", tamper, verifyErr)
			}
		}
		for _, table := range []string{"athena_events", "athena_outbox", "athena_inbox"} {
			if n := rowCount(t, db, table); n != 0 {
				t.Fatalf("tamper %d: %s holds %d rows, want none recorded", tamper, table, n)
			}
		}
		keyHex := hex.EncodeToString(key)
		msg := verifyErr.Error()
		if !strings.Contains(msg, provider) || !strings.Contains(msg, eventID) {
			t.Fatalf("tamper %d: error %q names no provider and event", tamper, msg)
		}
		if strings.Contains(msg, string(presented)) || strings.Contains(msg, sig) || strings.Contains(msg, keyHex) {
			t.Fatalf("tamper %d: error carries request material: %q", tamper, msg)
		}
	})
}

// TestProviderDedupeProperty checks Property 26 over drawn providers,
// events, bodies and redelivery counts: every redelivery maps to its
// first sighting's Operation_ID, reports duplicate, and records nothing
// new however the valid signature is encoded.
//
// Feature: athena-batch-2, Property 26: Provider event verification.
func TestProviderDedupeProperty(t *testing.T) {
	db := migrate(t)
	root := t.TempDir()
	p := secrets.NewFileProvider(root)
	iter := 0
	rapid.Check(t, func(t *rapid.T) {
		ctx := context.Background()
		cleanInboxTables(t, db)
		iter++
		provider := rapid.StringMatching(`[a-z0-9-]{1,36}`).Draw(t, "provider")
		eventID := rapid.StringMatching(`[a-z0-9-]{1,200}`).Draw(t, "event")
		keyName := fmt.Sprintf("prop-dedupe-%d", iter)
		key := rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "key")
		saveKeyV1(t, db, p, root, keyName, key)
		body, err := json.Marshal(drawClaims(t))
		if err != nil {
			t.Fatal(err)
		}
		inbox := &integrations.Inbox{Secrets: p}
		want := integrations.MapOperationID(provider, eventID)
		redeliveries := rapid.IntRange(1, 5).Draw(t, "redeliveries")
		for i := 0; i <= redeliveries; i++ {
			sig := sign(key, body)
			if i%2 == 1 {
				sig = "sha256=" + sig
			}
			req := integrations.IngestRequest{Provider: provider, EventID: eventID, KeyName: keyName, Body: body, Signature: sig}
			opID, duplicate, err := inbox.Ingest(ctx, db, store.MariaDB{}, req)
			if err != nil {
				t.Fatalf("delivery %d: ingest: %v", i, err)
			}
			if opID != want {
				t.Fatalf("delivery %d: operation id %q, want %q", i, opID, want)
			}
			if duplicate != (i > 0) {
				t.Fatalf("delivery %d: duplicate = %v, want %v", i, duplicate, i > 0)
			}
		}
		for _, table := range []string{"athena_events", "athena_outbox", "athena_inbox"} {
			if n := rowCount(t, db, table); n != 1 {
				t.Fatalf("%s holds %d rows, want exactly one recorded event", table, n)
			}
		}
		var eventType, operationID string
		if err := db.QueryRow(`SELECT event_type, operation_id FROM athena_events`).Scan(&eventType, &operationID); err != nil {
			t.Fatal(err)
		}
		if eventType != integrations.TypeProviderReceived || operationID != want {
			t.Fatalf("evidence event is %q %q, want provider.received with the mapped id", eventType, operationID)
		}
	})
}

// TestProviderRotationWindowProperty checks Property 26 over drawn
// windows, rotation ages and key material: after a rotation the
// previous key verifies exactly while the rotation is younger than the
// window and the active key always verifies; the same event ingested
// under either key maps to one Operation_ID and records once.
//
// Feature: athena-batch-2, Property 26: Provider event verification.
func TestProviderRotationWindowProperty(t *testing.T) {
	db := migrate(t)
	root := t.TempDir()
	p := secrets.NewFileProvider(root)
	iter := 0
	rapid.Check(t, func(t *rapid.T) {
		ctx := context.Background()
		cleanInboxTables(t, db)
		iter++
		now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
		window := time.Duration(rapid.IntRange(2, 4320).Draw(t, "window_minutes")) * time.Minute
		inside := rapid.IntRange(0, 1).Draw(t, "inside") == 1
		age := window / 2
		if !inside {
			age = 2 * window
		}
		provider := rapid.StringMatching(`[a-z0-9-]{1,36}`).Draw(t, "provider")
		eventID := rapid.StringMatching(`[a-z0-9-]{1,200}`).Draw(t, "event")
		keyName := fmt.Sprintf("prop-rotate-%d", iter)
		first := rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "first_key")
		second := rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "second_key")
		if bytes.Equal(first, second) {
			second[0] ^= 0x01
		}
		if _, err := secrets.SaveRef(ctx, db, keyName, p.Name(), keyName); err != nil {
			t.Fatalf("save ref: %v", err)
		}
		if _, err := secrets.Rotate(ctx, db, p, keyName, first); err != nil {
			t.Fatalf("rotate to v1: %v", err)
		}
		if _, err := secrets.Rotate(ctx, db, p, keyName, second); err != nil {
			t.Fatalf("rotate to v2: %v", err)
		}
		if _, err := db.Exec(`UPDATE athena_key_versions SET created_at = ? WHERE key_name = ? AND version = 2`, now.Add(-age), keyName); err != nil {
			t.Fatal(err)
		}
		body, err := json.Marshal(drawClaims(t))
		if err != nil {
			t.Fatal(err)
		}
		inbox := &integrations.Inbox{Secrets: p, Window: window, Now: func() time.Time { return now }}
		signed := func(material []byte, id string) integrations.IngestRequest {
			return integrations.IngestRequest{Provider: provider, EventID: id, KeyName: keyName, Body: body, Signature: sign(material, body)}
		}
		if v, err := inbox.Verify(ctx, db, signed(second, "evt-active")); err != nil || v != 2 {
			t.Fatalf("active-key verify = v%d, %v, want v2, nil", v, err)
		}
		v, err := inbox.Verify(ctx, db, signed(first, "evt-previous"))
		if inside && (err != nil || v != 1) {
			t.Fatalf("previous-key verify inside the window = v%d, %v, want v1, nil", v, err)
		}
		if !inside && err == nil {
			t.Fatal("previous-key verify past the window succeeded, want an error")
		}
		// The event dedupes across keys: whichever key signs first, the
		// other key's delivery is the same duplicate. Past the window
		// the previous key cannot sign, so both deliveries use the
		// active key and still record once.
		prior, next := first, second
		if rapid.Bool().Draw(t, "active_first") {
			prior, next = second, first
		}
		if !inside {
			prior, next = second, second
		}
		opID, duplicate, err := inbox.Ingest(ctx, db, store.MariaDB{}, signed(prior, eventID))
		if err != nil || duplicate {
			t.Fatalf("first ingest = %q duplicate=%v, %v", opID, duplicate, err)
		}
		again, duplicate, err := inbox.Ingest(ctx, db, store.MariaDB{}, signed(next, eventID))
		if err != nil {
			t.Fatalf("second ingest: %v", err)
		}
		if !duplicate || again != opID {
			t.Fatalf("same event under the other key returns %q duplicate=%v, want %q as duplicate", again, duplicate, opID)
		}
		if want := integrations.MapOperationID(provider, eventID); opID != want {
			t.Fatalf("operation id %q, want the mapped %q", opID, want)
		}
		if n := rowCount(t, db, "athena_events"); n != 1 {
			t.Fatalf("athena_events holds %d rows, want exactly one recorded event", n)
		}
	})
}

// TestMapOperationIDProperty checks the 15.2 mapping over drawn
// providers and event ids: it is deterministic, carries the inbox-
// prefix, and fits the operation_id column.
//
// Feature: athena-batch-2, Property 26: Provider event verification.
func TestMapOperationIDProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		provider := rapid.StringMatching(`[a-z0-9-]{1,36}`).Draw(t, "provider")
		eventID := rapid.StringMatching(`[a-z0-9-]{1,200}`).Draw(t, "event")
		first := integrations.MapOperationID(provider, eventID)
		if first != integrations.MapOperationID(provider, eventID) {
			t.Fatal("mapping is not deterministic")
		}
		if !strings.HasPrefix(first, "inbox-") {
			t.Fatalf("mapping %q carries no inbox- prefix", first)
		}
		if len(first) != len("inbox-")+64 {
			t.Fatalf("mapping %q is not inbox- plus 64 hex characters", first)
		}
		if _, err := hex.DecodeString(strings.TrimPrefix(first, "inbox-")); err != nil {
			t.Fatalf("mapping %q suffix is not hex: %v", first, err)
		}
		if len(first) > 140 {
			t.Fatalf("mapping %q exceeds the 140-character operation_id column", first)
		}
	})
}
