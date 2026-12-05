// Code in this file owns the OAuth state schema.
//
// Adding a table or column to this domain means appending a step to
// groupOAuth below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

func migrateCreateOAuthStates(tx *sql.Tx) error {
	// 8: Persist OAuth state to database to prevent CSRF attacks.
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS oauth_states (
			id TEXT PRIMARY KEY,
			state TEXT NOT NULL,
			redirect_url TEXT NOT NULL,
			provider TEXT NOT NULL,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Create index for state lookups and cleanup.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_oauth_states_expires 
		ON oauth_states(expires_at)
	`)

	return err
}

// groupOAuth is the OAuth state schema.
var groupOAuth = Group{
	Name: "oauth",
	Steps: []Step{
		{ID: "create_oauth_states_table", Seq: 37, Apply: migrateCreateOAuthStates},
	},
}
