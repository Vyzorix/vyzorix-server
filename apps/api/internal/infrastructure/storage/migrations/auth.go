// Code in this file owns the sessions, refresh tokens and revocation schema.
//
// Adding a table or column to this domain means appending a step to
// groupAuth below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"time"
)

func migrateCreateAuthSessions(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS auth_sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			organization_id TEXT,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL,
			user_agent TEXT,
			ip_address TEXT,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)
	`)

	return err
}

func migrateCreateSessionRevocationList(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS session_revocations (
			session_id TEXT PRIMARY KEY,
			revoked_at INTEGER NOT NULL,
			reason TEXT
		)
	`)

	return err
}

// migrateCreateRefreshTokens creates the refresh_tokens table.
func migrateCreateRefreshTokens(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS refresh_tokens (
			id              TEXT PRIMARY KEY,
			token_hash      TEXT NOT NULL UNIQUE,
			user_id     TEXT NOT NULL,
			session_id      TEXT NOT NULL,
			expires_at      INTEGER NOT NULL,
			created_at      INTEGER NOT NULL,
			replaced_by_id  TEXT,
			is_revoked      INTEGER NOT NULL DEFAULT 0,
			revoked_at      INTEGER,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE,
			FOREIGN KEY(session_id) REFERENCES auth_sessions(id) ON DELETE CASCADE,
			FOREIGN KEY(replaced_by_id) REFERENCES refresh_tokens(id)
		)
	`)
	if err != nil {
		return err
	}

	// Create index for token hash lookups.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_refresh_tokens_token_hash 
		ON refresh_tokens(token_hash)
	`)
	if err != nil {
		return err
	}

	// Create index for querying tokens by user.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_id 
		ON refresh_tokens(user_id)
	`)
	if err != nil {
		return err
	}

	// Create index for querying tokens by session.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_refresh_tokens_session_id 
		ON refresh_tokens(session_id)
	`)

	return err
}

// migrateAddSessionSigningKey adds the signing_key column to auth_sessions.
// This column stores the per-session HMAC secret used by the browser client.
// to sign every request. Idempotent — safe to run on databases that already.
// have the column.
func migrateAddSessionSigningKey(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`ALTER TABLE auth_sessions ADD COLUMN signing_key TEXT`)
	if err != nil && !isDuplicateColumnErr(err) {
		return err
	}
	return nil
}

// migrateFixRefreshTokensSchema repairs the refresh_tokens table so its column
// names match what RefreshTokenRepository expects.
//
// Migration 025 originally created the revoked flag as `revoked` and omitted the
// `revoked_at` timestamp entirely, but the repository code (session_storage.go)
// inserts/updates using `is_revoked` and `revoked_at`. This caused every logout
// (and any refresh-token revocation) to 500 with "no such column: is_revoked".
//
// Because SQLite cannot rename columns before 3.25 (and Turso may not support
// ALTER TABLE RENAME COLUMN reliably across replicas), we rebuild the table:
// create a new table with the correct schema, copy data, and swap. Idempotent.
//
//nolint:gocyclo // migration is inherently complex
func migrateFixRefreshTokensSchema(tx *sql.Tx) error {
	_, _ = tx.ExecContext(context.Background(), "DROP TABLE IF EXISTS refresh_tokens_new")

	ctx := context.Background()

	// If the table doesn't exist at all, migration 025 (now fixed) will have
	// created it with the correct schema. Nothing to do here.
	var exists int
	row := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='refresh_tokens'")
	if err := row.Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}

	// Check whether the old `revoked` column is present (i.e. the schema hasn't
	// been fixed yet). If it's already correct, this migration is a no-op.
	cols, err := tx.QueryContext(ctx, "PRAGMA table_info(refresh_tokens)")
	if err != nil {
		return err
	}
	defer func() { _ = cols.Close() }()

	hasRevoked := false
	hasIsRevoked := false
	hasRevokedAt := false
	for cols.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dfltValue *string
		if scanErr := cols.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); scanErr != nil {
			return scanErr
		}
		switch name {
		case "revoked":
			hasRevoked = true
		case "is_revoked":
			hasIsRevoked = true
		case "revoked_at":
			hasRevokedAt = true
		}
		if colsErr := cols.Err(); colsErr != nil {
			return err
		}
	}
	_ = cols.Close()

	// Already migrated — nothing to do.
	if !hasRevoked && hasIsRevoked && hasRevokedAt {
		return nil
	}

	// Build a fresh table with the correct schema and copy data over.
	_, err = tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS refresh_tokens_new (
			id              TEXT PRIMARY KEY,
			token_hash      TEXT NOT NULL UNIQUE,
			user_id     TEXT NOT NULL,
			session_id      TEXT NOT NULL,
			expires_at      INTEGER NOT NULL,
			created_at      INTEGER NOT NULL,
			replaced_by_id  TEXT,
			is_revoked      INTEGER NOT NULL DEFAULT 0,
			revoked_at      INTEGER,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE,
			FOREIGN KEY(session_id) REFERENCES auth_sessions(id) ON DELETE CASCADE,
			FOREIGN KEY(replaced_by_id) REFERENCES refresh_tokens_new(id)
		)
	`)
	if err != nil {
		return err
	}

	// Copy rows, mapping the old `revoked` column to `is_revoked` if present.
	if hasRevoked {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO refresh_tokens_new (id, token_hash, user_id, session_id, expires_at, created_at, replaced_by_id, is_revoked, revoked_at)
			SELECT id, token_hash, user_id, session_id, expires_at, created_at, replaced_by_id, revoked, NULL
			FROM refresh_tokens
		`)
	} else {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO refresh_tokens_new (id, token_hash, user_id, session_id, expires_at, created_at, replaced_by_id, is_revoked, revoked_at)
			SELECT id, token_hash, user_id, session_id, expires_at, created_at, replaced_by_id, 0, NULL
			FROM refresh_tokens
		`)
	}
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `DROP TABLE refresh_tokens`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `ALTER TABLE refresh_tokens_new RENAME TO refresh_tokens`)
	if err != nil {
		return err
	}

	// Recreate indexes (dropped with the old table).
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_refresh_tokens_token_hash ON refresh_tokens(token_hash)`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_id ON refresh_tokens(user_id)`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_refresh_tokens_session_id ON refresh_tokens(session_id)`)
	if err != nil {
		return err
	}

	return nil
}

