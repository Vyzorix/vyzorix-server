// Code in this file owns the outbound message queue schema.
//
// Adding a table or column to this domain means appending a step to
// groupMessageQueue below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

func migrateCreateMessageQueue(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS message_queue (
			id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL,
			frame_json TEXT NOT NULL,
			enqueued_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Create index for efficient queries.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_message_queue_device_expires 
		ON message_queue(device_id, expires_at)
	`)

	return err
}

// groupMessageQueue is the outbound message queue schema.
var groupMessageQueue = Group{
	Name: "message_queue",
	Steps: []Step{
		{ID: "create_message_queue_table", Seq: 19, Apply: migrateCreateMessageQueue},
	},
}
