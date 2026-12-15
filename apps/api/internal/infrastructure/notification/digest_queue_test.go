package notification

import (
	"context"
	"database/sql"
	"testing"
	"time"

	domainnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	_ "github.com/mattn/go-sqlite3"
)

func digestTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`
CREATE TABLE user_settings (
user_id TEXT PRIMARY KEY,
notify_digest_window_minutes INTEGER NOT NULL DEFAULT 60
);
CREATE TABLE notification_digest_queue (
id TEXT PRIMARY KEY,
user_id TEXT NOT NULL,
org_id TEXT NOT NULL DEFAULT '',
event_type TEXT NOT NULL,
title TEXT NOT NULL DEFAULT '',
body TEXT NOT NULL DEFAULT '',
created_at INTEGER NOT NULL
);`); err != nil {
		t.Fatalf("schema: %v", err)
	}

	return db
}

// TestDigestQueueDueWindows proves the per-member window: an old item is due, a
// fresh one is not, and a member who chose a short window is due sooner.
func TestDigestQueueDueWindows(t *testing.T) {
	db := digestTestDB(t)
	queue := NewDigestQueue(db)
	ctx := context.Background()
	now := time.Now()

	if _, err := db.Exec(`INSERT INTO user_settings (user_id, notify_digest_window_minutes) VALUES
('u-default', 60), ('u-short', 5)`); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	items := []domainnotification.DigestItem{
		{ID: "d1", UserID: "u-default", EventType: "update_available", Title: "Update", CreatedAt: now.Add(-90 * time.Minute)},
		{ID: "d2", UserID: "u-fresh", EventType: "update_available", Title: "Update", CreatedAt: now.Add(-10 * time.Minute)},
		{ID: "d3", UserID: "u-short", EventType: "update_available", Title: "Update", CreatedAt: now.Add(-10 * time.Minute)},
	}
	for _, item := range items {
		if err := queue.Enqueue(ctx, item); err != nil {
			t.Fatalf("enqueue %s: %v", item.ID, err)
		}
	}

	due, err := queue.DueUsers(ctx, now)
	if err != nil {
		t.Fatalf("DueUsers: %v", err)
	}
	got := map[string]time.Duration{}
	for _, entry := range due {
		got[entry.UserID] = entry.Window
	}
	if got["u-default"] != time.Hour {
		t.Fatalf("u-default window = %v, want 1h", got["u-default"])
	}
	if got["u-short"] != 5*time.Minute {
		t.Fatalf("u-short window = %v, want 5m", got["u-short"])
	}
	if _, ok := got["u-fresh"]; ok {
		t.Fatal("a member inside the window must not be due")
	}

	list, err := queue.ListForUser(ctx, "u-default", now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("ListForUser: %v", err)
	}
	if len(list) != 1 || list[0].ID != "d1" {
		t.Fatalf("list = %+v, want d1", list)
	}

	if err := queue.Delete(ctx, []string{"d1"}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	list, err = queue.ListForUser(ctx, "u-default", now)
	if err != nil {
		t.Fatalf("ListForUser: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("the sent item was not cleared: %+v", list)
	}
}
