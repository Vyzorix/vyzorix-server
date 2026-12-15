package migrations

import (
	"context"
	"database/sql"
)

// migrateDsarRequests stores data-subject access requests. A row is the workflow
// record; the data bundle itself is assembled at fulfilment and never stored.
func migrateDsarRequests(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS dsar_requests (
id TEXT PRIMARY KEY,
org_id TEXT NOT NULL,
user_id TEXT NOT NULL,
reason TEXT NOT NULL DEFAULT '',
status TEXT NOT NULL DEFAULT 'pending',
requested_by TEXT NOT NULL,
processed_by TEXT NOT NULL DEFAULT '',
resolution TEXT NOT NULL DEFAULT '',
requested_at INTEGER NOT NULL,
processed_at INTEGER
)`,
		`CREATE INDEX IF NOT EXISTS idx_dsar_requests_org ON dsar_requests(org_id, status, requested_at)`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			return err
		}
	}

	return nil
}

// migrateDsarDueAt records the deadline a request is answered by. It is computed
// from the organisation's SLA when the request is created, so the queue can show
// what is overdue instead of leaving the member to wonder.
func migrateDsarDueAt(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "dsar_requests", "due_at",
		`ALTER TABLE dsar_requests ADD COLUMN due_at INTEGER`); err != nil {
		return err
	}

	_, err := tx.ExecContext(context.Background(),
		`CREATE INDEX IF NOT EXISTS idx_dsar_requests_due ON dsar_requests(org_id, status, due_at)`)

	return err
}

var groupDSAR = Group{
	Name: "dsar",
	Steps: []Step{
		{ID: "create_dsar_requests", Apply: migrateDsarRequests},
		{ID: "dsar_due_at", Apply: migrateDsarDueAt},
	},
}
