// Attachments on Records (batch-2 G15, Requirement 15.4): staged uploads,
// content-addressed image bytes through the B9 Image storage, and
// immutable per-name versions in athena_attachments. Every download is
// authorised through Access, which the server implements from the
// caller's Grants in C10 slice 5; the RPC, gate and Desk surface land
// there too. This file also carries the shared Access seam used by
// search, comments and import.
package integrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"athena-erp/internal/files"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// Access answers whether the caller may read or modify the attachments,
// comments and search hits of one Record. The server implements it from
// the caller's Grants (the same Scope as reads); tests pass a closure.
// Reads fail closed: an error denies.
type Access interface {
	CanRead(ctx context.Context, recordType, recordID string) (bool, error)
	CanModify(ctx context.Context, recordType, recordID string) (bool, error)
}

// ErrAccessDenied hides whether the Record exists: callers map it and
// ErrAttachmentNotFound to the same not-found response.
var ErrAccessDenied = errors.New("integrations: access denied")

// ErrAttachmentNotFound is a download, listing or delete for an
// attachment id the caller may not see or that was never stored.
var ErrAttachmentNotFound = errors.New("integrations: attachment not found")

// AttachmentsPrefix owns every attachment byte in the Workspace file
// tree. Staged uploads sit beside final bytes so one sweeper pass owns
// the prefix; nothing else may write under it.
const AttachmentsPrefix = "images/attachments/"

// stagedMarker marks an upload that is stored but not yet attached to
// a Record. The abandoned-upload job removes staged files older than
// its cutoff.
const stagedMarker = "staged-"

