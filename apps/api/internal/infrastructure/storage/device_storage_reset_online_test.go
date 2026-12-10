package storage

import (
	"context"
	"reflect"
	"testing"
)

// TestDeviceRepository_ResetOnline covers the boot-time sweep: it must clear
// every stale online flag and leave already-offline rows untouched.
func TestDeviceRepository_ResetOnline(t *testing.T) {
	db := newTestDeviceDB(t)
	repo := NewDeviceRepository(db)
	ctx := context.Background()

	if _, err := db.Exec(`INSERT INTO devices
(id, firebase_install_id, online, registered_at, last_seen, created_at, updated_at)
VALUES
('online-dev', 'f1', 1, 1000, 1000, 1000, 1000),
('offline-dev', 'f2', 0, 1000, 1000, 1000, 2000)`); err != nil {
		t.Fatalf("seed devices: %v", err)
	}

	var onlineBefore, offlineBefore any
	_ = db.QueryRow(`SELECT updated_at FROM devices WHERE id = 'online-dev'`).Scan(&onlineBefore)
	_ = db.QueryRow(`SELECT updated_at FROM devices WHERE id = 'offline-dev'`).Scan(&offlineBefore)

	if err := repo.ResetOnline(ctx); err != nil {
		t.Fatalf("ResetOnline: %v", err)
	}

	var online int
	if err := db.QueryRow(`SELECT online FROM devices WHERE id = 'online-dev'`).Scan(&online); err != nil {
		t.Fatalf("read online-dev: %v", err)
	}
	if online != 0 {
		t.Fatalf("online-dev online = %d, want 0", online)
	}

	var onlineAfter, offlineAfter any
	_ = db.QueryRow(`SELECT updated_at FROM devices WHERE id = 'online-dev'`).Scan(&onlineAfter)
	_ = db.QueryRow(`SELECT updated_at FROM devices WHERE id = 'offline-dev'`).Scan(&offlineAfter)

	if reflect.DeepEqual(onlineBefore, onlineAfter) {
		t.Fatal("ResetOnline did not touch the online row's updated_at")
	}
	if !reflect.DeepEqual(offlineBefore, offlineAfter) {
		t.Fatalf("ResetOnline touched an already-offline row: %v -> %v", offlineBefore, offlineAfter)
	}
}
