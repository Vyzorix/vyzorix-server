// Code in this file owns the idempotency records schema.
//
// Adding a table or column to this domain means appending a step to
// groupIdempotency below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

// This table stores idempotency keys and their associated responses for request deduplication.
func migrateIdempotencyRecords(tx *sql.Tx) error {
	ctx := context.Background()

	// Create idempotency_records table.
	query := `
	CREATE TABLE IF NOT EXISTS idempotency_records (
		id TEXT PRIMARY KEY,
		method TEXT NOT NULL,
		path TEXT NOT NULL,
		hash TEXT NOT NULL,
		status_code INTEGER NOT NULL,
		response_body BLOB NOT NULL,
		created_at DATETIME NOT NULL,
		expires_at DATETIME NOT NULL,
		content_type TEXT NOT NULL,
		client_ip TEXT,
		user_agent TEXT
	)`

	_, err := tx.ExecContext(ctx, query)
	if err != nil {
		return err
	}

	// Create index on expires_at for cleanup queries.
	indexQuery := `
	CREATE INDEX IF NOT EXISTS idx_idempotency_expires_at ON idempotency_records(expires_at)`
	_, err = tx.ExecContext(ctx, indexQuery)
	if err != nil {
		return err
	}

	// Create composite index on method+path for lookup optimization.
	compositeQuery := `
	CREATE INDEX IF NOT EXISTS idx_idempotency_method_path ON idempotency_records(method, path)`
	_, err = tx.ExecContext(ctx, compositeQuery)
	if err != nil {
		return err
	}

	return nil
}

// migrateIdempotencyOrgAttribution adds the organisation an idempotency record belongs to.
//
// The domain record already carried OrganizationID and the middleware set it, but the table
// had no column for it, so the value was silently dropped on write. The stored key is a hash
// of the tenant, so the row still replayed correctly — but nobody could answer "which
// organisation used this key", which is the first question when investigating a duplicate or
// a collision. Nullable, because a record written before this column (or by an unauthenticated
// request) has no org.
func migrateIdempotencyOrgAttribution(tx *sql.Tx) error {
	ctx := context.Background()

	for _, stmt := range []string{
		`ALTER TABLE idempotency_records ADD COLUMN organization_id TEXT`,
		`CREATE INDEX IF NOT EXISTS idx_idempotency_records_org
             ON idempotency_records(organization_id, created_at DESC)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil &&
			!strings.Contains(err.Error(), "duplicate column") &&
			!strings.Contains(err.Error(), "already exists") {
			return err
		}
	}

	return nil
}

// groupIdempotency is the idempotency records schema.
var groupIdempotency = Group{
	Name: "idempotency",
	Steps: []Step{
		{ID: "create_idempotency_records_table", Seq: 33, Apply: migrateIdempotencyRecords},
		{ID: "idempotency_org_attribution", Seq: 105, Apply: migrateIdempotencyOrgAttribution},
	},
}
