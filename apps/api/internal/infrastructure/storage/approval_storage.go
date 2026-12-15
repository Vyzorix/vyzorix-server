package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/approval"
)

// ApprovalRepository stores dual-control approvals for sensitive actions.
type ApprovalRepository struct {
	db *sql.DB
}

func NewApprovalRepository(db *sql.DB) *ApprovalRepository {
	return &ApprovalRepository{db: db}
}

const approvalColumns = `id, org_id, action, resource_type, resource_id, reason, status,
requested_by, approved_by, approved_at, created_at, expires_at, consumed_at`

func scanApproval(row interface{ Scan(...any) error }) (*approval.Request, error) {
	var (
		request                approval.Request
		approvedAt, consumedAt sql.NullInt64
		createdAt, expiresAt   int64
	)
	if err := row.Scan(&request.ID, &request.OrgID, &request.Action, &request.ResourceType,
		&request.ResourceID, &request.Reason, &request.Status, &request.RequestedBy,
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

	return &request, nil
}

func (r *ApprovalRepository) Create(ctx context.Context, request *approval.Request) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO sensitive_action_approvals (id, org_id, action, resource_type, resource_id, reason, status,
requested_by, approved_by, approved_at, created_at, expires_at, consumed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', NULL, ?, ?, NULL)`,
		request.ID, request.OrgID, request.Action, request.ResourceType, request.ResourceID,
		request.Reason, request.Status, request.RequestedBy,
		request.CreatedAt.UnixMilli(), request.ExpiresAt.UnixMilli())

	return err
}

func (r *ApprovalRepository) Find(ctx context.Context, id string) (*approval.Request, error) {
	request, err := scanApproval(r.db.QueryRowContext(ctx,
		`SELECT `+approvalColumns+` FROM sensitive_action_approvals WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return request, err
}

func (r *ApprovalRepository) ListByOrg(ctx context.Context, orgID, status string, limit int) ([]*approval.Request, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := `SELECT ` + approvalColumns + ` FROM sensitive_action_approvals WHERE org_id = ?`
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

	var out []*approval.Request
	for rows.Next() {
		request, err := scanApproval(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, request)
	}

	return out, rows.Err()
}

// Approve marks a pending request approved. The SQL refuses self-approval and a
// request that is no longer pending, so two concurrent approvals cannot both win.
func (r *ApprovalRepository) Approve(ctx context.Context, id, orgID, approverID string, now time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE sensitive_action_approvals SET status = ?, approved_by = ?, approved_at = ?
WHERE id = ? AND org_id = ? AND status = ? AND requested_by <> ?`,
		approval.StatusApproved, approverID, now.UnixMilli(), id, orgID, approval.StatusPending, approverID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}

// Reject closes a pending request without granting anything.
func (r *ApprovalRepository) Reject(ctx context.Context, id, orgID, actorID string, now time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE sensitive_action_approvals SET status = ?, approved_by = ?, approved_at = ?
WHERE id = ? AND org_id = ? AND status = ?`,
		approval.StatusRejected, actorID, now.UnixMilli(), id, orgID, approval.StatusPending)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}

// Consume marks an approved request used. The WHERE clause repeats every domain
// rule, so a request cannot authorise a different action, resource or caller.
func (r *ApprovalRepository) Consume(ctx context.Context, id, orgID, actorID, action, resourceID string, now time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE sensitive_action_approvals SET status = ?, consumed_at = ?
WHERE id = ? AND org_id = ? AND status = ? AND requested_by = ? AND action = ?
  AND (resource_id = '' OR resource_id = ? OR ? = '')
  AND consumed_at IS NULL AND expires_at > ?`,
		approval.StatusConsumed, now.UnixMilli(), id, orgID, approval.StatusApproved, actorID, action,
		resourceID, resourceID, now.UnixMilli())
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}
