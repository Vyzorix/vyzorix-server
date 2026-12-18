package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

// ComplianceRepository reads the consent ledger scoped to an organisation's
// active members.
type ComplianceRepository struct {
	db *sql.DB
}

func NewComplianceRepository(db *sql.DB) *ComplianceRepository {
	return &ComplianceRepository{db: db}
}

func (r *ComplianceRepository) ListConsentsByOrg(ctx context.Context, orgID string, limit int) ([]legal.ConsentRecord, error) {
	return r.list(ctx, `
SELECT c.user_id, c.kind, c.version, c.accepted_at, COALESCE(c.content_hash, '')
FROM user_consents c
JOIN organization_members m ON m.user_id = c.user_id
WHERE m.organization_id = ? AND m.status = 'active'
ORDER BY c.accepted_at DESC
LIMIT ?`, orgID, limit)
}

func (r *ComplianceRepository) ListConsentsByUser(ctx context.Context, orgID, userID string) ([]legal.ConsentRecord, error) {
	return r.list(ctx, `
SELECT c.user_id, c.kind, c.version, c.accepted_at, COALESCE(c.content_hash, '')
FROM user_consents c
JOIN organization_members m ON m.user_id = c.user_id
WHERE m.organization_id = ? AND c.user_id = ?
ORDER BY c.accepted_at DESC`, orgID, userID)
}

func (r *ComplianceRepository) list(ctx context.Context, query string, args ...any) ([]legal.ConsentRecord, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []legal.ConsentRecord
	for rows.Next() {
		var record legal.ConsentRecord
		var acceptedAt int64
		if err := rows.Scan(&record.UserID, &record.Kind, &record.Version, &acceptedAt, &record.ContentHash); err != nil {
			return nil, err
		}
		record.AcceptedAt = time.UnixMilli(acceptedAt)
		out = append(out, record)
	}

	return out, rows.Err()
}
