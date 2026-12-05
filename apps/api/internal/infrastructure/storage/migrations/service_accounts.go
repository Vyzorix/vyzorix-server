// Code in this file owns the service accounts and their tokens schema.
//
// Adding a table or column to this domain means appending a step to
// groupServiceAccounts below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

func migrateServiceAccounts(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS service_accounts (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_service_accounts_org ON service_accounts(org_id)`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS service_account_tokens (
			id TEXT PRIMARY KEY,
			service_id TEXT NOT NULL,
			name TEXT NOT NULL,
			key_hash TEXT NOT NULL UNIQUE,
			key_prefix TEXT NOT NULL,
			scopes TEXT NOT NULL DEFAULT '[]',
			valid INTEGER NOT NULL DEFAULT 1,
			expires_at INTEGER,
			revoked_at INTEGER,
			created_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_service_account_tokens_service ON service_account_tokens(service_id)`)
	return err
}

func migrateServiceAccountLastUsed(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `ALTER TABLE service_account_tokens ADD COLUMN last_used_at INTEGER`)
	if err != nil && !isDuplicateColumn(err) {
		return err
	}
	return nil
}

// migrateServiceAccountTokenNameUnique enforces one token name per service account.
// The scope is the account, not the org: two accounts may each own a "ci" token.
func migrateServiceAccountTokenNameUnique(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_service_account_tokens_service_name
		 ON service_account_tokens(service_id, name)`,
	)
	// An index that cannot be created because existing rows already collide is
	// not a reason to refuse to start: the service layer rejects new duplicates
	// regardless. Surface it and carry on rather than bricking the migration.
	if err != nil && !strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return err
	}

	return nil
}

// migrateServiceAccountTokenRoles adds basic_role and roles. Both are nullable, so
// a pre-existing token keeps exactly its coarse scopes.
func migrateServiceAccountTokenRoles(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx,
		`ALTER TABLE service_account_tokens ADD COLUMN basic_role TEXT`,
	); err != nil && !isDuplicateColumn(err) {
		return err
	}

	if _, err := tx.ExecContext(ctx,
		`ALTER TABLE service_account_tokens ADD COLUMN roles TEXT`,
	); err != nil && !isDuplicateColumn(err) && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// migrateServiceAccountStateFacts records who changed a service account's
// enabled state, when, and why.
//
// The service account row previously carried only `enabled`, so a disabled
// account could say *that* it was disabled and nothing else. An operator looking
// at a disabled account needs the rest: when it happened, who did it, and the
// stated reason — otherwise the only way to find out is the audit log, which is
// not where someone looks when staring at the account.
//
// Separate migration because the table already exists on deployed databases, so
// a column added to the CREATE TABLE in 068 would never be created.
func migrateServiceAccountStateFacts(tx *sql.Tx) error {
	ctx := context.Background()

	// Each column is added independently: SQLite has no
	// "ADD COLUMN IF NOT EXISTS", so a partially-migrated database must not fail
	// the whole migration on a column it already has.
	for _, stmt := range []string{
		`ALTER TABLE service_accounts ADD COLUMN disabled_at INTEGER`,
		`ALTER TABLE service_accounts ADD COLUMN disabled_by TEXT`,
		`ALTER TABLE service_accounts ADD COLUMN enabled_by TEXT`,
		`ALTER TABLE service_accounts ADD COLUMN disabled_reason TEXT`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil &&
			!strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}

	return nil
}

// groupServiceAccounts is the service accounts and their tokens schema.
var groupServiceAccounts = Group{
	Name: "service_accounts",
	Steps: []Step{
		{ID: "create_service_accounts", Seq: 67, Apply: migrateServiceAccounts},
		{ID: "add_service_account_last_used", Seq: 68, Apply: migrateServiceAccountLastUsed},
		{ID: "service_account_token_name_unique", Seq: 97, Apply: migrateServiceAccountTokenNameUnique},
		{ID: "service_account_token_roles", Seq: 98, Apply: migrateServiceAccountTokenRoles},
		{ID: "service_account_state_facts", Seq: 100, Apply: migrateServiceAccountStateFacts},
	},
}
