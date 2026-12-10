package storage

import (
	"context"
	"database/sql"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/deviceasset"
)

// DeviceAssetRepository is the SQLite persistence for device-reported installed
// assets. One row per (device, kind): the latest verified install for that kind.
type DeviceAssetRepository struct {
	db *sql.DB
}

// NewDeviceAssetRepository builds the repository.
func NewDeviceAssetRepository(db *sql.DB) *DeviceAssetRepository {
	return &DeviceAssetRepository{db: db}
}

// Replace writes the device's full snapshot in one transaction.
func (r *DeviceAssetRepository) Replace(
	ctx context.Context,
	deviceID string,
	assets []deviceasset.Asset,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM device_assets WHERE device_id = ?`, deviceID); err != nil {
		return err
	}

	const insert = `
		INSERT INTO device_assets
			(device_id, kind, name, version, sha256, arch, state, installed_at, reported_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

	for _, a := range assets {
		if _, err := tx.ExecContext(
			ctx,
			insert,
			deviceID,
			a.Kind,
			a.Name,
			a.Version,
			a.SHA256,
			a.Arch,
			a.State,
			a.InstalledAt,
			a.ReportedAt,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// ListByDevice returns the stored snapshot, ordered by kind.
func (r *DeviceAssetRepository) ListByDevice(
	ctx context.Context,
	deviceID string,
) ([]deviceasset.Asset, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT kind, name, version, sha256, arch, state, installed_at, reported_at
		FROM device_assets
		WHERE device_id = ?
		ORDER BY kind`, deviceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []deviceasset.Asset
	for rows.Next() {
		var a deviceasset.Asset
		if err := rows.Scan(
			&a.Kind,
			&a.Name,
			&a.Version,
			&a.SHA256,
			&a.Arch,
			&a.State,
			&a.InstalledAt,
			&a.ReportedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}

	return out, rows.Err()
}

// AdoptionByOrganization counts installed devices per kind+digest and the total
// devices per kind, so the console can say "N installed, M behind".
func (r *DeviceAssetRepository) AdoptionByOrganization(
	ctx context.Context,
	organizationID string,
) ([]deviceasset.Adoption, error) {
	const byKindDigest = `
		SELECT da.kind, da.sha256, COUNT(*)
		FROM device_assets da
		JOIN devices d ON d.id = da.device_id
		WHERE d.organization_id = ? AND d.deregistered_at IS NULL
		GROUP BY da.kind, da.sha256`

	rows, err := r.db.QueryContext(ctx, byKindDigest, organizationID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]deviceasset.Adoption, 0)
	for rows.Next() {
		var a deviceasset.Adoption
		if scanErr := rows.Scan(&a.Kind, &a.SHA256, &a.Installed); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, rowsErr
	}

	const totalByKind = `
		SELECT da.kind, COUNT(*)
		FROM device_assets da
		JOIN devices d ON d.id = da.device_id
		WHERE d.organization_id = ? AND d.deregistered_at IS NULL
		GROUP BY da.kind`

	totalRows, err := r.db.QueryContext(ctx, totalByKind, organizationID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = totalRows.Close() }()

	totals := make(map[string]int)
	for totalRows.Next() {
		var kind string
		var total int
		if scanErr := totalRows.Scan(&kind, &total); scanErr != nil {
			return nil, scanErr
		}
		totals[kind] = total
	}
	if rowsErr := totalRows.Err(); rowsErr != nil {
		return nil, rowsErr
	}

	for i := range out {
		out[i].Total = totals[out[i].Kind]
		out[i].Behind = out[i].Total - out[i].Installed
	}

	return out, nil
}
