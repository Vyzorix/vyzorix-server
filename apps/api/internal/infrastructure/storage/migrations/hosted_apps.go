// Code in this file owns the hosted-app settings and env overrides schema.
//
// The live app state and event timeline are read from the device on demand, so
// there is no server-side copy to migrate here. What the server does own is the
// per-app settings that govern env writes, and the plain env overrides a user set
// from the console.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

func migrateCreateDeviceAppSettings(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS device_app_settings (
			device_id         TEXT NOT NULL,
			app               TEXT NOT NULL,
			env_apply_mode    TEXT NOT NULL DEFAULT 'restart',
			env_step_up_mode  TEXT NOT NULL DEFAULT 'deploy_policy',
			updated_at        INTEGER NOT NULL,
			PRIMARY KEY (device_id, app)
		)`,
		`CREATE TABLE IF NOT EXISTS device_app_env_overrides (
			device_id  TEXT NOT NULL,
			app        TEXT NOT NULL,
			key        TEXT NOT NULL,
			value      TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (device_id, app, key)
		)`,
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

// groupHostedApps is the per-app settings and env override schema.
var groupHostedApps = Group{
	Name: "hosted_apps",
	Steps: []Step{
		{ID: "create_device_app_settings", Apply: migrateCreateDeviceAppSettings},
	},
}