// recordKeyPattern mirrors the server's recordTypeKeyPattern: owner
// types are Record Type keys, so resolved names cannot inject SQL.
var recordKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,49}$`)

// Attachment is one immutable version of a named file on a Record:
// its owner, content digest, media type, size and storage path.
type Attachment struct {
	ID          string
	OwnerType   string
	OwnerID     string
	FileName    string
	Digest      string
	MediaType   string
	SizeBytes   int64
	Version     int64
	StoragePath string
	UploadedBy  string
	CreatedAt   time.Time
}

// attachmentColumns lists athena_attachments in scan order.
const attachmentColumns = `id, owner_type, owner_id, file_name, digest, media_type, size_bytes, version, storage_path, uploaded_by, created_at`

// scanAttachment scans one attachmentColumns row.
func scanAttachment(scanner interface {
	Scan(...any) error
}) (Attachment, error) {
	var a Attachment
	if err := scanner.Scan(&a.ID, &a.OwnerType, &a.OwnerID, &a.FileName, &a.Digest, &a.MediaType, &a.SizeBytes, &a.Version, &a.StoragePath, &a.UploadedBy, &a.CreatedAt); err != nil {
		return Attachment{}, err
	}
	return a, nil
}

// imageMedia maps a sniffed image format to its media type and file
// extension.
func imageMedia(format string) (mediaType, ext string, ok bool) {
	switch format {
	case "png":
		return "image/png", ".png", true
	case "jpeg":
		return "image/jpeg", ".jpg", true
	case "webp":
		return "image/webp", ".webp", true
	}
	return "", "", false
}

// checkFileName validates the display name an attachment is stored
// under. It is a name, never a path.
func checkFileName(fileName string) error {
	if fileName == "" || utf8.RuneCountInString(fileName) > 255 {
		return fmt.Errorf("integrations: attachment name must be 1 to 255 characters")
	}
	if strings.ContainsAny(fileName, "/\\") || strings.ContainsRune(fileName, 0) {
		return fmt.Errorf("integrations: attachment name must not hold a path")
	}
	return nil
}

// checkOwner validates the Record an attachment belongs to.
func checkOwner(ownerType, ownerID string) error {
	if !recordKeyPattern.MatchString(ownerType) {
		return fmt.Errorf("integrations: owner type %q is not a Record Type key", ownerType)
	}
	if ownerID == "" || len(ownerID) > 36 {
		return fmt.Errorf("integrations: owner id must be 1 to 36 characters")
	}
	return nil
}

// Stage stores uploaded bytes as an image under the attachments prefix
// and returns the staged path for Attach. Only PNG, JPEG and WebP are
// accepted: bytes travel the B9 PutImage path (validated, metadata
// stripped, versioned, audited), which sits on the workspace blob path
// rules. Anything else is refused here with its media family named,
// never its bytes.
func Stage(ctx context.Context, s *files.Store, fileName string, content []byte, meta files.Meta) (string, error) {
	ctx, span := otel.Tracer("athena/integrations").Start(ctx, "athena.integrations.attachments.stage")
	defer span.End()
	outcome := "ok"
	defer func() { span.SetAttributes(attribute.String("athena.outcome", outcome)) }()
	staged, err := stage(ctx, s, fileName, content, meta)
	if err != nil {
		outcome = "error"
		span.RecordError(err)
		return "", err
	}
	span.SetAttributes(attribute.String("athena.digest", files.Hash(content)), attribute.Int64("athena.size_bytes", int64(len(content))))
	return staged, nil
}

func stage(ctx context.Context, s *files.Store, fileName string, content []byte, meta files.Meta) (string, error) {
	if err := checkFileName(fileName); err != nil {
		return "", err
	}
	_, ext, ok := imageMedia(files.Sniff(content))
	if !ok {
		return "", fmt.Errorf("integrations: attachments hold PNG, JPEG and WebP images; nothing else is stored in beta")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	staged := AttachmentsPrefix + stagedMarker + strings.ReplaceAll(id.String(), "-", "") + ext
	if _, err := s.PutImage(ctx, staged, content, files.Expect{}, meta); err != nil {
		return "", fmt.Errorf("integrations: stage the upload: %w", err)
	}
	return staged, nil
}

// Attach moves a staged upload onto a Record as its next immutable
// version and records the attachment row. Attaching the same bytes
// again returns the existing row instead of a duplicate version. The
// caller needs modify access to the owner; existence of the owner is
// the server's check at the RPC layer.
func Attach(ctx context.Context, db *sql.DB, s *files.Store, ownerType, ownerID, fileName, stagedPath, actor string, access Access) (Attachment, error) {
	ctx, span := otel.Tracer("athena/integrations").Start(ctx, "athena.integrations.attachments.attach")
	defer span.End()
	outcome := "ok"
	defer func() { span.SetAttributes(attribute.String("athena.outcome", outcome)) }()
	attached, err := attach(ctx, db, s, ownerType, ownerID, fileName, stagedPath, actor, access)
	if err != nil {
		outcome = "error"
		span.RecordError(err)
		return Attachment{}, err
	}
	span.SetAttributes(attribute.String("athena.attachment_id", attached.ID), attribute.String("athena.digest", attached.Digest))
	return attached, nil
}

func attach(ctx context.Context, db *sql.DB, s *files.Store, ownerType, ownerID, fileName, stagedPath, actor string, access Access) (Attachment, error) {
	if err := checkOwner(ownerType, ownerID); err != nil {
		return Attachment{}, err
	}
	if err := checkFileName(fileName); err != nil {
		return Attachment{}, err
	}
	if !strings.HasPrefix(stagedPath, AttachmentsPrefix+stagedMarker) {
		return Attachment{}, fmt.Errorf("integrations: %q is not a staged upload", stagedPath)
	}
	allowed, err := access.CanModify(ctx, ownerType, ownerID)
	if err != nil || !allowed {
		return Attachment{}, ErrAccessDenied
	}
	_, content, err := s.Get(ctx, stagedPath, 0)
	if err != nil {
		return Attachment{}, fmt.Errorf("integrations: read the staged upload: %w", err)
	}
	mediaType, ext, ok := imageMedia(files.Sniff(content))
	if !ok {
		return Attachment{}, fmt.Errorf("integrations: the staged upload is no longer an image; stage it again")
	}
	digest := files.Hash(content)
	digestPath := AttachmentsPrefix + digest + ext
	if existing, found, err := attachmentByDigest(ctx, db, ownerType, ownerID, digest); err != nil {
		return Attachment{}, err
	} else if found {
		return keepAttached(ctx, db, s, existing, digestPath, stagedPath, content, actor)
	}
	var version sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT MAX(version) FROM athena_attachments WHERE owner_type = ? AND owner_id = ? AND file_name = ?`,
		ownerType, ownerID, fileName).Scan(&version); err != nil {
		return Attachment{}, fmt.Errorf("integrations: read attachment versions: %w", err)
	}
	meta := files.Meta{Actor: actor, Source: "attachments"}
	if _, err := s.Move(ctx, stagedPath, digestPath, files.Expect{Hash: files.Hash(content)}, meta); err != nil {
		if !errors.Is(err, files.ErrExists) {
			return Attachment{}, fmt.Errorf("integrations: attach the staged upload: %w", err)
		}
		// The bytes are shared with another attachment: drop the
		// staged copy and record this owner's row.
		if err := s.Delete(ctx, stagedPath, files.Expect{Hash: files.Hash(content)}, meta); err != nil {
			return Attachment{}, fmt.Errorf("integrations: attach the staged upload: %w", err)
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Attachment{}, err
	}
	attached := Attachment{
		ID: id.String(), OwnerType: ownerType, OwnerID: ownerID, FileName: fileName,
		Digest: digest, MediaType: mediaType, SizeBytes: int64(len(content)),
		Version: version.Int64 + 1, StoragePath: digestPath, UploadedBy: actor,
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO athena_attachments
		(id, owner_type, owner_id, file_name, digest, media_type, size_bytes, version, storage_path, uploaded_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		attached.ID, attached.OwnerType, attached.OwnerID, attached.FileName, attached.Digest,
		attached.MediaType, attached.SizeBytes, attached.Version, attached.StoragePath, attached.UploadedBy); err != nil {
		return Attachment{}, fmt.Errorf("integrations: record the attachment: %w", err)
	}
	return attached, nil
}

// attachmentByDigest returns the owner's row for digest, when one exists.
func attachmentByDigest(ctx context.Context, db *sql.DB, ownerType, ownerID, digest string) (Attachment, bool, error) {
	row := db.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM athena_attachments WHERE owner_type = ? AND owner_id = ? AND digest = ?`,
		ownerType, ownerID, digest)
	attachment, err := scanAttachment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, false, nil
	}
	if err != nil {
		return Attachment{}, false, fmt.Errorf("integrations: read the attachment: %w", err)
	}
	return attachment, true, nil
}

// keepAttached returns the existing row for re-attached bytes, restoring
// the shared bytes from the staged copy when a delete swept them first,
// and always dropping the staged copy.
func keepAttached(ctx context.Context, db *sql.DB, s *files.Store, existing Attachment, digestPath, stagedPath string, content []byte, actor string) (Attachment, error) {
	var live int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM athena_files WHERE path = ?`, digestPath).Scan(&live); err != nil {
		return Attachment{}, fmt.Errorf("integrations: read the attachment bytes: %w", err)
	}
	meta := files.Meta{Actor: actor, Source: "attachments"}
	if live == 0 {
		if _, err := s.Move(ctx, stagedPath, digestPath, files.Expect{Hash: files.Hash(content)}, meta); err != nil {
			if !errors.Is(err, files.ErrExists) {
				return Attachment{}, fmt.Errorf("integrations: restore the attachment bytes: %w", err)
			}
		} else {
			return existing, nil
		}
	}
	if err := s.Delete(ctx, stagedPath, files.Expect{Hash: files.Hash(content)}, meta); err != nil {
		return Attachment{}, fmt.Errorf("integrations: drop the staged upload: %w", err)
	}
	return existing, nil
}

