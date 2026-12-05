// Code in this file owns the audit log schema.
//
// Adding a table or column to this domain means appending a step to
// groupAudit below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

func migrateCreateAuditLogs(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS audit_logs (
			id TEXT PRIMARY KEY,
			user_id TEXT,
			action TEXT NOT NULL,
			details TEXT,
			ip_address TEXT,
			user_agent TEXT,
			created_at INTEGER NOT NULL
		)
	`)

	return err
}

// migrateAuditLogsResourceColumns adds the resource_type, resource_id, metadata,
// and result columns that the audit repository writes but migration 018 never.
// created. Idempotent: silently skips columns that already exist.
func migrateAuditLogsResourceColumns(tx *sql.Tx) error {
	for _, col := range []string{"resource_type", "resource_id", "metadata", "result"} {
		if _, err := tx.ExecContext(context.Background(),
			`ALTER TABLE audit_logs ADD COLUMN `+col+` TEXT`); err != nil {
			if !isDuplicateColumnErr(err) {
				return err
			}
		}
	}
	return nil
}

// migrateAuditLogsRiskColumns adds the trace_id and risk_tier columns to.
// audit_logs, enabling audit entries to be correlated with request traces and.
// classified by the risk tier of the audited operation. Idempotent.
func migrateAuditLogsRiskColumns(tx *sql.Tx) error {
	for _, col := range []string{"trace_id", "risk_tier"} {
		if _, err := tx.ExecContext(context.Background(),
			`ALTER TABLE audit_logs ADD COLUMN `+col+` TEXT`); err != nil {
			if !isDuplicateColumnErr(err) {
				return err
			}
		}
	}
	return nil
}

// migrateAuditLogsChangeTrackingColumns adds actor_type, actor_email, old_value,
// and new_value columns to audit_logs for change-tracking compliance. Idempotent.
func migrateAuditLogsChangeTrackingColumns(tx *sql.Tx) error {
	for _, col := range []string{"actor_type", "actor_email", "old_value", "new_value"} {
		if _, err := tx.ExecContext(context.Background(),
			`ALTER TABLE audit_logs ADD COLUMN `+col+` TEXT`); err != nil {
			if !isDuplicateColumnErr(err) {
				return err
			}
		}
	}
	return nil
}

// migrateAuditLogOrgAttribution adds the organisation an audit entry belongs to.
//
// The column is nullable on purpose. Rows written before it existed have no org, and
// guessing one would attribute another tenant's action to this one. An unattributed row is
// therefore shown only in its actor's personal log, never in an organisation scope.
func migrateAuditLogOrgAttribution(tx *sql.Tx) error {
	ctx := context.Background()

	for _, stmt := range []string{
		`ALTER TABLE audit_logs ADD COLUMN org_id TEXT`,
		// The org scope lists by org newest-first, so the index carries the sort column.
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_org_created
             ON audit_logs(org_id, created_at DESC)`,
		// The personal scope lists one actor's entries newest-first.
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_user_created
             ON audit_logs(user_id, created_at DESC)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil &&
			!strings.Contains(err.Error(), "duplicate column") &&
			!strings.Contains(err.Error(), "already exists") {
			return err
		}
	}

	return nil
}

// migrateAuditLogMessage adds the human-readable sentence an audit entry carries and
// backfills it from the older `details` column that used to hold the same text.
func migrateAuditLogMessage(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `ALTER TABLE audit_logs ADD COLUMN message TEXT`); err != nil {
		if !isDuplicateColumnErr(err) {
			return err
		}
	}

	_, err := tx.ExecContext(ctx, `UPDATE audit_logs SET message = details WHERE message IS NULL AND details IS NOT NULL`)

	return err
}

// groupAudit is the audit log schema.
var groupAudit = Group{
	Name: "audit",
	Steps: []Step{
		{ID: "create_audit_logs", Seq: 18, Apply: migrateCreateAuditLogs},
		{ID: "add_audit_logs_resource_columns", Seq: 53, Apply: migrateAuditLogsResourceColumns},
		{ID: "add_audit_logs_risk_columns", Seq: 57, Apply: migrateAuditLogsRiskColumns},
		{ID: "add_audit_logs_change_tracking_columns", Seq: 59, Apply: migrateAuditLogsChangeTrackingColumns},
		{ID: "audit_log_org_attribution", Seq: 104, Apply: migrateAuditLogOrgAttribution},
		{ID: "audit_log_message", Seq: 107, Apply: migrateAuditLogMessage},
	},
}
