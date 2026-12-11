package hub

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
)

func testQueueDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE message_queue (
id TEXT PRIMARY KEY, device_id TEXT NOT NULL, frame_json TEXT NOT NULL,
enqueued_at INTEGER NOT NULL, expires_at INTEGER NOT NULL)`); err != nil {
		t.Fatalf("schema: %v", err)
	}

	return db
}

func TestMessageQueueGlobalCapEvictsOldest(t *testing.T) {
	cfg := DefaultMessageQueueConfig()
	cfg.MaxQueueSize = 10
	cfg.GlobalCap = 2
	q := NewMessageQueue(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, cfg)

	q.Enqueue("dev-a", command.CommandFrame{Type: "command", DispatchID: "1"})
	q.Enqueue("dev-a", command.CommandFrame{Type: "command", DispatchID: "2"})
	q.Enqueue("dev-b", command.CommandFrame{Type: "command", DispatchID: "3"})

	if got := q.TotalQueuedMessages(); got != 2 {
		t.Fatalf("total = %d, want 2", got)
	}
	if got := q.GetMetrics().TotalDropped; got < 1 {
		t.Fatalf("dropped = %d, want >= 1", got)
	}
}

func TestMessageQueueLazyReplay(t *testing.T) {
	db := testQueueDB(t)
	defer func() { _ = db.Close() }()

	now := time.Now()
	if _, err := db.Exec(`INSERT INTO message_queue(id, device_id, frame_json, enqueued_at, expires_at) VALUES(?,?,?,?,?)`,
		"m1", "dev-a", `{"type":"command","dispatchId":"1"}`, now.UnixMilli(), now.Add(time.Hour).UnixMilli()); err != nil {
		t.Fatalf("insert: %v", err)
	}

	q := NewMessageQueue(slog.New(slog.NewTextHandler(io.Discard, nil)), db, DefaultMessageQueueConfig())
	dest := make(chan command.CommandFrame, 1)
	res := q.ReplayQueue("dev-a", dest)
	if res.Count != 1 {
		t.Fatalf("replayed = %d, want 1", res.Count)
	}
	if len(dest) != 1 {
		t.Fatalf("dest = %d, want 1", len(dest))
	}
}

func TestMessageQueuePrunesRetainedRows(t *testing.T) {
	db := testQueueDB(t)
	defer func() { _ = db.Close() }()

	now := time.Now()
	for i := 0; i < 3; i++ {
		if _, err := db.Exec(`INSERT INTO message_queue(id, device_id, frame_json, enqueued_at, expires_at) VALUES(?,?,?,?,?)`,
			fmt.Sprintf("m%d", i), "dev-a", `{}`, now.Add(time.Duration(i)*time.Second).UnixMilli(), now.Add(time.Hour).UnixMilli()); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	cfg := DefaultMessageQueueConfig()
	cfg.MaxQueueSize = 2
	q := NewMessageQueue(slog.New(slog.NewTextHandler(io.Discard, nil)), db, cfg)
	q.cleanupExpired()

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM message_queue`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
}

func TestMessageQueuePersistBatch(t *testing.T) {
	db := testQueueDB(t)
	defer func() { _ = db.Close() }()

	q := NewMessageQueue(slog.New(slog.NewTextHandler(io.Discard, nil)), db, DefaultMessageQueueConfig())
	now := time.Now()
	msgs := []*QueuedMessage{
		{ID: "b1", DeviceID: "d1", Frame: command.CommandFrame{Type: "command"}, EnqueuedAt: now, ExpiresAt: now.Add(time.Hour)},
		{ID: "b2", DeviceID: "d1", Frame: command.CommandFrame{Type: "command"}, EnqueuedAt: now, ExpiresAt: now.Add(time.Hour)},
	}
	if err := q.persistBatch(msgs); err != nil {
		t.Fatalf("persistBatch: %v", err)
	}

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM message_queue`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
}
