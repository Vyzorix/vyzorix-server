// Code in this file owns the user accounts and profile columns schema.
//
// Adding a table or column to this domain means appending a step to
// groupUsers below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func migrateCreateUsers(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			password_hash TEXT,
			mfa_secret TEXT,
			mfa_secret_mac TEXT,
			mfa_enabled INTEGER NOT NULL DEFAULT 0,
			backup_codes TEXT,
			email_verified INTEGER NOT NULL DEFAULT 0,
			google_id TEXT,
			github_id TEXT,
			thresholds TEXT,
			client_settings TEXT,
			last_organization_id TEXT,
			instance_role TEXT NOT NULL DEFAULT 'none',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)

	return err
}

func migrateAddUsersGitHubID(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `ALTER TABLE users ADD COLUMN github_id TEXT`)
	if err != nil {
		// Column may already exist.
		if !isColumnExistsError(err) {
			return fmt.Errorf("failed to add github_id column: %w", err)
		}
	}
	return nil
}

// migrateUserFCMToken adds fcm_token column to users table.
// for storing user FCM tokens for push notifications.
func migrateUserFCMToken(tx *sql.Tx) error {
	ctx := context.Background()

	// Add fcm_token column to users table if it doesn't exist.
	// SQLite doesn't support ADD COLUMN IF NOT EXISTS, so we check first.
	query := `
	ALTER TABLE users ADD COLUMN fcm_token TEXT`

	_, err := tx.ExecContext(ctx, query)
	if err != nil && !isDuplicateColumnErr(err) {
		// Any other failure is real. The duplicate-column case is matched by a
		// substring because the error text is driver-dependent: the libSQL/Turso
		// driver prefixes it with "SQLite error: ".
		return err
	}

	return nil
}

func migrateAddMFASecretMAC(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `ALTER TABLE users ADD COLUMN mfa_secret_mac TEXT`)
	if err != nil {
		// Column may already exist.
		if !isColumnExistsError(err) {
			return fmt.Errorf("failed to add mfa_secret_mac column: %w", err)
		}
	}
	return nil
}

