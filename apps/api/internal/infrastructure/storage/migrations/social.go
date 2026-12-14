// Code in this file owns the social publishing schema: one connection per
// organisation and the post queue that is sent to it.
package migrations

import (
	"context"
	"database/sql"
	"strings"
)

func migrateCreateSocialPublishing(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS social_connections (
			id               TEXT PRIMARY KEY,
			org_id           TEXT NOT NULL,
			provider         TEXT NOT NULL,
			app_id           TEXT NOT NULL DEFAULT '',
			app_secret_enc   TEXT NOT NULL DEFAULT '',
			page_id          TEXT NOT NULL DEFAULT '',
			page_name        TEXT NOT NULL DEFAULT '',
			page_link        TEXT NOT NULL DEFAULT '',
			access_token_enc TEXT NOT NULL DEFAULT '',
			status           TEXT NOT NULL DEFAULT 'disconnected',
			last_error       TEXT NOT NULL DEFAULT '',
			last_checked_at  INTEGER NOT NULL DEFAULT 0,
			connected_by     TEXT NOT NULL DEFAULT '',
			created_at       INTEGER NOT NULL,
			updated_at       INTEGER NOT NULL,
			UNIQUE(org_id, provider)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_social_connections_org ON social_connections(org_id)`,
		`CREATE TABLE IF NOT EXISTS social_posts (
			id               TEXT PRIMARY KEY,
			org_id           TEXT NOT NULL,
			body             TEXT NOT NULL,
			link_url         TEXT NOT NULL DEFAULT '',
			image_url        TEXT NOT NULL DEFAULT '',
			media_id         TEXT NOT NULL DEFAULT '',
			status           TEXT NOT NULL,
			scheduled_at     INTEGER NOT NULL DEFAULT 0,
			attempts         INTEGER NOT NULL DEFAULT 0,
			facebook_post_id TEXT NOT NULL DEFAULT '',
			permalink_url    TEXT NOT NULL DEFAULT '',
			last_error       TEXT NOT NULL DEFAULT '',
			created_by       TEXT NOT NULL DEFAULT '',
			created_at       INTEGER NOT NULL,
			updated_at       INTEGER NOT NULL,
			posted_at        INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_social_posts_org ON social_posts(org_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_social_posts_due ON social_posts(status, scheduled_at)`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			if strings.Contains(err.Error(), "already exists") {
				continue
			}

			return err
		}
	}

	return nil
}

func migrateAddSocialMediaID(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`ALTER TABLE social_posts ADD COLUMN media_id TEXT NOT NULL DEFAULT ''`)
	if err != nil && strings.Contains(err.Error(), "duplicate column name") {
		return nil
	}

	return err
}

func migrateCreateSocialReactions(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS social_reactions (
			org_id     TEXT NOT NULL,
			post_id    TEXT NOT NULL,
			reaction   TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (org_id, post_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_social_reactions_org ON social_reactions(org_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			if strings.Contains(err.Error(), "already exists") {
				continue
			}

			return err
		}
	}

	return nil
}

func migrateSocialPerUser(tx *sql.Tx) error {
	connCols, err := columnSet(tx, "social_connections")
	if err != nil {
		return err
	}
	if !connCols["user_id"] {
		statements := []string{
			`CREATE TABLE social_connections_new (
				id               TEXT PRIMARY KEY,
				user_id          TEXT NOT NULL DEFAULT '',
				org_id           TEXT NOT NULL DEFAULT '',
				provider         TEXT NOT NULL,
				app_id           TEXT NOT NULL DEFAULT '',
				app_secret_enc   TEXT NOT NULL DEFAULT '',
				page_id          TEXT NOT NULL DEFAULT '',
				page_name        TEXT NOT NULL DEFAULT '',
				page_link        TEXT NOT NULL DEFAULT '',
				access_token_enc TEXT NOT NULL DEFAULT '',
				status           TEXT NOT NULL DEFAULT 'disconnected',
				last_error       TEXT NOT NULL DEFAULT '',
				last_checked_at  INTEGER NOT NULL DEFAULT 0,
				connected_by     TEXT NOT NULL DEFAULT '',
				created_at       INTEGER NOT NULL,
				updated_at       INTEGER NOT NULL,
				UNIQUE(user_id, provider)
			)`,
			`INSERT INTO social_connections_new (id, user_id, org_id, provider, app_id, app_secret_enc, page_id, page_name, page_link, access_token_enc, status, last_error, last_checked_at, connected_by, created_at, updated_at)
			 SELECT id, connected_by, org_id, provider, app_id, app_secret_enc, page_id, page_name, page_link, access_token_enc, status, last_error, last_checked_at, connected_by, created_at, updated_at
			 FROM social_connections`,
			`DROP TABLE social_connections`,
			`ALTER TABLE social_connections_new RENAME TO social_connections`,
			`CREATE INDEX IF NOT EXISTS idx_social_connections_user ON social_connections(user_id)`,
		}
		for _, stmt := range statements {
			if _, err = tx.ExecContext(context.Background(), stmt); err != nil {
				return err
			}
		}
	}

	if err = addColumnIfMissing(tx, "social_posts", "user_id", `ALTER TABLE social_posts ADD COLUMN user_id TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(context.Background(),
		`UPDATE social_posts SET user_id = created_by WHERE user_id = '' AND created_by <> ''`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(context.Background(),
		`CREATE INDEX IF NOT EXISTS idx_social_posts_user ON social_posts(user_id, created_at DESC)`); err != nil {
		return err
	}

	reactCols, err := columnSet(tx, "social_reactions")
	if err != nil {
		return err
	}
	if !reactCols["user_id"] {
		statements := []string{
			`CREATE TABLE social_reactions_new (
				user_id    TEXT NOT NULL,
				post_id    TEXT NOT NULL,
				reaction   TEXT NOT NULL,
				created_at INTEGER NOT NULL,
				updated_at INTEGER NOT NULL,
				PRIMARY KEY (user_id, post_id)
			)`,
			`INSERT INTO social_reactions_new (user_id, post_id, reaction, created_at, updated_at)
			 SELECT COALESCE((SELECT p.user_id FROM social_posts p WHERE p.id = r.post_id), ''), r.post_id, r.reaction, r.created_at, r.updated_at
			 FROM social_reactions r`,
			`DROP TABLE social_reactions`,
			`ALTER TABLE social_reactions_new RENAME TO social_reactions`,
			`CREATE INDEX IF NOT EXISTS idx_social_reactions_user ON social_reactions(user_id)`,
		}
		for _, stmt := range statements {
			if _, err = tx.ExecContext(context.Background(), stmt); err != nil {
				return err
			}
		}
	}

	return nil
}

var groupSocial = Group{
	Name: "social",
	Steps: []Step{
		{ID: "create_social_publishing", Seq: 0, Apply: migrateCreateSocialPublishing},
		{ID: "add_social_media_id", Seq: 0, Apply: migrateAddSocialMediaID},
		{ID: "create_social_reactions", Seq: 0, Apply: migrateCreateSocialReactions},
		{ID: "social_per_user", Seq: 0, Apply: migrateSocialPerUser},
	},
}
