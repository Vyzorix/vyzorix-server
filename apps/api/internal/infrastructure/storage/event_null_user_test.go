package storage

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// TestGetByDeviceScansNullUserID guards the nullable user_id column. Scanning it
// straight into event.Event.UserID (a string) failed on rows written without a
// user, so the whole event list 500'd. A NULL must read as an empty string.
func TestGetByDeviceScansNullUserID(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE TABLE device_events (
		id TEXT PRIMARY KEY,
		device_id TEXT NOT NULL,
		event_type TEXT NOT NULL,
		timestamp TEXT NOT NULL,
		data TEXT,
		severity TEXT NOT NULL,
		source TEXT NOT NULL,
		user_id TEXT
	)`); err != nil {
		t.Fatalf("create device_events: %v", err)
	}

	if _, err := db.Exec(`INSERT INTO device_events
		(id, device_id, event_type, timestamp, data, severity, source, user_id)
		VALUES ('e1', 'dev-1', 'registration', '1795892300454', '{}', 'info', 'device', NULL)`); err != nil {
		t.Fatalf("insert event: %v", err)
	}

	result, err := NewEventRepository(db).GetByDevice(context.Background(), "dev-1", nil)
	if err != nil {
		t.Fatalf("GetByDevice: %v", err)
	}
	if len(result.Events) != 1 {
		t.Fatalf("got %d events, want 1", len(result.Events))
	}
	if result.Events[0].UserID != "" {
		t.Fatalf("NULL user_id = %q, want empty", result.Events[0].UserID)
	}
}
