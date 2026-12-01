package server

import (
	"context"
	"database/sql"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/gen/athena/v1/athenav1connect"
	"athena-erp/internal/auth"
	"athena-erp/internal/realtime"

	"connectrpc.com/connect/v2"
)

// maxChanges caps the notices in one message.
const maxChanges = 200

// Intervals are variables so tests can shorten them.
var (
	realtimeHeartbeat = 15 * time.Second
	realtimeRecheck   = 30 * time.Second
)

// realtimeService streams change notices read from the Audit Log by seq
// (ADR-0041, Proposed). A notice names a Record and carries no value. Each
// notice is checked against the caller's Grants and row Scope before it is
// sent, so an unreadable Record never produces one.
type realtimeService struct {
	db     *sql.DB
	auth   *auth.Service
	broker *realtime.Broker
}

func newRealtimeService(db *sql.DB, svc *auth.Service) realtimeService {
	s := realtimeService{db: db, auth: svc}
	if db != nil {
		s.broker = realtime.New(db, realtime.DefaultInterval)
	}
	return s
}

// noticeFilter decides which notices one caller may see. It remembers the
// Record Type definitions it loaded for the life of one stream or call.
type noticeFilter struct {
	db    *sql.DB
	p     *auth.Principal
	types map[string]*recordTypeDefinition
}

func newNoticeFilter(db *sql.DB, p *auth.Principal) *noticeFilter {
	return &noticeFilter{db: db, p: p, types: map[string]*recordTypeDefinition{}}
}

// definition returns the saved Record Type, or nil when it does not exist.
func (f *noticeFilter) definition(ctx context.Context, key string) (*recordTypeDefinition, error) {
	if d, ok := f.types[key]; ok {
		return d, nil
	}
	d, err := loadRecordTypeFrom(ctx, f.db, key)
	if connect.CodeOf(err) == connect.CodeNotFound {
		f.types[key] = nil
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.types[key] = &d
	return &d, nil
}

// visible reports whether the caller may be told about the change. A deleted
// Record cannot be scope-checked, so a delete goes to every holder of the
// type-level read Grant.
func (f *noticeFilter) visible(ctx context.Context, n realtime.Notice) (bool, error) {
	if f.p != nil && !f.p.Can(n.RecordType, auth.ActionRead) {
		return false, nil
	}
	d, err := f.definition(ctx, n.RecordType)
	if err != nil || d == nil {
		return false, err
	}
	if n.Action == "deleted" {
		return true, nil
	}
	err = authorizeRecord(ctx, f.db, f.p, *d, n.RecordID, auth.ActionRead)
	if err == nil {
		return true, nil
	}
	switch connect.CodeOf(err) {
	case connect.CodeNotFound, connect.CodePermissionDenied:
		return false, nil
	default:
		return false, err
	}
}

func (f *noticeFilter) changes(ctx context.Context, notices []realtime.Notice) ([]*athenav1.Change, error) {
	var out []*athenav1.Change
	for _, n := range notices {
		ok, err := f.visible(ctx, n)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, &athenav1.Change{Seq: n.Seq, RecordTypeKey: n.RecordType, RecordId: n.RecordID, Revision: n.Revision, Kind: n.Action, Source: n.Source})
		}
	}
	return out, nil
}

func (s realtimeService) ready() error {
	if s.db == nil {
		return connect.NewError(connect.CodeUnavailable, "the database is not configured")
	}
	return nil
}

func (s realtimeService) ListChanges(ctx context.Context, req *athenav1.ListChangesRequest) (*athenav1.ListChangesResponse, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	p, err := accessFor(ctx)
	if err != nil {
		return nil, err
	}
	limit := int(req.GetLimit())
	if limit <= 0 || limit > maxChanges {
		limit = maxChanges
	}
	after := max(req.GetAfterSeq(), 0)
	notices, head, err := s.broker.Tail(ctx, after, limit)
	if err != nil {
		return nil, internalError("read changes", err)
	}
	changes, err := newNoticeFilter(s.db, p).changes(ctx, notices)
	if err != nil {
		return nil, err
	}
	res := &athenav1.ListChangesResponse{Changes: changes, HeadSeq: head, NextSeq: head}
	if len(notices) == limit && notices[len(notices)-1].Seq < head {
		res.More, res.NextSeq = true, notices[len(notices)-1].Seq
	}
	if after == 0 {
		// Starting at the head: there is nothing to replay.
		res.Changes, res.More, res.NextSeq = nil, false, head
	}
	return res, nil
}

func (s realtimeService) WatchChanges(ctx context.Context, req *athenav1.WatchChangesRequest, stream athenav1connect.RealtimeServiceWatchChangesServerStream) error {
	if err := s.ready(); err != nil {
		return err
	}
	p, err := accessFor(ctx)
	if err != nil {
		return err
	}
	wake, stop := s.broker.Subscribe(ctx)
	defer stop()
	after := max(req.GetAfterSeq(), 0)
	head, err := s.broker.Head(ctx)
	if err != nil {
		return internalError("read changes", err)
	}
	if after == 0 || after > head {
		after = head
	}
	// The first message tells the client the stream is open and where it is.
	if err := stream.Send(&athenav1.WatchChangesResponse{HeadSeq: head, NextSeq: after}); err != nil {
		return err
	}
	filter := newNoticeFilter(s.db, p)
	heartbeat, recheck := time.NewTicker(realtimeHeartbeat), time.NewTicker(realtimeRecheck)
	defer heartbeat.Stop()
	defer recheck.Stop()
	token := sessionTokenFrom(ctx)
	drain := func() error {
		for {
			notices, head, err := s.broker.Tail(ctx, after, maxChanges)
			if err != nil {
				return internalError("read changes", err)
			}
			if len(notices) == 0 {
				return nil
			}
			changes, err := filter.changes(ctx, notices)
			if err != nil {
				return err
			}
			after = notices[len(notices)-1].Seq
			if len(changes) > 0 {
				if err := stream.Send(&athenav1.WatchChangesResponse{Changes: changes, HeadSeq: head, NextSeq: after}); err != nil {
					return err
				}
				heartbeat.Reset(realtimeHeartbeat)
			}
			if len(notices) < maxChanges {
				return nil
			}
		}
	}
	if err := drain(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-wake:
			if err := drain(); err != nil {
				return err
			}
		case <-heartbeat.C:
			head, err := s.broker.Head(ctx)
			if err != nil {
				return internalError("read changes", err)
			}
			if err := stream.Send(&athenav1.WatchChangesResponse{HeadSeq: head, NextSeq: after}); err != nil {
				return err
			}
		case <-recheck.C:
			// A revoked, expired or disabled session ends the stream. A
			// changed Grant set takes effect on the next notice.
			if p != nil && s.auth != nil {
				fresh, err := s.auth.AuthenticatePassive(ctx, token)
				if err != nil {
					return authError("check session", err)
				}
				filter = newNoticeFilter(s.db, fresh)
			}
		}
	}
}
