// Code in this file owns the password reset and resend throttling schema.
//
// Adding a table or column to this domain means appending a step to
// groupPasswordReset below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

func migrateCreatePasswordReset(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS password_reset_tokens (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			expires_at INTEGER NOT NULL,
			used_at INTEGER,
			created_at INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)
	`)

	return err
}

func migrateCreateResendTracker(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS password_reset_resend_tracker (
			id TEXT PRIMARY KEY,
			email_hash TEXT NOT NULL UNIQUE,
			resend_count INTEGER NOT NULL DEFAULT 1,
			last_resend_at INTEGER NOT NULL,
			lockout_until INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)

	return err
}

// groupPasswordReset is the password reset and resend throttling schema.
var groupPasswordReset = Group{
	Name: "password_reset",
	Steps: []Step{
		{ID: "create_password_reset_table", Seq: 7, Apply: migrateCreatePasswordReset},
		{ID: "create_resend_tracker_table", Seq: 12, Apply: migrateCreateResendTracker},
	},
}
