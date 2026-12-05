// Code in this file owns the permission grants, resource permissions and elevations schema.
//
// Adding a table or column to this domain means appending a step to
// groupPermissions below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

// migratePermissionGrants creates the table for custom scoped permission
// grants. Role defaults come from the permission engine; this table stores
// extra per-resource scopes an admin/super_admin assigns to a member, which are
// unioned on top of role defaults at evaluation time (Issue 4: scoped RBAC).
func migratePermissionGrants(tx *sql.Tx) error {
	ctx := context.Background()

	_, err := tx.ExecContext(ctx, `
	CREATE TABLE IF NOT EXISTS permission_grants (
		id          TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		org_id      TEXT NOT NULL,
		action      TEXT NOT NULL,
		scope       TEXT NOT NULL,
		created_at  DATETIME NOT NULL
	)`)
	if err != nil {
		return err
	}

	ndx := []string{
		`CREATE INDEX IF NOT EXISTS idx_permission_grants_operator_org ON permission_grants(user_id, org_id)`,
		`CREATE INDEX IF NOT EXISTS idx_permission_grants_scope ON permission_grants(scope)`,
	}
	for _, q := range ndx {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}

	// Prevent duplicate (user, org, action, scope) grants; idempotent insert.
	if _, err := tx.ExecContext(ctx, `
	CREATE UNIQUE INDEX IF NOT EXISTS idx_permission_grants_unique
	ON permission_grants(user_id, org_id, action, scope)`); err != nil {
		return err
	}
	return nil
}

// migrateResourcePermissions creates the canonical ResourcePermission table and
// retires the v60 permission_grants table (pre-production; no data to migrate).
// A grant is one row per (subject, scope) with a comma-separated actions column,
// grantable to users, teams, or built-in roles, with managed/inherited flags.
func migrateResourcePermissions(tx *sql.Tx) error {
	ctx := context.Background()

	_, err := tx.ExecContext(ctx, `
	CREATE TABLE IF NOT EXISTS resource_permissions (
		id            TEXT PRIMARY KEY,
		org_id        TEXT NOT NULL,
		subject_type  TEXT NOT NULL,
		subject_id    TEXT NOT NULL,
		actions       TEXT NOT NULL,
		scope         TEXT NOT NULL,
		is_managed    INTEGER NOT NULL DEFAULT 0,
		is_inherited  INTEGER NOT NULL DEFAULT 0,
		created_at    INTEGER NOT NULL,
		updated_at    INTEGER NOT NULL
	)`)
	if err != nil {
		return err
	}

	ndx := []string{
		`CREATE INDEX IF NOT EXISTS idx_rp_org ON resource_permissions(org_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rp_subject ON resource_permissions(subject_type, subject_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_rp_unique ON resource_permissions(org_id, subject_type, subject_id, scope)`,
	}
	for _, q := range ndx {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}

	// Drop the superseded v60 table (pre-production; no data to preserve).
	_, _ = tx.ExecContext(ctx, `DROP TABLE IF EXISTS permission_grants`)
	return nil
}

// migratePermissionElevations creates the store for time-boxed permission grants.
//
// A durable assignment lives in resource_permissions; an elevation is a loan that lapses
// on its own, so it is a separate row with an expiry, a grantor and a reason. The two
// stores are read together (ListEffective) and never merged on write, so a loan can never
// overwrite a durable grant on the same scope.
func migratePermissionElevations(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `
	CREATE TABLE IF NOT EXISTS permission_elevations (
		id          TEXT PRIMARY KEY,
		org_id      TEXT NOT NULL,
		user_id     TEXT NOT NULL,
		action      TEXT NOT NULL,
		scope       TEXT NOT NULL,
		granted_by  TEXT NOT NULL,
		granted_at  INTEGER NOT NULL,
		expires_at  INTEGER NOT NULL,
		reason      TEXT,
		revoked_at  INTEGER,
		revoked_by  TEXT
	)`); err != nil {
		return err
	}

	for _, q := range []string{
		// The effective read is "live rows for this user in this org".
		`CREATE INDEX IF NOT EXISTS idx_permission_elevations_user
			ON permission_elevations(user_id, org_id, revoked_at, expires_at)`,
		// The admin listing is per org, newest first.
		`CREATE INDEX IF NOT EXISTS idx_permission_elevations_org
			ON permission_elevations(org_id, granted_at DESC)`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}

	return nil
}

// groupPermissions is the permission grants, resource permissions and elevations schema.
// migratePermissionElevationsDelegable adds the flag that lets a grantor pass a
// time-boxed elevation on to someone else. The historical 108 table predates it.
func migratePermissionElevationsDelegable(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "permission_elevations", "delegable",
		`ALTER TABLE permission_elevations ADD COLUMN delegable INTEGER NOT NULL DEFAULT 0`)
}

var groupPermissions = Group{
	Name: "permissions",
	Steps: []Step{
		{ID: "create_permission_grants_table", Seq: 60, Apply: migratePermissionGrants},
		{ID: "create_resource_permissions_table", Seq: 62, Apply: migrateResourcePermissions},
		{ID: "permission_elevations", Seq: 108, Apply: migratePermissionElevations},
		{ID: "permission_elevations_delegable", Apply: migratePermissionElevationsDelegable},
	},
}
