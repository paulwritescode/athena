// Abandoned-upload sweep tests: old staged uploads and unreferenced
// digest bytes go, fresh and referenced bytes stay.
package jobs_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"athena-erp/internal/files"
	"athena-erp/internal/integrations"
	"athena-erp/internal/jobs"
	"athena-erp/internal/store"
)

// sweepAccess allows everything the sweep's fixtures need.
type sweepAccess struct{}

func (sweepAccess) CanRead(context.Context, string, string) (bool, error) { return true, nil }
func (sweepAccess) CanModify(context.Context, string, string) (bool, error) {
	return true, nil
}

// sweepPNG encodes a small valid PNG, red or blue by variant.
func sweepPNG(t *testing.T, variant int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	fill := color.RGBA{R: 200, A: 255}
	if variant != 0 {
		fill = color.RGBA{B: 200, A: 255}
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSweepUploads(t *testing.T) {
	ctx := context.Background()
	db := sharedDatabase(t)
	s, err := files.Open(t.TempDir(), db, store.MariaDB{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	meta := files.Meta{Actor: "walt", Source: "test"}
	age := func(path string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `UPDATE athena_files SET modified_at = DATE_SUB(NOW(), INTERVAL 25 HOUR) WHERE path = ?`, path); err != nil {
			t.Fatal(err)
		}
	}

	oldStaged, err := integrations.Stage(ctx, s, "old.png", sweepPNG(t, 0), meta)
	if err != nil {
		t.Fatal(err)
	}
	freshStaged, err := integrations.Stage(ctx, s, "fresh.png", sweepPNG(t, 1), meta)
	if err != nil {
		t.Fatal(err)
	}
	attached, err := integrations.Attach(ctx, db, s, "expense", "01911111-2222-7333-8444-555555555555", "kept.png", freshStaged, "walt", sweepAccess{})
	if err != nil {
		t.Fatal(err)
	}
	// An old digest file no row references, and a fresh one.
	ghost := "images/attachments/" + string(bytes.Repeat([]byte("ab"), 32)) + ".png"
	if _, err := s.PutImage(ctx, ghost, sweepPNG(t, 2), files.Expect{}, meta); err != nil {
		t.Fatal(err)
	}
	young := "images/attachments/" + string(bytes.Repeat([]byte("cd"), 32)) + ".png"
	if _, err := s.PutImage(ctx, young, sweepPNG(t, 3), files.Expect{}, meta); err != nil {
		t.Fatal(err)
	}
	age(oldStaged)
	age(attached.StoragePath)
	age(ghost)

	result, err := jobs.SweepUploads(ctx, db, s, 24*time.Hour)
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if result.StagedRemoved != 1 || result.UnreferencedRemoved != 1 || result.BytesReclaimed <= 0 {
		t.Fatalf("sweep = %+v, want one staged and one unreferenced removal with bytes", result)
	}
	if _, _, err := s.Get(ctx, oldStaged, 0); err == nil {
		t.Fatal("old staged upload survives, want it gone")
	}
	if _, _, err := s.Get(ctx, ghost, 0); err == nil {
		t.Fatal("old unreferenced bytes survive, want them gone")
	}
	if _, _, err := s.Get(ctx, attached.StoragePath, 0); err != nil {
		t.Fatalf("referenced bytes went with the sweep: %v", err)
	}
	if _, _, err := s.Get(ctx, young, 0); err != nil {
		t.Fatalf("fresh unreferenced bytes went with the sweep: %v", err)
	}

	// A second run finds nothing: the sweep is idempotent.
	again, err := jobs.SweepUploads(ctx, db, s, 24*time.Hour)
	if err != nil {
		t.Fatalf("resweep: %v", err)
	}
	if again.StagedRemoved != 0 || again.UnreferencedRemoved != 0 {
		t.Fatalf("resweep = %+v, want nothing removed", again)
	}
}

func TestSweepUploadsHandler(t *testing.T) {
	ctx := context.Background()
	db := sharedDatabase(t)
	s, err := files.Open(t.TempDir(), db, store.MariaDB{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	meta := files.Meta{Actor: "walt", Source: "test"}
	staged, err := integrations.Stage(ctx, s, "old.png", sweepPNG(t, 0), meta)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE athena_files SET modified_at = DATE_SUB(NOW(), INTERVAL 2 HOUR) WHERE path = ?`, staged); err != nil {
		t.Fatal(err)
	}

	handler := jobs.SweepUploadsHandler(db, s)
	outcome, err := handler(ctx, nil, jobs.Job{Kind: jobs.KindSweepUploads, Payload: map[string]any{"older_than_hours": 1.0}})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if outcome["staged_removed"] != 1 {
		t.Fatalf("handler outcome = %v, want one staged removal", outcome)
	}
	if _, err := handler(ctx, nil, jobs.Job{Kind: jobs.KindSweepUploads, Payload: map[string]any{"older_than_hours": "soon"}}); err == nil {
		t.Fatal("handler with a bad payload succeeded, want an error")
	}
}
