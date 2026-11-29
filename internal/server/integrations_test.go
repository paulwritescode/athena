package server

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"

	"connectrpc.com/connect/v2"
)

func testPNG(t *testing.T, variant ...int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: 200, B: uint8(len(variant) * 100), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type integrationFixture struct {
	svc     integrationService
	records recordService
	north   *athenav1.Record
	south   *athenav1.Record
}

// newIntegrationFixture saves a Record Type with a label field and two
// Records in different regions, over a Workspace directory.
func newIntegrationFixture(t *testing.T) *integrationFixture {
	t.Helper()
	types, records := newServices(t)
	if err := saveType(t, types, &athenav1.RecordType{Key: "intnote", Label: "Note", Kind: "master", LabelField: "title", Fields: []*athenav1.RecordTypeField{
		{Key: "title", Label: "Title", Type: "Text"},
		{Key: "region", Label: "Region", Type: "Text"},
		{Key: "body", Label: "Body", Type: "Long text"},
		{Key: "secret", Label: "Secret", Type: "Text", PermissionLevel: 5},
	}}); err != nil {
		t.Fatal(err)
	}
	svc := newIntegrationService(&Workspace{Root: t.TempDir()}, records.db, nil, "")
	t.Cleanup(func() { _ = svc.files.Close() })
	f := &integrationFixture{svc: svc, records: svc.records}
	create := func(title, region string) *athenav1.Record {
		res, err := svc.records.CreateRecord(context.Background(), &athenav1.CreateRecordRequest{RecordTypeKey: "intnote", Values: map[string]*athenav1.FieldValue{
			"title": text(title), "region": text(region), "body": text("harbour lanterns"), "secret": text("hidden words"),
		}})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetRecord()
	}
	f.north = create("Northern ledger", "north")
	f.south = create("Southern ledger", "south")
	return f
}

// northOnly is a principal whose only Assignment reads and writes Records
// of the north region.
func northOnly(ctx context.Context) context.Context {
	return auth.WithPrincipal(ctx, &auth.Principal{UserID: "u1", Username: "nora",
		Assignments: []auth.Assignment{{ID: "a", Active: true, Grants: []auth.Grant{
			grantOf("intnote", 0, `doc.region == "north"`, auth.ActionRead, auth.ActionWrite, auth.ActionCreate),
		}}}})
}

func TestIntegrationAttachmentsFollowRecordScope(t *testing.T) {
	f := newIntegrationFixture(t)
	ctx := context.Background()
	up, err := f.svc.UploadAttachment(ctx, &athenav1.UploadAttachmentRequest{RecordTypeKey: "intnote", RecordId: f.north.GetId(), FileName: "photo.png", Content: testPNG(t)})
	if err != nil {
		t.Fatalf("operator upload: %v", err)
	}
	if up.GetAttachment().GetVersion() != 1 || up.GetAttachment().GetMediaType() != "image/png" {
		t.Fatalf("attachment = %+v", up.GetAttachment())
	}
	scoped := northOnly(ctx)
	if _, err := f.svc.UploadAttachment(scoped, &athenav1.UploadAttachmentRequest{RecordTypeKey: "intnote", RecordId: f.north.GetId(), FileName: "second.png", Content: testPNG(t, 1)}); err != nil {
		t.Fatalf("scoped upload on an in-scope Record: %v", err)
	}
	if _, err := f.svc.UploadAttachment(scoped, &athenav1.UploadAttachmentRequest{RecordTypeKey: "intnote", RecordId: f.south.GetId(), FileName: "x.png", Content: testPNG(t)}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("upload on an out-of-scope Record: %v, want not found", err)
	}
	list, err := f.svc.ListAttachments(scoped, &athenav1.ListAttachmentsRequest{RecordTypeKey: "intnote", RecordId: f.north.GetId()})
	if err != nil || len(list.GetAttachments()) != 2 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if _, err := f.svc.ListAttachments(scoped, &athenav1.ListAttachmentsRequest{RecordTypeKey: "intnote", RecordId: f.south.GetId()}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("list on an out-of-scope Record: %v, want not found", err)
	}
	southern, err := f.svc.UploadAttachment(ctx, &athenav1.UploadAttachmentRequest{RecordTypeKey: "intnote", RecordId: f.south.GetId(), FileName: "south.png", Content: testPNG(t, 2)})
	if err != nil {
		t.Fatal(err)
	}
	// Downloading by id must apply the scope of the Record the attachment sits on.
	if _, err := f.svc.DownloadAttachment(scoped, &athenav1.DownloadAttachmentRequest{RecordTypeKey: "intnote", Id: southern.GetAttachment().GetId()}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("download of an out-of-scope attachment: %v, want not found", err)
	}
	got, err := f.svc.DownloadAttachment(scoped, &athenav1.DownloadAttachmentRequest{RecordTypeKey: "intnote", Id: up.GetAttachment().GetId()})
	if err != nil || len(got.GetContent()) == 0 || got.GetAttachment().GetMediaType() != "image/png" {
		t.Fatalf("download = %v, %v", got, err)
	}
	if _, err := f.svc.DeleteAttachment(scoped, &athenav1.DeleteAttachmentRequest{RecordTypeKey: "intnote", Id: southern.GetAttachment().GetId()}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("delete of an out-of-scope attachment: %v, want not found", err)
	}
	if _, err := f.svc.UploadAttachment(ctx, &athenav1.UploadAttachmentRequest{RecordTypeKey: "intnote", RecordId: f.north.GetId(), FileName: "notes.txt", Content: []byte("plain text")}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("non-image upload: %v, want invalid argument", err)
	}
}

func TestIntegrationCommentsInheritVisibility(t *testing.T) {
	f := newIntegrationFixture(t)
	ctx := context.Background()
	scoped := northOnly(ctx)
	added, err := f.svc.AddComment(scoped, &athenav1.AddCommentRequest{RecordTypeKey: "intnote", RecordId: f.north.GetId(), Body: "check this", Mentions: []string{"@ana"}})
	if err != nil {
		t.Fatal(err)
	}
	if added.GetComment().GetAuthor() != "nora" || len(added.GetComment().GetMentions()) != 1 || added.GetComment().GetMentions()[0] != "ana" {
		t.Fatalf("comment = %+v", added.GetComment())
	}
	if _, err := f.svc.AddComment(scoped, &athenav1.AddCommentRequest{RecordTypeKey: "intnote", RecordId: f.south.GetId(), Body: "no"}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("comment on an out-of-scope Record: %v, want not found", err)
	}
	if _, err := f.svc.ListComments(scoped, &athenav1.ListCommentsRequest{RecordTypeKey: "intnote", RecordId: f.south.GetId()}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("list on an out-of-scope Record: %v, want not found", err)
	}
	list, err := f.svc.ListComments(scoped, &athenav1.ListCommentsRequest{RecordTypeKey: "intnote", RecordId: f.north.GetId()})
	if err != nil || len(list.GetComments()) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if _, err := f.svc.DeleteComment(scoped, &athenav1.DeleteCommentRequest{RecordTypeKey: "intnote", Id: added.GetComment().GetId()}); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationSearchIsScopedAndIndexed(t *testing.T) {
	f := newIntegrationFixture(t)
	ctx := context.Background()
	all, err := f.svc.Search(ctx, &athenav1.SearchRequest{Query: "harbour lanterns"})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, hit := range all.GetHits() {
		found[hit.GetRecordId()] = true
		if strings.Contains(hit.GetSnippet(), "hidden") {
			t.Fatalf("a field above level 0 reached the index: %q", hit.GetSnippet())
		}
	}
	if !found[f.north.GetId()] || !found[f.south.GetId()] {
		t.Fatalf("operator hits = %v", found)
	}
	scoped, err := f.svc.Search(northOnly(ctx), &athenav1.SearchRequest{Query: "harbour lanterns"})
	if err != nil {
		t.Fatal(err)
	}
	for _, hit := range scoped.GetHits() {
		if hit.GetRecordId() == f.south.GetId() {
			t.Fatal("search returned a Record outside the caller's Scope")
		}
	}
	titled, err := f.svc.Search(ctx, &athenav1.SearchRequest{Query: "Northern"})
	if err != nil || len(titled.GetHits()) == 0 || titled.GetHits()[0].GetTitle() != "Northern ledger" {
		t.Fatalf("title search = %v, %v", titled, err)
	}
	// Deleting the Record drops its row.
	if _, err := f.svc.records.DeleteRecord(ctx, &athenav1.DeleteRecordRequest{RecordTypeKey: "intnote", Id: f.north.GetId(), ExpectedRevision: f.north.GetRevision()}); err != nil {
		t.Fatal(err)
	}
	after, err := f.svc.Search(ctx, &athenav1.SearchRequest{Query: "Northern"})
	if err != nil || len(after.GetHits()) != 0 {
		t.Fatalf("hits after delete = %v, %v", after, err)
	}
}

func TestIntegrationImportExportRoundTrip(t *testing.T) {
	f := newIntegrationFixture(t)
	ctx := context.Background()
	data := []byte("title,region,body\nImported one,east,first\nImported two,east,second\n")
	dry, err := f.svc.ImportRecords(ctx, &athenav1.ImportRecordsRequest{RecordTypeKey: "intnote", Format: "csv", Data: data, DryRun: true})
	if err != nil || !dry.GetValid() || len(dry.GetOutcomes()) != 0 {
		t.Fatalf("dry run = %v, %v", dry, err)
	}
	bad, err := f.svc.ImportRecords(ctx, &athenav1.ImportRecordsRequest{RecordTypeKey: "intnote", Format: "csv", Data: []byte("title,nope\nx,y\n")})
	if err != nil || bad.GetValid() || len(bad.GetOutcomes()) != 0 {
		t.Fatalf("invalid import = %v, %v", bad, err)
	}
	res, err := f.svc.ImportRecords(ctx, &athenav1.ImportRecordsRequest{RecordTypeKey: "intnote", Format: "csv", Data: data})
	if err != nil || len(res.GetOutcomes()) != 2 || res.GetOutcomes()[0].GetError() != "" {
		t.Fatalf("import = %v, %v", res, err)
	}
	exported, err := f.svc.ExportRecords(ctx, &athenav1.ExportRecordsRequest{RecordTypeKey: "intnote", Format: "csv"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exported.GetData()), "Imported two") || !strings.HasPrefix(string(exported.GetData()), "title,region,body,secret") {
		t.Fatalf("export = %q", exported.GetData())
	}
	// The scoped caller exports only the Records its Scope reads.
	scoped, err := f.svc.ExportRecords(northOnly(ctx), &athenav1.ExportRecordsRequest{RecordTypeKey: "intnote", Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(scoped.GetData()), "Imported") || strings.Contains(string(scoped.GetData()), "hidden words") {
		t.Fatalf("scoped export leaked: %s", scoped.GetData())
	}
	// Import reaches Records through the write path, so it is searchable.
	hits, err := f.svc.Search(ctx, &athenav1.SearchRequest{Query: "Imported"})
	if err != nil || len(hits.GetHits()) != 2 {
		t.Fatalf("search after import = %v, %v", hits, err)
	}
}

func TestIntegrationProviderEventsNeedBuild(t *testing.T) {
	f := newIntegrationFixture(t)
	plain := auth.WithPrincipal(context.Background(), &auth.Principal{UserID: "u2", Username: "pat"})
	if _, err := f.svc.ListProviderEvents(plain, &athenav1.ListProviderEventsRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("list without build: %v, want permission denied", err)
	}
	if _, err := f.svc.ListProviderEvents(context.Background(), &athenav1.ListProviderEventsRequest{}); err != nil {
		t.Fatalf("operator list: %v", err)
	}
}
