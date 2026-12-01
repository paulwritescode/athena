package realtime

import (
	"context"
	"testing"
	"time"

	"athena-erp/internal/audit"
	"athena-erp/internal/store"
	"athena-erp/internal/testdb"
)

func appendRow(t *testing.T, b *Broker, recordType, id, secret string) {
	t.Helper()
	ctx := context.Background()
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = audit.Append(ctx, tx, store.MariaDB{}, audit.Entry{RecordType: recordType, RecordID: id, Revision: 1, Action: "created", Actor: "tester", Source: "api",
		Changes: []audit.Change{{Field: "title", New: &secret}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func newBroker(t *testing.T) *Broker {
	t.Helper()
	db := testdb.New(t)
	// The two audit tables as the system migration creates them.
	for _, statement := range []string{
		"CREATE TABLE athena_audit_log (log_name VARCHAR(40) NOT NULL, seq BIGINT NOT NULL, id CHAR(36) NOT NULL, record_type_name VARCHAR(140) NOT NULL, record_id CHAR(36) NOT NULL, revision BIGINT NOT NULL, action VARCHAR(30) NOT NULL, changes JSON NOT NULL, actor VARCHAR(255) NOT NULL, source VARCHAR(20) NOT NULL, request_id CHAR(36) NULL, created_at TIMESTAMP(3) NOT NULL, prev_hash CHAR(64) NOT NULL, hash CHAR(64) NOT NULL, PRIMARY KEY (log_name, seq))",
		"CREATE TABLE athena_audit_heads (log_name VARCHAR(40) NOT NULL PRIMARY KEY, head_seq BIGINT NOT NULL, head_hash VARCHAR(64) NOT NULL)",
		"INSERT INTO athena_audit_heads VALUES ('audit', 0, '')",
	} {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return New(db, 20*time.Millisecond)
}

func TestTailReadsNoticesInOrderAfterASeq(t *testing.T) {
	b := newBroker(t)
	ctx := context.Background()
	if head, err := b.Head(ctx); err != nil || head != 0 {
		t.Fatalf("empty head = %d, %v", head, err)
	}
	for _, id := range []string{"id-a", "id-b", "id-c"} {
		appendRow(t, b, "note", id, "a secret value")
	}
	got, head, err := b.Tail(ctx, 1, 10)
	if err != nil || head != 3 || len(got) != 2 || got[0].Seq != 2 || got[0].RecordID != "id-b" || got[1].Seq != 3 || got[0].Action != "created" || got[0].Source != "api" || got[0].Revision != 1 {
		t.Fatalf("tail = %+v head %d err %v", got, head, err)
	}
	if got, _, _ := b.Tail(ctx, 1, 1); len(got) != 1 || got[0].Seq != 2 {
		t.Fatalf("limit = %+v", got)
	}
	if got, _, _ := b.Tail(ctx, 3, 10); len(got) != 0 {
		t.Fatalf("past the head = %+v", got)
	}
}

func TestSubscribersWakeWhenTheHeadMoves(t *testing.T) {
	b := newBroker(t)
	wake, stop := b.Subscribe(context.Background())
	defer stop()
	<-wake // the poller's first look
	appendRow(t, b, "note", "id-a", "x")
	select {
	case <-wake:
	case <-time.After(time.Second):
		t.Fatal("no wake after a write")
	}
	stop()
	b.mu.Lock()
	running := b.cancel != nil
	b.mu.Unlock()
	if running {
		t.Fatal("the poller kept running with no subscriber")
	}
}
