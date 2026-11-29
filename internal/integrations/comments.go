// Comments and mentions on Records (batch-2 G15, Requirement 15.7):
// short notes that inherit the Record's visibility, with @-mentions
// stored for the Desk to highlight in C10 slice 5. Adding needs modify
// access to the Record; listing needs read access. The RPC and Desk
// surface land with slice 5.
package integrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxCommentBodyRunes is the longest comment body.
const MaxCommentBodyRunes = 10000

// MaxMentions is the most @-mentions one comment may carry.
const MaxMentions = 20

// MaxCommentsPage caps one comment listing.
const MaxCommentsPage = 100

// Comment is one note on a Record with its mentions.
type Comment struct {
	ID         string
	RecordType string
	RecordID   string
	Author     string
	Body       string
	Mentions   []string
	CreatedAt  time.Time
}

// AddComment stores a note on a Record. The caller needs modify access;
// the author is recorded for the Audit Log in slice 5. Mentions are
// usernames without the @ sign; blanks are dropped.
func AddComment(ctx context.Context, db *sql.DB, recordType, recordID, author, body string, mentions []string, access Access) (Comment, error) {
	if !recordKeyPattern.MatchString(recordType) {
		return Comment{}, fmt.Errorf("integrations: record type %q is not a Record Type key", recordType)
	}
	if recordID == "" || len(recordID) > 36 {
		return Comment{}, fmt.Errorf("integrations: record id must be 1 to 36 characters")
	}
	if author == "" || utf8.RuneCountInString(author) > 140 {
		return Comment{}, fmt.Errorf("integrations: the comment author must be 1 to 140 characters")
	}
	if strings.TrimSpace(body) == "" {
		return Comment{}, fmt.Errorf("integrations: the comment body must not be empty")
	}
	if utf8.RuneCountInString(body) > MaxCommentBodyRunes {
		return Comment{}, fmt.Errorf("integrations: the comment body holds more than %d characters", MaxCommentBodyRunes)
	}
	kept := make([]string, 0, len(mentions))
	for _, mention := range mentions {
		mention = strings.TrimSpace(strings.TrimPrefix(mention, "@"))
		if mention == "" {
			continue
		}
		if utf8.RuneCountInString(mention) > 140 {
			return Comment{}, fmt.Errorf("integrations: the mention %q is longer than 140 characters", mention)
		}
		kept = append(kept, mention)
	}
	if len(kept) > MaxMentions {
		return Comment{}, fmt.Errorf("integrations: a comment carries at most %d mentions", MaxMentions)
	}
	allowed, err := access.CanModify(ctx, recordType, recordID)
	if err != nil || !allowed {
		return Comment{}, ErrAccessDenied
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return Comment{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Comment{}, err
	}
	comment := Comment{ID: id.String(), RecordType: recordType, RecordID: recordID, Author: author, Body: body, Mentions: kept}
	if _, err := db.ExecContext(ctx, `INSERT INTO athena_comments (id, record_type, record_id, author, body, mentions) VALUES (?, ?, ?, ?, ?, ?)`,
		comment.ID, comment.RecordType, comment.RecordID, comment.Author, comment.Body, string(encoded)); err != nil {
		return Comment{}, fmt.Errorf("integrations: add the comment: %w", err)
	}
	return comment, nil
}

// ListComments returns the Record's comments oldest first. The caller
// needs read access; comments inherit Record visibility on every read,
// so narrowed Grants hide them again.
func ListComments(ctx context.Context, db *sql.DB, recordType, recordID string, limit int, access Access) ([]Comment, error) {
	if !recordKeyPattern.MatchString(recordType) {
		return nil, fmt.Errorf("integrations: record type %q is not a Record Type key", recordType)
	}
	if recordID == "" || len(recordID) > 36 {
		return nil, fmt.Errorf("integrations: record id must be 1 to 36 characters")
	}
	if limit < 1 {
		limit = 1
	}
	if limit > MaxCommentsPage {
		limit = MaxCommentsPage
	}
	allowed, err := access.CanRead(ctx, recordType, recordID)
	if err != nil || !allowed {
		return nil, ErrAccessDenied
	}
	rows, err := db.QueryContext(ctx, `SELECT id, author, body, mentions, created_at FROM athena_comments
		WHERE record_type = ? AND record_id = ? ORDER BY created_at, id LIMIT ?`, recordType, recordID, limit)
	if err != nil {
		return nil, fmt.Errorf("integrations: list the comments: %w", err)
	}
	defer rows.Close()
	var out []Comment
	for rows.Next() {
		var comment Comment
		var encoded sql.NullString
		comment.RecordType, comment.RecordID = recordType, recordID
		if err := rows.Scan(&comment.ID, &comment.Author, &comment.Body, &encoded, &comment.CreatedAt); err != nil {
			return nil, fmt.Errorf("integrations: list the comments: %w", err)
		}
		if encoded.Valid && encoded.String != "" {
			if err := json.Unmarshal([]byte(encoded.String), &comment.Mentions); err != nil {
				return nil, fmt.Errorf("integrations: list the comments: %w", err)
			}
		}
		out = append(out, comment)
	}
	return out, rows.Err()
}

// ErrCommentNotFound is a delete for a comment id the caller may not
// see or that was never stored.
var ErrCommentNotFound = errors.New("integrations: comment not found")

// DeleteComment removes one comment. The caller needs modify access to
// the Record it sits on.
func DeleteComment(ctx context.Context, db *sql.DB, id string, access Access) error {
	var recordType, recordID string
	if err := db.QueryRowContext(ctx, `SELECT record_type, record_id FROM athena_comments WHERE id = ?`, id).Scan(&recordType, &recordID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrCommentNotFound
		}
		return fmt.Errorf("integrations: read the comment: %w", err)
	}
	allowed, err := access.CanModify(ctx, recordType, recordID)
	if err != nil || !allowed {
		return ErrAccessDenied
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM athena_comments WHERE id = ?`, id); err != nil {
		return fmt.Errorf("integrations: delete the comment: %w", err)
	}
	return nil
}
