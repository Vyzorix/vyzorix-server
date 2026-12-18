package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/transaction"
)

// Ensure TelemetryRepository implements telemetry.Repository.
var _ telemetry.Repository = (*TelemetryRepository)(nil)

// TelemetryRepository implements telemetry.Repository using SQLite.
type TelemetryRepository struct {
	db *sql.DB
	// preferJSON uses the json_each batch path. It is on for remote libSQL
	// (Turso), where one round trip per batch dominates, and can be forced for
	// tests with WithJSONBatch.
	preferJSON bool
}

// NewTelemetryRepository creates a new TelemetryRepository.
func NewTelemetryRepository(db *sql.DB) *TelemetryRepository {
	useJSON := strings.Contains(fmt.Sprintf("%T", db.Driver()), "libsql")
	return &TelemetryRepository{db: db, preferJSON: useJSON}
}

// getQuerier returns the transaction from context if available, otherwise the db.
func (r *TelemetryRepository) getQuerier(ctx context.Context) Querier {
	if tx, ok := transaction.TxFromContext(ctx); ok {
		return tx
	}
	return instrumentQuerier(r.db)
}

// queryRow is a helper that uses transaction-aware querier.
func (r *TelemetryRepository) queryRow(ctx context.Context, query string, args ...interface{}) *sql.Row {
	return r.getQuerier(ctx).QueryRowContext(ctx, query, args...)
}

// queryRows is a helper that uses transaction-aware querier.
func (r *TelemetryRepository) queryRows(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	return r.getQuerier(ctx).QueryContext(ctx, query, args...)
}

// exec is a helper that uses transaction-aware querier.
func (r *TelemetryRepository) exec(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	return r.getQuerier(ctx).ExecContext(ctx, query, args...)
}

// Save saves a telemetry frame for a device. The row is compact: the hot
// rollup columns plus a payload holding the full frame JSON.
func (r *TelemetryRepository) Save(ctx context.Context, deviceID string, raw []byte, frame telemetry.TelemetryFrame) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer SafeRollbackNoLog(tx)

	if err := insertTelemetryRow(ctx, tx, deviceID, raw, frame); err != nil {
		return err
	}
	if err := upsertTelemetryLatest(ctx, tx, deviceID, time.Now().UnixMilli(), frame); err != nil {
		return err
	}

	return tx.Commit()
}

// PruneDeviceTelemetry removes old telemetry entries for a specific device,.
// keeping only the latest maxEntries. This is called by a background job.

func (r *TelemetryRepository) PruneDeviceTelemetry(ctx context.Context, deviceID string, maxEntries int) error {
	if maxEntries <= 0 {
		maxEntries = 500 // Default per-device limit.
	}

	_, err := r.exec(ctx,
		`DELETE FROM telemetry WHERE device_id = ? AND id NOT IN (
			SELECT id FROM telemetry WHERE device_id = ? ORDER BY received_at DESC LIMIT ?
		)`,
		deviceID, deviceID, maxEntries,
	)
	return err
}

// PruneAllDevices iterates over all devices and prunes their telemetry.
// This should be called by a background job to avoid blocking INSERTs.
func (r *TelemetryRepository) PruneAllDevices(ctx context.Context, maxEntriesPerDevice int) error {
	if maxEntriesPerDevice <= 0 {
		maxEntriesPerDevice = 500
	}

	// Get all unique device IDs.
	rows, err := r.queryRows(ctx, `SELECT DISTINCT device_id FROM telemetry`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var deviceID string
		if err := rows.Scan(&deviceID); err != nil {
			continue
		}
		// Prune each device (ignore errors for individual devices).
		_ = r.PruneDeviceTelemetry(ctx, deviceID, maxEntriesPerDevice)
	}

	return rows.Err()
}

// List retrieves telemetry entries for a device with pagination. The row's
// payload is the full frame JSON, so the entry is reconstructed by decoding it;
// rows written before the compact payload fall back to frame_data.
func (r *TelemetryRepository) List(ctx context.Context, deviceID string, limit int) ([]telemetry.TelemetryEntry, error) {
	return r.listEntries(ctx,
		`SELECT id, device_id, received_at, COALESCE(NULLIF(payload, ''), frame_data)
 FROM telemetry WHERE device_id = ? ORDER BY received_at DESC LIMIT ?`,
		deviceID, clampTelemetryLimit(limit))
}

