// Code in this file owns the known device signals schema.
//
// Adding a table or column to this domain means appending a step to
// groupKnownDevices below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

// migrateKnownDevices creates the tables backing the persistent device store used
// for new-device login notifications.
//
// known_devices holds one row per (user, fingerprint). A fingerprint is
// derived from request signals (IP, User-Agent, Accept-Language, Accept-Encoding)
// so it is client-influenced; the per-user row count is capped in the store.
//
// known_device_signals holds the distinct IPs / User-Agents observed for a device.
// Keeping them in their own table (rather than a JSON blob) lets the store evict
// individual signals and query "has this device been seen from this IP?" without
// rewriting a whole column.
func migrateKnownDevices(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS known_devices (
			user_id   TEXT NOT NULL,
			fingerprint   TEXT NOT NULL,
			first_seen_at INTEGER NOT NULL,
			last_seen_at  INTEGER NOT NULL,
			is_trusted    INTEGER NOT NULL DEFAULT 1,
			PRIMARY KEY (user_id, fingerprint)
		)
	`); err != nil {
		return err
	}

	// Supports eviction of the least-recently-seen device per user.
	if _, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_known_devices_operator_last_seen
			ON known_devices(user_id, last_seen_at)`); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS known_device_signals (
			user_id TEXT NOT NULL,
			fingerprint TEXT NOT NULL,
			kind        TEXT NOT NULL,
			value       TEXT NOT NULL,
			seen_at     INTEGER NOT NULL,
			PRIMARY KEY (user_id, fingerprint, kind, value)
		)
	`); err != nil {
		return err
	}

	// Supports eviction of the oldest signal per (device, kind).
	if _, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_known_device_signals_operator_kind
			ON known_device_signals(user_id, fingerprint, kind, seen_at)`); err != nil {
		return err
	}

	// Cascading cleanup: dropping a device drops its signals. SQLite needs
	// foreign_keys enabled for this to fire, so the store also deletes explicitly.
	return nil
}

// groupKnownDevices is the known device signals schema.
// migrateKnownDeviceTrustColumns extends the login device store into the
// account security surface: a human label, parsed browser/OS, the last IP, and
// the trust window. Existing rows stay trusted; new rows are inserted untrusted.
func migrateKnownDeviceTrustColumns(tx *sql.Tx) error {
	columns := []struct {
		name string
		ddl  string
	}{
		{"label", `ALTER TABLE known_devices ADD COLUMN label TEXT`},
		{"browser", `ALTER TABLE known_devices ADD COLUMN browser TEXT`},
		{"os", `ALTER TABLE known_devices ADD COLUMN os TEXT`},
		{"user_agent", `ALTER TABLE known_devices ADD COLUMN user_agent TEXT`},
		{"last_ip", `ALTER TABLE known_devices ADD COLUMN last_ip TEXT`},
		{"trusted_at", `ALTER TABLE known_devices ADD COLUMN trusted_at INTEGER`},
		{"trusted_until", `ALTER TABLE known_devices ADD COLUMN trusted_until INTEGER`},
		{"revoked_at", `ALTER TABLE known_devices ADD COLUMN revoked_at INTEGER`},
	}

	for _, c := range columns {
		if err := addColumnIfMissing(tx, "known_devices", c.name, c.ddl); err != nil {
			return err
		}
	}

	return nil
}

// migrateKnownDeviceBlockedAt records an explicit block. Unlike a forgotten
// row, a blocked row is never purged, so the refusal survives sign-in attempts.
func migrateKnownDeviceBlockedAt(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "known_devices", "blocked_at",
		`ALTER TABLE known_devices ADD COLUMN blocked_at INTEGER`)
}

var groupKnownDevices = Group{
	Name: "known_devices",
	Steps: []Step{
		{ID: "create_known_devices_tables", Seq: 72, Apply: migrateKnownDevices},
		{ID: "known_device_trust_columns", Apply: migrateKnownDeviceTrustColumns},
		{ID: "known_device_blocked_at", Apply: migrateKnownDeviceBlockedAt},
	},
}
