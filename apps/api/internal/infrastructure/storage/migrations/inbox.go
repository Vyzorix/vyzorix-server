// Code in this file owns the device inbox and registration schema.
//
// Adding a table or column to this domain means appending a step to
// groupInbox below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

// migrateCreateInboxAndRegistration creates inbox_requests and registration_logs tables.
func migrateCreateInboxAndRegistration(tx *sql.Tx) error {
	// Create inbox_requests table.
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS inbox_requests (
			id                      TEXT PRIMARY KEY,
			device_imei             TEXT NOT NULL,
			firebase_install_id      TEXT NOT NULL,
			fcm_token               TEXT,
			device_name             TEXT,
			manufacturer            TEXT,
			os_version              TEXT,
			app_version             TEXT,
			device_class            TEXT,
			device_model            TEXT,
			status                  TEXT NOT NULL DEFAULT 'pending',
			reviewed_by             TEXT,
			reviewed_at             INTEGER,
			reviewed_reason         TEXT,
			rejection_reason        TEXT,
			command_secret          TEXT,
			created_at              INTEGER NOT NULL,
			updated_at              INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Create index for querying pending inbox requests.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_inbox_status 
		ON inbox_requests(status, created_at DESC)
	`)
	if err != nil {
		return err
	}

	// Create index for querying by device IMEI.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_inbox_imei 
		ON inbox_requests(device_imei)
	`)
	if err != nil {
		return err
	}

	// Create registration_logs table.
	_, err = tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS registration_logs (
			id                  TEXT PRIMARY KEY,
			inbox_request_id    TEXT,
			device_id           TEXT,
			action              TEXT NOT NULL,
			old_status          TEXT,
			new_status          TEXT,
			performed_by        TEXT,
			reason              TEXT,
			created_at          INTEGER NOT NULL,
			FOREIGN KEY(inbox_request_id) REFERENCES inbox_requests(id) ON DELETE SET NULL
		)
	`)
	if err != nil {
		return err
	}

	// Create index for querying logs by inbox request.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_registration_logs_request 
		ON registration_logs(inbox_request_id, created_at DESC)
	`)
	if err != nil {
		return err
	}

	// Create index for querying logs by device.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_registration_logs_device 
		ON registration_logs(device_id, created_at DESC)
	`)

	return err
}

// migrateInboxIMEIUnique adds a unique constraint on device_imei in inbox_requests.
// This migration handles existing duplicates by keeping the oldest entry per IMEI.
func migrateInboxIMEIUnique(tx *sql.Tx) error {
	ctx := context.Background()

	// Step 1: Find and remove duplicate IMEIs, keeping the oldest entry.
	// This query finds all MIN(id) per device_imei and deletes everything else.
	cleanupQuery := `
		DELETE FROM inbox_requests 
		WHERE id NOT IN (
			SELECT MIN(id) 
			FROM inbox_requests 
			GROUP BY device_imei
		)
	`
	_, err := tx.ExecContext(ctx, cleanupQuery)
	if err != nil {
		return err
	}

	// Step 2: Add unique constraint on device_imei.
	// SQLite doesn't support DROP COLUMN or ADD CONSTRAINT in the same way as PostgreSQL,.
	// so we recreate the table with the unique constraint.
	// However, SQLite does support UNIQUE constraints on columns directly.

	// First, check if the unique index already exists.
	var count int
	err = tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_inbox_imei_unique'").Scan(&count)
	if err != nil {
		return err
	}

	if count == 0 {
		// Create unique index on device_imei.
		_, err = tx.ExecContext(ctx, `
			CREATE UNIQUE INDEX IF NOT EXISTS idx_inbox_imei_unique 
			ON inbox_requests(device_imei)
		`)
		if err != nil {
			return err
		}
	}

	return nil
}

func migrateRegistrationAuditFields(tx *sql.Tx) error {
	ctx := context.Background()

	// Add client_ip column if not exists.
	_, err := tx.ExecContext(ctx, `
		ALTER TABLE registration_logs ADD COLUMN client_ip TEXT
	`)
	if err != nil && !strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return err
	}

	// Add user_agent column if not exists (same approach).
	_, err = tx.ExecContext(ctx, `
		ALTER TABLE registration_logs ADD COLUMN user_agent TEXT
	`)
	if err != nil && !strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return err
	}

	return nil
}

// groupInbox is the device inbox and registration schema.
var groupInbox = Group{
	Name: "inbox",
	Steps: []Step{
		{ID: "create_inbox_and_registration_tables", Seq: 21, Apply: migrateCreateInboxAndRegistration},
		{ID: "add_inbox_imei_unique_constraint", Seq: 31, Apply: migrateInboxIMEIUnique},
		{ID: "add_registration_audit_fields", Seq: 32, Apply: migrateRegistrationAuditFields},
	},
}