// ListSince retrieves telemetry entries since a given timestamp.
func (r *TelemetryRepository) ListSince(ctx context.Context, deviceID string, sinceTimestamp int64, limit int) ([]telemetry.TelemetryEntry, error) {
	return r.listEntries(ctx,
		`SELECT id, device_id, received_at, COALESCE(NULLIF(payload, ''), frame_data)
 FROM telemetry WHERE device_id = ? AND received_at > ? ORDER BY received_at DESC LIMIT ?`,
		deviceID, sinceTimestamp, clampTelemetryLimit(limit))
}

func clampTelemetryLimit(limit int) int {
	if limit <= 0 {
		return 100
	}
	if limit > 5000 {
		return 5000
	}
	return limit
}

func (r *TelemetryRepository) listEntries(ctx context.Context, query string, args ...any) ([]telemetry.TelemetryEntry, error) {
	rows, err := r.queryRows(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var entries []telemetry.TelemetryEntry

	for rows.Next() {
		var e telemetry.TelemetryEntry
		var receivedAt int64
		var payload sql.NullString

		if err := rows.Scan(&e.ID, &e.DeviceID, &receivedAt, &payload); err != nil {
			return nil, err
		}
		id, deviceID := e.ID, e.DeviceID
		if payload.Valid && payload.String != "" {
			_ = json.Unmarshal([]byte(payload.String), &e)
		}
		e.ID = id
		e.DeviceID = deviceID
		e.Payload = payload.String
		e.ReceivedAt = time.UnixMilli(receivedAt).UTC()
		entries = append(entries, e)
	}

	return entries, rows.Err()
}

// Count returns the number of telemetry entries for a device.
func (r *TelemetryRepository) Count(ctx context.Context, deviceID string) (int, error) {
	var count int
	err := r.queryRow(ctx,
		`SELECT COUNT(*) FROM telemetry WHERE device_id = ?`,
		deviceID,
	).Scan(&count)

	return count, err
}

// DeleteOlderThan removes telemetry entries older than the given timestamp.
func (r *TelemetryRepository) DeleteOlderThan(ctx context.Context, olderThanTimestamp int64) (int64, error) {
	result, err := r.exec(ctx,
		`DELETE FROM telemetry WHERE received_at < ?`,
		olderThanTimestamp,
	)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// DeleteByDeviceIDs deletes all telemetry entries for the given device IDs.
// This is used during organization deletion.
func (r *TelemetryRepository) DeleteByDeviceIDs(ctx context.Context, deviceIDs []string) (int64, error) {
	if len(deviceIDs) == 0 {
		return 0, nil
	}

	tables := []string{"telemetry", "telemetry_latest"}
	for _, table := range rollupTables {
		tables = append(tables, table)
	}

	var total int64

	for start := 0; start < len(deviceIDs); start += 500 {
		end := start + 500
		if end > len(deviceIDs) {
			end = len(deviceIDs)
		}
		chunk := deviceIDs[start:end]

		placeholders := make([]string, len(chunk))
		args := make([]interface{}, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}

		for _, table := range tables {
			query := fmt.Sprintf(`DELETE FROM %s WHERE device_id IN (%s)`, table, strings.Join(placeholders, ","))
			res, err := r.exec(ctx, query, args...)
			if err != nil {
				return total, err
			}
			if table == "telemetry" {
				n, _ := res.RowsAffected()
				total += n
			}
		}
	}

	return total, nil
}

// LatestByOrganization returns one row per device in the organization with the
// device's latest telemetry sample. Devices without telemetry are included with
// zeros and HasTelemetry=false, so the estate table can show them.
func (r *TelemetryRepository) LatestByOrganization(ctx context.Context, orgID string) ([]telemetry.EstateSample, error) {
	rows, err := r.queryRows(ctx, `
SELECT d.id, COALESCE(d.device_name, ''), COALESCE(d.model, ''), COALESCE(d.device_class, ''),
COALESCE(d.online, 0), COALESCE(d.last_seen, 0),
COALESCE(t.risk_score, 0), COALESCE(t.risk_tier, ''),
COALESCE(t.cpu_percent, 0), COALESCE(t.memory_percent, 0), COALESCE(t.app_heap_percent, 0),
COALESCE(t.battery_level, 0), COALESCE(t.battery_temp_c, 0), COALESCE(t.network_utilization_percent, 0),
COALESCE(t.storage_data_free_bytes, 0), COALESCE(t.storage_data_total_bytes, 0),
COALESCE(t.thermal_status, 0),
COALESCE(t.cpu_available, 0), COALESCE(t.load_available, 0),
COALESCE(t.container_network_available, 0), COALESCE(t.selinux_available, 0),
COALESCE(t.received_at, 0)
FROM devices d
LEFT JOIN telemetry t ON t.id = (
SELECT id FROM telemetry WHERE device_id = d.id ORDER BY received_at DESC LIMIT 1
)
WHERE d.organization_id = ? AND d.deregistered_at IS NULL
ORDER BY d.device_name ASC, d.id ASC`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []telemetry.EstateSample
	for rows.Next() {
		var s telemetry.EstateSample
		var online, cpuAvail, loadAvail, containerAvail, selinuxAvail int
		if err := rows.Scan(
			&s.DeviceID, &s.Name, &s.Model, &s.DeviceClass,
			&online, &s.LastSeen,
			&s.RiskScore, &s.RiskTier,
			&s.CPUPct, &s.MemoryPct, &s.AppHeapPct,
			&s.BatteryLevel, &s.BatteryTempC, &s.NetworkUtilizationPct,
			&s.StorageDataFreeBytes, &s.StorageDataTotalBytes,
			&s.ThermalStatus,
			&cpuAvail, &loadAvail, &containerAvail, &selinuxAvail,
			&s.ReceivedAt,
		); err != nil {
			return nil, err
		}
		s.Online = online != 0
		s.CPUPctAvailable = cpuAvail != 0
		s.LoadAvailable = loadAvail != 0
		s.ContainerNetworkAvailable = containerAvail != 0
		s.SelinuxAvailable = selinuxAvail != 0
		s.HasTelemetry = s.ReceivedAt > 0
		out = append(out, s)
	}
	return out, rows.Err()
}

// DeleteByDevice removes every telemetry sample for a device.
func (r *TelemetryRepository) DeleteByDevice(ctx context.Context, deviceID string) (int64, error) {
	res, err := r.exec(ctx, `DELETE FROM telemetry WHERE device_id = ?`, deviceID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()

	if _, err := r.exec(ctx, `DELETE FROM telemetry_latest WHERE device_id = ?`, deviceID); err != nil {
		return n, err
	}
	for _, table := range rollupTables {
		if _, err := r.exec(ctx, "DELETE FROM "+table+" WHERE device_id = ?", deviceID); err != nil {
			return n, err
		}
	}

	return n, nil
}

// RollupSeries serves an aggregated series from one rollup tier.
func (r *TelemetryRepository) RollupSeries(ctx context.Context, deviceID string, from, to int64, tier string) ([]telemetry.TelemetryEntry, error) {
	table, ok := rollupTables[tier]
	if !ok {
		table = rollupTables["1m"]
	}

	rows, err := r.queryRows(ctx,
		"SELECT bucket_ts, sample_count, cpu_avg, mem_avg, battery_last, temp_max, net_rx_sum, net_tx_sum FROM "+table+
			" WHERE device_id = ? AND bucket_ts >= ? AND bucket_ts < ? ORDER BY bucket_ts ASC",
		deviceID, from, to)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []telemetry.TelemetryEntry

	for rows.Next() {
		var bucket int64
		var sampleCount, battery int
		var cpu, mem, temp float64
		var rx, tx int64

		if scanErr := rows.Scan(&bucket, &sampleCount, &cpu, &mem, &battery, &temp, &rx, &tx); scanErr != nil {
			return nil, scanErr
		}

		e := telemetry.TelemetryEntry{
			DeviceID:     deviceID,
			ReceivedAt:   time.UnixMilli(bucket),
			CPUPct:       cpu,
			MemoryPct:    mem,
			BatteryLevel: battery,
			ThermalTemp:  temp,
		}
		if sampleCount > 0 {
			e.NetworkRxBps = rx / int64(sampleCount)
			e.NetworkTxBps = tx / int64(sampleCount)
		}

		if payload, marshalErr := json.Marshal(map[string]any{
			"type": "telemetry", "rollup": tier, "sampleCount": sampleCount,
			"cpuPercent": cpu, "memoryPercent": mem, "batteryLevel": battery,
			"thermalTemp": temp, "networkRxBps": e.NetworkRxBps, "networkTxBps": e.NetworkTxBps,
		}); marshalErr == nil {
			e.Payload = string(payload)
		}

		out = append(out, e)
	}

	return out, rows.Err()
}
