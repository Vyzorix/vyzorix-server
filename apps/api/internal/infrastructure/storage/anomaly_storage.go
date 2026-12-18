package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/anomaly"
	"github.com/google/uuid"
)

// anomalyNoticeInterval is how long a continuing finding stays quiet after it has
// been reported once.
const anomalyNoticeInterval = 24 * time.Hour

// AnomalyRepository answers the anomaly rules and stores what a scan found. The
// rules read the stores the deployment already keeps, so detection has no second
// copy of the trail to keep in step.
type AnomalyRepository struct {
	db *sql.DB
}

// NewAnomalyRepository creates an AnomalyRepository.
func NewAnomalyRepository(db *sql.DB) *AnomalyRepository {
	return &AnomalyRepository{db: db}
}

// ExportSpikes reports members who requested many bulk exports in the window.
func (r *AnomalyRepository) ExportSpikes(ctx context.Context, orgID string, since time.Time, threshold int) ([]anomaly.Finding, error) {
	return r.findings(ctx, `
		SELECT requested_by, COUNT(*), MIN(created_at), MAX(created_at)
		FROM audit_export_requests
		WHERE org_id = ? AND created_at >= ?
		GROUP BY requested_by HAVING COUNT(*) >= ?
		ORDER BY COUNT(*) DESC`, orgID, since, threshold,
		anomaly.TypeExportSpike, "warning", "bulk export requests")
}

// AccessSpikes reports members who read an unusual amount of member data.
func (r *AnomalyRepository) AccessSpikes(ctx context.Context, orgID string, since time.Time, threshold int) ([]anomaly.Finding, error) {
	return r.findings(ctx, `
		SELECT actor_user_id, COUNT(*), MIN(created_at), MAX(created_at)
		FROM privacy_access_events
		WHERE org_id = ? AND created_at >= ?
		GROUP BY actor_user_id HAVING COUNT(*) >= ?
		ORDER BY COUNT(*) DESC`, orgID, since, threshold,
		anomaly.TypeAccessSpike, "info", "member-data reads")
}

// RepeatedUnmasks reports administrators who unmasked many personal devices.
func (r *AnomalyRepository) RepeatedUnmasks(ctx context.Context, orgID string, since time.Time, threshold int) ([]anomaly.Finding, error) {
	return r.findings(ctx, `
		SELECT actor_user_id, COUNT(*), MIN(created_at), MAX(created_at)
		FROM privacy_access_events
		WHERE org_id = ? AND action = 'unmask_device' AND created_at >= ?
		GROUP BY actor_user_id HAVING COUNT(*) >= ?
		ORDER BY COUNT(*) DESC`, orgID, since, threshold,
		anomaly.TypeRepeatedUnmask, "warning", "personal-device unmask")
}

func (r *AnomalyRepository) findings(ctx context.Context, query, orgID string, since time.Time, threshold int, kind, severity, detail string) ([]anomaly.Finding, error) {
	rows, err := r.db.QueryContext(ctx, query, orgID, since.UnixMilli(), threshold)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []anomaly.Finding
	for rows.Next() {
		var (
			actor   string
			count   int
			firstAt int64
			lastAt  int64
		)
		if err := rows.Scan(&actor, &count, &firstAt, &lastAt); err != nil {
			return nil, err
		}
		out = append(out, anomaly.Finding{
			Type: kind, Severity: severity, ActorUserID: actor, Count: count,
			FirstAt: time.UnixMilli(firstAt), LastAt: time.UnixMilli(lastAt),
			Detail: fmt.Sprintf("%d %s in the window", count, detail),
		})
	}

	return out, rows.Err()
}

// LoginPairs returns consecutive successful sign-ins per member inside the
// window, so the travel rule can compare them.
func (r *AnomalyRepository) LoginPairs(ctx context.Context, orgID string, since time.Time, gap time.Duration) ([]anomaly.LoginPair, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT user_id, COALESCE(ip_address, ''), created_at
		FROM audit_logs
		WHERE org_id = ? AND action = 'login_success' AND created_at >= ?
		ORDER BY user_id, created_at`, orgID, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []anomaly.LoginPair
	var (
		prevUser string
		prevIP   string
		prevAt   time.Time
	)
	for rows.Next() {
		var (
			userID    string
			ipAddress string
			createdAt int64
		)
		if err := rows.Scan(&userID, &ipAddress, &createdAt); err != nil {
			return nil, err
		}
		at := time.UnixMilli(createdAt)
		if userID == prevUser && ipAddress != prevIP && at.Sub(prevAt) <= gap {
			out = append(out, anomaly.LoginPair{UserID: userID, FromIP: prevIP, ToIP: ipAddress, FromAt: prevAt, ToAt: at})
		}
		prevUser, prevIP, prevAt = userID, ipAddress, at
	}

	return out, rows.Err()
}

// OrganizationIDs lists every organisation a scan should cover.
func (r *AnomalyRepository) OrganizationIDs(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id FROM organizations`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}

	return out, rows.Err()
}

