// Attachment tests: staged uploads through the B9 Image storage,
// content-addressed bytes, immutable versions, per-download
// authorisation and detach.
package integrations_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"athena-erp/internal/files"
	"athena-erp/internal/integrations"
	"athena-erp/internal/store"
)

// testAccess grants what it is told. Falsefails closed like the real
// Grants check.
type testAccess struct {
	read   bool
	modify bool
}

func (a testAccess) CanRead(context.Context, string, string) (bool, error) {
	return a.read, nil
}

func (a testAccess) CanModify(context.Context, string, string) (bool, error) {
	return a.modify, nil
}

var openAccess = testAccess{read: true, modify: true}

// pngBytes encodes a small valid PNG: red when variant is 0, blue
// otherwise, so two fixtures differ in bytes.
func pngBytes(t *testing.T, variant int) []byte {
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

// jpegBytes encodes a small valid JPEG.
func jpegBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestStageAndAttach(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	dir := t.TempDir()
	s, err := files.Open(dir, db, store.MariaDB{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	meta := files.Meta{Actor: "walt", Source: "test"}
	content := pngBytes(t, 0)

	staged, err := integrations.Stage(ctx, s, "receipt.png", content, meta)
	if err != nil {
		t.Fatalf("stage: %v", err)
	}
	if !strings.HasPrefix(staged, "images/attachments/staged-") || !strings.HasSuffix(staged, ".png") {
		t.Fatalf("staged path %q is not a staged PNG under the attachments prefix", staged)
	}
	attached, err := integrations.Attach(ctx, db, s, "expense", "01911111-2222-7333-8444-555555555555", "receipt.png", staged, "walt", openAccess)
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	if attached.Version != 1 || attached.MediaType != "image/png" || attached.FileName != "receipt.png" {
		t.Fatalf("attached = %+v, want version 1 image/png receipt.png", attached)
	}
	if attached.Digest == "" || attached.StoragePath == "" || !strings.HasPrefix(attached.StoragePath, "images/attachments/") {
		t.Fatalf("attached = %+v, want a digest and a storage path under the prefix", attached)
	}
	if strings.Contains(attached.StoragePath, "staged-") {
		t.Fatalf("attached storage path %q is still staged", attached.StoragePath)
	}

	got, downloaded, err := integrations.Download(ctx, db, s, attached.ID, openAccess)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if got.ID != attached.ID || got.Digest != attached.Digest {
		t.Fatalf("downloaded %+v, want %+v", got, attached)
	}
	if files.Hash(downloaded) != attached.Digest || int64(len(downloaded)) != attached.SizeBytes {
		t.Fatal("downloaded bytes do not match the recorded digest and size")
	}

	// Attaching the same bytes again returns the existing row.
	restaged, err := integrations.Stage(ctx, s, "receipt.png", content, meta)
	if err != nil {
		t.Fatalf("restage: %v", err)
	}
	again, err := integrations.Attach(ctx, db, s, "expense", "01911111-2222-7333-8444-555555555555", "receipt.png", restaged, "walt", openAccess)
	if err != nil {
		t.Fatalf("reattach: %v", err)
	}
	if again.ID != attached.ID || again.Version != 1 {
		t.Fatalf("reattach = %+v, want the existing version 1 row", again)
	}

	// New bytes under the same name open version 2.
	second, err := integrations.Stage(ctx, s, "receipt.png", pngBytes(t, 1), meta)
	if err != nil {
		t.Fatalf("stage second: %v", err)
	}
	v2, err := integrations.Attach(ctx, db, s, "expense", "01911111-2222-7333-8444-555555555555", "receipt.png", second, "walt", openAccess)
	if err != nil {
		t.Fatalf("attach second: %v", err)
	}
	if v2.Version != 2 || v2.ID == attached.ID {
		t.Fatalf("second attach = %+v, want a new version 2 row", v2)
	}
	latest, err := integrations.ListAttachments(ctx, db, "expense", "01911111-2222-7333-8444-555555555555", openAccess)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(latest) != 1 || latest[0].ID != v2.ID {
		t.Fatalf("list = %+v, want only version 2", latest)
	}
	versions, err := integrations.AttachmentVersions(ctx, db, "expense", "01911111-2222-7333-8444-555555555555", "receipt.png", openAccess)
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(versions) != 2 || versions[0].Version != 1 || versions[1].Version != 2 {
		t.Fatalf("versions = %+v, want versions 1 and 2 oldest first", versions)
	}
}

func TestStageRefusesNonImage(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	dir := t.TempDir()
	s, err := files.Open(dir, db, store.MariaDB{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	meta := files.Meta{Actor: "walt", Source: "test"}
	for name, content := range map[string][]byte{
		"text":             []byte("hello, world"),
		"pdf":              []byte("%PDF-1.4 fake binary \x00\x01\x02"),
		"jpeg-as-png-name": jpegBytes(t),
	} {
		staged, err := integrations.Stage(ctx, s, name, content, meta)
		if name == "jpeg-as-png-name" {
			if err != nil {
				t.Fatalf("jpeg stage: %v", err)
			}
			if !strings.HasSuffix(staged, ".jpg") {
				t.Fatalf("jpeg staged path %q carries no .jpg extension", staged)
			}
			continue
		}
		if err == nil {
			t.Fatalf("stage %s succeeded, want refusal", name)
		}
		if !strings.Contains(err.Error(), "PNG, JPEG and WebP") {
			t.Fatalf("stage %s error %v names no accepted types", name, err)
		}
	}
}

func TestAttachmentAccess(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	dir := t.TempDir()
	s, err := files.Open(dir, db, store.MariaDB{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	meta := files.Meta{Actor: "walt", Source: "test"}
	staged, err := integrations.Stage(ctx, s, "receipt.png", pngBytes(t, 0), meta)
	if err != nil {
		t.Fatal(err)
	}
	denied := testAccess{}
	if _, err := integrations.Attach(ctx, db, s, "expense", "01911111-2222-7333-8444-555555555555", "receipt.png", staged, "walt", denied); err != integrations.ErrAccessDenied {
		t.Fatalf("attach without modify access = %v, want access denied", err)
	}
	attached, err := integrations.Attach(ctx, db, s, "expense", "01911111-2222-7333-8444-555555555555", "receipt.png", staged, "walt", openAccess)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := integrations.Download(ctx, db, s, attached.ID, denied); err != integrations.ErrAccessDenied {
		t.Fatalf("download without read access = %v, want access denied", err)
	}
	if _, err := integrations.ListAttachments(ctx, db, "expense", "01911111-2222-7333-8444-555555555555", denied); err != integrations.ErrAccessDenied {
		t.Fatalf("list without read access = %v, want access denied", err)
	}
	if err := integrations.Detach(ctx, db, s, attached.ID, meta, denied); err != integrations.ErrAccessDenied {
		t.Fatalf("detach without modify access = %v, want access denied", err)
	}
	if _, _, err := integrations.Download(ctx, db, s, "01911111-2222-7333-8444-666666666666", openAccess); err != integrations.ErrAttachmentNotFound {
		t.Fatalf("download of a missing id = %v, want not found", err)
	}
}

func TestAttachRejectsNonStaged(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	dir := t.TempDir()
	s, err := files.Open(dir, db, store.MariaDB{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := integrations.Attach(ctx, db, s, "expense", "01911111-2222-7333-8444-555555555555", "x.png", "images/logo.png", "walt", openAccess); err == nil {
		t.Fatal("attach of a non-staged path succeeded, want an error")
	}
	if _, err := integrations.Attach(ctx, db, s, "Expense", "01911111-2222-7333-8444-555555555555", "x.png", "images/attachments/staged-abc.png", "walt", openAccess); err == nil {
		t.Fatal("attach to a non-key owner type succeeded, want an error")
	}
	if _, err := integrations.Stage(ctx, s, "a/b.png", pngBytes(t, 0), files.Meta{Actor: "w"}); err == nil {
		t.Fatal("stage with a path name succeeded, want an error")
	}
}

func TestDetach(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	dir := t.TempDir()
	s, err := files.Open(dir, db, store.MariaDB{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	meta := files.Meta{Actor: "walt", Source: "test"}
	ownerA, ownerB := "01911111-2222-7333-8444-555555555555", "01911111-2222-7333-8444-666666666666"
	content := pngBytes(t, 0)
	stageAttach := func(owner string) integrations.Attachment {
		t.Helper()
		staged, err := integrations.Stage(ctx, s, "receipt.png", content, meta)
		if err != nil {
			t.Fatal(err)
		}
		attached, err := integrations.Attach(ctx, db, s, "expense", owner, "receipt.png", staged, "walt", openAccess)
		if err != nil {
			t.Fatal(err)
		}
		return attached
	}
	a, b := stageAttach(ownerA), stageAttach(ownerB)
	if a.StoragePath != b.StoragePath {
		t.Fatalf("shared bytes live at %q and %q, want one digest path", a.StoragePath, b.StoragePath)
	}
	if err := integrations.Detach(ctx, db, s, a.ID, meta, openAccess); err != nil {
		t.Fatalf("detach: %v", err)
	}
	if _, _, err := integrations.Download(ctx, db, s, b.ID, openAccess); err != nil {
		t.Fatalf("shared bytes went with the detach: %v", err)
	}
	if err := integrations.Detach(ctx, db, s, b.ID, meta, openAccess); err != nil {
		t.Fatalf("detach last: %v", err)
	}
	if _, _, err := s.Get(ctx, b.StoragePath, 0); err == nil {
		t.Fatal("unreferenced bytes survive the last detach, want them gone")
	}
	if err := integrations.Detach(ctx, db, s, b.ID, meta, openAccess); err != integrations.ErrAttachmentNotFound {
		t.Fatalf("second detach = %v, want not found", err)
	}
}
