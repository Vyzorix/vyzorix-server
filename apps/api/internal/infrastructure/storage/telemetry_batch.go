package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/shared"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

// telemetryHotColumns is the compact row: the rollup inputs plus the scalar
// fields the latest/history views read directly. Everything else lives in the
// payload JSON, which keeps the row small at fleet scale.
var telemetryHotColumns = []struct{ column, key string }{
	{"id", "id"},
	{"device_id", "deviceId"},
	{"received_at", "receivedAt"},
	{"payload", "payload"},
	{"cpu_percent", "cpuPercent"},
	{"memory_percent", "memoryPercent"},
	{"app_heap_percent", "appHeapPercent"},
	{"battery_level", "batteryLevel"},
	{"battery_temp_c", "batteryTemperatureC"},
	{"thermal_temp", "thermalTemp"},
	{"network_rx_bps", "networkRxBps"},
	{"network_tx_bps", "networkTxBps"},
	{"network_utilization_percent", "networkUtilizationPercent"},
	{"container_rx_bps", "containerRxBps"},
	{"container_tx_bps", "containerTxBps"},
	{"risk_score", "riskScore"},
	{"risk_tier", "riskTier"},
	{"buffer_level", "bufferLevel"},
	{"uptime", "uptime"},
	{"thermal_status", "thermalStatus"},
	{"thermal_headroom", "thermalHeadroom"},
	{"storage_data_free_bytes", "storageDataFreeBytes"},
	{"storage_data_total_bytes", "storageDataTotalBytes"},
	{"storage_emulated_free_bytes", "storageEmulatedFreeBytes"},
	{"storage_emulated_total_bytes", "storageEmulatedTotalBytes"},
	{"cpu_available", "cpuAvailable"},
	{"load_available", "loadAvailable"},
	{"container_network_available", "containerNetworkAvailable"},
	{"selinux_available", "selinuxAvailable"},
	{"latitude", "latitude"},
	{"longitude", "longitude"},
	{"location_accuracy_m", "locationAccuracyM"},
	{"location_provider", "locationProvider"},
	{"location_at", "locationAt"},
	{"location_available", "locationAvailable"},
	{"location_country", "locationCountry"},
	{"location_area", "locationArea"},
}

var (
	telemetryInsertSQL     = buildTelemetryInsertSQL()
	telemetryJSONSQL       = buildTelemetryJSONInsertSQL()
	telemetryLatestJSONSQL = buildTelemetryLatestJSONUpsertSQL()
)

