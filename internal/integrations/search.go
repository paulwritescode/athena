// Scoped search (batch-2 G15, Requirement 15.6): one index row per
// Record, written by the server on save in C10 slice 5, read through
// the store's dialect Search method and filtered by the same Scope as
// reads. The RPC and Desk surface land with slice 5.
package integrations

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"athena-erp/internal/store"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// Hit is one search result. It aliases the store shape so the dialect
// and the service never drift apart.
type Hit = store.SearchHit

// MaxTitleRunes is the longest indexed title, the width of the indexed
// column.
const MaxTitleRunes = 500

// IndexRecord writes the search row for a Record, replacing the
// previous one. The server builds title and content from the Record
// Type's title and search fields when a Record saves; empty content
// keeps a title-only row.
func IndexRecord(ctx context.Context, db *sql.DB, dialect store.Dialect, recordType, recordID, title, content string) error {
	if !recordKeyPattern.MatchString(recordType) {
		return fmt.Errorf("integrations: record type %q is not a Record Type key", recordType)
	}
	if recordID == "" || len(recordID) > 36 {
		return fmt.Errorf("integrations: record id must be 1 to 36 characters")
	}
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("integrations: the indexed title must not be empty")
	}
	if len([]rune(title)) > MaxTitleRunes {
		return fmt.Errorf("integrations: the indexed title holds more than %d characters", MaxTitleRunes)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("integrations: index the record: %w", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO athena_search_index (id, record_type, record_id, title, content) VALUES (?, ?, ?, ?, ?)`,
		id.String(), recordType, recordID, title, content); err != nil {
		if dialect.Classify(err) != store.ErrDuplicateKey {
			return fmt.Errorf("integrations: index the record: %w", err)
		}
		if _, err := db.ExecContext(ctx, `UPDATE athena_search_index SET title = ?, content = ? WHERE record_type = ? AND record_id = ?`,
			title, content, recordType, recordID); err != nil {
			return fmt.Errorf("integrations: index the record: %w", err)
		}
	}
	return nil
}

// RemoveFromIndex drops the search row of a deleted Record. A Record
// that was never indexed is already gone.
func RemoveFromIndex(ctx context.Context, db *sql.DB, recordType, recordID string) error {
	if !recordKeyPattern.MatchString(recordType) {
		return fmt.Errorf("integrations: record type %q is not a Record Type key", recordType)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM athena_search_index WHERE record_type = ? AND record_id = ?`, recordType, recordID); err != nil {
		return fmt.Errorf("integrations: remove the record from the index: %w", err)
	}
	return nil
}

// Search runs query through the dialect's full-text method and keeps
// the hits the caller may read. Fewer than limit hits may come back:
// filtering never widens the query, so a narrow Scope sees a short
// list. The span carries counts and the outcome, never the query text
// or the hits.
func Search(ctx context.Context, db *sql.DB, dialect store.Dialect, query string, limit int, access Access) ([]Hit, error) {
	ctx, span := otel.Tracer("athena/integrations").Start(ctx, "athena.integrations.search")
	defer span.End()
	outcome := "ok"
	defer func() { span.SetAttributes(attribute.String("athena.outcome", outcome)) }()
	hits, err := search(ctx, db, dialect, query, limit, access)
	if err != nil {
		outcome = "error"
		span.RecordError(err)
		return nil, err
	}
	span.SetAttributes(attribute.Int("athena.hit_count", len(hits)))
	return hits, nil
}

func search(ctx context.Context, db *sql.DB, dialect store.Dialect, query string, limit int, access Access) ([]Hit, error) {
	candidates, err := dialect.Search(ctx, db, query, limit)
	if err != nil {
		return nil, fmt.Errorf("integrations: search the index: %w", err)
	}
	var out []Hit
	for _, hit := range candidates {
		allowed, err := access.CanRead(ctx, hit.RecordType, hit.RecordID)
		if err != nil || !allowed {
			continue
		}
		out = append(out, hit)
	}
	return out, nil
}
