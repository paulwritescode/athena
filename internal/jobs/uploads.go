// Abandoned-upload sweep (batch-2 G15, Requirement 15.5): staged
// attachment bytes that were never attached to a Record are removed
// after a cutoff, as are digest bytes no attachment row references.
// The sweep is idempotent, so a retry or a racing run is harmless. The
// server registers the handler and enqueues the periodic job in C10
// slice 5; the kind, payload and result shape are fixed here.
package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"athena-erp/internal/files"
)

// KindSweepUploads is the abandoned-upload job kind.
const KindSweepUploads = "sweep-uploads"

// DefaultSweepAge bounds staging: uploads older than this without an
// attachment row are abandoned.
const DefaultSweepAge = 24 * time.Hour

// sweepPrefixes mirror the attachments layout in
// internal/integrations/attachments.go: staged uploads and final
// digest bytes share the attachments prefix, which nothing else may
// write under.
const stagedPrefix = "images/attachments/staged-"

// digestPattern matches final attachment bytes: the content digest and
// its image extension.
var digestPattern = regexp.MustCompile(`^images/attachments/[0-9a-f]{64}\.(png|jpg|jpeg|webp)$`)

// SweepResult counts one sweep: the staged uploads removed, the
// unreferenced digest bytes removed, and the bytes reclaimed.
type SweepResult struct {
	StagedRemoved       int
	UnreferencedRemoved int
	BytesReclaimed      int64
}

// SweepUploads removes staged uploads and unreferenced digest bytes
// older than olderThan (non-positive means the default). Every removal
// goes through the file store, so swept bytes keep their recorded
// versions and audit entries. A file that changed under the sweep is
// left for the next run; other failures are collected and the first is
// returned after the sweep finishes its pass.
func SweepUploads(ctx context.Context, db *sql.DB, s *files.Store, olderThan time.Duration) (SweepResult, error) {
	if olderThan <= 0 {
		olderThan = DefaultSweepAge
	}
	cutoff := time.Now().UTC().Add(-olderThan)
	rows, err := db.QueryContext(ctx, `SELECT path, hash, size FROM athena_files
		WHERE path LIKE 'images/attachments/%' AND modified_at < ?`, cutoff)
	if err != nil {
		return SweepResult{}, fmt.Errorf("jobs: list staged uploads: %w", err)
	}
	defer rows.Close()
	type candidate struct {
		path string
		hash string
		size int64
	}
	var staged, digests []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.path, &c.hash, &c.size); err != nil {
			return SweepResult{}, fmt.Errorf("jobs: list staged uploads: %w", err)
		}
		switch {
		case strings.HasPrefix(c.path, stagedPrefix):
			staged = append(staged, c)
		case digestPattern.MatchString(c.path):
			digests = append(digests, c)
		}
	}
	if err := rows.Err(); err != nil {
		return SweepResult{}, fmt.Errorf("jobs: list staged uploads: %w", err)
	}
	var result SweepResult
	var firstErr error
	fail := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}
	meta := files.Meta{Actor: "upload-sweeper", Source: "job"}
	for _, c := range staged {
		if err := s.Delete(ctx, c.path, files.Expect{Hash: c.hash}, meta); err != nil {
			if errors.Is(err, files.ErrNotFound) || errors.Is(err, files.ErrStale) {
				continue
			}
			fail(fmt.Errorf("jobs: sweep %s: %w", c.path, err))
			continue
		}
		result.StagedRemoved++
		result.BytesReclaimed += c.size
	}
	for _, c := range digests {
		var refs int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM athena_attachments WHERE storage_path = ?`, c.path).Scan(&refs); err != nil {
			fail(fmt.Errorf("jobs: count references to %s: %w", c.path, err))
			continue
		}
		if refs > 0 {
			continue
		}
		if err := s.Delete(ctx, c.path, files.Expect{Hash: c.hash}, meta); err != nil {
			if errors.Is(err, files.ErrNotFound) || errors.Is(err, files.ErrStale) {
				continue
			}
			fail(fmt.Errorf("jobs: sweep %s: %w", c.path, err))
			continue
		}
		result.UnreferencedRemoved++
		result.BytesReclaimed += c.size
	}
	return result, firstErr
}

// SweepUploadsHandler runs the sweep as a job. The payload may carry
// older_than_hours; without it the default age applies.
func SweepUploadsHandler(db *sql.DB, s *files.Store) Handler {
	return func(ctx context.Context, _ *sql.Tx, job Job) (map[string]any, error) {
		olderThan := DefaultSweepAge
		if raw, ok := job.Payload["older_than_hours"]; ok {
			hours, ok := raw.(float64)
			if !ok || hours <= 0 {
				return nil, fmt.Errorf("jobs: older_than_hours must be a positive number of hours")
			}
			olderThan = time.Duration(hours * float64(time.Hour))
		}
		result, err := SweepUploads(ctx, db, s, olderThan)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"staged_removed":       result.StagedRemoved,
			"unreferenced_removed": result.UnreferencedRemoved,
			"bytes_reclaimed":      result.BytesReclaimed,
		}, nil
	}
}
