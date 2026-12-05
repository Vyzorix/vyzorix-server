package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/webauthn"
)

// WebAuthnRepository persists passkey credentials and the short-lived ceremony
// sessions that bind a begin call to its finish call.
type WebAuthnRepository struct {
	db *sql.DB
}

// NewWebAuthnRepository creates a WebAuthnRepository.
func NewWebAuthnRepository(db *sql.DB) *WebAuthnRepository {
	return &WebAuthnRepository{db: db}
}

// ListCredentials returns a user's passkeys, newest first.
func (r *WebAuthnRepository) ListCredentials(ctx context.Context, userID string) ([]webauthn.Credential, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, credential_json, label, rpid, created_at, last_used_at
		FROM webauthn_credentials WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]webauthn.Credential, 0, 4)
	for rows.Next() {
		c, err := scanWebAuthnCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCredential returns one passkey by its credential id.
func (r *WebAuthnRepository) GetCredential(ctx context.Context, id string) (*webauthn.Credential, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, credential_json, label, rpid, created_at, last_used_at
		FROM webauthn_credentials WHERE id = ?`, id)
	c, err := scanWebAuthnCredential(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, webauthn.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// SaveCredential inserts a new passkey or updates an existing record's JSON and
// last-used timestamp (the label and rpid are preserved on update).
func (r *WebAuthnRepository) SaveCredential(ctx context.Context, c *webauthn.Credential) error {
	var lastUsed any
	if c.LastUsedAt != nil {
		lastUsed = c.LastUsedAt.UnixMilli()
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO webauthn_credentials (id, user_id, credential_json, label, rpid, created_at, last_used_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			credential_json = excluded.credential_json,
			last_used_at = excluded.last_used_at`,
		c.ID, c.UserID, c.CredentialJSON, c.Label, c.RPID, c.CreatedAt.UnixMilli(), lastUsed)
	return err
}

// DeleteCredential removes a user's passkey.
func (r *WebAuthnRepository) DeleteCredential(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM webauthn_credentials WHERE user_id = ? AND id = ?`, userID, id)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return webauthn.ErrNotFound
	}
	return nil
}

// SaveSession stores (or replaces) a ceremony session.
func (r *WebAuthnRepository) SaveSession(ctx context.Context, s *webauthn.Session) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO webauthn_sessions (id, user_id, kind, action, resource, session_data, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			session_data = excluded.session_data,
			expires_at = excluded.expires_at`,
		s.ID, s.UserID, s.Kind, s.Action, s.Resource, s.Data, s.ExpiresAt.UnixMilli(), s.CreatedAt.UnixMilli())
	return err
}

// GetSession returns one ceremony session.
func (r *WebAuthnRepository) GetSession(ctx context.Context, id string) (*webauthn.Session, error) {
	var (
		s       webauthn.Session
		action  sql.NullString
		res     sql.NullString
		expires int64
		created int64
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, kind, action, resource, session_data, expires_at, created_at
		FROM webauthn_sessions WHERE id = ?`, id).
		Scan(&s.ID, &s.UserID, &s.Kind, &action, &res, &s.Data, &expires, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, webauthn.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.Action = action.String
	s.Resource = res.String
	s.ExpiresAt = time.UnixMilli(expires)
	s.CreatedAt = time.UnixMilli(created)
	return &s, nil
}

// DeleteSession removes a finished ceremony.
func (r *WebAuthnRepository) DeleteSession(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM webauthn_sessions WHERE id = ?`, id)
	return err
}

// DeleteExpiredSessions reclaims ceremonies that were never finished.
func (r *WebAuthnRepository) DeleteExpiredSessions(ctx context.Context, before time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM webauthn_sessions WHERE expires_at <= ?`, before.UnixMilli())
	return err
}

func scanWebAuthnCredential(scanner interface{ Scan(dest ...any) error }) (webauthn.Credential, error) {
	var (
		c          webauthn.Credential
		created    int64
		lastUsedAt sql.NullInt64
	)
	err := scanner.Scan(&c.ID, &c.UserID, &c.CredentialJSON, &c.Label, &c.RPID, &created, &lastUsedAt)
	if err != nil {
		return webauthn.Credential{}, err
	}
	c.CreatedAt = time.UnixMilli(created)
	if lastUsedAt.Valid {
		t := time.UnixMilli(lastUsedAt.Int64)
		c.LastUsedAt = &t
	}
	return c, nil
}

var _ webauthn.Repository = (*WebAuthnRepository)(nil)
