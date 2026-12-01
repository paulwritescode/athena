// Comment tests: notes and mentions on Records with Record
// visibility.
package integrations_test

import (
	"context"
	"strings"
	"testing"

	"athena-erp/internal/integrations"
)

func TestComments(t *testing.T) {
	ctx := context.Background()
	db := migrate(t)
	recordType, recordID := "invoice", "01911111-2222-7333-8444-555555555555"

	first, err := integrations.AddComment(ctx, db, recordType, recordID, "walt", "Called about the late loaves.", []string{"rita"}, openAccess)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if first.ID == "" || len(first.Mentions) != 1 || first.Mentions[0] != "rita" {
		t.Fatalf("added = %+v, want the mention kept", first)
	}
	second, err := integrations.AddComment(ctx, db, recordType, recordID, "rita", "Credited, see you Thursday.", []string{"@walt", "  ", "@walt"}, openAccess)
	if err != nil {
		t.Fatalf("add second: %v", err)
	}
	if len(second.Mentions) != 2 || second.Mentions[0] != "walt" {
		t.Fatalf("added = %+v, want mentions trimmed of @ and blanks", second)
	}

	comments, err := integrations.ListComments(ctx, db, recordType, recordID, 10, openAccess)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(comments) != 2 || comments[0].ID != first.ID || comments[1].ID != second.ID {
		t.Fatalf("list = %+v, want both comments oldest first", comments)
	}
	if comments[1].Author != "rita" || len(comments[1].Mentions) != 2 {
		t.Fatalf("listed = %+v, want author and mentions round-tripped", comments[1])
	}

	// Other Records see nothing; the hidden cannot be read.
	others, err := integrations.ListComments(ctx, db, recordType, "01911111-2222-7333-8444-666666666666", 10, openAccess)
	if err != nil || len(others) != 0 {
		t.Fatalf("list of another record = %+v, %v, want nothing", others, err)
	}
	if _, err := integrations.ListComments(ctx, db, recordType, recordID, 10, testAccess{}); err != integrations.ErrAccessDenied {
		t.Fatalf("list without read access = %v, want access denied", err)
	}
	if _, err := integrations.AddComment(ctx, db, recordType, recordID, "walt", "No.", nil, testAccess{read: true}); err != integrations.ErrAccessDenied {
		t.Fatalf("add with read-only access = %v, want access denied", err)
	}

	// Validation refuses empties and excess.
	for name, call := range map[string]func() error{
		"empty body": func() error {
			_, err := integrations.AddComment(ctx, db, recordType, recordID, "walt", "  ", nil, openAccess)
			return err
		},
		"empty author": func() error {
			_, err := integrations.AddComment(ctx, db, recordType, recordID, "", "Hi.", nil, openAccess)
			return err
		},
		"long body": func() error {
			_, err := integrations.AddComment(ctx, db, recordType, recordID, "walt", strings.Repeat("x", integrations.MaxCommentBodyRunes+1), nil, openAccess)
			return err
		},
	} {
		if err := call(); err == nil {
			t.Fatalf("%s: add succeeded, want an error", name)
		}
	}

	if err := integrations.DeleteComment(ctx, db, first.ID, testAccess{read: true}); err != integrations.ErrAccessDenied {
		t.Fatalf("delete with read-only access = %v, want access denied", err)
	}
	if err := integrations.DeleteComment(ctx, db, first.ID, openAccess); err != nil {
		t.Fatalf("delete: %v", err)
	}
	comments, err = integrations.ListComments(ctx, db, recordType, recordID, 10, openAccess)
	if err != nil || len(comments) != 1 || comments[0].ID != second.ID {
		t.Fatalf("list after delete = %+v, %v, want only the second", comments, err)
	}
	if err := integrations.DeleteComment(ctx, db, first.ID, openAccess); err != integrations.ErrCommentNotFound {
		t.Fatalf("second delete = %v, want not found", err)
	}
}