func questionMarks(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func buildTelemetryInsertSQL() string {
	cols := make([]string, len(telemetryHotColumns))
	for i, c := range telemetryHotColumns {
		cols[i] = c.column
	}
	return "INSERT OR IGNORE INTO telemetry(" + strings.Join(cols, ",") + ") VALUES(" + questionMarks(len(cols)) + ")"
}

func buildTelemetryJSONInsertSQL() string {
	cols := make([]string, len(telemetryHotColumns))
	exprs := make([]string, len(telemetryHotColumns))
	for i, c := range telemetryHotColumns {
		cols[i] = c.column
		exprs[i] = "json_extract(value,'$." + c.key + "')"
	}
	return "INSERT OR IGNORE INTO telemetry(" + strings.Join(cols, ",") + ") SELECT " + strings.Join(exprs, ",") + " FROM json_each(?)"
}

// telemetryLatestColumns is the latest-row shape, kept in sync with
// telemetryLatestUpsertSQL.
var telemetryLatestColumns = []struct{ column, key string }{
	{"device_id", "deviceId"},
	{"received_at", "receivedAt"},
	{"risk_score", "riskScore"},
	{"risk_tier", "riskTier"},
	{"cpu_percent", "cpuPercent"},
	{"memory_percent", "memoryPercent"},
	{"app_heap_percent", "appHeapPercent"},
	{"battery_level", "batteryLevel"},
	{"battery_temp_c", "batteryTemperatureC"},
	{"network_utilization_percent", "networkUtilizationPercent"},
	{"storage_data_free_bytes", "storageDataFreeBytes"},
	{"storage_data_total_bytes", "storageDataTotalBytes"},
	{"thermal_status", "thermalStatus"},
	{"cpu_available", "cpuAvailable"},
	{"load_available", "loadAvailable"},
	{"container_network_available", "containerNetworkAvailable"},
	{"selinux_available", "selinuxAvailable"},
}

func buildTelemetryLatestJSONUpsertSQL() string {
	cols := make([]string, len(telemetryLatestColumns))
	exprs := make([]string, len(telemetryLatestColumns))
	for i, c := range telemetryLatestColumns {
		cols[i] = c.column
		exprs[i] = "json_extract(value,'$." + c.key + "')"
	}
	return "INSERT INTO telemetry_latest(" + strings.Join(cols, ",") + ") SELECT " + strings.Join(exprs, ",") +
		" FROM json_each(?) ON CONFLICT(device_id) DO UPDATE SET " + telemetryLatestUpdateSet()
}

func telemetryLatestUpdateSet() string {
	parts := make([]string, 0, len(telemetryLatestColumns)-1)
	for _, c := range telemetryLatestColumns {
		if c.column == "device_id" {
			continue
		}
		parts = append(parts, c.column+"=excluded."+c.column)
	}
	return strings.Join(parts, ", ")
}

func telemetryPayload(raw []byte, frame telemetry.TelemetryFrame) string {
	if b, err := json.Marshal(frame); err == nil && len(b) > 2 {
		return string(b)
	}
	return string(raw)
}

func telemetryInsertArgs(id, deviceID string, now int64, payload string, frame telemetry.TelemetryFrame) []any {
	return []any{
		id, deviceID, now, payload,
		frame.CPUPct, frame.MemoryPct, frame.AppHeapPct,
		frame.BatteryLevel, frame.BatteryTempC, frame.ThermalTemp,
		frame.NetworkRxBps, frame.NetworkTxBps, frame.NetworkUtilizationPct,
		frame.ContainerRxBps, frame.ContainerTxBps,
		frame.RiskScore, frame.RiskTier, frame.BufferLevel, frame.Uptime,
		frame.ThermalStatus, frame.ThermalHeadroom,
		frame.StorageDataFreeBytes, frame.StorageDataTotalBytes,
		frame.StorageEmulatedFreeBytes, frame.StorageEmulatedTotalBytes,
		frame.CpuAvailable, frame.LoadAvailable, frame.ContainerNetworkAvailable, frame.SelinuxAvailable,
		frame.Latitude, frame.Longitude, frame.LocationAccuracyM, frame.LocationProvider,
		frame.LocationAt, frame.LocationAvailable, frame.LocationCountry, frame.LocationArea,
	}
}

func insertTelemetryRow(ctx context.Context, tx *sql.Tx, deviceID string, raw []byte, frame telemetry.TelemetryFrame) error {
	now := time.Now().UnixMilli()
	payload := telemetryPayload(raw, frame)
	_, err := tx.ExecContext(ctx, telemetryInsertSQL, telemetryInsertArgs(shared.GenerateID(), deviceID, now, payload, frame)...)
	return err
}

func telemetryJSONRow(id, deviceID string, now int64, payload string, frame telemetry.TelemetryFrame) map[string]any {
	return map[string]any{
		"id": id, "deviceId": deviceID, "receivedAt": now, "payload": payload,
		"cpuPercent": frame.CPUPct, "memoryPercent": frame.MemoryPct, "appHeapPercent": frame.AppHeapPct,
		"batteryLevel": frame.BatteryLevel, "batteryTemperatureC": frame.BatteryTempC, "thermalTemp": frame.ThermalTemp,
		"networkRxBps": frame.NetworkRxBps, "networkTxBps": frame.NetworkTxBps,
		"networkUtilizationPercent": frame.NetworkUtilizationPct,
		"containerRxBps":            frame.ContainerRxBps, "containerTxBps": frame.ContainerTxBps,
		"riskScore": frame.RiskScore, "riskTier": frame.RiskTier, "bufferLevel": frame.BufferLevel, "uptime": frame.Uptime,
		"thermalStatus": frame.ThermalStatus, "thermalHeadroom": frame.ThermalHeadroom,
		"storageDataFreeBytes": frame.StorageDataFreeBytes, "storageDataTotalBytes": frame.StorageDataTotalBytes,
		"storageEmulatedFreeBytes": frame.StorageEmulatedFreeBytes, "storageEmulatedTotalBytes": frame.StorageEmulatedTotalBytes,
		"cpuAvailable": frame.CpuAvailable, "loadAvailable": frame.LoadAvailable,
		"containerNetworkAvailable": frame.ContainerNetworkAvailable, "selinuxAvailable": frame.SelinuxAvailable,
		"latitude": frame.Latitude, "longitude": frame.Longitude, "locationAccuracyM": frame.LocationAccuracyM,
		"locationProvider": frame.LocationProvider, "locationAt": frame.LocationAt,
		"locationAvailable": frame.LocationAvailable, "locationCountry": frame.LocationCountry, "locationArea": frame.LocationArea,
	}
}

// SaveBatch persists many samples in one transaction. One commit per batch is the
// difference between ~200 rows/s and thousands; the per-row transaction in Save is
// the ingest bottleneck at fleet scale.
func (r *TelemetryRepository) SaveBatch(ctx context.Context, samples []telemetry.Sample) error {
	if len(samples) == 0 {
		return nil
	}

	if r.jsonBatch() {
		if err := r.saveBatchJSON(ctx, samples); err == nil {
			return nil
		} else if strings.Contains(strings.ToLower(err.Error()), "json") {
			// JSON1 is unavailable on this build/plan: stop trying it.
			r.disableJSONBatch()
		}
	}

	return r.saveBatchPrepared(ctx, samples)
}

// saveBatchJSON writes the whole batch with one json_each statement: one
// parameter, N rows, one round trip. Preferred on remote libSQL/Turso where a
// round trip dominates.
func (r *TelemetryRepository) saveBatchJSON(ctx context.Context, samples []telemetry.Sample) error {
	rows := make([]map[string]any, 0, len(samples))
	latest := make(map[string]telemetry.Sample, len(samples))
	now := time.Now().UnixMilli()

	for _, s := range samples {
		payload := telemetryPayload(s.Raw, s.Frame)
		rows = append(rows, telemetryJSONRow(shared.GenerateID(), s.DeviceID, now, payload, s.Frame))
		latest[s.DeviceID] = s
	}

	blob, err := json.Marshal(rows)
	if err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer SafeRollbackNoLog(tx)

	if _, err := tx.ExecContext(ctx, telemetryJSONSQL, string(blob)); err != nil {
		return err
	}
	if err := upsertTelemetryLatestBatch(ctx, tx, latest, now); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *TelemetryRepository) saveBatchPrepared(ctx context.Context, samples []telemetry.Sample) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer SafeRollbackNoLog(tx)

	stmt, err := tx.PrepareContext(ctx, telemetryInsertSQL)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()

	now := time.Now().UnixMilli()
	latest := make(map[string]telemetry.Sample, len(samples))

	for _, s := range samples {
		args := telemetryInsertArgs(shared.GenerateID(), s.DeviceID, now, telemetryPayload(s.Raw, s.Frame), s.Frame)
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return err
		}
		latest[s.DeviceID] = s
	}

	if err := upsertTelemetryLatestBatch(ctx, tx, latest, now); err != nil {
		return err
	}

	return tx.Commit()
}

