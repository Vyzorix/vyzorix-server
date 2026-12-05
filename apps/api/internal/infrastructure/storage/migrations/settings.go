// Code in this file owns the application, user and device settings schema.
//
// Adding a table or column to this domain means appending a step to
// groupSettings below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

func migrateCreateSettings(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)

	return err
}

// migrateCreateUserSettings creates the user_settings table.
func migrateCreateUserSettings(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS user_settings (
			user_id              TEXT PRIMARY KEY,
			server_url               TEXT,
			device_id                TEXT,
			request_timeout_ms        INTEGER NOT NULL DEFAULT 8000,
			auto_reconnect           INTEGER NOT NULL DEFAULT 1,
			strict_hmac              INTEGER NOT NULL DEFAULT 0,
			log_buffer_limit         INTEGER NOT NULL DEFAULT 500,
			signal_history_limit     INTEGER NOT NULL DEFAULT 240,
			risk_warn                INTEGER NOT NULL DEFAULT 70,
			risk_crit                INTEGER NOT NULL DEFAULT 85,
			thermal_warn             INTEGER NOT NULL DEFAULT 45,
			thermal_crit             INTEGER NOT NULL DEFAULT 50,
			buffer_warn              INTEGER NOT NULL DEFAULT 30,
			buffer_crit              INTEGER NOT NULL DEFAULT 15,
			notifications_enabled    INTEGER NOT NULL DEFAULT 1,
			notify_email             TEXT,
			notify_push              INTEGER NOT NULL DEFAULT 1,
			notify_webhook           INTEGER NOT NULL DEFAULT 0,
			webhook_url              TEXT,
			webhook_secret           TEXT,
			webhook_types            TEXT,
			notify_threshold_breach  INTEGER NOT NULL DEFAULT 1,
			notify_device_offline    INTEGER NOT NULL DEFAULT 1,
			notify_device_online     INTEGER NOT NULL DEFAULT 1,
			notify_update_available   INTEGER NOT NULL DEFAULT 1,
			notify_command_failed     INTEGER NOT NULL DEFAULT 1,
			notify_registration_request INTEGER NOT NULL DEFAULT 1,
			created_at               INTEGER NOT NULL,
			updated_at               INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)
	`)

	return err
}

// migrateDeviceSettings creates the device_settings table.
func migrateDeviceSettings(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS device_settings (
			id TEXT PRIMARY KEY,
			device_imei TEXT NOT NULL UNIQUE,
			custom_name TEXT,
			location TEXT,
			metadata JSONB,
			thresholds JSONB,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY (device_imei) REFERENCES devices(imei) ON DELETE CASCADE
		)
	`)
	if err != nil {
		return err
	}

	// Create index for efficient lookups.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_device_settings_imei ON device_settings(device_imei)
	`)

	return err
}

// migrateFixDeviceSettingsFK repairs the malformed foreign key on device_settings.
//
// Migration 042 (migrateDeviceSettings) created device_settings with:
//
//	FOREIGN KEY (device_imei) REFERENCES devices(imei) ON DELETE CASCADE.
//
// but the devices table has no `imei` column — the IMEI is stored in devices.id.
// Every other child table (commands, telemetry, device_events, dashboard logs)
// correctly references devices(id). The mismatched reference makes the foreign.
// key unresolvable, so SQLite raises "foreign key mismatch" on any DELETE.
// against devices once a device_settings row exists, and the intended ON DELETE.
// CASCADE never fires. This breaks the device-deletion worker for any device.
// that has settings.
//
// SQLite cannot ALTER a foreign key in place, so this migration rebuilds.
// device_settings: it captures the existing CREATE TABLE SQL, rewrites the bad.
// REFERENCES clause to devices(id), recreates the table under a temporary name,
// copies the data, drops the old table, and renames. Idempotent — if the FK.
// already targets devices(id) the migration is a no-op.
func migrateFixDeviceSettingsFK(tx *sql.Tx) error {
	_, _ = tx.ExecContext(context.Background(), "DROP TABLE IF EXISTS _device_settings_new")

	// Determine whether the FK is already correct by inspecting the foreign key.
	// list. If devices(id) is present (and devices(imei) is not), skip.
	fkRows, err := tx.QueryContext(context.Background(), "PRAGMA foreign_key_list(device_settings)")
	if err != nil {
		// Table may not exist yet on a partially-migrated DB; nothing to fix.
		return nil //nolint:nilerr // intentional: missing table is not an error here
	}
	defer func() { _ = fkRows.Close() }()

	needsFix := false
	for fkRows.Next() {
		var id, seq int
		var table, from, to, onUpdate, onDelete, match string
		if scanErr := fkRows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); scanErr != nil {
			return scanErr
		}
		if strings.EqualFold(table, "devices") && (to == "" || strings.EqualFold(to, "imei")) {
			needsFix = true
		}
	}
	if err = fkRows.Err(); err != nil {
		return err
	}

	if !needsFix {
		return nil
	}

	// Rebuild device_settings with the corrected FK. The column set is fixed by.
	// migration 042 and unchanged since, so a literal recreation is safe here.
	createStmt := `
		CREATE TABLE _device_settings_new (
			id TEXT PRIMARY KEY,
			device_imei TEXT NOT NULL UNIQUE,
			custom_name TEXT,
			location TEXT,
			metadata JSONB,
			thresholds JSONB,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY (device_imei) REFERENCES devices(id) ON DELETE CASCADE
		)`
	if _, err := tx.ExecContext(context.Background(), createStmt); err != nil {
		return err
	}

	copyStmt := `INSERT INTO _device_settings_new (id, device_imei, custom_name, location, metadata, thresholds, created_at, updated_at)
		SELECT id, device_imei, custom_name, location, metadata, thresholds, created_at, updated_at FROM device_settings`
	if _, err := tx.ExecContext(context.Background(), copyStmt); err != nil {
		_, _ = tx.ExecContext(context.Background(), "DROP TABLE _device_settings_new")
		return err
	}

	if _, err := tx.ExecContext(context.Background(), "DROP TABLE device_settings"); err != nil {
		_, _ = tx.ExecContext(context.Background(), "DROP TABLE _device_settings_new")
		return err
	}
	if _, err := tx.ExecContext(context.Background(), "ALTER TABLE _device_settings_new RENAME TO device_settings"); err != nil {
		return err
	}

	// Recreate the lookup index (idempotent).
	if _, err := tx.ExecContext(context.Background(),
		"CREATE INDEX IF NOT EXISTS idx_device_settings_imei ON device_settings(device_imei)"); err != nil {
		return err
	}

	return nil
}

// migrateAddOrgSettingsTheme adds the organisation's default UI theme id.
//
// This is a separate migration rather than a line in the CREATE TABLE in 041:
// that table already exists on every deployed database, so `CREATE TABLE IF NOT
// EXISTS` is a no-op and a new column added there would never be created. The
// ALTER is what actually adds it; the duplicate-column guard keeps the migration
// idempotent on a database that already has it.
//
// The default is empty, not 'dark': an organisation with no explicit choice must
// contribute nothing to the theme cascade, so the system default (dark) applies
// at the bottom. Defaulting the column to 'dark' would shadow that tier.
func migrateAddOrgSettingsTheme(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`ALTER TABLE organization_settings ADD COLUMN theme TEXT NOT NULL DEFAULT ''`,
	)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// migrateAddOrgSettingsWeekStart adds the organisation's default week start.
