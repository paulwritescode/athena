package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/gen/athena/v1/athenav1connect"
	"athena-erp/internal/auth"
	"athena-erp/internal/files"
	"athena-erp/internal/integrations"
	"athena-erp/internal/lifecycle"

	"connectrpc.com/connect/v2"
	"github.com/go-sql-driver/mysql"
)

// integrationService serves IntegrationService (ADR-0035, Proposed):
// attachments, comments, search, import and export over the one write
// path, each behind the caller's Grants on the Record and its row Scope.
// The CLI uses the same type through Kernel.Integrations and acts as the
// operator.
type integrationService struct {
	db      *sql.DB
	files   *files.Store
	records recordService
}

// newIntegrationService returns a handler over the Workspace directory.
// Without a directory the attachment procedures fail with a clear
// message; the others still work.
func newIntegrationService(workspace *Workspace, db *sql.DB, hooks *lifecycle.Registry, slug string) integrationService {
	s := integrationService{db: db, records: recordService{db: db, hooks: hooks, workspace: slug}}
	if workspace == nil || workspace.Root == "" || db == nil {
		return s
	}
	if store, err := files.Open(workspace.Root, db, dialect); err == nil {
		s.files = store
	}
	return s
}

func (s integrationService) ready() error {
	if s.db == nil {
		return connect.NewError(connect.CodeUnavailable, "the database is not configured")
	}
	return nil
}

func (s integrationService) readyFiles() error {
	if err := s.ready(); err != nil {
		return err
	}
	if s.files == nil {
		return connect.NewError(connect.CodeFailedPrecondition, "this server has no Workspace directory; start it with athena run")
	}
	return nil
}

// recordAccess implements integrations.Access from the caller's Grants: a
// Record is reachable when it exists (and is not soft-deleted), the
// principal's Grants allow the action on its type and its row Scope covers
// the row. Errors and misses both deny, so existence never leaks. The
// operator (no principal) reaches every existing Record.
type recordAccess struct {
	s integrationService
	p *auth.Principal
	// scope narrows reads to one view scope Record (ADR-0036); nil is the combined view.
	scope *viewScope
}

func (s integrationService) access(ctx context.Context) (recordAccess, error) {
	p, err := accessFor(ctx)
	if err != nil {
		return recordAccess{}, err
	}
	return recordAccess{s: s, p: p}, nil
}

func (a recordAccess) CanRead(ctx context.Context, recordType, recordID string) (bool, error) {
	return a.allowed(ctx, recordType, recordID, auth.ActionRead)
}

func (a recordAccess) CanModify(ctx context.Context, recordType, recordID string) (bool, error) {
	return a.allowed(ctx, recordType, recordID, auth.ActionWrite)
}

func (a recordAccess) allowed(ctx context.Context, recordType, recordID, action string) (bool, error) {
	d, err := loadRecordTypeFrom(ctx, a.s.db, recordType)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return false, nil
		}
		return false, err
	}
	if a.p != nil && !a.p.Can(d.Name, action) {
		return false, nil
	}
	query := "SELECT 1 FROM " + dialect.QuoteIdent(recordTypeTableName(d.Name)) + " WHERE `id` = ?"
	if live := liveClause(dialect, d); live != "" {
		query += " AND " + live
	}
	rows, err := a.s.db.QueryContext(ctx, query+" LIMIT 1", recordID)
	if err != nil {
		return false, err
	}
	found := rows.Next()
	rows.Close()
	if !found {
		return false, nil
	}
	if action == auth.ActionRead {
		if w, args, ok := a.scope.predicate(d); ok {
			rows, err := a.s.db.QueryContext(ctx, "SELECT 1 FROM "+dialect.QuoteIdent(recordTypeTableName(d.Name))+" WHERE `id` = ? AND "+w+" LIMIT 1", append([]any{recordID}, args...)...)
			if err != nil {
				return false, err
			}
			inScope := rows.Next()
			rows.Close()
			if !inScope {
				return false, nil
			}
		}
	}
	if a.p == nil {
		return true, nil
	}
	if err := authorizeRecord(ctx, a.s.db, a.p, d, recordID, action); err != nil {
		return false, nil
	}
	return true, nil
}

