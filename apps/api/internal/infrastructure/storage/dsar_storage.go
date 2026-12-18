package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

// DSARRepository stores data-subject access requests.
type DSARRepository struct {
	db *sql.DB
}

func NewDSARRepository(db *sql.DB) *DSARRepository {
	return &DSARRepository{db: db}
}

const dsarColumns = `id, org_id, user_id, reason, status, requested_by, processed_by, resolution, requested_at, processed_at, due_at`

func scanDSAR(row interface{ Scan(...any) error }) (*legal.DSARRequest, error) {
	var (
		request     legal.DSARRequest
		requestedAt int64
		processedAt sql.NullInt64
		dueAt       sql.NullInt64
	)
	if err := row.Scan(&request.ID, &request.OrgID, &request.UserID, &request.Reason, &request.Status,
		&request.RequestedBy, &request.ProcessedBy, &request.Resolution, &requestedAt, &processedAt, &dueAt); err != nil {
		return nil, err
	}
	request.RequestedAt = time.UnixMilli(requestedAt)
	if processedAt.Valid {
		t := time.UnixMilli(processedAt.Int64)
		request.ProcessedAt = &t
	}
	if dueAt.Valid {
		t := time.UnixMilli(dueAt.Int64)
		request.DueAt = &t
	}

	return &request, nil
}

func (r *DSARRepository) Create(ctx context.Context, request *legal.DSARRequest) error {
	var dueAt any
	if request.DueAt != nil {
		dueAt = request.DueAt.UnixMilli()
	}

	_, err := r.db.ExecContext(ctx, `
INSERT INTO dsar_requests (id, org_id, user_id, reason, status, requested_by, processed_by, resolution, requested_at, processed_at, due_at)
VALUES (?, ?, ?, ?, ?, ?, '', '', ?, NULL, ?)`,
		request.ID, request.OrgID, request.UserID, request.Reason, request.Status,
		request.RequestedBy, request.RequestedAt.UnixMilli(), dueAt)

	return err
}

func (r *DSARRepository) Find(ctx context.Context, id string) (*legal.DSARRequest, error) {
	request, err := scanDSAR(r.db.QueryRowContext(ctx, `SELECT `+dsarColumns+` FROM dsar_requests WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return request, err
}

func (r *DSARRepository) ListByOrg(ctx context.Context, orgID, status string, limit int) ([]*legal.DSARRequest, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := `SELECT ` + dsarColumns + ` FROM dsar_requests WHERE org_id = ?`
	args := []any{orgID}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	query += " ORDER BY requested_at DESC LIMIT ?"
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*legal.DSARRequest
	for rows.Next() {
		request, err := scanDSAR(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, request)
	}

	return out, rows.Err()
}

// ListByUser returns the member's own requests.
func (r *DSARRepository) ListByUser(ctx context.Context, orgID, userID string, limit int) ([]*legal.DSARRequest, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+dsarColumns+`
FROM dsar_requests WHERE org_id = ? AND user_id = ? ORDER BY requested_at DESC LIMIT ?`,
		orgID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*legal.DSARRequest
	for rows.Next() {
		request, err := scanDSAR(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, request)
	}

	return out, rows.Err()
}

// Resolve closes a pending request. It reports false when the request is missing,
// in another organisation, or no longer pending.
func (r *DSARRepository) Resolve(ctx context.Context, id, orgID, actorID, status, resolution string, at time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE dsar_requests SET status = ?, processed_by = ?, resolution = ?, processed_at = ?
WHERE id = ? AND org_id = ? AND status = ?`,
		status, actorID, resolution, at.UnixMilli(), id, orgID, legal.DSARPending)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}
