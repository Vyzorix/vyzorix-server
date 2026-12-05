// Code in this file owns the real-time event stream schema.
//
// Adding a table or column to this domain means appending a step to
// groupEvents below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

// migrateCreateEvents creates the events table for real-time dashboard broadcasting.
func migrateCreateEvents(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS events (
			id              TEXT PRIMARY KEY,
			event_type      TEXT NOT NULL,
			device_id       TEXT,
			user_id     TEXT,
			payload         TEXT,
			created_at      INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Index for querying events by device.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_events_device_id 
		ON events(device_id, created_at DESC)
	`)
	if err != nil {
		return err
	}

	// Index for querying events by user.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_events_user_id 
		ON events(user_id, created_at DESC)
	`)
	if err != nil {
		return err
	}

	// Index for querying events by type.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_events_type 
		ON events(event_type, created_at DESC)
	`)

	return err
}

// groupEvents is the real-time event stream schema.
var groupEvents = Group{
	Name: "events",
	Steps: []Step{
		{ID: "create_events_table", Seq: 20, Apply: migrateCreateEvents},
	},
}
