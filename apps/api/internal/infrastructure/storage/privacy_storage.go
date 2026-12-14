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
