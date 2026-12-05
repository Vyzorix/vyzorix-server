// Code in this file owns the device event log schema.
//
// Adding a table or column to this domain means appending a step to
// groupDeviceEvents below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

// migrateDeviceEvents creates the device_events table for Diagnostics Timeline.
// This table stores chronological event audit trail for device diagnostics.
func migrateDeviceEvents(tx *sql.Tx) error {
	ctx := context.Background()

	// Create device_events table.
	// Note: SQLite uses TEXT for timestamps (stored as ISO8601 strings) and TEXT for JSON.
	// TIMESTAMPTZ and JSONB are PostgreSQL-specific types not supported by SQLite.
	query := `
	CREATE TABLE IF NOT EXISTS device_events (
		id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
		device_id TEXT NOT NULL,
		event_type TEXT NOT NULL,
		timestamp TEXT NOT NULL DEFAULT (datetime('now')),
		data TEXT,
		
		CONSTRAINT fk_device_events_device 
			FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
	)`

	_, err := tx.ExecContext(ctx, query)
	if err != nil {
		return err
	}

	// Create index on device_id and timestamp for efficient timeline queries.
	indexQuery := `
	CREATE INDEX IF NOT EXISTS idx_device_events_device_timestamp 
		ON device_events(device_id, timestamp DESC)`
	_, err = tx.ExecContext(ctx, indexQuery)
	if err != nil {
		return err
	}

	// Create composite index for cursor-based pagination.
	cursorIndex := `
	CREATE INDEX IF NOT EXISTS idx_device_events_cursor 
		ON device_events(device_id, timestamp DESC, id)`
	_, err = tx.ExecContext(ctx, cursorIndex)
	if err != nil {
		return err
	}

	// Create index for event type filtering.
	typeIndex := `
	CREATE INDEX IF NOT EXISTS idx_device_events_type 
		ON device_events(device_id, event_type, timestamp DESC)`
	_, err = tx.ExecContext(ctx, typeIndex)
	if err != nil {
		return err
	}

	return nil
}

// migrateDeviceEventsExtended adds extended columns to device_events for real-time events.
func migrateDeviceEventsExtended(tx *sql.Tx) error {
	ctx := context.Background()

	// Add severity column if not exists (with idempotent error handling for SQLite).
	_, err := tx.ExecContext(ctx, `ALTER TABLE device_events ADD COLUMN severity TEXT DEFAULT 'info'`)
	if err != nil {
		if !isColumnExistsError(err) {
			return err
		}
	}

	// Add source column if not exists (with idempotent error handling for SQLite).
	_, err = tx.ExecContext(ctx, `ALTER TABLE device_events ADD COLUMN source TEXT DEFAULT 'server'`)
	if err != nil {
		if !isColumnExistsError(err) {
			return err
		}
	}

	// Add user_id column if not exists (with idempotent error handling for SQLite).
	_, err = tx.ExecContext(ctx, `ALTER TABLE device_events ADD COLUMN user_id TEXT`)
	if err != nil {
		if !isColumnExistsError(err) {
			return err
		}
	}

	// Create index on severity for filtering.
	severityIndex := `
	CREATE INDEX IF NOT EXISTS idx_device_events_severity
		ON device_events(device_id, severity, timestamp DESC)`
	_, err = tx.ExecContext(ctx, severityIndex)
	if err != nil {
		return err
	}

	// Create index on source for filtering.
	sourceIndex := `
	CREATE INDEX IF NOT EXISTS idx_device_events_source
		ON device_events(device_id, source, timestamp DESC)`
	_, err = tx.ExecContext(ctx, sourceIndex)
	if err != nil {
		return err
	}

	return nil
}

// groupDeviceEvents is the device event log schema.
var groupDeviceEvents = Group{
	Name: "device_events",
	Steps: []Step{
		{ID: "create_device_events_table", Seq: 34, Apply: migrateDeviceEvents},
		{ID: "add_device_events_extended_columns", Seq: 35, Apply: migrateDeviceEventsExtended},
	},
}
