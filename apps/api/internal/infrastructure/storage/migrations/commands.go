// Code in this file owns the command dispatch, retries and confirmations schema.
//
// Adding a table or column to this domain means appending a step to
// groupCommands below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func migrateCreateCommands(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS commands (
			id TEXT PRIMARY KEY,
			dispatch_id TEXT NOT NULL UNIQUE,
			device_id TEXT NOT NULL,
			command TEXT NOT NULL,
			args TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			delivered_at INTEGER,
			completed_at INTEGER,
			status TEXT NOT NULL DEFAULT 'pending',
			failure_reason TEXT,
			wake_sent INTEGER NOT NULL DEFAULT 0,
			FOREIGN KEY(device_id) REFERENCES devices(id) ON DELETE CASCADE
		)
	`)

	return err
}

func migrateAddCommandsColumns(tx *sql.Tx) error {
	// Add columns if they don't exist (with idempotent error handling for SQLite).
	cols := []struct {
		sql  string
		name string
	}{
		{`ALTER TABLE commands ADD COLUMN wake_sent INTEGER NOT NULL DEFAULT 0`, "wake_sent"},
		{`ALTER TABLE commands ADD COLUMN failure_reason TEXT`, "failure_reason"},
	}
	for _, col := range cols {
		_, err := tx.ExecContext(context.Background(), col.sql)
		if err != nil {
			// Column may already exist (SQLite ignores duplicate column additions).
			if !isColumnExistsError(err) {
				return fmt.Errorf("failed to add %s column: %w", col.name, err)
			}
		}
	}

	return nil
}

// migrateAddCommandRetryColumns adds retry tracking columns for the outbox pattern.
// This enables the background worker to track retry attempts with exponential backoff.
func migrateAddCommandRetryColumns(tx *sql.Tx) error {
	// Add retry_count column to track number of delivery attempts.
	_, err := tx.ExecContext(context.Background(), `
		ALTER TABLE commands ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	// Add max_retries column to set maximum delivery attempts before marking failed.
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE commands ADD COLUMN max_retries INTEGER NOT NULL DEFAULT 5
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	// Add next_retry_at column for exponential backoff scheduling.
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE commands ADD COLUMN next_retry_at INTEGER
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	// Create index for efficient pending retry queries.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_commands_pending_retry
		ON commands(status, next_retry_at)
		WHERE status = 'pending'
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// migrateCommandConfirmations creates the table that stores short-lived,
// single-use confirmation tokens for risky device commands (Phase 3).
func migrateCommandConfirmations(tx *sql.Tx) error {
	ctx := context.Background()

	_, err := tx.ExecContext(ctx, `
	CREATE TABLE IF NOT EXISTS command_confirmations (
		token       TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		org_id      TEXT,
		command     TEXT NOT NULL,
		device_id   TEXT,
		risk_tier   TEXT,
		created_at  DATETIME NOT NULL,
		expires_at  DATETIME NOT NULL,
		consumed_at DATETIME
	)`)
	if err != nil {
		return err
	}

	// Lookup by user + command (the consume path filters on these).
	if _, err := tx.ExecContext(ctx, `
	CREATE INDEX IF NOT EXISTS idx_command_confirmations_operator
	ON command_confirmations(user_id, command)`); err != nil {
		return err
	}

	// Cleanup scans on expires_at.
	if _, err := tx.ExecContext(ctx, `
	CREATE INDEX IF NOT EXISTS idx_command_confirmations_expires_at
	ON command_confirmations(expires_at)`); err != nil {
		return err
	}

	return nil
}

// migrateAddCommandResult adds a result column so a completed command can carry
// the output a device reports (for example SHELL_EXEC stdout). It is deliberately
// separate from failure_reason, which is reserved for failures: a successful
// command with its output stored under a "failure reason" would read as a failed
// command in the dashboard and the command history API.
func migrateAddCommandResult(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		ALTER TABLE commands ADD COLUMN result TEXT
	`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// groupCommands is the command dispatch, retries and confirmations schema.
var groupCommands = Group{
	Name: "commands",
	Steps: []Step{
		{ID: "create_commands_table", Seq: 3, Apply: migrateCreateCommands},
		{ID: "add_commands_columns", Seq: 9, Apply: migrateAddCommandsColumns},
		{ID: "add_command_retry_columns", Seq: 43, Apply: migrateAddCommandRetryColumns},
		{ID: "create_command_confirmations_table", Seq: 58, Apply: migrateCommandConfirmations},
		{ID: "add_command_result", Seq: 73, Apply: migrateAddCommandResult},
	},
}
