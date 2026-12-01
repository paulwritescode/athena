// Package realtime tails the Audit Log so open Desk sessions learn that a
// Record changed (ADR-0041, Proposed). The Audit Log keeps a gapless seq in
// commit order and every Record write path appends to it, so seq is the
// resume id. Tail reads only seq, Record Type, Record id, revision, action
// and source. It never reads the changes column, so a notice cannot carry a
// Record value.
package realtime

import (
	"context"
	"database/sql"
	"sync"
	"time"
)

// DefaultInterval is how often the shared poller reads the chain head.
const DefaultInterval = 400 * time.Millisecond

// Log is the Audit Log chain that Record changes land in.
const Log = "audit"

// Notice says one Record changed. It holds no value.
type Notice struct {
	Seq        int64
	RecordType string
	RecordID   string
	Revision   int64
	Action     string
	Source     string
}

// Broker reads the Audit Log head on one shared timer and wakes the open
// streams when it moves. The timer runs only while someone is subscribed.
type Broker struct {
	db       *sql.DB
	interval time.Duration

	mu     sync.Mutex
	subs   map[chan struct{}]struct{}
	cancel context.CancelFunc
}

// New returns a Broker. A zero interval means DefaultInterval.
func New(db *sql.DB, interval time.Duration) *Broker {
	if interval <= 0 {
		interval = DefaultInterval
	}
	return &Broker{db: db, interval: interval, subs: map[chan struct{}]struct{}{}}
}

// Head returns the newest seq in the chain, or 0 when it is empty.
func (b *Broker) Head(ctx context.Context) (int64, error) {
	var head int64
	err := b.db.QueryRowContext(ctx, "SELECT head_seq FROM athena_audit_heads WHERE log_name = ?", Log).Scan(&head)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return head, err
}

// Tail returns up to limit notices with seq above after, oldest first, and
// the head it read first. Rows past that head are left for the next call.
func (b *Broker) Tail(ctx context.Context, after int64, limit int) ([]Notice, int64, error) {
	head, err := b.Head(ctx)
	if err != nil || head <= after || limit <= 0 {
		return nil, head, err
	}
	rows, err := b.db.QueryContext(ctx, "SELECT seq, record_type_name, record_id, revision, action, source FROM athena_audit_log WHERE log_name = ? AND seq > ? AND seq <= ? ORDER BY seq LIMIT ?", Log, after, head, limit)
	if err != nil {
		return nil, head, err
	}
	defer rows.Close()
	var out []Notice
	for rows.Next() {
		var n Notice
		if err := rows.Scan(&n.Seq, &n.RecordType, &n.RecordID, &n.Revision, &n.Action, &n.Source); err != nil {
			return nil, head, err
		}
		out = append(out, n)
	}
	return out, head, rows.Err()
}

// Subscribe returns a channel that receives a signal when the head moves and
// a function that ends the subscription. The first subscriber starts the
// poller and the last one stops it.
func (b *Broker) Subscribe(ctx context.Context) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	if b.cancel == nil {
		pollCtx, cancel := context.WithCancel(context.Background())
		b.cancel = cancel
		go b.poll(pollCtx)
	}
	b.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			delete(b.subs, ch)
			if len(b.subs) == 0 && b.cancel != nil {
				b.cancel()
				b.cancel = nil
			}
		})
	}
}

func (b *Broker) poll(ctx context.Context) {
	ticker := time.NewTicker(b.interval)
	defer ticker.Stop()
	last := int64(-1)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		head, err := b.Head(ctx)
		if err != nil || head == last {
			continue
		}
		last = head
		b.mu.Lock()
		for ch := range b.subs {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
		b.mu.Unlock()
	}
}
