package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/google/uuid"
)

const privacyPreferencesKey = "privacy"

// PrivacyRepository stores member settings in user_settings.preferences.privacy.
type PrivacyRepository struct {
	db *sql.DB
}

func NewPrivacyRepository(db *sql.DB) *PrivacyRepository {
	return &PrivacyRepository{db: db}
}

func (r *PrivacyRepository) GetMember(ctx context.Context, userID string) (privacy.Settings, error) {
	var preferences sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT preferences FROM user_settings WHERE user_id = ?`, userID).Scan(&preferences)
	if errors.Is(err, sql.ErrNoRows) {
		return privacy.Settings{}.Normalise(), nil
	}
	if err != nil {
		return privacy.Settings{}, err
	}

	return decodePrivacy(preferences.String)
}

func (r *PrivacyRepository) GetMembers(ctx context.Context, userIDs []string) (map[string]privacy.Settings, error) {
	out := make(map[string]privacy.Settings, len(userIDs))
	ids := uniqueStrings(userIDs)
	if len(ids) == 0 {
		return out, nil
	}

	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT user_id, preferences FROM user_settings WHERE user_id IN (`+strings.Join(placeholders, ",")+`)`,
		args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var userID string
		var preferences sql.NullString
		if err := rows.Scan(&userID, &preferences); err != nil {
			return nil, err
		}
		settings, err := decodePrivacy(preferences.String)
		if err != nil {
			return nil, fmt.Errorf("privacy settings for %s: %w", userID, err)
		}
		out[userID] = settings
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

func (r *PrivacyRepository) SaveMember(ctx context.Context, userID string, settings privacy.Settings) error {
	var current sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT preferences FROM user_settings WHERE user_id = ?`, userID).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	preferences := map[string]json.RawMessage{}
	if current.Valid && strings.TrimSpace(current.String) != "" {
		if err := json.Unmarshal([]byte(current.String), &preferences); err != nil {
			return fmt.Errorf("existing preferences for %s are not valid JSON: %w", userID, err)
		}
	}

	encoded, err := json.Marshal(settings.Normalise())
	if err != nil {
		return err
	}
	preferences[privacyPreferencesKey] = encoded

	raw, err := json.Marshal(preferences)
	if err != nil {
		return err
	}

	now := time.Now().UnixMilli()
	_, err = r.db.ExecContext(ctx,
		`INSERT INTO user_settings (user_id, preferences, risk_warn, risk_crit, thermal_warn, thermal_crit,
		                            buffer_warn, buffer_crit, updated_at, created_at)
		 VALUES (?, ?, 70, 85, 45, 50, 30, 15, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET preferences = excluded.preferences,
		                                     updated_at = excluded.updated_at`,
		userID, string(raw), now, now)

	return err
}

func decodePrivacy(raw string) (privacy.Settings, error) {
	if strings.TrimSpace(raw) == "" {
		return privacy.Settings{}.Normalise(), nil
	}

	var preferences map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &preferences); err != nil {
		return privacy.Settings{}, err
	}

	encoded, ok := preferences[privacyPreferencesKey]
	if !ok {
		return privacy.Settings{}.Normalise(), nil
	}

	var settings privacy.Settings
	if err := json.Unmarshal(encoded, &settings); err != nil {
		return privacy.Settings{}, err
	}

	return settings.Normalise(), nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}

	return out
}

func (r *PrivacyRepository) RecordAccess(ctx context.Context, event privacy.AccessEvent) error {
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now()
	}

	_, err := r.db.ExecContext(ctx,
		`INSERT INTO privacy_access_events (id, org_id, subject_user_id, actor_user_id, actor_email, action, resource_type, resource_id, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.ID, event.OrgID, event.SubjectUserID, event.ActorUserID, event.ActorEmail,
		string(event.Action), event.ResourceType, event.ResourceID, event.CreatedAt.UnixMilli())

	return err
}

func (r *PrivacyRepository) ListAccess(ctx context.Context, orgID, subjectUserID string, limit int) ([]privacy.AccessEvent, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, org_id, subject_user_id, actor_user_id, actor_email, action, resource_type, resource_id, created_at
		 FROM privacy_access_events WHERE org_id = ? AND subject_user_id = ? ORDER BY created_at DESC LIMIT ?`,
		orgID, subjectUserID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]privacy.AccessEvent, 0, limit)
	for rows.Next() {
		var event privacy.AccessEvent
		var action string
		var createdAt int64
		if err := rows.Scan(&event.ID, &event.OrgID, &event.SubjectUserID, &event.ActorUserID,
			&event.ActorEmail, &action, &event.ResourceType, &event.ResourceID, &createdAt); err != nil {
			return nil, err
		}
		event.Action = privacy.AccessAction(action)
		event.CreatedAt = time.UnixMilli(createdAt)
		out = append(out, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

// CreateErasure stores a member's erasure request.
func (r *PrivacyRepository) CreateErasure(ctx context.Context, request *privacy.ErasureRequest) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO privacy_erasure_requests (id, org_id, user_id, reason, status, resolution, requested_at, processed_by, processed_at)
VALUES (?, ?, ?, ?, ?, '', ?, '', NULL)`,
		request.ID, request.OrgID, request.UserID, request.Reason, string(request.Status), request.RequestedAt.UnixMilli())

	return err
}

func scanErasure(row interface{ Scan(...any) error }) (*privacy.ErasureRequest, error) {
	var (
		request     privacy.ErasureRequest
		status      string
		requestedAt int64
		processedAt sql.NullInt64
	)
	if err := row.Scan(&request.ID, &request.OrgID, &request.UserID, &request.Reason, &status,
		&request.Resolution, &requestedAt, &request.ProcessedBy, &processedAt); err != nil {
		return nil, err
	}
	request.Status = privacy.ErasureStatus(status)
	request.RequestedAt = time.UnixMilli(requestedAt)
	if processedAt.Valid {
		t := time.UnixMilli(processedAt.Int64)
		request.ProcessedAt = &t
	}

	return &request, nil
}

const erasureColumns = `id, org_id, user_id, reason, status, resolution, requested_at, processed_by, processed_at`

// OpenErasure returns the member's pending request, or nil.
func (r *PrivacyRepository) OpenErasure(ctx context.Context, orgID, userID string) (*privacy.ErasureRequest, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+erasureColumns+`
FROM privacy_erasure_requests WHERE org_id = ? AND user_id = ? AND status = 'pending'
ORDER BY requested_at DESC LIMIT 1`, orgID, userID)
	request, err := scanErasure(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return request, err
}

// ListErasureByUser returns the member's own requests.
func (r *PrivacyRepository) ListErasureByUser(ctx context.Context, orgID, userID string, limit int) ([]*privacy.ErasureRequest, error) {
	return r.listErasure(ctx, `SELECT `+erasureColumns+`
FROM privacy_erasure_requests WHERE org_id = ? AND user_id = ?
ORDER BY requested_at DESC LIMIT ?`, orgID, userID, limit)
}

// ListErasureByOrg returns an organisation's requests, optionally by status.
func (r *PrivacyRepository) ListErasureByOrg(ctx context.Context, orgID, status string, limit int) ([]*privacy.ErasureRequest, error) {
	if status == "" {
		return r.listErasure(ctx, `SELECT `+erasureColumns+`
FROM privacy_erasure_requests WHERE org_id = ?
ORDER BY requested_at DESC LIMIT ?`, orgID, limit)
	}

	return r.listErasure(ctx, `SELECT `+erasureColumns+`
FROM privacy_erasure_requests WHERE org_id = ? AND status = ?
ORDER BY requested_at DESC LIMIT ?`, orgID, status, limit)
}

func (r *PrivacyRepository) listErasure(ctx context.Context, query string, args ...any) ([]*privacy.ErasureRequest, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*privacy.ErasureRequest
	for rows.Next() {
		request, err := scanErasure(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, request)
	}

	return out, rows.Err()
}

// FindErasure returns one request by id.
func (r *PrivacyRepository) FindErasure(ctx context.Context, id string) (*privacy.ErasureRequest, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+erasureColumns+` FROM privacy_erasure_requests WHERE id = ?`, id)
	request, err := scanErasure(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return request, err
}

// ResolveErasure marks a pending request resolved. It reports false when the
// request is missing, belongs to another organisation, or is no longer pending.
func (r *PrivacyRepository) ResolveErasure(ctx context.Context, id, orgID, resolverID, status, resolution string, at time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE privacy_erasure_requests
SET status = ?, resolution = ?, processed_by = ?, processed_at = ?
WHERE id = ? AND org_id = ? AND status = 'pending'`,
		status, resolution, resolverID, at.UnixMilli(), id, orgID)
	if err != nil {
		return false, err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}

// RecentUnmask reports whether the administrator already produced an unmask
// event for this device since the cutoff.
func (r *PrivacyRepository) RecentUnmask(ctx context.Context, orgID, actorID, deviceID string, since time.Time) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx, `
SELECT 1 FROM privacy_access_events
WHERE org_id = ? AND actor_user_id = ? AND resource_id = ? AND action = 'unmask_device' AND created_at >= ?
LIMIT 1`, orgID, actorID, deviceID, since.UnixMilli()).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return true, nil
}

// AnonymiseAccessActorEmail clears the subject's email wherever they appear as
// an actor in the organisation's access log.
func (r *PrivacyRepository) AnonymiseAccessActorEmail(ctx context.Context, orgID, userID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE privacy_access_events SET actor_email = '' WHERE org_id = ? AND actor_user_id = ?`,
		orgID, userID)

	return err
}

// AnonymiseErasureReason clears the free-text reason on a member's erasure
// requests in one organisation. The request record stays, so the queue and the
// outcome are still auditable; only the member's own words go.
func (r *PrivacyRepository) AnonymiseErasureReason(ctx context.Context, orgID, userID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE privacy_erasure_requests SET reason = '' WHERE org_id = ? AND user_id = ?`,
		orgID, userID)

	return err
}

// DeleteAccessForSubject removes the subject's own access-transparency log.
func (r *PrivacyRepository) DeleteAccessForSubject(ctx context.Context, orgID, subjectUserID string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM privacy_access_events WHERE org_id = ? AND subject_user_id = ?`,
		orgID, subjectUserID)

	return err
}