const telemetryLatestUpsertSQL = `INSERT INTO telemetry_latest(device_id, received_at, risk_score, risk_tier, cpu_percent, memory_percent, app_heap_percent, battery_level, battery_temp_c, network_utilization_percent, storage_data_free_bytes, storage_data_total_bytes, thermal_status, cpu_available, load_available, container_network_available, selinux_available)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(device_id) DO UPDATE SET
 received_at=excluded.received_at, risk_score=excluded.risk_score, risk_tier=excluded.risk_tier,
 cpu_percent=excluded.cpu_percent, memory_percent=excluded.memory_percent, app_heap_percent=excluded.app_heap_percent,
 battery_level=excluded.battery_level, battery_temp_c=excluded.battery_temp_c,
 network_utilization_percent=excluded.network_utilization_percent,
 storage_data_free_bytes=excluded.storage_data_free_bytes, storage_data_total_bytes=excluded.storage_data_total_bytes,
 thermal_status=excluded.thermal_status, cpu_available=excluded.cpu_available, load_available=excluded.load_available,
 container_network_available=excluded.container_network_available, selinux_available=excluded.selinux_available`

func upsertTelemetryLatest(ctx context.Context, tx *sql.Tx, deviceID string, now int64, frame telemetry.TelemetryFrame) error {
	_, err := tx.ExecContext(ctx, telemetryLatestUpsertSQL,
		deviceID, now, frame.RiskScore, frame.RiskTier, frame.CPUPct, frame.MemoryPct, frame.AppHeapPct,
		frame.BatteryLevel, frame.BatteryTempC, frame.NetworkUtilizationPct,
		frame.StorageDataFreeBytes, frame.StorageDataTotalBytes, frame.ThermalStatus,
		frame.CpuAvailable, frame.LoadAvailable, frame.ContainerNetworkAvailable, frame.SelinuxAvailable,
	)

	return err
}

