package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/stepup"
)

// Ensure StepUpRepository implements stepup.Repository.
var _ stepup.Repository = (*StepUpRepository)(nil)

// StepUpRepository stores action-scoped step-up challenges in SQLite.
type StepUpRepository struct {
	db *sql.DB
}

// NewStepUpRepository creates a StepUpRepository.
func NewStepUpRepository(db *sql.DB) *StepUpRepository {
	return &StepUpRepository{db: db}
}

func (r *StepUpRepository) Create(ctx context.Context, c *stepup.Challenge) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO step_up_challenges
(id, user_id, session_id, action, resource, method, code_hash, expires_at, attempts, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.UserID, c.SessionID, c.Action, nullString(c.Resource), c.Method, nullString(c.CodeHash),
		c.ExpiresAt.UnixMilli(), c.Attempts, c.CreatedAt.UnixMilli(),
	)
	return err
}

func (r *StepUpRepository) GetByID(ctx context.Context, id string) (*stepup.Challenge, error) {
	var c stepup.Challenge
	var resource, codeHash sql.NullString
	var expiresAt, createdAt, consumedAt sql.NullInt64

	err := r.db.QueryRowContext(ctx, `
SELECT id, user_id, session_id, action, resource, method, code_hash, expires_at, consumed_at, attempts, created_at
FROM step_up_challenges WHERE id = ?`, id).Scan(
		&c.ID, &c.UserID, &c.SessionID, &c.Action, &resource, &c.Method, &codeHash,
		&expiresAt, &consumedAt, &c.Attempts, &createdAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, stepup.ErrChallengeNotFound
	}
	if err != nil {
		return nil, err
	}

	c.Resource = resource.String
	c.CodeHash = codeHash.String
	if expiresAt.Valid {
		c.ExpiresAt = time.UnixMilli(expiresAt.Int64)
	}
	if createdAt.Valid {
		c.CreatedAt = time.UnixMilli(createdAt.Int64)
	}
	if consumedAt.Valid {
		t := time.UnixMilli(consumedAt.Int64)
		c.ConsumedAt = &t
	}
	return &c, nil
}

func (r *StepUpRepository) IncrementAttempts(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE step_up_challenges SET attempts = attempts + 1 WHERE id = ?`, id)
	return err
}

func (r *StepUpRepository) Consume(ctx context.Context, id string, at time.Time) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE step_up_challenges SET consumed_at = ? WHERE id = ? AND consumed_at IS NULL`,
		at.UnixMilli(), id,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return stepup.ErrChallengeNotFound
	}
	return nil
}

func (r *StepUpRepository) DeleteExpired(ctx context.Context, before time.Time) (int, error) {
	result, err := r.db.ExecContext(ctx,
		`DELETE FROM step_up_challenges WHERE expires_at < ?`, before.UnixMilli(),
	)
	if err != nil {
		return 0, err
	}
	rows, err := result.RowsAffected()
	return int(rows), err
}
