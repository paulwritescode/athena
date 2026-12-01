package server

import (
	"context"
	"strings"
	"testing"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/gen/athena/v1/athenav1connect"
	"athena-erp/internal/auth"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
)

// feed reads a stream on its own goroutine so a test can wait with a limit.
type feed struct {
	messages chan *athenav1.WatchChangesResponse
	errs     chan error
}

func watch(t *testing.T, s *session, after int64) *feed {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	stream, err := s.realtime.WatchChanges(ctx, &athenav1.WatchChangesRequest{AfterSeq: after})
	if err != nil {
		t.Fatal(err)
	}
	f := &feed{messages: make(chan *athenav1.WatchChangesResponse, 64), errs: make(chan error, 1)}
	go func() {
		for {
			m, err := stream.Receive()
			if err != nil {
				f.errs <- err
				return
			}
			f.messages <- m
		}
	}()
	// The first message says the stream is open.
	if m := f.next(t, 5*time.Second); m == nil || len(m.GetChanges()) != 0 {
		t.Fatalf("first message = %v", m)
	}
	return f
}

// next returns the next message with changes, or nil when none arrives in d.
func (f *feed) next(t *testing.T, d time.Duration) *athenav1.WatchChangesResponse {
	t.Helper()
	timeout := time.After(d)
	for {
		select {
		case m := <-f.messages:
			return m
		case err := <-f.errs:
			t.Fatalf("stream ended: %v", err)
		case <-timeout:
			return nil
		}
	}
}

func (f *feed) changes(t *testing.T, d time.Duration) []*athenav1.Change {
	t.Helper()
	deadline := time.Now().Add(d)
	var out []*athenav1.Change
	for time.Now().Before(deadline) {
		m := f.next(t, time.Until(deadline))
		if m == nil {
			break
		}
		out = append(out, m.GetChanges()...)
	}
	return out
}

func apiNote(t *testing.T, s *session, title string) string {
	t.Helper()
	res, err := s.records.CreateRecord(context.Background(), &athenav1.CreateRecordRequest{RecordTypeKey: "note", Values: map[string]*athenav1.FieldValue{"title": text(title)}})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetRecord().GetId()
}

func TestRealtimeDeliversAnotherSessionsWriteQuickly(t *testing.T) {
	f := newAccessFixture(t)
	f.notes(t)
	f.role(t, "reader", nil, grantOf("note", 0, "", auth.ActionRead))
	f.role(t, "writer", nil, grantOf("note", 0, "", auth.ActionRead, auth.ActionCreate, auth.ActionWrite))
	f.user(t, "reader", "reader")
	f.user(t, "writer", "writer")
	reader, writer := f.browser(t), f.browser(t)
	reader.login(t, "reader")
	writer.login(t, "writer")
	feed := watch(t, reader, 0)
	start := time.Now()
	id := apiNote(t, writer, "secret title")
	m := feed.next(t, 1500*time.Millisecond)
	if m == nil || len(m.GetChanges()) != 1 {
		t.Fatalf("no notice within the limit: %v", m)
	}
	if took := time.Since(start); took > time.Second+500*time.Millisecond {
		t.Fatalf("notice took %v", took)
	}
	c := m.GetChanges()[0]
	if c.GetRecordTypeKey() != "note" || c.GetRecordId() != id || c.GetRevision() != 1 || c.GetKind() != "created" || c.GetSource() != "api" || c.GetSeq() == 0 {
		t.Fatalf("change = %v", c)
	}
	// A notice names the Record and holds no value.
	fields := c.ProtoReflect().Descriptor().Fields()
	want := map[string]bool{"seq": true, "record_type_key": true, "record_id": true, "revision": true, "kind": true, "source": true}
	if fields.Len() != len(want) {
		t.Fatalf("Change has %d fields, want %d", fields.Len(), len(want))
	}
	for i := 0; i < fields.Len(); i++ {
		if !want[string(fields.Get(i).Name())] {
			t.Fatalf("Change has unexpected field %s", fields.Get(i).Name())
		}
	}
	raw, _ := proto.Marshal(m)
	if strings.Contains(string(raw), "secret title") {
		t.Fatal("a notice carried a Record value")
	}
	// An update arrives as a notice for the new revision.
	if _, err := writer.records.UpdateRecord(context.Background(), &athenav1.UpdateRecordRequest{RecordTypeKey: "note", Id: id, ExpectedRevision: 1, Values: map[string]*athenav1.FieldValue{"title": text("changed")}}); err != nil {
		t.Fatal(err)
	}
	if got := feed.changes(t, 1500*time.Millisecond); len(got) != 1 || got[0].GetKind() != "updated" || got[0].GetRevision() != 2 {
		t.Fatalf("update notices = %v", got)
	}
}

