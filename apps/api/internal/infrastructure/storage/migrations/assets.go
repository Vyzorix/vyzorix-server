// Code in this file owns the per-device installed-asset schema.
//
// Adding a table or column to this domain means appending a step to groupAssets
// below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

// migrateDeviceAssets creates the device_assets table.
//
// It is the server's record of what a device reports it has installed: one row per
// (device, kind), holding the digest the device verified. The assets page joins it
// with the release list to say "installed", "update available" or "not installed"
// per asset, and to compute "N devices behind" without guessing from command
// history. The device is the authority: it writes a marker after a verified install
// and reports a full snapshot, so a row that disagrees with the device is corrected
// on the next report.
func migrateDeviceAssets(tx *sql.Tx) error {
	ctx := context.Background()

	query := `
	CREATE TABLE IF NOT EXISTS device_assets (
		device_id    TEXT NOT NULL,
		kind         TEXT NOT NULL,
		name         TEXT NOT NULL,
		version      TEXT NOT NULL DEFAULT '',
		sha256       TEXT NOT NULL DEFAULT '',
		arch         TEXT NOT NULL DEFAULT '',
		state        TEXT NOT NULL DEFAULT 'installed',
		installed_at INTEGER NOT NULL DEFAULT 0,
		reported_at  INTEGER NOT NULL DEFAULT 0,

		PRIMARY KEY (device_id, kind),

		CONSTRAINT fk_device_assets_device
			FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
	)`

	if _, err := tx.ExecContext(ctx, query); err != nil {
		return err
	}

	// "N devices behind" groups by kind + digest, so this is the index that answers it.
	index := `
	CREATE INDEX IF NOT EXISTS idx_device_assets_kind_sha
		ON device_assets(kind, sha256)`

	_, err := tx.ExecContext(ctx, index)

	return err
}

// groupAssets is the installed-asset schema.
var groupAssets = Group{
	Name: "assets",
	Steps: []Step{
		{ID: "create_device_assets_table", Apply: migrateDeviceAssets},
	},
}
