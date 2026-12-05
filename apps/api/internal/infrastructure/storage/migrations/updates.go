// Code in this file owns the OTA update catalogue and sync state schema.
//
// Adding a table or column to this domain means appending a step to
// groupUpdates below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

// migrateCreateUpdateTables creates update_versions, update_pushes, and update_push_devices tables.
func migrateCreateUpdateTables(tx *sql.Tx) error {
	// Create update_versions table.
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS update_versions (
			id              TEXT PRIMARY KEY,
			version         TEXT NOT NULL UNIQUE,
			apk_filename    TEXT NOT NULL,
			apk_size        INTEGER NOT NULL,
			sha256          TEXT NOT NULL,
			release_date    INTEGER NOT NULL,
			release_notes   TEXT,
			release_type    TEXT NOT NULL DEFAULT 'minor',
			is_latest       INTEGER NOT NULL DEFAULT 0,
			created_at      INTEGER NOT NULL,
			updated_at      INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Create index for querying versions by date.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_versions_date 
		ON update_versions(release_date DESC)
	`)
	if err != nil {
		return err
	}

	// Create index for querying latest version.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_versions_latest 
		ON update_versions(is_latest)
	`)
	if err != nil {
		return err
	}

	// Create update_pushes table.
	_, err = tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS update_pushes (
			id              TEXT PRIMARY KEY,
			version_id      TEXT NOT NULL,
			install_type    TEXT NOT NULL DEFAULT 'immediate',
			scheduled_at    INTEGER,
			status          TEXT NOT NULL DEFAULT 'pending',
			initiated_by   TEXT NOT NULL,
			initiated_at    INTEGER NOT NULL,
			completed_at    INTEGER,
			cancelled_at    INTEGER,
			cancelled_by    TEXT,
			FOREIGN KEY(version_id) REFERENCES update_versions(id),
			FOREIGN KEY(initiated_by) REFERENCES users(id)
		)
	`)
	if err != nil {
		return err
	}

	// Create index for querying pushes by status.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_update_pushes_status 
		ON update_pushes(status)
	`)
	if err != nil {
		return err
	}

	// Create index for querying pushes by initiation time.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_update_pushes_initiated_at 
		ON update_pushes(initiated_at DESC)
	`)
	if err != nil {
		return err
	}

	// Create update_push_devices table.
	_, err = tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS update_push_devices (
			id              TEXT PRIMARY KEY,
			push_id         TEXT NOT NULL,
			device_id       TEXT NOT NULL,
			status          TEXT NOT NULL DEFAULT 'pending',
			sent_at         INTEGER,
			acknowledged_at INTEGER,
			error           TEXT,
			retry_count     INTEGER NOT NULL DEFAULT 0,
			created_at      INTEGER NOT NULL,
			updated_at      INTEGER NOT NULL,
			FOREIGN KEY(push_id) REFERENCES update_pushes(id) ON DELETE CASCADE,
			FOREIGN KEY(device_id) REFERENCES devices(id)
		)
	`)
	if err != nil {
		return err
	}

	// Create unique index for push + device combination.
	_, err = tx.ExecContext(context.Background(), `
		CREATE UNIQUE INDEX IF NOT EXISTS idx_push_device 
		ON update_push_devices(push_id, device_id)
	`)
	if err != nil {
		return err
	}

	// Create index for querying push devices by status.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_push_devices_status 
		ON update_push_devices(status)
	`)

	return err
}

// migrateCreateUpdateSyncStatus creates the update_sync_status table.
func migrateCreateUpdateSyncStatus(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS update_sync_status (
			id                INTEGER PRIMARY KEY CHECK (id = 1),
			status            TEXT NOT NULL DEFAULT 'idle',
			last_sync_at      INTEGER,
			next_sync_at      INTEGER,
			last_error        TEXT,
			versions_found    INTEGER DEFAULT 0,
			syncing_since     INTEGER,
			created_at        INTEGER NOT NULL,
			updated_at        INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Insert default row if not exists.
	_, err = tx.ExecContext(context.Background(), `
		INSERT OR IGNORE INTO update_sync_status (id, status, created_at, updated_at)
		VALUES (1, 'idle', ?, ?)
	`, sql.NullInt64{}, sql.NullInt64{})

	return err
}

// migrateAddUpdatePushOrgColumn adds the organization_id column to update_pushes.
//
// The multi-tenant refactor (migration 039/040) made update pushes org-scoped —.
// UpdatesStorage.ListPushes / GetPushByID / ListPushDevices all filter with.
// "WHERE organization_id = ?" and CreatePush inserts it — but the original.
// create_update_tables migration (023) never included the column, and no later.
// migration added it. As a result every push query failed at runtime with.
// "no such column: organization_id" (GET /v1/updates/history returned 500).
//
// Idempotent: skips if the column already exists.
func migrateAddUpdatePushOrgColumn(tx *sql.Tx) error {
	rows, err := tx.QueryContext(context.Background(), "PRAGMA table_info(update_pushes)")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	hasOrg := false
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if scanErr := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); scanErr != nil {
			return scanErr
		}
		if strings.EqualFold(name, "organization_id") {
			hasOrg = true
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}

	if hasOrg {
		return nil
	}

	_, err = tx.ExecContext(context.Background(), "ALTER TABLE update_pushes ADD COLUMN organization_id TEXT")
	return err
}

// groupUpdates is the OTA update catalogue and sync state schema.
var groupUpdates = Group{
	Name: "updates",
	Steps: []Step{
		{ID: "create_update_tables", Seq: 23, Apply: migrateCreateUpdateTables},
		{ID: "create_update_sync_status_table", Seq: 28, Apply: migrateCreateUpdateSyncStatus},
		{ID: "add_update_pushes_organization_id", Seq: 51, Apply: migrateAddUpdatePushOrgColumn},
	},
}
