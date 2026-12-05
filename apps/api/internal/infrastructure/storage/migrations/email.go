// Code in this file owns the email verification schema.
//
// Adding a table or column to this domain means appending a step to
// groupEmail below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

func migrateCreateEmailVerifications(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS email_verifications (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)
	`)

	return err
}

// migrateEmailVerificationTracking adds columns to track email verification delivery status.
func migrateEmailVerificationTracking(tx *sql.Tx) error {
	// Add email_sent_at column to track when verification email was sent.
	_, err := tx.Exec(`
		ALTER TABLE email_verifications ADD COLUMN email_sent_at INTEGER
	`)
	if err != nil && !isColumnExistsError(err) {
		return err
	}

	// Add email_error column to track email delivery failures.
	_, err = tx.Exec(`
		ALTER TABLE email_verifications ADD COLUMN email_error TEXT DEFAULT ''
	`)
	if err != nil && !isColumnExistsError(err) {
		return err
	}

	return nil
}

// groupEmail is the email verification schema.
var groupEmail = Group{
	Name: "email",
	Steps: []Step{
		{ID: "create_email_verifications_table", Seq: 6, Apply: migrateCreateEmailVerifications},
		{ID: "add_email_verification_tracking", Seq: 46, Apply: migrateEmailVerificationTracking},
	},
}
