package migrations

import (
	"context"
	"database/sql"
)

// migratePrivacyErasureRequests creates the member erasure-request store. A row
// records the request, who resolved it and the outcome; the erasure itself is an
// audited administrative action, not a silent delete.
func migratePrivacyErasureRequests(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS privacy_erasure_requests (
id TEXT PRIMARY KEY,
org_id TEXT NOT NULL,
user_id TEXT NOT NULL,
reason TEXT NOT NULL DEFAULT '',
status TEXT NOT NULL DEFAULT 'pending',
resolution TEXT NOT NULL DEFAULT '',
requested_at INTEGER NOT NULL,
processed_by TEXT NOT NULL DEFAULT '',
processed_at INTEGER
)`,
		`CREATE INDEX IF NOT EXISTS idx_privacy_erasure_org ON privacy_erasure_requests(org_id, status, requested_at)`,
		`CREATE INDEX IF NOT EXISTS idx_privacy_erasure_user ON privacy_erasure_requests(user_id, requested_at)`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			return err
		}
	}

	return nil
}