// integrationError maps an integrations or file store error to the
// response a caller sees. Missing and denied look the same. Database and
// storage faults are logged and hidden; every other message names a rule
// the caller broke and holds no request material.
func integrationError(action string, err error) error {
	var driverErr *mysql.MySQLError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, integrations.ErrAccessDenied), errors.Is(err, integrations.ErrAttachmentNotFound), errors.Is(err, integrations.ErrCommentNotFound):
		return connect.NewError(connect.CodeNotFound, "the record, attachment or comment does not exist")
	case errors.Is(err, integrations.ErrPlanInvalid):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, files.ErrNotFound), errors.Is(err, files.ErrExists), errors.Is(err, files.ErrStale), errors.Is(err, files.ErrLimit),
		errors.Is(err, files.ErrInvalidPath), errors.Is(err, files.ErrTooLarge), errors.Is(err, files.ErrNotText), errors.Is(err, files.ErrNotImage), errors.Is(err, files.ErrInvalidFile):
		return fileError(action, err)
	case errors.As(err, &driverErr), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded), errors.Is(err, sql.ErrConnDone):
		return internalError(action, err)
	}
	var connectErr *connect.Error
	if errors.As(err, &connectErr) {
		return err
	}
	if strings.HasPrefix(err.Error(), "integrations: ") {
		return connect.NewError(connect.CodeInvalidArgument, strings.TrimPrefix(err.Error(), "integrations: "))
	}
	return internalError(action, err)
}

func attachmentMessage(a integrations.Attachment) *athenav1.Attachment {
	return &athenav1.Attachment{
		Id: a.ID, RecordTypeKey: a.OwnerType, RecordId: a.OwnerID, FileName: a.FileName, Digest: a.Digest,
		MediaType: a.MediaType, SizeBytes: a.SizeBytes, Version: a.Version, UploadedBy: a.UploadedBy,
		CreatedAt: formatAt(a.CreatedAt),
	}
}

func commentMessage(c integrations.Comment) *athenav1.Comment {
	return &athenav1.Comment{
		Id: c.ID, RecordTypeKey: c.RecordType, RecordId: c.RecordID, Author: c.Author, Body: c.Body,
		Mentions: c.Mentions, CreatedAt: formatAt(c.CreatedAt),
	}
}

func (s integrationService) ListAttachments(ctx context.Context, req *athenav1.ListAttachmentsRequest) (res *athenav1.ListAttachmentsResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "list_attachments", req.GetRecordTypeKey())
	defer func() { end(err) }()
	if err := s.ready(); err != nil {
		return nil, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	var found []integrations.Attachment
	if req.GetFileName() != "" {
		found, err = integrations.AttachmentVersions(ctx, s.db, req.GetRecordTypeKey(), req.GetRecordId(), req.GetFileName(), access)
	} else {
		found, err = integrations.ListAttachments(ctx, s.db, req.GetRecordTypeKey(), req.GetRecordId(), access)
	}
	if err != nil {
		return nil, integrationError("list attachments", err)
	}
	res = &athenav1.ListAttachmentsResponse{}
	for _, a := range found {
		res.Attachments = append(res.Attachments, attachmentMessage(a))
	}
	return res, nil
}

