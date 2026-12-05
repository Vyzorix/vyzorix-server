package migrations

import (
	"context"
	"database/sql"
)

func migrateUsersMFALastVerified(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "users", "mfa_last_verified_at",
		`ALTER TABLE users ADD COLUMN mfa_last_verified_at INTEGER`)
}

func migrateCreateMFAEnrollments(tx *sql.Tx) error {
	ctx := context.Background()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS mfa_enrollments (
			id                TEXT PRIMARY KEY,
			user_id           TEXT NOT NULL UNIQUE,
			secret_ciphertext TEXT NOT NULL,
			secret_mac        TEXT NOT NULL,
			expires_at        INTEGER NOT NULL,
			attempts          INTEGER NOT NULL DEFAULT 0,
			created_at        INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_mfa_enrollments_expiry ON mfa_enrollments(expires_at)`)
	return err
}

func migrateCreateMFAChallenges(tx *sql.Tx) error {
	ctx := context.Background()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS mfa_challenges (
			id          TEXT PRIMARY KEY,
			user_id     TEXT NOT NULL,
			token_hash  TEXT NOT NULL UNIQUE,
			expires_at  INTEGER NOT NULL,
			consumed_at INTEGER,
			attempts    INTEGER NOT NULL DEFAULT 0,
			created_at  INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)`); err != nil {
		return err
	}

	for _, q := range []string{
		`CREATE INDEX IF NOT EXISTS idx_mfa_challenges_user ON mfa_challenges(user_id, expires_at)`,
		`CREATE INDEX IF NOT EXISTS idx_mfa_challenges_expiry ON mfa_challenges(expires_at)`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}

	return nil
}

func migrateUsersMFAMethod(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "users", "mfa_method",
		`ALTER TABLE users ADD COLUMN mfa_method TEXT NOT NULL DEFAULT 'totp'`)
}

func migrateCreateStepUpChallenges(tx *sql.Tx) error {
	if _, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS step_up_challenges (
id          TEXT PRIMARY KEY,
user_id     TEXT NOT NULL,
session_id  TEXT NOT NULL,
action      TEXT NOT NULL,
resource    TEXT,
method      TEXT NOT NULL,
code_hash   TEXT,
expires_at  INTEGER NOT NULL,
consumed_at INTEGER,
attempts    INTEGER NOT NULL DEFAULT 0,
created_at  INTEGER NOT NULL,
FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
)`); err != nil {
		return err
	}

	for _, q := range []string{
		`CREATE INDEX IF NOT EXISTS idx_step_up_challenges_user ON step_up_challenges(user_id, expires_at)`,
		`CREATE INDEX IF NOT EXISTS idx_step_up_challenges_session ON step_up_challenges(session_id)`,
		`CREATE INDEX IF NOT EXISTS idx_step_up_challenges_expiry ON step_up_challenges(expires_at)`,
	} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

// migrateMFAChallengesDeviceFingerprint records the browser fingerprint on the
// login challenge so the session created after the second factor carries it.
func migrateMFAChallengesDeviceFingerprint(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "mfa_challenges", "device_fingerprint",
		`ALTER TABLE mfa_challenges ADD COLUMN device_fingerprint TEXT`)
}

func migrateWebAuthnCredentials(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS webauthn_credentials (
			id              TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			credential_json TEXT NOT NULL,
			label           TEXT NOT NULL DEFAULT '',
			rpid            TEXT NOT NULL DEFAULT '',
			created_at      INTEGER NOT NULL,
			last_used_at    INTEGER
		)`); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_webauthn_credentials_user
		 ON webauthn_credentials(user_id, created_at DESC)`)
	return err
}

func migrateWebAuthnSessions(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS webauthn_sessions (
			id           TEXT PRIMARY KEY,
			user_id      TEXT NOT NULL,
			kind         TEXT NOT NULL,
			action       TEXT,
			resource     TEXT,
			session_data TEXT NOT NULL,
			expires_at   INTEGER NOT NULL,
			created_at   INTEGER NOT NULL
		)`); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_webauthn_sessions_expiry ON webauthn_sessions(expires_at)`)
	return err
}

var groupMFA = Group{
	Name: "mfa",
	Steps: []Step{
		{ID: "users_mfa_last_verified", Apply: migrateUsersMFALastVerified},
		{ID: "users_mfa_method", Apply: migrateUsersMFAMethod},
		{ID: "create_mfa_enrollments", Apply: migrateCreateMFAEnrollments},
		{ID: "create_mfa_challenges", Apply: migrateCreateMFAChallenges},
		{ID: "mfa_challenges_device_fingerprint", Apply: migrateMFAChallengesDeviceFingerprint},
		{ID: "create_step_up_challenges", Apply: migrateCreateStepUpChallenges},
		{ID: "create_webauthn_credentials", Apply: migrateWebAuthnCredentials},
		{ID: "create_webauthn_sessions", Apply: migrateWebAuthnSessions},
	},
}
