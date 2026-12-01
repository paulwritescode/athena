// Search tests: indexing, dialect full-text search and Scope
// filtering.
package integrations_test

import (
	"context"
	"testing"

	"athena-erp/internal/integrations"
	"athena-erp/internal/store"
)

// denyType hides one Record Type from search results.
type denyType struct {
	testAccess
	hidden string
}

func (a denyType) CanRead(ctx context.Context, recordType, recordID string) (bool, error) {
	if recordType == a.hidden {
		return false, nil
	}
	return a.testAccess.CanRead(ctx, recordType, recordID)
}

func TestSearch(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	dialect := store.MariaDB{}
	index := func(recordType, recordID, title, content string) {
		t.Helper()
		if err := integrations.IndexRecord(ctx, db, dialect, recordType, recordID, title, content); err != nil {
			t.Fatalf("index %s %s: %v", recordType, recordID, err)
		}
	}
	index("customer", "01911111-2222-7333-8444-555555555555", "Acme bakeries", "wholesale sourdough supplier downtown")
	index("customer", "01911111-2222-7333-8444-666666666666", "Biren pastries", "retail croissant counter uptown")
	index("invoice", "01911111-2222-7333-8444-777777777777", "Invoice for sourdough", "twelve loaves for the downtown bakery")

	hits, err := integrations.Search(ctx, db, dialect, "sourdough", 10, openAccess)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("search found %d hits, want 2: %+v", len(hits), hits)
	}
	if hits[0].Relevance < hits[1].Relevance {
		t.Fatalf("hits are not best first: %+v", hits)
	}
	for _, hit := range hits {
		if hit.Snippet == "" || hit.Title == "" {
			t.Fatalf("hit %+v carries no title and snippet", hit)
		}
	}

	// Re-indexing replaces the row: the old words stop matching.
	index("customer", "01911111-2222-7333-8444-555555555555", "Acme bakeries", "wholesale bagel supplier downtown")
	hits, err = integrations.Search(ctx, db, dialect, "sourdough", 10, openAccess)
	if err != nil {
		t.Fatalf("search after reindex: %v", err)
	}
	if len(hits) != 1 || hits[0].RecordID != "01911111-2222-7333-8444-777777777777" {
		t.Fatalf("search after reindex = %+v, want only the invoice", hits)
	}

	// Scope filtering hides what reads cannot see.
	hits, err = integrations.Search(ctx, db, dialect, "downtown", 10, denyType{testAccess: openAccess, hidden: "invoice"})
	if err != nil {
		t.Fatalf("scoped search: %v", err)
	}
	for _, hit := range hits {
		if hit.RecordType == "invoice" {
			t.Fatalf("scoped search leaks %+v", hit)
		}
	}
	if len(hits) == 0 {
		t.Fatal("scoped search hides everything, want the visible customer")
	}

	// Removing the index row drops the Record from results.
	if err := integrations.RemoveFromIndex(ctx, db, "customer", "01911111-2222-7333-8444-555555555555"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	hits, err = integrations.Search(ctx, db, dialect, "bagel", 10, openAccess)
	if err != nil {
		t.Fatalf("search after remove: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("search after remove = %+v, want nothing", hits)
	}

	// An empty query matches nothing; bad input is refused.
	hits, err = integrations.Search(ctx, db, dialect, "  ", 10, openAccess)
	if err != nil || len(hits) != 0 {
		t.Fatalf("empty search = %+v, %v, want nothing", hits, err)
	}
	if err := integrations.IndexRecord(ctx, db, dialect, "Customer", "x", "t", "c"); err == nil {
		t.Fatal("index with a non-key record type succeeded, want an error")
	}
	if err := integrations.IndexRecord(ctx, db, dialect, "customer", "x", "  ", "c"); err == nil {
		t.Fatal("index with an empty title succeeded, want an error")
	}
}
