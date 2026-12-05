// Code in this file owns the API clients, keys and signing secrets schema.
//
// Adding a table or column to this domain means appending a step to
// groupAPIKeys below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

func addMissingColumns(tx *sql.Tx, table string, missing []string, types map[string]string) error {
	for _, col := range missing {
		decl := types[col]
		if decl == "" {
			decl = "TEXT"
		}
		if _, err := tx.ExecContext(context.Background(),
			"ALTER TABLE "+table+" ADD COLUMN "+col+" "+decl); err != nil {
			// Column may already exist concurrently; ignore that specific error.
			if !isColumnExistsError(err) {
				return err
			}
		}
	}
	return nil
}

func rebuildAPIKeysTable(tx *sql.Tx) error {
	// Expected rich schema columns for api_keys.
	wantAPIKeys := []string{
		"id", "user_id", "name", "key_prefix", "key_hash", "scope",
		"expires_at", "is_active", "request_count", "last_request_at",
		"created_at", "updated_at", "revoked_at", "organization_id",
	}
	has, missing, err := tableHasColumns(tx, "api_keys", wantAPIKeys)
	if err != nil {
		return err
	}
	if has {
		return nil // already the rich schema (or a superset).
	}

	// If the table exists but is missing expected columns, rebuild it.
	exists, err := tableExists(tx, "api_keys")
	if err != nil {
		return err
	}
	if exists {
		// Only rebuild when there is no data to preserve; the feature is new.
		count, errCount := rowCount(tx, "api_keys")
		if errCount != nil {
			return errCount
		}
		if count > 0 {
			// Data present: add only the missing columns defensively rather than drop.
			return addMissingColumns(tx, "api_keys", missing, map[string]string{
				"user_id":         "TEXT",
				"key_prefix":      "TEXT",
				"scope":           "TEXT DEFAULT 'read'",
				"is_active":       "INTEGER NOT NULL DEFAULT 1",
				"request_count":   "INTEGER NOT NULL DEFAULT 0",
				"last_request_at": "INTEGER",
				"revoked_at":      "INTEGER",
			})
		}
		if _, err = tx.ExecContext(context.Background(), `DROP TABLE IF EXISTS api_keys`); err != nil {
			return err
		}
	}

	_, err = tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS api_keys (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			name TEXT NOT NULL,
			key_prefix TEXT NOT NULL,
			key_hash TEXT NOT NULL,
			signing_secret TEXT NOT NULL DEFAULT '',
			scope TEXT NOT NULL DEFAULT 'read',
			expires_at INTEGER,
			is_active INTEGER NOT NULL DEFAULT 1,
			request_count INTEGER NOT NULL DEFAULT 0,
			last_request_at INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			revoked_at INTEGER,
			organization_id TEXT,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)
	`)
	if err != nil {
		return err
	}

	for _, idx := range []string{
		`CREATE INDEX IF NOT EXISTS idx_api_keys_user_id ON api_keys(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_key_hash ON api_keys(key_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_created_at ON api_keys(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_is_active ON api_keys(is_active)`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_org ON api_keys(organization_id)`,
	} {
		if _, err := tx.ExecContext(context.Background(), idx); err != nil {
			return err
		}
	}
	return nil
}

func rebuildAPIClientsTable(tx *sql.Tx) error {
	wantAPIClients := []string{
		"id", "user_id", "name", "platform", "client_secret_hash", "hmac_key",
		"allowed_origins", "allowed_paths", "rate_limit", "is_active",
		"request_count", "last_request_at", "created_at", "updated_at",
	}
	has, missing, err := tableHasColumns(tx, "api_clients", wantAPIClients)
	if err != nil {
		return err
	}
	if has {
		return nil
	}

	exists, err := tableExists(tx, "api_clients")
	if err != nil {
		return err
	}
	if exists {
		count, errCount := rowCount(tx, "api_clients")
		if errCount != nil {
			return errCount
		}
		if count > 0 {
			return addMissingColumns(tx, "api_clients", missing, map[string]string{
				"user_id":            "TEXT",
				"platform":           "TEXT",
				"client_secret_hash": "TEXT",
				"hmac_key":           "TEXT",
				"allowed_origins":    "TEXT",
				"allowed_paths":      "TEXT",
				"rate_limit":         "INTEGER NOT NULL DEFAULT 0",
				"is_active":          "INTEGER NOT NULL DEFAULT 1",
				"request_count":      "INTEGER NOT NULL DEFAULT 0",
				"last_request_at":    "INTEGER",
			})
		}
		if _, err = tx.ExecContext(context.Background(), `DROP TABLE IF EXISTS api_clients`); err != nil {
			return err
		}
	}

	_, err = tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS api_clients (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			name TEXT NOT NULL,
			platform TEXT NOT NULL DEFAULT 'web',
			client_secret_hash TEXT NOT NULL,
			hmac_key TEXT,
			allowed_origins TEXT,
			allowed_paths TEXT,
			rate_limit INTEGER NOT NULL DEFAULT 0,
			is_active INTEGER NOT NULL DEFAULT 1,
			request_count INTEGER NOT NULL DEFAULT 0,
			last_request_at INTEGER,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
		)
	`)
	if err != nil {
		return err
	}

	for _, idx := range []string{
		`CREATE INDEX IF NOT EXISTS idx_api_clients_user_id ON api_clients(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_api_clients_is_active ON api_clients(is_active)`,
	} {
		if _, err := tx.ExecContext(context.Background(), idx); err != nil {
			return err
		}
	}
	return nil
}

func migrateCreateAPIClients(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS api_clients (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			api_key_hash TEXT NOT NULL,
			hmac_key_hash TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)

	return err
}

func migrateCreateSigningKeys(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS signing_keys (
			id TEXT PRIMARY KEY,
			client_id TEXT NOT NULL,
			key_hash TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			expires_at INTEGER,
			FOREIGN KEY(client_id) REFERENCES api_clients(id) ON DELETE CASCADE
		)
	`)

	return err
}

// migrateRebuildAPIKeyTables rebuilds the api_keys and api_clients tables to the.
// schema the current repository code actually expects.
//
// Background: an earlier multi-tenant API key implementation (commit b3fbf3f,
// file 038_api_keys.go, since deleted) created api_keys with columns.
// rate_limit_per_minute / last_used_at, and api_clients was created by migration.
// 013 with a minimal schema (id, name, api_key_hash, hmac_key_hash, ...). The.
// current code (039_api_key_storage.go APIKeyRepositoryImpl and.
// client_storage.go ClientRepository) queries a richer schema.
// (user_id, key_prefix, scope, is_active, request_count, last_request_at,
// revoked_at for api_keys; user_id, platform, client_secret_hash, hmac_key,
// allowed_origins, allowed_paths, rate_limit, is_active, request_count,
// last_request_at for api_clients). SetupAPIKeysTable is never wired into the.
// migration list, and CREATE TABLE IF NOT EXISTS cannot add columns to an.
// existing table, so the rich schema was never applied. The result: every.
// /v1/auth/api-keys, /v1/admin/api-keys, /v1/auth/client-credentials, and.
// /v1/admin/clients endpoint failed at runtime with "no such column".
//
// Both tables are empty in production (the feature is new), so we drop and.
// recreate them with the intended schema. Idempotent: if a table already has.
// the expected columns, it is left untouched.
func migrateRebuildAPIKeyTables(tx *sql.Tx) error {
	if err := rebuildAPIKeysTable(tx); err != nil {
		return err
	}
	if err := rebuildAPIClientsTable(tx); err != nil {
		return err
	}
	return nil
}

// migrateAddAPIKeySigningSecret adds a signing_secret column to api_keys.
// API keys need their own signing secret so API-key-authenticated requests.
// can be HMAC-signed (Domain A: client↔server request signing) without a.
// session. The secret is a deterministic SHA-512 derivation of the full API.
// key value, generated at creation time and stored alongside the key hash.
// Existing keys get an empty signing_secret (signing is opt-in per key until.
// rotated). Idempotent.
func migrateAddAPIKeySigningSecret(tx *sql.Tx) error {
	_, err := tx.Exec(`
		ALTER TABLE api_keys ADD COLUMN signing_secret TEXT NOT NULL DEFAULT ''
	`)
	// The column may already exist on an idempotent re-run. isDuplicateColumnErr
	// matches on a substring, because the error text is driver-dependent: the
	// libSQL/Turso driver prefixes it with "SQLite error: ", so an exact compare
	// against the bare SQLite message misses and fails the migration.
	if err != nil && !isDuplicateColumnErr(err) {
		return err
	}
	return nil
}

// groupAPIKeys is the API clients, keys and signing secrets schema.
func migrateAPIKeysStepUpExempt(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "api_keys", "step_up_exempt",
		`ALTER TABLE api_keys ADD COLUMN step_up_exempt INTEGER NOT NULL DEFAULT 0`)
}

var groupAPIKeys = Group{
	Name: "api_keys",
	Steps: []Step{
		{ID: "create_api_clients_table", Seq: 13, Apply: migrateCreateAPIClients},
		{ID: "create_signing_keys_table", Seq: 14, Apply: migrateCreateSigningKeys},
		{ID: "rebuild_api_key_tables", Seq: 52, Apply: migrateRebuildAPIKeyTables},
		{ID: "add_api_keys_signing_secret", Seq: 55, Apply: migrateAddAPIKeySigningSecret},
		{ID: "api_keys_step_up_exempt", Apply: migrateAPIKeysStepUpExempt},
	},
}