// groupAuth is the sessions, refresh tokens and revocation schema.
// migrateAuthSessionLastActivity records the last authenticated activity so the
// server can enforce an idle timeout.
func migrateAuthSessionLastActivity(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "auth_sessions", "last_activity_at",
		`ALTER TABLE auth_sessions ADD COLUMN last_activity_at INTEGER`); err != nil {
		return err
	}

	_, err := tx.Exec(`UPDATE auth_sessions SET last_activity_at = ? WHERE last_activity_at IS NULL`, time.Now().UnixMilli())
	return err
}

// migrateAuthSessionStepUp adds the action-scoped step-up proof columns.
func migrateAuthSessionStepUp(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "auth_sessions", "step_up_at",
		`ALTER TABLE auth_sessions ADD COLUMN step_up_at INTEGER`); err != nil {
		return err
	}

	return addColumnIfMissing(tx, "auth_sessions", "step_up_actions",
		`ALTER TABLE auth_sessions ADD COLUMN step_up_actions TEXT`)
}

// migrateAuthSessionDeviceFingerprint records the device fingerprint on the
// session, so forgetting a browser can revoke exactly its sessions and the
// security tab can mark the current browser without re-deriving the fingerprint.
func migrateAuthSessionDeviceFingerprint(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "auth_sessions", "device_fingerprint",
		`ALTER TABLE auth_sessions ADD COLUMN device_fingerprint TEXT`)
}

// migrateAuthSessionImpersonation records break-glass sessions: the acting
// administrator and the reason they gave. Both stay on the session row so the
// banner and the audit trail agree about who is really at the keyboard.
func migrateAuthSessionImpersonation(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "auth_sessions", "impersonated_by",
		`ALTER TABLE auth_sessions ADD COLUMN impersonated_by TEXT`); err != nil {
		return err
	}

	return addColumnIfMissing(tx, "auth_sessions", "impersonation_reason",
		`ALTER TABLE auth_sessions ADD COLUMN impersonation_reason TEXT`)
}

// migrateAuthSessionImpersonationActor records the administrator's own session so
// ending break-glass can restore it rather than sign the administrator out.
func migrateAuthSessionImpersonationActor(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "auth_sessions", "impersonation_actor_session_id",
		`ALTER TABLE auth_sessions ADD COLUMN impersonation_actor_session_id TEXT`)
}

var groupAuth = Group{
	Name: "auth",
	Steps: []Step{
		{ID: "create_auth_sessions_table", Seq: 5, Apply: migrateCreateAuthSessions},
		{ID: "create_session_revocation_list", Seq: 15, Apply: migrateCreateSessionRevocationList},
		{ID: "create_refresh_tokens_table", Seq: 25, Apply: migrateCreateRefreshTokens},
		{ID: "add_auth_sessions_signing_key", Seq: 54, Apply: migrateAddSessionSigningKey},
		{ID: "fix_refresh_tokens_schema", Seq: 56, Apply: migrateFixRefreshTokensSchema},
		{ID: "auth_sessions_last_activity", Apply: migrateAuthSessionLastActivity},
		{ID: "auth_sessions_step_up", Apply: migrateAuthSessionStepUp},
		{ID: "auth_sessions_device_fingerprint", Apply: migrateAuthSessionDeviceFingerprint},
		{ID: "auth_sessions_impersonation", Apply: migrateAuthSessionImpersonation},
		{ID: "auth_sessions_impersonation_actor", Apply: migrateAuthSessionImpersonationActor},
	},
}
