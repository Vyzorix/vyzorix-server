package notification

import (
	"context"
	"database/sql"
	"strings"
	"time"

	domainnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

// DigestQueue is the SQL holding area for batched notifications.
type DigestQueue struct {
	db *sql.DB
}

// NewDigestQueue creates a DigestQueue.
func NewDigestQueue(db *sql.DB) *DigestQueue {
	return &DigestQueue{db: db}
}

// Enqueue stores one item for the member's next digest.
func (q *DigestQueue) Enqueue(ctx context.Context, item domainnotification.DigestItem) error {
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now()
	}

	_, err := q.db.ExecContext(ctx, `
INSERT INTO notification_digest_queue (id, user_id, org_id, event_type, title, body, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.UserID, item.OrgID, item.EventType, item.Title, item.Body, item.CreatedAt.UnixMilli())

	return err
}

// DueUsers returns the members whose oldest queued item is older than their
// window. The window comes from the member's settings, defaulting to 60 minutes.
func (q *DigestQueue) DueUsers(ctx context.Context, now time.Time) ([]domainnotification.DigestDue, error) {
	rows, err := q.db.QueryContext(ctx, `
SELECT q.user_id,
       COALESCE(NULLIF(MAX(s.notify_digest_window_minutes), 0), 60) AS window_minutes
FROM notification_digest_queue q
LEFT JOIN user_settings s ON s.user_id = q.user_id
GROUP BY q.user_id
HAVING MIN(q.created_at) <= ? - COALESCE(NULLIF(MAX(s.notify_digest_window_minutes), 0), 60) * 60000`,
		now.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []domainnotification.DigestDue
	for rows.Next() {
		var due domainnotification.DigestDue
		var minutes int
		if err := rows.Scan(&due.UserID, &minutes); err != nil {
			return nil, err
		}
		due.Window = time.Duration(minutes) * time.Minute
		out = append(out, due)
	}

	return out, rows.Err()
}

// ListForUser returns the queued items for one member up to before.
func (q *DigestQueue) ListForUser(ctx context.Context, userID string, before time.Time) ([]domainnotification.DigestItem, error) {
	rows, err := q.db.QueryContext(ctx, `
SELECT id, user_id, org_id, event_type, title, body, created_at
FROM notification_digest_queue
WHERE user_id = ? AND created_at <= ?
ORDER BY created_at`, userID, before.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []domainnotification.DigestItem
	for rows.Next() {
		var item domainnotification.DigestItem
		var createdAt int64
		if err := rows.Scan(&item.ID, &item.UserID, &item.OrgID, &item.EventType, &item.Title, &item.Body, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = time.UnixMilli(createdAt)
		out = append(out, item)
	}

	return out, rows.Err()
}

// Delete removes the items that made it into a sent digest.
func (q *DigestQueue) Delete(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	_, err := q.db.ExecContext(ctx, `DELETE FROM notification_digest_queue WHERE id IN (`+placeholders+`)`, args...)

	return err
}
