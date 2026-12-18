package audit

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// chainCheckpoint is the last position one organisation's chain verified to.
// Keeping it makes a scheduled verification cheap: the next run reads only the
// entries written since, instead of the whole trail.
type chainCheckpoint struct {
	VerifiedSeq  int64
	VerifiedHash string
	OK           bool
}

func (r *Repository) loadChainCheckpoint(ctx context.Context, orgID string) (chainCheckpoint, bool, error) {
	var checkpoint chainCheckpoint

	var ok int
	err := r.db.QueryRowContext(ctx, `
SELECT verified_seq, verified_hash, ok FROM audit_chain_checkpoints WHERE org_id = ?`, orgID).
		Scan(&checkpoint.VerifiedSeq, &checkpoint.VerifiedHash, &ok)
	if errors.Is(err, sql.ErrNoRows) {
		return chainCheckpoint{}, false, nil
	}
	checkpoint.OK = ok != 0

	return checkpoint, err == nil, err
}

func (r *Repository) saveChainCheckpoint(ctx context.Context, orgID string, seq int64, hash string,
	ok bool, brokenAt string, checked int, at time.Time,
) error {
	okValue := 0
	if ok {
		okValue = 1
	}

	_, err := r.db.ExecContext(ctx, `
INSERT INTO audit_chain_checkpoints (org_id, verified_seq, verified_hash, ok, broken_at, checked, checked_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(org_id) DO UPDATE SET
        verified_seq = excluded.verified_seq,
        verified_hash = excluded.verified_hash,
        ok = excluded.ok,
        broken_at = excluded.broken_at,
        checked = excluded.checked,
        checked_at = excluded.checked_at`,
		orgID, seq, hash, okValue, brokenAt, checked, at.UnixMilli())

	return err
}

// VerifyChainIncremental resumes one organisation's chain from its checkpoint.
// It is nil-safe, so a deployment with audit disabled reports nothing.
func (l *Logger) VerifyChainIncremental(ctx context.Context, orgID string) (ChainVerification, error) {
	if l == nil || l.repo == nil {
		return ChainVerification{}, nil
	}

	return l.repo.VerifyChainIncremental(ctx, orgID)
}

// OrganizationIDs lists the organisations that have an audit trail.
func (l *Logger) OrganizationIDs(ctx context.Context) ([]string, error) {
	if l == nil || l.repo == nil {
		return nil, nil
	}

	return l.repo.OrganizationIDs(ctx)
}
