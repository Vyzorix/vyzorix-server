package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

// ProviderOAuthStateRepository persists one-time provider OAuth attempts.
type ProviderOAuthStateRepository struct {
	db *sql.DB
}

// NewProviderOAuthStateRepository creates a ProviderOAuthStateRepository.
func NewProviderOAuthStateRepository(db *sql.DB) *ProviderOAuthStateRepository {
	return &ProviderOAuthStateRepository{db: db}
}

// Create stores an authorization attempt until it expires, pruning attempts
// that have already expired.
func (r *ProviderOAuthStateRepository) Create(ctx context.Context, state *notification.ProviderOAuthState) error {
	_, _ = r.db.ExecContext(ctx, `DELETE FROM provider_oauth_states WHERE expires_at <= ?`, time.Now().UnixMilli())
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO provider_oauth_states (state, org_id, user_id, code_verifier, redirect_url, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, state.State, state.OrgID, state.UserID, state.CodeVerifier, state.RedirectURL,
		state.ExpiresAt.UnixMilli(), state.CreatedAt.UnixMilli())
	return err
}

// Consume returns the attempt for a state and deletes it, so a callback cannot
// be replayed. Expired attempts are deleted and reported as not found.
func (r *ProviderOAuthStateRepository) Consume(ctx context.Context, state string) (*notification.ProviderOAuthState, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var attempt notification.ProviderOAuthState
	var expiresAt, createdAt int64
	err = tx.QueryRowContext(ctx, `
		SELECT state, org_id, user_id, code_verifier, redirect_url, expires_at, created_at
		FROM provider_oauth_states WHERE state = ?
	`, state).Scan(&attempt.State, &attempt.OrgID, &attempt.UserID, &attempt.CodeVerifier,
		&attempt.RedirectURL, &expiresAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notification.ErrProviderOAuthStateInvalid
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM provider_oauth_states WHERE state = ?`, state); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	attempt.ExpiresAt = time.UnixMilli(expiresAt)
	attempt.CreatedAt = time.UnixMilli(createdAt)
	if time.Now().After(attempt.ExpiresAt) {
		return nil, notification.ErrProviderOAuthStateInvalid
	}
	return &attempt, nil
}

// PagerDutyIncidentRepository maps an alert dedup key to the incident the REST
// API created for it.
type PagerDutyIncidentRepository struct {
	db *sql.DB
}

// NewPagerDutyIncidentRepository creates a PagerDutyIncidentRepository.
func NewPagerDutyIncidentRepository(db *sql.DB) *PagerDutyIncidentRepository {
	return &PagerDutyIncidentRepository{db: db}
}

// Remember upserts the incident for a dedup key, pruning mappings that are old
// enough that their alert can no longer resolve.
func (r *PagerDutyIncidentRepository) Remember(ctx context.Context, orgID, dedupKey, incidentID string) error {
	now := time.Now()
	_, _ = r.db.ExecContext(ctx, `DELETE FROM pagerduty_incidents WHERE created_at < ?`,
		now.Add(-30*24*time.Hour).UnixMilli())
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO pagerduty_incidents (org_id, dedup_key, incident_id, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(org_id, dedup_key) DO UPDATE SET
			incident_id = excluded.incident_id,
			created_at = excluded.created_at
	`, orgID, dedupKey, incidentID, now.UnixMilli())
	return err
}

// Lookup returns the incident a dedup key created, if any.
func (r *PagerDutyIncidentRepository) Lookup(ctx context.Context, orgID, dedupKey string) (string, bool, error) {
	var incidentID string
	err := r.db.QueryRowContext(ctx,
		`SELECT incident_id FROM pagerduty_incidents WHERE org_id = ? AND dedup_key = ?`,
		orgID, dedupKey).Scan(&incidentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return incidentID, incidentID != "", nil
}

// Forget drops the mapping once the incident is resolved.
func (r *PagerDutyIncidentRepository) Forget(ctx context.Context, orgID, dedupKey string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM pagerduty_incidents WHERE org_id = ? AND dedup_key = ?`, orgID, dedupKey)
	return err
}