// upsertTelemetryLatestBatch writes one latest row per device in a single
// statement. The per-row upsert loop was the dominant cost of a flush at fleet
// scale; one json_each statement removes it.
func upsertTelemetryLatestBatch(ctx context.Context, tx *sql.Tx, latest map[string]telemetry.Sample, now int64) error {
	if len(latest) == 0 {
		return nil
	}

	rows := make([]map[string]any, 0, len(latest))
	for _, s := range latest {
		f := s.Frame
		rows = append(rows, map[string]any{
			"deviceId": s.DeviceID, "receivedAt": now,
			"riskScore": f.RiskScore, "riskTier": f.RiskTier,
			"cpuPercent": f.CPUPct, "memoryPercent": f.MemoryPct, "appHeapPercent": f.AppHeapPct,
			"batteryLevel": f.BatteryLevel, "batteryTemperatureC": f.BatteryTempC,
			"networkUtilizationPercent": f.NetworkUtilizationPct,
			"storageDataFreeBytes":      f.StorageDataFreeBytes, "storageDataTotalBytes": f.StorageDataTotalBytes,
			"thermalStatus": f.ThermalStatus,
			"cpuAvailable":  f.CpuAvailable, "loadAvailable": f.LoadAvailable,
			"containerNetworkAvailable": f.ContainerNetworkAvailable, "selinuxAvailable": f.SelinuxAvailable,
		})
	}

	blob, err := json.Marshal(rows)
	if err == nil {
		if _, execErr := tx.ExecContext(ctx, telemetryLatestJSONSQL, string(blob)); execErr == nil {
			return nil
		}
	}

	// JSON1 unavailable: fall back to the per-row upsert.
	for _, s := range latest {
		if err := upsertTelemetryLatest(ctx, tx, s.DeviceID, now, s.Frame); err != nil {
			return err
		}
	}
	return nil
}

// jsonBatchDisabled records databases whose JSON1 probe failed, so the writer
// does not pay for a failed attempt on every batch.
var jsonBatchDisabled sync.Map

func (r *TelemetryRepository) jsonBatch() bool {
	if _, disabled := jsonBatchDisabled.Load(r.db); disabled {
		return false
	}
	return r.preferJSON
}

func (r *TelemetryRepository) disableJSONBatch() {
	jsonBatchDisabled.Store(r.db, struct{}{})
}

// WithJSONBatch forces the json_each path on or off, for tests and callers that
// know the backend's JSON1 support.
func (r *TelemetryRepository) WithJSONBatch(enabled bool) *TelemetryRepository {
	r.preferJSON = enabled
	return r
}
