package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// RetentionRepository deletes aged rows for one organisation at a time.
//
// Every delete is scoped by organisation, because retention is a tenant
// boundary: an organisation's setting must never remove another organisation's
// data. Two of the three tables have no organisation column of their own
// (telemetry and device_logs are device-scoped), so those deletes join through
// devices. That join is the whole reason this lives in one place rather than
// being three ad-hoc DELETE statements at the call site.
type RetentionRepository struct {
	db     *sql.DB
	shards *ShardSet
}

// NewRetentionRepository creates a new RetentionRepository.
func NewRetentionRepository(db *sql.DB) *RetentionRepository {
	return &RetentionRepository{db: db}
}

// NewRetentionRepositoryWithShards routes telemetry deletes to the
// organisation's shard. Device logs and audit stay on the control database.
func NewRetentionRepositoryWithShards(db *sql.DB, shards *ShardSet) *RetentionRepository {
	return &RetentionRepository{db: db, shards: shards}
}

// OrganizationIDs returns every organisation that could have data to age out.
// Soft-deleted organisations are included: their rows are still stored, and a
// purge should not silently skip them.
func (r *RetentionRepository) OrganizationIDs(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id FROM organizations`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var ids []string

	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return ids, nil
}

// DeleteTelemetryBefore removes one organisation's telemetry older than cutoff.
func (r *RetentionRepository) deviceIDsForOrg(ctx context.Context, orgID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id FROM devices WHERE organization_id = ?`, orgID)
	if err != nil {
		return nil, fmt.Errorf("retention devices: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ids []string
	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr != nil {
			return nil, scanErr
		}
		ids = append(ids, id)
	}

	return ids, rows.Err()
}

func (r *RetentionRepository) deleteForOrgDevices(ctx context.Context, orgID, table, timeColumn string, cutoff time.Time) (int64, error) {
	if r.shards == nil || r.shards.Count <= 1 {
		return r.delete(ctx,
			"DELETE FROM "+table+" WHERE "+timeColumn+" < ? AND device_id IN (SELECT id FROM devices WHERE organization_id = ?)",
			cutoff.UnixMilli(), orgID)
	}

	ids, err := r.deviceIDsForOrg(ctx, orgID)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}

	shardDB := r.shards.DBForOrg(orgID)
	var total int64

	for start := 0; start < len(ids); start += 500 {
		end := start + 500
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, 0, len(chunk)+1)
		args = append(args, cutoff.UnixMilli())
		for _, id := range chunk {
			args = append(args, id)
		}

		res, execErr := shardDB.ExecContext(ctx,
			"DELETE FROM "+table+" WHERE "+timeColumn+" < ? AND device_id IN ("+placeholders+")", args...)
		if execErr != nil {
			return total, fmt.Errorf("retention delete: %w", execErr)
		}
		n, _ := res.RowsAffected()
		total += n
	}

	return total, nil
}

func (r *RetentionRepository) DeleteTelemetryBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error) {
	return r.deleteForOrgDevices(ctx, orgID, "telemetry", "received_at", cutoff)
}

// DeleteRollupsBefore removes the organisation's rollup rows older than cutoff
// from every tier, on the organisation's shard.
func (r *RetentionRepository) DeleteRollupsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error) {
	var total int64

	for _, table := range rollupTables {
		n, err := r.deleteForOrgDevices(ctx, orgID, table, "bucket_ts", cutoff)
		if err != nil {
			return total, err
		}
		total += n
	}

	return total, nil
}

// DeleteDeviceLogsBefore removes one organisation's device logs older than cutoff.
func (r *RetentionRepository) DeleteDeviceLogsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error) {
	return r.delete(ctx, `
		DELETE FROM device_logs
		WHERE timestamp < ?
		  AND device_id IN (SELECT id FROM devices WHERE organization_id = ?)
	`, cutoff.UnixMilli(), orgID)
}

// DeleteAuditLogsBefore removes one organisation's audit entries older than cutoff.
//
// It matches on org_id only. Rows written before org attribution existed have a
// NULL org_id and belong to no organisation, so they are left alone: guessing an
// owner for them could delete another tenant's trail.
func (r *RetentionRepository) DeleteAuditLogsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error) {
	return r.delete(ctx, `
		DELETE FROM audit_logs
		WHERE created_at < ? AND org_id = ?
	`, cutoff.UnixMilli(), orgID)
}

func (r *RetentionRepository) delete(ctx context.Context, query string, args ...any) (int64, error) {
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("retention delete: %w", err)
	}

	return result.RowsAffected()
}