// migrateConfirmedAt adds confirmed_at column to inbox_requests.
// Tracks when a device confirmed its registration (single-use token).
func migrateConfirmedAt(tx *sql.Tx) error {
	// Check if column already exists.
	var exists int
	err := tx.QueryRowContext(context.Background(),
		"SELECT 1 FROM pragma_table_info('inbox_requests') WHERE name = 'confirmed_at'").Scan(&exists)
	if err == nil {
		// Column already exists.
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	// Add confirmed_at column.
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE inbox_requests ADD COLUMN confirmed_at INTEGER
	`)
	return err
}

// migrateConsolidateUserSchema brings a database created by an older release
// onto the current person schema: the person table is `users`, the settings
// table is `user_settings`, and every foreign key to the person is `user_id`.
//
// A fresh database already creates the current names (the CREATE TABLE
// statements in the earlier migrations use them), so this is a no-op there; it
// exists for a database created before the consolidation. SQLite has no
// "RENAME COLUMN IF EXISTS", so each rename is attempted and a missing
// table/column is tolerated — the ledger runs each migration once, and an older
// database may already be partly consolidated.
//
// The `role` column is untouched: its values name a role, not the person.
func migrateConsolidateUserSchema(tx *sql.Tx) error {
	ctx := context.Background()

	// 1. The person table and its settings table.
	if err := renameTableIfExists(ctx, tx, "operators", "users"); err != nil {
		return err
	}
	if err := renameTableIfExists(ctx, tx, "operator_settings", "user_settings"); err != nil {
		return err
	}

	// 2. Every table that carries a foreign key to the person. The list is the set
	// of tables that referenced it at the time of the consolidation; a table
	// absent from an older database is skipped.
	renames := []struct{ table, oldCol, newCol string }{
		{"auth_sessions", "operator_id", "user_id"},
		{"refresh_tokens", "operator_id", "user_id"},
		{"api_keys", "operator_id", "user_id"},
		{"api_clients", "operator_id", "user_id"},
		{"devices", "operator_id", "user_id"},
		{"commands", "operator_id", "user_id"},
		{"command_confirmations", "operator_id", "user_id"},
		{"audit_logs", "operator_id", "user_id"},
		{"events", "operator_id", "user_id"},
		{"device_logs", "operator_id", "user_id"},
		{"device_events", "operator_id", "user_id"},
		{"device_settings", "operator_id", "user_id"},
		{"organization_members", "operator_id", "user_id"},
		{"invitations", "operator_id", "user_id"},
		{"permission_grants", "operator_id", "user_id"},
		{"resource_permissions", "operator_id", "user_id"},
		{"known_devices", "operator_id", "user_id"},
		{"known_device_signals", "operator_id", "user_id"},
		{"account_lockouts", "operator_id", "user_id"},
		{"failed_login_attempts", "operator_id", "user_id"},
		{"email_verifications", "operator_id", "user_id"},
		{"password_reset_tokens", "operator_id", "user_id"},
		{"session_revocations", "operator_id", "user_id"},
		{"notification_audit_log", "operator_id", "user_id"},
		{"notification_deliveries", "operator_id", "user_id"},
		{"registration_logs", "operator_id", "user_id"},
		{"inbox_requests", "operator_id", "user_id"},
		{"config_versions", "operator_id", "user_id"},
		{"device_deploy_configs", "operator_id", "user_id"},
		{"device_deploy_credentials", "operator_id", "user_id"},
		{"annotations", "operator_id", "user_id"},
		{"update_pushes", "operator_id", "user_id"},
		{"alert_events", "operator_id", "user_id"},
		{"idempotency_records", "operator_id", "user_id"},
		{"oauth_states", "operator_id", "user_id"},
		{"message_queue", "operator_id", "user_id"},
	}
	for _, r := range renames {
		if err := renameColumnIfExists(ctx, tx, r.table, r.oldCol, r.newCol); err != nil {
			return err
		}
	}

	// 3. Non-`_id` person columns on the person-adjacent tables.
	for _, r := range []struct{ table, oldCol, newCol string }{
		{"users", "operator_name", "user_name"},
		{"users", "operator_email", "user_email"},
		{"organization_members", "operator_name", "user_name"},
		{"organization_members", "operator_email", "user_email"},
	} {
		if err := renameColumnIfExists(ctx, tx, r.table, r.oldCol, r.newCol); err != nil {
			return err
		}
	}

	return nil
}

// migrateAddUserAvatarURL adds the user's avatar image URL.
//
// A separate migration rather than a line in the CREATE TABLE: the users table
// already exists on every deployed database, so `CREATE TABLE IF NOT EXISTS`
// there is a no-op and a new column added to it would never be created.
func migrateAddUserAvatarURL(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`ALTER TABLE users ADD COLUMN avatar_url TEXT NOT NULL DEFAULT ''`,
	)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// migrateAddUserLastLogin adds the timestamp of the user's most recent login.
//
// A separate migration rather than a line in the CREATE TABLE: the users table
// already exists on every deployed database, so `CREATE TABLE IF NOT EXISTS`
// there is a no-op and a new column added to it would never be created.
//
// NULL means "never recorded" — an account created before this migration has no
// known last login, and the profile shows a dash rather than a fabricated time.
func migrateAddUserLastLogin(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`ALTER TABLE users ADD COLUMN last_login_at INTEGER`,
	)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// migrateAddUserDisabled adds the account-disable timestamp; NULL means active.
//
// A separate migration because the users table already exists on deployed
// databases, so a column added to its CREATE TABLE would never be created.
func migrateAddUserDisabled(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`ALTER TABLE users ADD COLUMN disabled_at INTEGER`,
	)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// groupUsers is the user accounts and profile columns schema.
// migrateRenameResidualOperatorColumns finishes the operator_id -> user_id rename
// for the two tables 085 missed. 085 has already run everywhere, so a database
// created before the rename keeps operator_id and repository queries fail with
// "no such column: user_id". Idempotent: renameColumnIfExists skips when the
// old column is absent, which is the case on a fresh database and after the first run.
func migrateRenameResidualOperatorColumns(tx *sql.Tx) error {
	ctx := context.Background()

	for _, table := range []string{"device_group_members", "user_settings"} {
		if err := renameColumnIfExists(ctx, tx, table, "operator_id", "user_id"); err != nil {
			return err
		}
	}

	return nil
}

func migrateAddUserAvatarData(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "users", "avatar_data", `ALTER TABLE users ADD COLUMN avatar_data BLOB`); err != nil {
		return err
	}

	return addColumnIfMissing(tx, "users", "avatar_content_type", `ALTER TABLE users ADD COLUMN avatar_content_type TEXT NOT NULL DEFAULT ''`)
}

// migrateAddUserHandle adds a unique member handle and backfills one derived
// from each user's email local-part. Mentions resolve @handle through it.
func migrateAddUserHandle(tx *sql.Tx) error {
	ctx := context.Background()
	if err := addColumnIfMissing(tx, "users", "handle", `ALTER TABLE users ADD COLUMN handle TEXT`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS ux_users_handle ON users(handle) WHERE handle IS NOT NULL AND handle <> ''`); err != nil {
		return err
	}

	rows, err := tx.QueryContext(ctx, `SELECT id, email FROM users WHERE handle IS NULL OR handle = ''`)
	if err != nil {
		return err
	}
	type pendingUser struct{ id, email string }
	var pending []pendingUser
	for rows.Next() {
		var p pendingUser
		if err := rows.Scan(&p.id, &p.email); err != nil {
			_ = rows.Close()
			return err
		}
		pending = append(pending, p)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	existing := map[string]bool{}
	hrows, err := tx.QueryContext(ctx, `SELECT handle FROM users WHERE handle IS NOT NULL AND handle <> ''`)
	if err != nil {
		return err
	}
	for hrows.Next() {
		var h string
		if err := hrows.Scan(&h); err != nil {
			_ = hrows.Close()
			return err
		}
		existing[h] = true
	}
	if err := hrows.Err(); err != nil {
		_ = hrows.Close()
		return err
	}
	_ = hrows.Close()

	for _, p := range pending {
		base := deriveHandle(p.email)
		handle := base
		for i := 2; existing[handle]; i++ {
			handle = fmt.Sprintf("%s%d", base, i)
		}
		existing[handle] = true
		if _, err := tx.ExecContext(ctx, `UPDATE users SET handle = ? WHERE id = ?`, handle, p.id); err != nil {
			return err
		}
	}
	return nil
}

// deriveHandle builds a valid handle from an email local-part: lowercase, only
// letters, digits, dot, underscore and dash, starting with a letter, max 32.
func deriveHandle(email string) string {
	local := email
	if i := strings.IndexByte(local, '@'); i >= 0 {
		local = local[:i]
	}
	var b strings.Builder
	for _, r := range strings.ToLower(local) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	handle := b.String()
	if handle == "" || handle[0] < 'a' || handle[0] > 'z' {
		handle = "u" + handle
	}
	if len(handle) > 32 {
		handle = handle[:32]
	}
	return handle
}

var groupUsers = Group{
	Name: "users",
	Steps: []Step{
		{ID: "create_users_table", Seq: 4, Apply: migrateCreateUsers},
		{ID: "add_users_github_id", Seq: 11, Apply: migrateAddUsersGitHubID},
		{ID: "add_user_fcm_token_column", Seq: 36, Apply: migrateUserFCMToken},
		{ID: "add_mfa_secret_mac_column", Seq: 38, Apply: migrateAddMFASecretMAC},
		{ID: "add_confirmed_at", Seq: 45, Apply: migrateConfirmedAt},
		{ID: "consolidate_user_schema", Seq: 85, Apply: migrateConsolidateUserSchema},
		{ID: "add_user_avatar_url", Seq: 88, Apply: migrateAddUserAvatarURL},
		{ID: "add_user_last_login", Seq: 90, Apply: migrateAddUserLastLogin},
		{ID: "add_user_disabled", Seq: 96, Apply: migrateAddUserDisabled},
		{ID: "rename_residual_operator_columns", Apply: migrateRenameResidualOperatorColumns},
		{ID: "add_user_avatar_data", Apply: migrateAddUserAvatarData},
		{ID: "add_user_handle", Apply: migrateAddUserHandle},
	},
}
