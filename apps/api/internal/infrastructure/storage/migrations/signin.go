// Code in this file owns the sign-in event history used by the risk rules.

package migrations

import (
	"context"
	"database/sql"
)

// migrateSignInEvents creates the append-only record of successful sign-ins.
// Country and coordinates are optional: they are filled when an edge or a
// GeoIP resolver supplies them, and the country rule simply stays inactive
// until they are.
func migrateSignInEvents(tx *sql.Tx) error {
	ctx := context.Background()

	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS sign_in_events (
			id           TEXT PRIMARY KEY,
			user_id      TEXT NOT NULL,
			method       TEXT NOT NULL DEFAULT '',
			ip_address   TEXT NOT NULL DEFAULT '',
			user_agent   TEXT NOT NULL DEFAULT '',
			country_code TEXT NOT NULL DEFAULT '',
			city         TEXT NOT NULL DEFAULT '',
			latitude     REAL,
			longitude    REAL,
			created_at   INTEGER NOT NULL,

			CONSTRAINT fk_sign_in_events_user
				FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_sign_in_events_user
			ON sign_in_events(user_id, created_at DESC)`)

	return err
}

// groupSignIn is the sign-in history schema.
var groupSignIn = Group{
	Name: "signin",
	Steps: []Step{
		{ID: "create_sign_in_events_table", Apply: migrateSignInEvents},
	},
}
