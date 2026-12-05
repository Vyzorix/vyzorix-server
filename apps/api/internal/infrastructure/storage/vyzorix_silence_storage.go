package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
)

// SilenceRepository is the SQL persistence for alert silences.
type SilenceRepository struct {
	db *sql.DB
}

// NewSilenceRepository creates a SilenceRepository.
func NewSilenceRepository(db *sql.DB) *SilenceRepository {
	return &SilenceRepository{db: db}
}

// Save upserts a silence.
func (r *SilenceRepository) Save(ctx context.Context, silence *alert.Silence) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO alert_silences (id, org_id, rule_id, labels_hash, reason, created_by, starts_at, ends_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			reason = excluded.reason,
			starts_at = excluded.starts_at,
			ends_at = excluded.ends_at
	`,
		silence.ID, silence.OrgID, silence.RuleID, silence.LabelsHash, silence.Reason,
		silence.CreatedBy, silence.StartsAt.UnixMilli(), silence.EndsAt.UnixMilli(),
		silence.CreatedAt.UnixMilli(),
	)
	return err
}

const silenceColumns = `id, org_id, rule_id, labels_hash, reason, created_by, starts_at, ends_at, created_at`

func scanSilence(scanner interface{ Scan(...any) error }) (*alert.Silence, error) {
	var silence alert.Silence
	var startsAt, endsAt, createdAt int64
	err := scanner.Scan(
		&silence.ID, &silence.OrgID, &silence.RuleID, &silence.LabelsHash,
		&silence.Reason, &silence.CreatedBy, &startsAt, &endsAt, &createdAt,
	)
	if err != nil {
		return nil, err
	}
	silence.StartsAt = time.UnixMilli(startsAt)
	silence.EndsAt = time.UnixMilli(endsAt)
	silence.CreatedAt = time.UnixMilli(createdAt)
	return &silence, nil
}

// GetByID returns a silence or alert.ErrSilenceNotFound.
func (r *SilenceRepository) GetByID(ctx context.Context, id string) (*alert.Silence, error) {
	silence, err := scanSilence(r.db.QueryRowContext(ctx,
		`SELECT `+silenceColumns+` FROM alert_silences WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, alert.ErrSilenceNotFound
	}
	return silence, err
}

// ListActiveByOrg returns silences covering the instant, ordered by end time.
func (r *SilenceRepository) ListActiveByOrg(ctx context.Context, orgID string, at time.Time) ([]*alert.Silence, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+silenceColumns+` FROM alert_silences
		WHERE org_id = ? AND starts_at <= ? AND ends_at > ?
		ORDER BY ends_at, created_at
	`, orgID, at.UnixMilli(), at.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var silences []*alert.Silence
	for rows.Next() {
		silence, err := scanSilence(rows)
		if err != nil {
			return nil, err
		}
		silences = append(silences, silence)
	}
	return silences, rows.Err()
}

// ListByOrg returns active and upcoming silences (ends_at > at), ordered by
// start time. Upcoming rows are maintenance windows.
func (r *SilenceRepository) ListByOrg(ctx context.Context, orgID string, at time.Time) ([]*alert.Silence, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+silenceColumns+` FROM alert_silences
		WHERE org_id = ? AND ends_at > ?
		ORDER BY starts_at, ends_at, created_at
	`, orgID, at.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var silences []*alert.Silence
	for rows.Next() {
		silence, err := scanSilence(rows)
		if err != nil {
			return nil, err
		}
		silences = append(silences, silence)
	}
	return silences, rows.Err()
}

// IsSilenced reports whether a rule or one of its instances is silenced.
func (r *SilenceRepository) IsSilenced(ctx context.Context, orgID, ruleID, labelsHash string, at time.Time) (bool, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM alert_silences
		WHERE org_id = ? AND rule_id = ? AND (labels_hash = '' OR labels_hash = ?)
			AND starts_at <= ? AND ends_at > ?
	`, orgID, ruleID, labelsHash, at.UnixMilli(), at.UnixMilli()).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Delete removes a silence.
func (r *SilenceRepository) Delete(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM alert_silences WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