//
// A separate migration rather than a line in the CREATE TABLE in 041: that table
// already exists on every deployed database, so `CREATE TABLE IF NOT EXISTS` is a
// no-op and a new column added there would never be created.
//
// The default is empty, not 'monday': an organisation with no explicit choice
// must contribute nothing to the preference cascade, so the system default
// applies at the bottom. Defaulting the column would shadow that tier.
func migrateAddOrgSettingsWeekStart(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`ALTER TABLE organization_settings ADD COLUMN week_start TEXT NOT NULL DEFAULT ''`,
	)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// migrateDeviceSettingsEnforceHMAC stores the per-device command-signing policy.
func migrateDeviceSettingsEnforceHMAC(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "device_settings", "enforce_hmac",
		`ALTER TABLE device_settings ADD COLUMN enforce_hmac INTEGER DEFAULT 0`)
}

// groupSettings is the application, user and device settings schema.
var groupSettings = Group{
	Name: "settings",
	Steps: []Step{
		{ID: "create_settings_table", Seq: 8, Apply: migrateCreateSettings},
		{ID: "create_user_settings_table", Seq: 24, Apply: migrateCreateUserSettings},
		{ID: "create_device_settings_table", Seq: 41, Apply: migrateDeviceSettings},
		{ID: "fix_device_settings_fk", Seq: 50, Apply: migrateFixDeviceSettingsFK},
		{ID: "add_org_settings_theme", Seq: 87, Apply: migrateAddOrgSettingsTheme},
		{ID: "add_org_settings_week_start", Seq: 89, Apply: migrateAddOrgSettingsWeekStart},
		{ID: "add_device_settings_enforce_hmac", Apply: migrateDeviceSettingsEnforceHMAC},
	},
}
