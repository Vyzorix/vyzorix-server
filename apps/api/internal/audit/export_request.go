package audit

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Export request states. A request is pending until a different administrator
// approves it, then approved until one export consumes it.
const (
	ExportPending  = "pending"
	ExportApproved = "approved"
	ExportConsumed = "consumed"
)

// ExportRequest is one dual-control bulk-export approval.
type ExportRequest struct {
	ApprovedAt  *time.Time
	ConsumedAt  *time.Time
	CreatedAt   time.Time
	ExpiresAt   time.Time
	ID          string
	OrgID       string
	RequestedBy string
	Reason      string
	Status      string
	ApprovedBy  string
}

// ExportRequestRepository stores the dual-control export approvals.
type ExportRequestRepository struct {
	db *sql.DB
}

// NewExportRequestRepository creates an ExportRequestRepository.
func NewExportRequestRepository(db *sql.DB) *ExportRequestRepository {
	return &ExportRequestRepository{db: db}
}

// Create stores a pending request.
func (r *ExportRequestRepository) Create(ctx context.Context, request *ExportRequest) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO audit_export_requests
(id, org_id, requested_by, reason, status, approved_by, approved_at, created_at, expires_at, consumed_at)
VALUES (?, ?, ?, ?, ?, '', NULL, ?, ?, NULL)`,
		request.ID, request.OrgID, request.RequestedBy, request.Reason, request.Status,
		request.CreatedAt.UnixMilli(), request.ExpiresAt.UnixMilli())

	return err
}

// Find returns one request by id.
func (r *ExportRequestRepository) Find(ctx context.Context, id string) (*ExportRequest, error) {
	var (
		request                ExportRequest
		approvedAt, consumedAt sql.NullInt64
		createdAt, expiresAt   int64
	)
	err := r.db.QueryRowContext(ctx, `
SELECT id, org_id, requested_by, reason, status, approved_by, approved_at, created_at, expires_at, consumed_at
FROM audit_export_requests WHERE id = ?`, id).Scan(
		&request.ID, &request.OrgID, &request.RequestedBy, &request.Reason, &request.Status,
		&request.ApprovedBy, &approvedAt, &createdAt, &expiresAt, &consumedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	request.CreatedAt = time.UnixMilli(createdAt)
	request.ExpiresAt = time.UnixMilli(expiresAt)
	if approvedAt.Valid {
		t := time.UnixMilli(approvedAt.Int64)
		request.ApprovedAt = &t
	}
	if consumedAt.Valid {
		t := time.UnixMilli(consumedAt.Int64)
		request.ConsumedAt = &t
	}

	return &request, nil
}

// ListByOrg returns one organisation's export requests, newest first, optionally
// narrowed to one status.
func (r *ExportRequestRepository) ListByOrg(ctx context.Context, orgID, status string, limit int) ([]*ExportRequest, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := `
SELECT id, org_id, requested_by, reason, status, approved_by, approved_at, created_at, expires_at, consumed_at
FROM audit_export_requests WHERE org_id = ?`
	args := []any{orgID}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*ExportRequest
	for rows.Next() {
		var (
			request                ExportRequest
			approvedAt, consumedAt sql.NullInt64
			createdAt, expiresAt   int64
		)
		if err := rows.Scan(&request.ID, &request.OrgID, &request.RequestedBy, &request.Reason, &request.Status,
			&request.ApprovedBy, &approvedAt, &createdAt, &expiresAt, &consumedAt); err != nil {
			return nil, err
		}
		request.CreatedAt = time.UnixMilli(createdAt)
		request.ExpiresAt = time.UnixMilli(expiresAt)
		if approvedAt.Valid {
			t := time.UnixMilli(approvedAt.Int64)
			request.ApprovedAt = &t
		}
		if consumedAt.Valid {
			t := time.UnixMilli(consumedAt.Int64)
			request.ConsumedAt = &t
		}
		out = append(out, &request)
	}

	return out, rows.Err()
}

// Approve marks a pending request approved. The SQL refuses self-approval and a
// request that is not pending, so two concurrent approvals cannot both win.
func (r *ExportRequestRepository) Approve(ctx context.Context, id, orgID, approverID string, now time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE audit_export_requests
SET status = ?, approved_by = ?, approved_at = ?
WHERE id = ? AND org_id = ? AND status = ? AND requested_by <> ?`,
		ExportApproved, approverID, now.UnixMilli(), id, orgID, ExportPending, approverID)
	if err != nil {
		return false, err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}

// Consume marks an approved request used. It succeeds once, so an approval
// cannot authorise two exports.
func (r *ExportRequestRepository) Consume(ctx context.Context, id, orgID string, now time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE audit_export_requests
SET status = ?, consumed_at = ?
WHERE id = ? AND org_id = ? AND status = ? AND consumed_at IS NULL`,
		ExportConsumed, now.UnixMilli(), id, orgID, ExportApproved)
	if err != nil {
		return false, err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}

// ApprovalSatisfied reports whether a request authorises an export by requester.
// The approver must be a different administrator, the approval must not have
// expired, and it must not have been used already.
func ApprovalSatisfied(request *ExportRequest, requesterID string, now time.Time) bool {
	if request == nil || request.Status != ExportApproved || request.ApprovedBy == "" {
		return false
	}
	if request.RequestedBy != requesterID || request.ApprovedBy == request.RequestedBy {
		return false
	}
	if request.ConsumedAt != nil || !now.Before(request.ExpiresAt) {
		return false
	}

	return true
}
