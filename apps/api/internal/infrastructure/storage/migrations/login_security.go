// Code in this file owns the failed logins and account lockouts schema.
//
// Adding a table or column to this domain means appending a step to
// groupLoginSecurity below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

func migrateCreateFailedLoginAttempts(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS failed_login_attempts (
			email TEXT NOT NULL,
			ip_address TEXT NOT NULL,
			attempted_at INTEGER NOT NULL,
			success INTEGER NOT NULL DEFAULT 0
		)
	`)

	return err
}

func migrateCreateAccountLockouts(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS account_lockouts (
			email TEXT PRIMARY KEY,
			locked_until INTEGER,
			attempt_count INTEGER NOT NULL DEFAULT 0,
			first_attempt_at INTEGER NOT NULL
		)
	`)

	return err
}

// groupLoginSecurity is the failed logins and account lockouts schema.
var groupLoginSecurity = Group{
	Name: "login_security",
	Steps: []Step{
		{ID: "create_failed_login_attempts", Seq: 16, Apply: migrateCreateFailedLoginAttempts},
		{ID: "create_account_lockouts", Seq: 17, Apply: migrateCreateAccountLockouts},
	},
}