// Download authorises and reads one attachment: its row and the bytes
// at its storage path, refused when the bytes no longer match the
// recorded digest.
func Download(ctx context.Context, db *sql.DB, s *files.Store, id string, access Access) (Attachment, []byte, error) {
	ctx, span := otel.Tracer("athena/integrations").Start(ctx, "athena.integrations.attachments.download")
	defer span.End()
	outcome := "ok"
	defer func() { span.SetAttributes(attribute.String("athena.outcome", outcome)) }()
	attachment, content, err := download(ctx, db, s, id, access)
	if err != nil {
		outcome = "error"
		span.RecordError(err)
		return Attachment{}, nil, err
	}
	span.SetAttributes(attribute.String("athena.attachment_id", attachment.ID), attribute.Int64("athena.size_bytes", attachment.SizeBytes))
	return attachment, content, nil
}

func download(ctx context.Context, db *sql.DB, s *files.Store, id string, access Access) (Attachment, []byte, error) {
	row := db.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM athena_attachments WHERE id = ?`, id)
	attachment, err := scanAttachment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, nil, ErrAttachmentNotFound
	}
	if err != nil {
		return Attachment{}, nil, fmt.Errorf("integrations: read the attachment: %w", err)
	}
	allowed, err := access.CanRead(ctx, attachment.OwnerType, attachment.OwnerID)
	if err != nil || !allowed {
		return Attachment{}, nil, ErrAccessDenied
	}
	info, content, err := s.Get(ctx, attachment.StoragePath, 0)
	if err != nil {
		return Attachment{}, nil, fmt.Errorf("integrations: read the attachment bytes: %w", err)
	}
	if info.Hash != attachment.Digest {
		return Attachment{}, nil, fmt.Errorf("integrations: the bytes of attachment %s no longer match its digest", attachment.ID)
	}
	return attachment, content, nil
}

// ListAttachments returns the latest version of each file on the
// Record, ordered by file name. The caller needs read access.
func ListAttachments(ctx context.Context, db *sql.DB, ownerType, ownerID string, access Access) ([]Attachment, error) {
	if err := checkOwner(ownerType, ownerID); err != nil {
		return nil, err
	}
	allowed, err := access.CanRead(ctx, ownerType, ownerID)
	if err != nil || !allowed {
		return nil, ErrAccessDenied
	}
	rows, err := db.QueryContext(ctx, `SELECT `+attachmentColumns+` FROM athena_attachments a
		WHERE owner_type = ? AND owner_id = ? AND version = (
			SELECT MAX(version) FROM athena_attachments
			WHERE owner_type = a.owner_type AND owner_id = a.owner_id AND file_name = a.file_name)
		ORDER BY file_name`, ownerType, ownerID)
	if err != nil {
		return nil, fmt.Errorf("integrations: list the attachments: %w", err)
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		attachment, err := scanAttachment(rows)
		if err != nil {
			return nil, fmt.Errorf("integrations: list the attachments: %w", err)
		}
		out = append(out, attachment)
	}
	return out, rows.Err()
}

// AttachmentVersions returns every version of one file on the Record,
// oldest first. The caller needs read access.
func AttachmentVersions(ctx context.Context, db *sql.DB, ownerType, ownerID, fileName string, access Access) ([]Attachment, error) {
	if err := checkOwner(ownerType, ownerID); err != nil {
		return nil, err
	}
	if err := checkFileName(fileName); err != nil {
		return nil, err
	}
	allowed, err := access.CanRead(ctx, ownerType, ownerID)
	if err != nil || !allowed {
		return nil, ErrAccessDenied
	}
	rows, err := db.QueryContext(ctx, `SELECT `+attachmentColumns+` FROM athena_attachments
		WHERE owner_type = ? AND owner_id = ? AND file_name = ? ORDER BY version`, ownerType, ownerID, fileName)
	if err != nil {
		return nil, fmt.Errorf("integrations: list the attachment versions: %w", err)
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		attachment, err := scanAttachment(rows)
		if err != nil {
			return nil, fmt.Errorf("integrations: list the attachment versions: %w", err)
		}
		out = append(out, attachment)
	}
	return out, rows.Err()
}

// Detach removes one attachment version. When no row references its
// bytes anymore the bytes go too, best effort: whatever survives a
// crash or a race is swept by the abandoned-upload job, and attaching
// the same bytes again restores them. The caller needs modify access
// to the owner.
func Detach(ctx context.Context, db *sql.DB, s *files.Store, id string, meta files.Meta, access Access) error {
	ctx, span := otel.Tracer("athena/integrations").Start(ctx, "athena.integrations.attachments.detach")
	defer span.End()
	outcome := "ok"
	defer func() { span.SetAttributes(attribute.String("athena.outcome", outcome)) }()
	if err := detach(ctx, db, s, id, meta, access); err != nil {
		outcome = "error"
		span.RecordError(err)
		return err
	}
	span.SetAttributes(attribute.String("athena.attachment_id", id))
	return nil
}

func detach(ctx context.Context, db *sql.DB, s *files.Store, id string, meta files.Meta, access Access) error {
	row := db.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM athena_attachments WHERE id = ?`, id)
	attachment, err := scanAttachment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAttachmentNotFound
	}
	if err != nil {
		return fmt.Errorf("integrations: read the attachment: %w", err)
	}
	allowed, err := access.CanModify(ctx, attachment.OwnerType, attachment.OwnerID)
	if err != nil || !allowed {
		return ErrAccessDenied
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM athena_attachments WHERE id = ?`, id); err != nil {
		return fmt.Errorf("integrations: detach the attachment: %w", err)
	}
	var refs int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM athena_attachments WHERE digest = ?`, attachment.Digest).Scan(&refs); err != nil {
		return fmt.Errorf("integrations: count the attachment bytes: %w", err)
	}
	if refs > 0 {
		return nil
	}
	var hash string
	if err := db.QueryRowContext(ctx, `SELECT hash FROM athena_files WHERE path = ?`, attachment.StoragePath).Scan(&hash); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return fmt.Errorf("integrations: read the attachment bytes: %w", err)
	}
	if err := s.Delete(ctx, attachment.StoragePath, files.Expect{Hash: hash}, meta); err != nil &&
		!errors.Is(err, files.ErrNotFound) && !errors.Is(err, files.ErrStale) {
		return fmt.Errorf("integrations: delete the attachment bytes: %w", err)
	}
	return nil
}
