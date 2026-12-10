// Code in this file owns per-organisation OpenID Connect configuration, the
// short-lived login state and external identity mappings.

package migrations

import (
	"context"
	"database/sql"
)

func migrateOrganizationOIDCConfigs(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
CREATE TABLE IF NOT EXISTS organization_oidc_configs (
organization_id       TEXT PRIMARY KEY,
issuer                TEXT NOT NULL,
client_id             TEXT NOT NULL,
client_secret         TEXT NOT NULL DEFAULT '',
scopes                TEXT NOT NULL DEFAULT '[]',
default_role          TEXT NOT NULL DEFAULT 'viewer',
allowed_email_domains TEXT NOT NULL DEFAULT '[]',
auto_provision        INTEGER NOT NULL DEFAULT 1,
enabled               INTEGER NOT NULL DEFAULT 0,
button_label          TEXT NOT NULL DEFAULT 'Continue with SSO',
updated_by            TEXT NOT NULL DEFAULT '',
updated_at            INTEGER NOT NULL
)`)

	return err
}

func migrateOIDCLoginStates(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
CREATE TABLE IF NOT EXISTS oidc_login_states (
state           TEXT PRIMARY KEY,
organization_id TEXT NOT NULL,
nonce           TEXT NOT NULL,
code_verifier   TEXT NOT NULL,
redirect_url    TEXT NOT NULL DEFAULT '',
expires_at      INTEGER NOT NULL,
created_at      INTEGER NOT NULL
)`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(context.Background(),
		`CREATE INDEX IF NOT EXISTS idx_oidc_login_states_expiry ON oidc_login_states(expires_at)`)

	return err
}

func migrateUserOIDCIdentities(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
CREATE TABLE IF NOT EXISTS user_oidc_identities (
issuer     TEXT NOT NULL,
subject    TEXT NOT NULL,
user_id    TEXT NOT NULL,
email      TEXT NOT NULL DEFAULT '',
created_at INTEGER NOT NULL,

PRIMARY KEY (issuer, subject),

CONSTRAINT fk_user_oidc_identities_user
FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
)`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(context.Background(),
		`CREATE INDEX IF NOT EXISTS idx_user_oidc_identities_user ON user_oidc_identities(user_id)`)

	return err
}

// groupOIDC is the per-organisation OpenID Connect schema.
var groupOIDC = Group{
	Name: "oidc",
	Steps: []Step{
		{ID: "create_organization_oidc_configs", Apply: migrateOrganizationOIDCConfigs},
		{ID: "create_oidc_login_states", Apply: migrateOIDCLoginStates},
		{ID: "create_user_oidc_identities", Apply: migrateUserOIDCIdentities},
	},
}
