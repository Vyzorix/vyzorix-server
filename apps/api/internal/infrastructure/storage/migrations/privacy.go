package migrations

import (
	"context"
	"database/sql"
	"time"
)

// migratePrivacyAccessEvents creates the member-facing access-transparency log.
// Each row records one admin view or unmask of a member's profile or device.
func migratePrivacyAccessEvents(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS privacy_access_events (
id TEXT PRIMARY KEY,
org_id TEXT NOT NULL,
subject_user_id TEXT NOT NULL,
actor_user_id TEXT NOT NULL,
actor_email TEXT NOT NULL DEFAULT '',
action TEXT NOT NULL,
resource_type TEXT NOT NULL DEFAULT '',
resource_id TEXT NOT NULL DEFAULT '',
created_at INTEGER NOT NULL
)`,
		`CREATE INDEX IF NOT EXISTS idx_privacy_access_subject ON privacy_access_events(subject_user_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_privacy_access_org ON privacy_access_events(org_id, created_at DESC)`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			return err
		}
	}

	return nil
}

// migratePrivacyErasureSinglePending makes "one open request per member per
// organisation" a database rule instead of a read-then-write race. Any duplicate
// pending rows are closed first, so the index can be created on an existing
// database; the oldest request wins and the rest are recorded as rejected.
func migratePrivacyErasureSinglePending(tx *sql.Tx) error {
	if _, err := tx.ExecContext(context.Background(), `
		UPDATE privacy_erasure_requests
		SET status = 'rejected', resolution = 'duplicate of an open request', processed_at = ?
		WHERE status = 'pending'
		  AND EXISTS (
			SELECT 1 FROM privacy_erasure_requests older
			WHERE older.status = 'pending'
			  AND older.org_id = privacy_erasure_requests.org_id
			  AND older.user_id = privacy_erasure_requests.user_id
			  AND (older.requested_at < privacy_erasure_requests.requested_at
			       OR (older.requested_at = privacy_erasure_requests.requested_at
			           AND older.id < privacy_erasure_requests.id))
		  )`, time.Now().UnixMilli()); err != nil {
		return err
	}

	_, err := tx.ExecContext(context.Background(),
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_privacy_erasure_pending
		 ON privacy_erasure_requests(org_id, user_id) WHERE status = 'pending'`)

	return err
}

var groupPrivacy = Group{
	Name: "privacy",
	Steps: []Step{
		{ID: "create_privacy_access_events", Apply: migratePrivacyAccessEvents},
		{ID: "create_privacy_erasure_requests", Apply: migratePrivacyErasureRequests},
		{ID: "privacy_erasure_single_pending", Apply: migratePrivacyErasureSinglePending},
	},
}
