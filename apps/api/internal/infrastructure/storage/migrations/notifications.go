// Code in this file owns the notification audit, pending FCM, Slack and web push schema.
//
// Adding a table or column to this domain means appending a step to
// groupNotifications below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

// migrateCreateNotificationAuditLog creates the notification_audit_log table.
func migrateCreateNotificationAuditLog(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS notification_audit_log (
			id              TEXT PRIMARY KEY,
			user_id     TEXT NOT NULL,
			event_type      TEXT NOT NULL,
			channel         TEXT NOT NULL,
			payload         TEXT,
			sent_at         INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id)
		)
	`)
	if err != nil {
		return err
	}

	// Create index for querying by user.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_notification_audit_operator 
		ON notification_audit_log(user_id, sent_at DESC)
	`)
	if err != nil {
		return err
	}

	// Create index for querying by event type.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_notification_audit_type 
		ON notification_audit_log(event_type, sent_at DESC)
	`)
	if err != nil {
		return err
	}

	// Create index for querying by channel.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_notification_audit_channel 
		ON notification_audit_log(channel, sent_at DESC)
	`)

	return err
}

// migrateCreatePendingFCM creates the pending_fcm table for FCM retry persistence.
func migrateCreatePendingFCM(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS pending_fcm (
			id              INTEGER PRIMARY KEY AUTOINCREMENT,
			dispatch_id     TEXT NOT NULL,
			device_id       TEXT NOT NULL,
			token           TEXT NOT NULL,
			command         TEXT NOT NULL,
			priority        TEXT NOT NULL DEFAULT 'high',
			retry_count     INTEGER NOT NULL DEFAULT 0,
			next_retry_at   INTEGER NOT NULL,
			last_error      TEXT,
			created_at     INTEGER NOT NULL,
			updated_at     INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Create index for querying pending notifications.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_pending_fcm_next_retry
		ON pending_fcm(next_retry_at)
	`)
	if err != nil {
		return err
	}

	// Create index for dispatch lookup.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_pending_fcm_dispatch
		ON pending_fcm(dispatch_id)
	`)
	return err
}

// migrateAddNotificationAuditColumns adds the columns the audit repository writes
// but the original table never declared.
//
// The table was created with `id, user_id, event_type, channel, payload,
// sent_at`, but `notification.Repository.LogEntry` inserts `device_id, success,
// error_msg` as well. Every audit write therefore failed with "table
// notification_audit_log has no column named device_id", and because the caller
// only logs the error, notifications were sent with no audit trail and nothing
// surfaced until it was read in the server log.
//
// `device_id` is nullable: not every notification concerns a device. `success`
// defaults to 0 and `error_msg` is nullable; both are supplied on every insert, so
// the defaults only matter for rows written before this migration.
func migrateAddNotificationAuditColumns(tx *sql.Tx) error {
	statements := []string{
		`ALTER TABLE notification_audit_log ADD COLUMN device_id TEXT`,
		`ALTER TABLE notification_audit_log ADD COLUMN success INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE notification_audit_log ADD COLUMN error_msg TEXT`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			// Re-running the migration on a database that already has the column is
			// not an error: SQLite has no `ADD COLUMN IF NOT EXISTS`, so the
			// duplicate-column error is the idempotency signal.
			if !strings.Contains(err.Error(), "duplicate column") {
				return err
			}
		}
	}

	return nil
}

// migrateSlackNotifications adds every column the notification-channel work
// needs, in one migration, because it is one unshipped feature:
//
//   - notify_email_address: a custom "from me" address. Empty means "use the
//     account email", so the default path needs no backfill.
//   - notify_slack: the slack channel flag. Channels are persisted as one boolean
//     column per channel (notify_email, notify_push, notify_webhook) and rebuilt
//     from those flags on read, so a channel without a column would be dropped on
//     write and never reappear.
//   - slack_*: the result of the Slack OAuth link-up (team, user, bot token and
//     the target channel). All empty until the user connects.
//   - oauth_states.user_id: the user who started a link-up from an authenticated
//     session, so the callback can attach the workspace to the right account.
//
// Columns are added by ALTER rather than in CREATE TABLE: user_settings and
// oauth_states already exist on every deployed database, so CREATE TABLE IF NOT
// EXISTS there is a no-op and a new column would never be created. Each ALTER
// tolerates "duplicate column" so the migration is safe to re-run.
func migrateSlackNotifications(tx *sql.Tx) error {
	statements := []string{
		`ALTER TABLE user_settings ADD COLUMN notify_email_address TEXT`,
		`ALTER TABLE user_settings ADD COLUMN notify_slack INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE user_settings ADD COLUMN slack_enabled INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE user_settings ADD COLUMN slack_team_id TEXT`,
		`ALTER TABLE user_settings ADD COLUMN slack_team_name TEXT`,
		`ALTER TABLE user_settings ADD COLUMN slack_user_id TEXT`,
		`ALTER TABLE user_settings ADD COLUMN slack_access_token TEXT`,
		`ALTER TABLE user_settings ADD COLUMN slack_channel_id TEXT`,
		`ALTER TABLE user_settings ADD COLUMN slack_channel_name TEXT`,
		`ALTER TABLE oauth_states ADD COLUMN user_id TEXT`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			if strings.Contains(err.Error(), "duplicate column") {
				continue
			}
			return err
		}
	}

	return nil
}