// AdminUserIDs lists the active administrators who receive an anomaly notice.
func (r *AnomalyRepository) AdminUserIDs(ctx context.Context, orgID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT user_id FROM organization_members
		WHERE organization_id = ? AND status = 'active' AND role IN ('admin', 'super_admin')`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}

	return out, rows.Err()
}

// UpsertFindings stores the scan result and returns the findings that need a
// notice: a new one, or one that has not been reported for a day. The input
// slice is annotated in place with the stored ID and acknowledgement state, so
// the caller can return the same rows to the console.
func (r *AnomalyRepository) UpsertFindings(ctx context.Context, orgID string, findings []anomaly.Finding, now time.Time) ([]anomaly.Finding, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	fresh := make([]anomaly.Finding, 0, len(findings))
	for i := range findings {
		finding := &findings[i]
		var (
			id                   string
			acknowledgedAt       sql.NullInt64
			acknowledgedBy, note sql.NullString
			notifiedAt           sql.NullInt64
		)
		err := tx.QueryRowContext(ctx, `
SELECT id, acknowledged_at, acknowledged_by, acknowledged_note, notified_at FROM anomaly_findings
WHERE org_id = ? AND type = ? AND actor_user_id = ? AND resource_id = ?`,
			orgID, finding.Type, finding.ActorUserID, finding.ResourceID).
			Scan(&id, &acknowledgedAt, &acknowledgedBy, &note, &notifiedAt)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			id = uuid.NewString()
			finding.ID = id
			if _, err := tx.ExecContext(ctx, `
INSERT INTO anomaly_findings (id, org_id, type, severity, actor_user_id, resource_id, detail, count, first_at, last_at, notified_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, orgID, finding.Type, finding.Severity, finding.ActorUserID, finding.ResourceID,
				finding.Detail, finding.Count, finding.FirstAt.UnixMilli(), finding.LastAt.UnixMilli(),
				now.UnixMilli(), now.UnixMilli()); err != nil {
				return nil, err
			}
			fresh = append(fresh, *finding)
		case err != nil:
			return nil, err
		default:
			finding.ID = id
			if _, err := tx.ExecContext(ctx, `
UPDATE anomaly_findings SET severity = ?, detail = ?, count = ?, last_at = ?
WHERE org_id = ? AND type = ? AND actor_user_id = ? AND resource_id = ?`,
				finding.Severity, finding.Detail, finding.Count, finding.LastAt.UnixMilli(),
				orgID, finding.Type, finding.ActorUserID, finding.ResourceID); err != nil {
				return nil, err
			}
			if acknowledgedAt.Valid {
				t := time.UnixMilli(acknowledgedAt.Int64)
				finding.AcknowledgedAt = &t
				finding.AcknowledgedBy = acknowledgedBy.String
				finding.AcknowledgedNote = note.String
			} else if !notifiedAt.Valid || notifiedAt.Int64 < now.Add(-anomalyNoticeInterval).UnixMilli() {
				// An acknowledged finding is expected: refresh it, never repeat the notice.
				if _, err := tx.ExecContext(ctx, `
UPDATE anomaly_findings SET notified_at = ?
WHERE org_id = ? AND type = ? AND actor_user_id = ? AND resource_id = ?`,
					now.UnixMilli(), orgID, finding.Type, finding.ActorUserID, finding.ResourceID); err != nil {
					return nil, err
				}
				fresh = append(fresh, *finding)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return fresh, nil
}

// ListFindings returns the persisted findings, newest first.
func (r *AnomalyRepository) ListFindings(ctx context.Context, orgID string, includeAcknowledged bool, limit int) ([]anomaly.Finding, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := `
SELECT id, type, severity, actor_user_id, resource_id, detail, count, first_at, last_at,
       acknowledged_at, acknowledged_by, acknowledged_note
FROM anomaly_findings WHERE org_id = ?`
	if !includeAcknowledged {
		query += ` AND acknowledged_at IS NULL`
	}
	query += ` ORDER BY last_at DESC LIMIT ?`

	rows, err := r.db.QueryContext(ctx, query, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []anomaly.Finding
	for rows.Next() {
		var (
			finding        anomaly.Finding
			acknowledgedAt sql.NullInt64
			acknowledgedBy sql.NullString
			note           sql.NullString
			first, last    int64
		)
		if err := rows.Scan(&finding.ID, &finding.Type, &finding.Severity, &finding.ActorUserID,
			&finding.ResourceID, &finding.Detail, &finding.Count, &first, &last,
			&acknowledgedAt, &acknowledgedBy, &note); err != nil {
			return nil, err
		}
		finding.FirstAt = time.UnixMilli(first)
		finding.LastAt = time.UnixMilli(last)
		if acknowledgedAt.Valid {
			t := time.UnixMilli(acknowledgedAt.Int64)
			finding.AcknowledgedAt = &t
			finding.AcknowledgedBy = acknowledgedBy.String
			finding.AcknowledgedNote = note.String
		}
		out = append(out, finding)
	}

	return out, rows.Err()
}

// Acknowledge marks one finding as expected. The update is scoped to the
// organisation, so a finding ID from another tenant is not acknowledged.
func (r *AnomalyRepository) Acknowledge(ctx context.Context, orgID, id, userID, note string, at time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE anomaly_findings SET acknowledged_at = ?, acknowledged_by = ?, acknowledged_note = ?
WHERE id = ? AND org_id = ?`,
		at.UnixMilli(), userID, note, id, orgID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}

// Unacknowledge clears the expected mark, so the finding is reported again.
func (r *AnomalyRepository) Unacknowledge(ctx context.Context, orgID, id string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE anomaly_findings SET acknowledged_at = NULL, acknowledged_by = '', acknowledged_note = ''
WHERE id = ? AND org_id = ?`, id, orgID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}
