package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// HostedAppSettings is the per-app settings the console can change.
type HostedAppSettings struct {
	UpdatedAt     time.Time
	DeviceID      string
	App           string
	EnvApplyMode  string
	EnvStepUpMode string
}

// HostedAppRepository stores per-app settings and plain env overrides.
//
// The live app state and event timeline are read from the device on demand, so
// this repository deliberately owns only the server-side settings and overrides.
type HostedAppRepository struct {
	db *sql.DB
}

// NewHostedAppRepository creates the repository.
func NewHostedAppRepository(db *sql.DB) *HostedAppRepository {
	return &HostedAppRepository{db: db}
}

// Defaults returns the server defaults for an app with no stored settings.
func Defaults(deviceID, app string) *HostedAppSettings {
	return &HostedAppSettings{
		DeviceID:      deviceID,
		App:           app,
		EnvApplyMode:  "restart",
		EnvStepUpMode: "deploy_policy",
	}
}

// GetSettings returns the stored settings, or the defaults when none are stored.
func (r *HostedAppRepository) GetSettings(ctx context.Context, deviceID, app string) (*HostedAppSettings, error) {
	var (
		apply string
		step  string
		at    int64
	)

	err := r.db.QueryRowContext(ctx, `
		SELECT env_apply_mode, env_step_up_mode, updated_at
		FROM device_app_settings WHERE device_id = ? AND app = ?`,
		deviceID, app,
	).Scan(&apply, &step, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return Defaults(deviceID, app), nil
	}
	if err != nil {
		return nil, err
	}

	return &HostedAppSettings{
		DeviceID:      deviceID,
		App:           app,
		EnvApplyMode:  apply,
		EnvStepUpMode: step,
		UpdatedAt:     time.UnixMilli(at),
	}, nil
}

// SaveSettings upserts the settings.
func (r *HostedAppRepository) SaveSettings(ctx context.Context, settings *HostedAppSettings) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO device_app_settings (device_id, app, env_apply_mode, env_step_up_mode, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(device_id, app) DO UPDATE SET
			env_apply_mode = excluded.env_apply_mode,
			env_step_up_mode = excluded.env_step_up_mode,
			updated_at = excluded.updated_at`,
		settings.DeviceID, settings.App, settings.EnvApplyMode, settings.EnvStepUpMode,
		time.Now().UnixMilli(),
	)

	return err
}

// ListEnvOverrides returns the plain env overrides for one app.
func (r *HostedAppRepository) ListEnvOverrides(ctx context.Context, deviceID, app string) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT key, value FROM device_app_env_overrides
		WHERE device_id = ? AND app = ? ORDER BY key`,
		deviceID, app,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		out[key] = value
	}

	return out, rows.Err()
}

// EnvOverridesForDevice returns every plain env override for a device, grouped by
// app. It feeds the config delivery path, which merges them into the signed
// document so a runtime env change survives the next config apply.
func (r *HostedAppRepository) EnvOverridesForDevice(ctx context.Context, deviceID string) (map[string]map[string]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT app, key, value FROM device_app_env_overrides
		WHERE device_id = ? ORDER BY app, key`,
		deviceID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := map[string]map[string]string{}
	for rows.Next() {
		var app, key, value string
		if err := rows.Scan(&app, &key, &value); err != nil {
			return nil, err
		}
		if out[app] == nil {
			out[app] = map[string]string{}
		}
		out[app][key] = value
	}

	return out, rows.Err()
}

// SetEnvOverride upserts one plain env override.
func (r *HostedAppRepository) SetEnvOverride(ctx context.Context, deviceID, app, key, value string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO device_app_env_overrides (device_id, app, key, value, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(device_id, app, key) DO UPDATE SET
			value = excluded.value,
			updated_at = excluded.updated_at`,
		deviceID, app, key, value, time.Now().UnixMilli(),
	)

	return err
}

// DeleteEnvOverride removes one plain env override.
func (r *HostedAppRepository) DeleteEnvOverride(ctx context.Context, deviceID, app, key string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM device_app_env_overrides WHERE device_id = ? AND app = ? AND key = ?`,
		deviceID, app, key,
	)

	return err
}
