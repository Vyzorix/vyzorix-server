package migrations

import (
	"context"
	"database/sql"
)

// migrateAnomalyFindings stores the anomaly scan's findings. The unique key is the
// rule's identity (organisation, type, actor, resource), so a repeated scan
// refreshes the row instead of piling up copies, and the worker can tell a new
// finding from a continuing one.
func migrateAnomalyFindings(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS anomaly_findings (
id TEXT PRIMARY KEY,
org_id TEXT NOT NULL,
type TEXT NOT NULL,
severity TEXT NOT NULL DEFAULT 'warning',
actor_user_id TEXT NOT NULL DEFAULT '',
resource_id TEXT NOT NULL DEFAULT '',
detail TEXT NOT NULL DEFAULT '',
count INTEGER NOT NULL DEFAULT 0,
first_at INTEGER NOT NULL,
last_at INTEGER NOT NULL,
notified_at INTEGER,
created_at INTEGER NOT NULL,
UNIQUE(org_id, type, actor_user_id, resource_id)
)`,
		`CREATE INDEX IF NOT EXISTS idx_anomaly_findings_org ON anomaly_findings(org_id, last_at DESC)`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			return err
		}
	}

	return nil
}

// migrateAnomalyFindingAcknowledgement lets an administrator mark a finding as
// expected. The row stays (it is still evidence), but the notice path and the
// default list skip it until it is un-acknowledged.
func migrateAnomalyFindingAcknowledgement(tx *sql.Tx) error {
	columns := []struct{ name, statement string }{
		{"acknowledged_at", `ALTER TABLE anomaly_findings ADD COLUMN acknowledged_at INTEGER`},
		{"acknowledged_by", `ALTER TABLE anomaly_findings ADD COLUMN acknowledged_by TEXT NOT NULL DEFAULT ''`},
		{"acknowledged_note", `ALTER TABLE anomaly_findings ADD COLUMN acknowledged_note TEXT NOT NULL DEFAULT ''`},
	}
	for _, column := range columns {
		if err := addColumnIfMissing(tx, "anomaly_findings", column.name, column.statement); err != nil {
			return err
		}
	}

	_, err := tx.ExecContext(context.Background(),
		`CREATE INDEX IF NOT EXISTS idx_anomaly_findings_ack ON anomaly_findings(org_id, acknowledged_at)`)

	return err
}

var groupAnomalies = Group{
	Name: "anomalies",
	Steps: []Step{
		{ID: "create_anomaly_findings", Apply: migrateAnomalyFindings},
		{ID: "anomaly_finding_acknowledgement", Apply: migrateAnomalyFindingAcknowledgement},
	},
}