func TestRealtimeSendsNothingWithoutAReadGrant(t *testing.T) {
	f := newAccessFixture(t)
	f.notes(t)
	f.role(t, "writer", nil, grantOf("note", 0, "", auth.ActionRead, auth.ActionCreate, auth.ActionWrite))
	f.user(t, "writer", "writer")
	f.user(t, "nobody")
	writer, nobody := f.browser(t), f.browser(t)
	writer.login(t, "writer")
	nobody.login(t, "nobody")
	feed := watch(t, nobody, 0)
	apiNote(t, writer, "hidden")
	f.operatorNote(t, "also hidden")
	if got := feed.changes(t, 1500*time.Millisecond); len(got) != 0 {
		t.Fatalf("a user without a Grant got notices: %v", got)
	}
	res, err := nobody.realtime.ListChanges(context.Background(), &athenav1.ListChangesRequest{AfterSeq: 1})
	if err != nil || len(res.GetChanges()) != 0 || res.GetHeadSeq() < 2 {
		t.Fatalf("list = %v, %v", res, err)
	}
}

func TestRealtimeFollowsRowScope(t *testing.T) {
	f := newAccessFixture(t)
	f.notes(t)
	f.role(t, "own", nil, grantOf("note", 0, "doc.owner == user.name", auth.ActionRead, auth.ActionCreate, auth.ActionWrite, auth.ActionDelete))
	f.user(t, "alice", "own")
	f.user(t, "bob", "own")
	alice, bob := f.browser(t), f.browser(t)
	alice.login(t, "alice")
	bob.login(t, "bob")
	feed := watch(t, alice, 0)
	apiNote(t, bob, "bob's")
	f.operatorNote(t, "operator's")
	mine := apiNote(t, alice, "alice's")
	got := feed.changes(t, 1500*time.Millisecond)
	if len(got) != 1 || got[0].GetRecordId() != mine {
		t.Fatalf("notices = %v, want only %s", got, mine)
	}
	// A delete cannot be scope-checked, so it reaches holders of the type Grant.
	if _, err := alice.records.DeleteRecord(context.Background(), &athenav1.DeleteRecordRequest{RecordTypeKey: "note", Id: mine, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	if got := feed.changes(t, 1500*time.Millisecond); len(got) != 1 || got[0].GetKind() != "deleted" {
		t.Fatalf("delete notices = %v", got)
	}
}

func TestRealtimeResumeReplaysNothingTwice(t *testing.T) {
	f := newAccessFixture(t)
	f.notes(t)
	f.role(t, "writer", nil, grantOf("note", 0, "", auth.ActionRead, auth.ActionCreate, auth.ActionWrite))
	f.user(t, "writer", "writer")
	w := f.browser(t)
	w.login(t, "writer")
	ctx := context.Background()
	apiNote(t, w, "seed") // a chain with a head, since cursor 0 means "start at the head"
	start, err := w.realtime.ListChanges(ctx, &athenav1.ListChangesRequest{})
	if err != nil || len(start.GetChanges()) != 0 {
		t.Fatalf("start = %v, %v", start, err)
	}
	first, second := apiNote(t, w, "one"), apiNote(t, w, "two")
	res, err := w.realtime.ListChanges(ctx, &athenav1.ListChangesRequest{AfterSeq: start.GetNextSeq(), Limit: 1})
	if err != nil || len(res.GetChanges()) != 1 || res.GetChanges()[0].GetRecordId() != first || !res.GetMore() {
		t.Fatalf("first page = %v, %v", res, err)
	}
	res, err = w.realtime.ListChanges(ctx, &athenav1.ListChangesRequest{AfterSeq: res.GetNextSeq(), Limit: 1})
	if err != nil || len(res.GetChanges()) != 1 || res.GetChanges()[0].GetRecordId() != second || res.GetMore() {
		t.Fatalf("second page = %v, %v", res, err)
	}
	// A stream that resumes from the cursor sees the later write only.
	feed := watch(t, w, res.GetNextSeq())
	third := apiNote(t, w, "three")
	if got := feed.changes(t, 1500*time.Millisecond); len(got) != 1 || got[0].GetRecordId() != third {
		t.Fatalf("resumed notices = %v", got)
	}
	// A stream that resumes from the start replays the two it missed.
	again := watch(t, w, start.GetNextSeq())
	if got := again.changes(t, 1500*time.Millisecond); len(got) != 3 {
		t.Fatalf("replayed notices = %v", got)
	}
}

func TestRealtimeEndsWhenTheSessionIsRevoked(t *testing.T) {
	old := realtimeRecheck
	realtimeRecheck = 200 * time.Millisecond
	t.Cleanup(func() { realtimeRecheck = old })
	f := newAccessFixture(t)
	f.notes(t)
	f.role(t, "reader", nil, grantOf("note", 0, "", auth.ActionRead))
	f.user(t, "clerk", "reader")
	clerk, other := f.browser(t), f.browser(t)
	clerk.login(t, "clerk")
	other.login(t, "clerk")
	feed := watch(t, other, 0)
	ctx := context.Background()
	listed, err := other.auth.ListSessions(ctx, &athenav1.ListSessionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range listed.GetSessions() {
		if s.GetCurrent() {
			if _, err := clerk.auth.RevokeSession(ctx, &athenav1.RevokeSessionRequest{Id: s.GetId()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	select {
	case err := <-feed.errs:
		if connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("stream ended with %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the stream outlived its session")
	}
}

func TestRealtimeSendsHeartbeatsWithTheHead(t *testing.T) {
	old := realtimeHeartbeat
	realtimeHeartbeat = 200 * time.Millisecond
	t.Cleanup(func() { realtimeHeartbeat = old })
	f := newAccessFixture(t)
	f.notes(t)
	f.role(t, "reader", nil, grantOf("note", 0, "", auth.ActionRead))
	f.user(t, "clerk", "reader")
	clerk := f.browser(t)
	clerk.login(t, "clerk")
	feed := watch(t, clerk, 0)
	f.operatorNote(t, "tick")
	deadline := time.After(2 * time.Second)
	for {
		select {
		case m := <-feed.messages:
			if len(m.GetChanges()) == 0 && m.GetHeadSeq() > 0 {
				return
			}
		case <-deadline:
			t.Fatal("no heartbeat with a head_seq")
		}
	}
}

func TestRealtimeProceduresNeedASession(t *testing.T) {
	f := newAccessFixture(t)
	b := f.browser(t)
	_, err := b.realtime.ListChanges(context.Background(), &athenav1.ListChangesRequest{})
	requireCode(t, err, connect.CodeUnauthenticated)
	stream, err := b.realtime.WatchChanges(context.Background(), &athenav1.WatchChangesRequest{})
	if err == nil {
		_, err = stream.Receive()
	}
	requireCode(t, err, connect.CodeUnauthenticated)
	if athenav1connect.RealtimeServiceWatchChangesProcedure == "" {
		t.Fatal("no procedure")
	}
}
