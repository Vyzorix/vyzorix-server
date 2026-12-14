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

var groupSocial = Group{
	Name: "social",
	Steps: []Step{
		{ID: "create_social_publishing", Seq: 0, Apply: migrateCreateSocialPublishing},
		{ID: "add_social_media_id", Seq: 0, Apply: migrateAddSocialMediaID},
		{ID: "create_social_reactions", Seq: 0, Apply: migrateCreateSocialReactions},
	},
}
