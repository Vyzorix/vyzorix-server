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
// migrateAuditExportRequests creates the dual-control export store. A request is
// created by one reader and approved by a different administrator; the export
// endpoint consumes it once. The rows are also the data type that export
// retention ages out.
func migrateAuditExportRequests(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS audit_export_requests (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			requested_by TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			approved_by TEXT NOT NULL DEFAULT '',
			approved_at INTEGER,
			created_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			consumed_at INTEGER
		)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_export_requests_org ON audit_export_requests(org_id, created_at)`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			return err
		}
	}

	return nil
}

// migrateAuditLogsChain adds the tamper-evidence chain. Every entry carries the
// hash of the previous entry and its own hash, computed over the immutable facts
// (event, time, action, resource, result, message, network metadata). Attribution
// columns are deliberately excluded: offboarding pseudonymises them, and a
// legitimate rewrite must not look like tampering.
func migrateAuditLogsChain(tx *sql.Tx) error {
	columns := []struct{ name, statement string }{
		{"chain_seq", `ALTER TABLE audit_logs ADD COLUMN chain_seq INTEGER NOT NULL DEFAULT 0`},
		{"prev_hash", `ALTER TABLE audit_logs ADD COLUMN prev_hash TEXT NOT NULL DEFAULT ''`},
		{"entry_hash", `ALTER TABLE audit_logs ADD COLUMN entry_hash TEXT NOT NULL DEFAULT ''`},
	}
	for _, column := range columns {
		if err := addColumnIfMissing(tx, "audit_logs", column.name, column.statement); err != nil {
			return err
		}
	}

	_, err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_audit_logs_chain_seq ON audit_logs(chain_seq)`)

	return err
}

// migrateAuditLogsImpersonatedBy records the administrator behind a break-glass
// session on every entry written through it. The actor stays the subject, so the
// column is what distinguishes "the member did it" from "an admin did it as them".
func migrateAuditLogsImpersonatedBy(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "audit_logs", "impersonated_by",
		`ALTER TABLE audit_logs ADD COLUMN impersonated_by TEXT`)
}

// migrateAuditLogsChainUnique makes the per-organisation sequence number a
// database rule. The in-process mutex serialises one server's writers; the unique
// index is what makes two servers safe, and the repository retries the loser.
func migrateAuditLogsChainUnique(tx *sql.Tx) error {
	// Partial: only an assigned sequence number is a claim. A row written outside
	// the repository keeps chain_seq 0 and must not collide with another one.
	_, err := tx.ExecContext(context.Background(),
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_logs_org_chain
		 ON audit_logs(COALESCE(org_id, ''), chain_seq) WHERE chain_seq > 0`)

	return err
}

// migrateAuditChainCheckpoints stores the last position each organisation's
// chain verified to, so scheduled verification is incremental rather than a full
// scan on every run.
func migrateAuditChainCheckpoints(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
CREATE TABLE IF NOT EXISTS audit_chain_checkpoints (
        org_id TEXT PRIMARY KEY,
        verified_seq INTEGER NOT NULL DEFAULT 0,
        verified_hash TEXT NOT NULL DEFAULT '',
        ok INTEGER NOT NULL DEFAULT 0,
        broken_at TEXT NOT NULL DEFAULT '',
        checked INTEGER NOT NULL DEFAULT 0,
        checked_at INTEGER NOT NULL
)`)

	return err
}

// migrateAuditLogsLoginIndex serves the login-pair self-join the anomaly travel
// rule runs. Without it the join scans the whole trail for every organisation.
func migrateAuditLogsLoginIndex(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_org_action_created
         ON audit_logs(COALESCE(org_id, ''), action, created_at)`)

	return err
}

var groupAudit = Group{
	Name: "audit",
	Steps: []Step{
		{ID: "audit_export_requests", Apply: migrateAuditExportRequests},
		{ID: "audit_logs_chain", Apply: migrateAuditLogsChain},
		{ID: "audit_logs_chain_unique", Apply: migrateAuditLogsChainUnique},
		{ID: "audit_logs_org_action_created", Apply: migrateAuditLogsLoginIndex},
		{ID: "audit_chain_checkpoints", Apply: migrateAuditChainCheckpoints},
		{ID: "audit_logs_impersonated_by", Apply: migrateAuditLogsImpersonatedBy},
		{ID: "create_audit_logs", Seq: 18, Apply: migrateCreateAuditLogs},
		{ID: "add_audit_logs_resource_columns", Seq: 53, Apply: migrateAuditLogsResourceColumns},
		{ID: "add_audit_logs_risk_columns", Seq: 57, Apply: migrateAuditLogsRiskColumns},
		{ID: "add_audit_logs_change_tracking_columns", Seq: 59, Apply: migrateAuditLogsChangeTrackingColumns},
		{ID: "audit_log_org_attribution", Seq: 104, Apply: migrateAuditLogOrgAttribution},
		{ID: "audit_log_message", Seq: 107, Apply: migrateAuditLogMessage},
	},
}
