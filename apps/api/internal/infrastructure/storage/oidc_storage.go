package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/oidc"
)

// OIDCRepository persists per-organisation OIDC configuration, login state and
// external identity mappings. The client secret is encrypted at rest with the
// same session-derived key as the other reversible secrets.
type OIDCRepository struct {
	db     *sql.DB
	cipher *secretCipher
}

// NewOIDCRepository creates the repository. An empty secret leaves secrets
// unencrypted, which keeps direct construction in tests working; production
// wiring passes the session secret.
func NewOIDCRepository(db *sql.DB, secret string) *OIDCRepository {
	repo := &OIDCRepository{db: db}
	if secret != "" {
		repo.cipher = newSecretCipher(secret)
	}

	return repo
}

func (r *OIDCRepository) encrypt(plaintext string) string {
	if r.cipher == nil || plaintext == "" {
		return plaintext
	}
	encrypted, err := r.cipher.encrypt(plaintext)
	if err != nil {
		return plaintext
	}

	return encrypted
}

func (r *OIDCRepository) decrypt(stored string) string {
	if r.cipher == nil || stored == "" {
		return stored
	}

	return r.cipher.decrypt(stored)
}

// GetConfig returns the organisation's configuration, or oidc.ErrNotFound.
func (r *OIDCRepository) GetConfig(ctx context.Context, organizationID string) (*oidc.Config, error) {
	var (
		config        oidc.Config
		scopesJSON    string
		domainsJSON   string
		secret        string
		autoProvision int
		enabled       int
	)

	err := r.db.QueryRowContext(ctx, `
SELECT organization_id, issuer, client_id, client_secret, scopes, default_role,
       allowed_email_domains, auto_provision, enabled, button_label, updated_by, updated_at
FROM organization_oidc_configs WHERE organization_id = ?`, organizationID).
		Scan(&config.OrganizationID, &config.Issuer, &config.ClientID, &secret, &scopesJSON,
			&config.DefaultRole, &domainsJSON, &autoProvision, &enabled, &config.ButtonLabel,
			&config.UpdatedBy, &config.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, oidc.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	config.ClientSecret = r.decrypt(secret)
	config.AutoProvision = autoProvision == 1
	config.Enabled = enabled == 1
	_ = json.Unmarshal([]byte(scopesJSON), &config.Scopes)
	_ = json.Unmarshal([]byte(domainsJSON), &config.AllowedEmailDomains)

	return &config, nil
}

// SaveConfig inserts or replaces the organisation's configuration.
func (r *OIDCRepository) SaveConfig(ctx context.Context, config *oidc.Config) error {
	scopes, err := json.Marshal(config.Scopes)
	if err != nil {
		return err
	}
	domains, err := json.Marshal(config.AllowedEmailDomains)
	if err != nil {
		return err
	}

	_, err = r.db.ExecContext(ctx, `
INSERT INTO organization_oidc_configs
(organization_id, issuer, client_id, client_secret, scopes, default_role,
 allowed_email_domains, auto_provision, enabled, button_label, updated_by, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(organization_id) DO UPDATE SET
issuer = excluded.issuer,
client_id = excluded.client_id,
client_secret = excluded.client_secret,
scopes = excluded.scopes,
default_role = excluded.default_role,
allowed_email_domains = excluded.allowed_email_domains,
auto_provision = excluded.auto_provision,
enabled = excluded.enabled,
button_label = excluded.button_label,
updated_by = excluded.updated_by,
updated_at = excluded.updated_at`,
		config.OrganizationID, config.Issuer, config.ClientID, r.encrypt(config.ClientSecret),
		string(scopes), config.DefaultRole, string(domains), boolInt(config.AutoProvision),
		boolInt(config.Enabled), config.ButtonLabel, config.UpdatedBy, config.UpdatedAt)

	return err
}

// DeleteConfig removes the organisation's configuration.
func (r *OIDCRepository) DeleteConfig(ctx context.Context, organizationID string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM organization_oidc_configs WHERE organization_id = ?`, organizationID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return oidc.ErrNotFound
	}

	return nil
}

// CreateLoginState stores the one-time authorization state and prunes expired
// rows opportunistically.
func (r *OIDCRepository) CreateLoginState(ctx context.Context, state *oidc.LoginState) error {
	_, _ = r.db.ExecContext(ctx, `DELETE FROM oidc_login_states WHERE expires_at < ?`, time.Now().UTC().UnixMilli())

	_, err := r.db.ExecContext(ctx, `
INSERT INTO oidc_login_states (state, organization_id, nonce, code_verifier, redirect_url, expires_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		state.State, state.OrganizationID, state.Nonce, state.CodeVerifier, state.RedirectURL, state.ExpiresAt, state.CreatedAt)

	return err
}

// ConsumeLoginState returns and deletes the state in one transaction. A missing,
// expired or already-used state is oidc.ErrNotFound.
func (r *OIDCRepository) ConsumeLoginState(ctx context.Context, state string) (*oidc.LoginState, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var stored oidc.LoginState
	err = tx.QueryRowContext(ctx, `
SELECT state, organization_id, nonce, code_verifier, redirect_url, expires_at, created_at
FROM oidc_login_states WHERE state = ?`, state).
		Scan(&stored.State, &stored.OrganizationID, &stored.Nonce, &stored.CodeVerifier,
			&stored.RedirectURL, &stored.ExpiresAt, &stored.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, oidc.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM oidc_login_states WHERE state = ?`, state); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if time.Now().UTC().UnixMilli() > stored.ExpiresAt {
		return nil, oidc.ErrNotFound
	}

	return &stored, nil
}

// FindIdentity returns the account linked to an external identity.
func (r *OIDCRepository) FindIdentity(ctx context.Context, issuer, subject string) (string, error) {
	var userID string
	err := r.db.QueryRowContext(ctx,
		`SELECT user_id FROM user_oidc_identities WHERE issuer = ? AND subject = ?`, issuer, subject).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", oidc.ErrNotFound
	}

	return userID, err
}

// SaveIdentity links an external identity to an account. Re-linking the same
// identity updates the email and user.
func (r *OIDCRepository) SaveIdentity(ctx context.Context, issuer, subject, userID, email string) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO user_oidc_identities (issuer, subject, user_id, email, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(issuer, subject) DO UPDATE SET
user_id = excluded.user_id,
email = excluded.email`,
		issuer, subject, userID, email, time.Now().UTC().UnixMilli())

	return err
}