// migrateNotificationsReadAt adds the per-user notification read watermark.
//
// The notification history is an audit trail with no per-row read flag; "unread"
// is derived from whether an entry is newer than the user's last "mark all read"
// timestamp. NULL means the user has never marked anything read, so everything
// is treated as read (an empty history shows no badge).
func migrateNotificationsReadAt(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`ALTER TABLE user_settings ADD COLUMN notifications_read_at INTEGER`,
	)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	return nil
}

// migratePushSubscriptions creates the table of browser push subscriptions.
//
// One row per browser/device a user enabled Web Push on. The endpoint and keys
// come from the browser's PushSubscription.toJSON(); a user may have several
// (one per browser). The endpoint is the unique key: re-subscribing the same
// browser updates its keys rather than duplicating.
func migratePushSubscriptions(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS push_subscriptions (
			endpoint   TEXT PRIMARY KEY,
			user_id    TEXT NOT NULL,
			p256dh     TEXT NOT NULL,
			auth       TEXT NOT NULL,
			user_agent TEXT,
			created_at INTEGER NOT NULL,
			FOREIGN KEY(user_id) REFERENCES users(id)
		)
	`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_push_subscriptions_user
		ON push_subscriptions(user_id)
	`)
	return err
}

// migrateAddNotificationCriticalOnly adds the critical-only delivery switch. It is
// its own step because add_slack_notifications is already recorded as applied on
// every deployed database, and a step that has run is never run again: adding a
// column to it would leave that column missing on every existing install.
func migrateAddNotificationCriticalOnly(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`ALTER TABLE user_settings ADD COLUMN notify_critical_only INTEGER NOT NULL DEFAULT 0`)
	if err != nil && strings.Contains(err.Error(), "duplicate column") {
		return nil
	}

	return err
}

// migrateNotificationDigest adds the digest switch and its window. A digest
// batches non-critical notifications into one message instead of sending each
// one as it happens.
func migrateNotificationDigest(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "user_settings", "notify_digest_enabled",
		`ALTER TABLE user_settings ADD COLUMN notify_digest_enabled INTEGER NOT NULL DEFAULT 0`); err != nil {
		return err
	}

	return addColumnIfMissing(tx, "user_settings", "notify_digest_window_minutes",
		`ALTER TABLE user_settings ADD COLUMN notify_digest_window_minutes INTEGER NOT NULL DEFAULT 60`)
}

// migrateNotificationDigestQueue creates the holding area for batched events.
// Rows are removed when the digest is sent, so the table stays small.
func migrateNotificationDigestQueue(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS notification_digest_queue (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			org_id TEXT NOT NULL DEFAULT '',
			event_type TEXT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			body TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_notification_digest_user ON notification_digest_queue(user_id, created_at)`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			return err
		}
	}

	return nil
}

// groupNotifications is the notification audit, pending FCM, Slack and web push schema.
var groupNotifications = Group{
	Name: "notifications",
	Steps: []Step{
		{ID: "create_notification_audit_log_table", Seq: 26, Apply: migrateCreateNotificationAuditLog},
		{ID: "create_pending_fcm_table", Seq: 47, Apply: migrateCreatePendingFCM},
		{ID: "add_notification_audit_columns", Seq: 83, Apply: migrateAddNotificationAuditColumns},
		{ID: "add_slack_notifications", Seq: 91, Apply: migrateSlackNotifications},
		{ID: "add_notifications_read_at", Seq: 94, Apply: migrateNotificationsReadAt},
		{ID: "create_push_subscriptions", Seq: 95, Apply: migratePushSubscriptions},
		{ID: "add_notification_critical_only", Apply: migrateAddNotificationCriticalOnly},
		{ID: "notification_digest", Apply: migrateNotificationDigest},
		{ID: "notification_digest_queue", Apply: migrateNotificationDigestQueue},
	},
}
