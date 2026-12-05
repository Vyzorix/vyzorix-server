// Code in this file owns the columns added across tables after v41 schema.
//
// Adding a table or column to this domain means appending a step to
// groupPostV41 below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

// migratePostV41Combined combines all post-V41 migrations into a single migration.
// This includes: org context columns, inbox org column, and MFA tracking.
func migratePostV41Combined(tx *sql.Tx) error {
	// Add last_organization_id to users table for auto-select on login.
	_, err := tx.ExecContext(context.Background(), `
		ALTER TABLE users ADD COLUMN last_organization_id TEXT
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	// Add organization_id to auth_sessions table for session-scoped org context.
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE auth_sessions ADD COLUMN organization_id TEXT
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	// Add organization_id to inbox_requests table for multi-tenant isolation.
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE inbox_requests ADD COLUMN organization_id TEXT
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	// Create index for org-scoped queries.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_inbox_organization 
		ON inbox_requests(organization_id, status, created_at DESC)
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	// Add mfa_enabled_at column to users table for MFA tracking.
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE users ADD COLUMN mfa_enabled_at INTEGER
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	// Add mfa_verified_at column to auth_sessions table for MFA session tracking.
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE auth_sessions ADD COLUMN mfa_verified_at INTEGER
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// groupPostV41 is the columns added across tables after v41 schema.
var groupPostV41 = Group{
	Name: "post_v41",
	Steps: []Step{
		{ID: "post_v41_combined", Seq: 42, Apply: migratePostV41Combined},
	},
}
