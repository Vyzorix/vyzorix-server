// Code in this file owns the annotations and config versions schema.
//
// Adding a table or column to this domain means appending a step to
// groupAnnotations below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

func migrateAnnotations(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS annotations (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			title TEXT NOT NULL,
			text TEXT NOT NULL DEFAULT '',
			tags TEXT NOT NULL DEFAULT '[]',
			source TEXT NOT NULL DEFAULT '',
			start_time INTEGER NOT NULL,
			end_time INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_annotations_org ON annotations(org_id, start_time DESC)`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_annotations_tags ON annotations(tags)`)
	return err
}

func migrateConfigVersions(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS config_versions (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			resource_type TEXT NOT NULL,
			version INTEGER NOT NULL,
			snapshot TEXT NOT NULL,
			changed_by TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			UNIQUE(org_id, resource_type, version)
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_config_versions_lookup ON config_versions(org_id, resource_type, version DESC)`)
	return err
}

// groupAnnotations is the annotations and config versions schema.
var groupAnnotations = Group{
	Name: "annotations",
	Steps: []Step{
		{ID: "create_annotations", Seq: 69, Apply: migrateAnnotations},
		{ID: "create_config_versions", Seq: 70, Apply: migrateConfigVersions},
	},
}