func (s integrationService) UploadAttachment(ctx context.Context, req *athenav1.UploadAttachmentRequest) (res *athenav1.UploadAttachmentResponse, err error) {
	ctx, meta, end := fileOp(ctx, "upload_attachment", "")
	defer func() { end(err, len(req.GetContent()), 1) }()
	if err := s.readyFiles(); err != nil {
		return nil, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	// Check the Record first, so a caller who cannot modify it stages nothing.
	allowed, err := access.CanModify(ctx, req.GetRecordTypeKey(), req.GetRecordId())
	if err != nil {
		return nil, internalError("check access", err)
	}
	if !allowed {
		return nil, integrationError("upload attachment", integrations.ErrAccessDenied)
	}
	staged, err := integrations.Stage(ctx, s.files, req.GetFileName(), req.GetContent(), meta)
	if err != nil {
		return nil, integrationError("upload attachment", err)
	}
	attached, err := integrations.Attach(ctx, s.db, s.files, req.GetRecordTypeKey(), req.GetRecordId(), req.GetFileName(), staged, displayActor(ctx), access)
	if err != nil {
		return nil, integrationError("upload attachment", err)
	}
	return &athenav1.UploadAttachmentResponse{Attachment: attachmentMessage(attached)}, nil
}

func (s integrationService) DownloadAttachment(ctx context.Context, req *athenav1.DownloadAttachmentRequest) (res *athenav1.DownloadAttachmentResponse, err error) {
	ctx, _, end := fileOp(ctx, "download_attachment", "")
	defer func() { end(err, len(res.GetContent()), 1) }()
	if err := s.readyFiles(); err != nil {
		return nil, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	attachment, content, err := integrations.Download(ctx, s.db, s.files, req.GetId(), access)
	if err != nil {
		return nil, integrationError("download attachment", err)
	}
	return &athenav1.DownloadAttachmentResponse{Attachment: attachmentMessage(attachment), Content: content}, nil
}

func (s integrationService) DeleteAttachment(ctx context.Context, req *athenav1.DeleteAttachmentRequest) (res *athenav1.DeleteAttachmentResponse, err error) {
	ctx, meta, end := fileOp(ctx, "delete_attachment", "")
	defer func() { end(err, 0, 1) }()
	if err := s.readyFiles(); err != nil {
		return nil, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	if err := integrations.Detach(ctx, s.db, s.files, req.GetId(), meta, access); err != nil {
		return nil, integrationError("delete attachment", err)
	}
	return &athenav1.DeleteAttachmentResponse{}, nil
}

func (s integrationService) ListComments(ctx context.Context, req *athenav1.ListCommentsRequest) (res *athenav1.ListCommentsResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "list_comments", req.GetRecordTypeKey())
	defer func() { end(err) }()
	if err := s.ready(); err != nil {
		return nil, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	found, err := integrations.ListComments(ctx, s.db, req.GetRecordTypeKey(), req.GetRecordId(), int(req.GetLimit()), access)
	if err != nil {
		return nil, integrationError("list comments", err)
	}
	res = &athenav1.ListCommentsResponse{}
	for _, c := range found {
		res.Comments = append(res.Comments, commentMessage(c))
	}
	return res, nil
}

func (s integrationService) AddComment(ctx context.Context, req *athenav1.AddCommentRequest) (res *athenav1.AddCommentResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "add_comment", req.GetRecordTypeKey())
	defer func() { end(err) }()
	if err := s.ready(); err != nil {
		return nil, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	comment, err := integrations.AddComment(ctx, s.db, req.GetRecordTypeKey(), req.GetRecordId(), displayActor(ctx), req.GetBody(), req.GetMentions(), access)
	if err != nil {
		return nil, integrationError("add comment", err)
	}
	return &athenav1.AddCommentResponse{Comment: commentMessage(comment)}, nil
}

func (s integrationService) DeleteComment(ctx context.Context, req *athenav1.DeleteCommentRequest) (res *athenav1.DeleteCommentResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "delete_comment", req.GetRecordTypeKey())
	defer func() { end(err) }()
	if err := s.ready(); err != nil {
		return nil, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	if err := integrations.DeleteComment(ctx, s.db, req.GetId(), access); err != nil {
		return nil, integrationError("delete comment", err)
	}
	return &athenav1.DeleteCommentResponse{}, nil
}

// searchLimit defaults a search to 20 hits.
func searchLimit(want int32) int {
	if want <= 0 {
		return 20
	}
	return int(want)
}

func (s integrationService) Search(ctx context.Context, req *athenav1.SearchRequest) (res *athenav1.SearchResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "search", "")
	defer func() { end(err) }()
	if err := s.ready(); err != nil {
		return nil, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	if access.scope, err = resolveViewScope(ctx, s.db, req.GetViewScopeRecordId()); err != nil {
		return nil, err
	}
	hits, err := integrations.Search(ctx, s.db, dialect, req.GetQuery(), searchLimit(req.GetLimit()), access)
	if err != nil {
		return nil, integrationError("search", err)
	}
	res = &athenav1.SearchResponse{}
	for _, hit := range hits {
		res.Hits = append(res.Hits, &athenav1.SearchHit{
			RecordTypeKey: hit.RecordType, RecordId: hit.RecordID, Title: hit.Title, Snippet: hit.Snippet, Relevance: hit.Relevance,
		})
	}
	return res, nil
}

// ListProviderEvents returns the inbox evidence rows, newest first, without
// the raw body. Ids are UUIDv7, so id order is arrival order.
func (s integrationService) ListProviderEvents(ctx context.Context, req *athenav1.ListProviderEventsRequest) (res *athenav1.ListProviderEventsResponse, err error) {
	ctx, _, end := startKernelSpan(ctx, "list_provider_events", "")
	defer func() { end(err) }()
	if err := s.ready(); err != nil {
		return nil, err
	}
	if _, err := requireSystem(ctx, auth.PermissionBuild); err != nil {
		return nil, err
	}
	size := queuePageSize(req.GetPageSize())
	where, args := "1 = 1", []any{}
	if req.GetProvider() != "" {
		where += " AND provider = ?"
		args = append(args, req.GetProvider())
	}
	if req.GetPageToken() != "" {
		where += " AND id < ?"
		args = append(args, req.GetPageToken())
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, provider, provider_event_id, operation_id, key_version, created_at
		FROM athena_provider_inbox WHERE `+where+` ORDER BY id DESC LIMIT ?`, append(args, size+1)...)
	if err != nil {
		return nil, internalError("list provider events", err)
	}
	defer rows.Close()
	res = &athenav1.ListProviderEventsResponse{}
	for rows.Next() {
		var event athenav1.ProviderEvent
		var at time.Time
		if err := rows.Scan(&event.Id, &event.Provider, &event.ProviderEventId, &event.OperationId, &event.KeyVersion, &at); err != nil {
			return nil, internalError("list provider events", err)
		}
		event.CreatedAt = formatAt(at)
		if len(res.Events) == size {
			res.NextPageToken = res.Events[size-1].Id
			break
		}
		res.Events = append(res.Events, &event)
	}
	if err := rows.Err(); err != nil {
		return nil, internalError("list provider events", err)
	}
	return res, nil
}

var _ athenav1connect.IntegrationServiceHandler = integrationService{}

// indexRecord writes the search row of a saved Record: its label (or a
// short name from the id) as the title and its plain text fields as the
// content. Fields above permission level 0, links, images and checkboxes
// stay out, so a snippet never shows what a reader's field level would hide.
// A failure is logged and never fails the save: search is a view over the
// Record, and `athena search reindex` rebuilds it.
func indexRecord(ctx context.Context, db *sql.DB, d recordTypeDefinition, record *athenav1.Record) {
	if db == nil || record == nil {
		return
	}
	text := func(name string) string {
		return strings.TrimSpace(record.GetValues()[name].GetStringValue())
	}
	title := ""
	for _, field := range d.Fields {
		if field.Name == d.LabelField && field.PermissionLevel == 0 {
			title = text(field.Name)
		}
	}
	if title == "" {
		title = fmt.Sprintf("%s %s", d.Label, record.GetId()[:min(8, len(record.GetId()))])
	}
	var parts []string
	for _, field := range d.Fields {
		switch field.Type {
		case "Link", "Image", "Checkbox", "Money":
			continue
		}
		if field.PermissionLevel > 0 || field.Name == d.LabelField {
			continue
		}
		if value := text(field.Name); value != "" {
			parts = append(parts, value)
		}
	}
	if err := integrations.IndexRecord(ctx, db, dialect, d.Name, record.GetId(), title, strings.Join(parts, " ")); err != nil {
		log.Printf("search index: could not index a %s record", d.Name)
	}
}

// unindexRecord drops the search row of a deleted Record.
func unindexRecord(ctx context.Context, db *sql.DB, d recordTypeDefinition, id string) {
	if db == nil {
		return
	}
	if err := integrations.RemoveFromIndex(ctx, db, d.Name, id); err != nil {
		log.Printf("search index: could not remove a %s record", d.Name)
	}
}

// Reindex rebuilds the search rows of one top-level Record Type from its
// saved Records and reports how many it wrote. Records saved before search
// existed, and Records created by Packs or amend, appear after it runs.
func (k *Kernel) Reindex(ctx context.Context, recordType string) (int, error) {
	records := recordService{db: k.db}
	d, err := records.recordType(ctx, recordType)
	if err != nil {
		return 0, err
	}
	if d.kind() == kindChild {
		return 0, invalid("a child Record Type has no search rows of its own")
	}
	count, token := 0, ""
	for {
		page, err := records.ListRecords(ctx, &athenav1.ListRecordsRequest{RecordTypeKey: d.Name, PageSize: 200, PageToken: token})
		if err != nil {
			return count, err
		}
		for _, record := range page.GetRecords() {
			indexRecord(ctx, k.db, d, record)
			count++
		}
		if token = page.GetNextPageToken(); token == "" {
			return count, nil
		}
	}
}
