package migrations

import (
	"context"
	"database/sql"
)

// migrateSensitiveActionApprovals creates the dual-control store for terminal and
// secret access. One administrator requests, a different one approves, and the
// approval authorises one use on one device.
func migrateSensitiveActionApprovals(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS sensitive_action_approvals (
id TEXT PRIMARY KEY,
org_id TEXT NOT NULL,
action TEXT NOT NULL,
resource_type TEXT NOT NULL DEFAULT 'device',
resource_id TEXT NOT NULL DEFAULT '',
reason TEXT NOT NULL DEFAULT '',
status TEXT NOT NULL DEFAULT 'pending',
requested_by TEXT NOT NULL,
approved_by TEXT NOT NULL DEFAULT '',
approved_at INTEGER,
created_at INTEGER NOT NULL,
expires_at INTEGER NOT NULL,
consumed_at INTEGER
)`,
		`CREATE INDEX IF NOT EXISTS idx_sensitive_approvals_org ON sensitive_action_approvals(org_id, status, created_at)`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			return err
		}
	}

	return nil
}

var groupApprovals = Group{
	Name: "approvals",
	Steps: []Step{
		{ID: "create_sensitive_action_approvals", Apply: migrateSensitiveActionApprovals},
	},
}
