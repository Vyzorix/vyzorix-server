package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/shared"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/transaction"
)

// Ensure TelemetryRepository implements telemetry.Repository.
var _ telemetry.Repository = (*TelemetryRepository)(nil)

// TelemetryRepository implements telemetry.Repository using SQLite.
type TelemetryRepository struct {
	db *sql.DB
}

// NewTelemetryRepository creates a new TelemetryRepository.
func NewTelemetryRepository(db *sql.DB) *TelemetryRepository {
	return &TelemetryRepository{db: db}
}

// getQuerier returns the transaction from context if available, otherwise the db.
func (r *TelemetryRepository) getQuerier(ctx context.Context) Querier {
	if tx, ok := transaction.TxFromContext(ctx); ok {
		return tx
	}
	return r.db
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

// Save saves a telemetry frame for a device.

// to avoid O(N) DELETE on every INSERT and to make retention per-device.
func (r *TelemetryRepository) Save(ctx context.Context, deviceID string, raw []byte, frame telemetry.TelemetryFrame) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer SafeRollbackNoLog(tx)

	// Generate UUIDv7 for the telemetry entry.
	telemetryID := shared.GenerateID()

	now := time.Now().UnixMilli()

	// Use uptime from frame if available, otherwise 0.
	uptime := frame.Uptime
	if uptime == 0 {
		uptime = 0 // Default to 0 if not provided.
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO telemetry(id, device_id, received_at, frame_data, risk_score, buffer_level, thermal_temp, uptime,
			cpu_percent, memory_percent, app_heap_percent, battery_level, battery_temp_c,
			network_rx_bps, network_tx_bps, network_utilization_percent, container_rx_bps, container_tx_bps, risk_tier,
			thermal_status,
			thermal_headroom,
			storage_data_free_bytes,
			storage_data_total_bytes,
			storage_emulated_free_bytes,
			storage_emulated_total_bytes,
			power_save_mode,
			device_idle_mode,
			interactive,
			display_width_px,
			display_height_px,
			display_density_dpi,
			display_refresh_rate_hz,
			low_ram_device,
			device_locked,
			root_detected,
			selinux_enforcing,
			emulator,
			battery_plugged,
			battery_technology,
			battery_charge_counter_uah,
			battery_energy_counter_nwh,
			memory_cached_bytes,
			memory_buffers_bytes,
			memory_slab_bytes,
			memory_dirty_bytes,
			memory_writeback_bytes,
			gc_count,
			gc_time_ms,
			pss_bytes,
			rss_bytes,
			thread_count,
			process_read_bytes,
			process_write_bytes,
			network_metered,
			wifi_rssi_dbm,
			wifi_frequency_mhz,
			app_storage_available,
			uid_network_available,
			uid_network_rx_bytes,
			uid_network_tx_bytes,
			installed_apps_available,
			installed_app_count,
			wifi_identity_available,
			wifi_ssid,
			wifi_bssid,
			ip_addresses,
			dns_servers,
			cpu_available, load_available, container_network_available, selinux_available,
					latitude, longitude, location_accuracy_m, location_provider, location_at, location_available, location_country, location_area)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		telemetryID, deviceID, now, string(raw), frame.RiskScore, frame.BufferLevel, frame.ThermalTemp, uptime,
		frame.CPUPct, frame.MemoryPct, frame.AppHeapPct, frame.BatteryLevel, frame.BatteryTempC,
		frame.NetworkRxBps, frame.NetworkTxBps, frame.NetworkUtilizationPct, frame.ContainerRxBps, frame.ContainerTxBps, frame.RiskTier,
		frame.ThermalStatus, frame.ThermalHeadroom, frame.StorageDataFreeBytes, frame.StorageDataTotalBytes, frame.StorageEmulatedFreeBytes, frame.StorageEmulatedTotalBytes, frame.PowerSaveMode, frame.DeviceIdleMode, frame.Interactive, frame.DisplayWidthPx, frame.DisplayHeightPx, frame.DisplayDensityDpi, frame.DisplayRefreshRateHz, frame.LowRamDevice, frame.DeviceLocked, frame.RootDetected, frame.SELinuxEnforcing, frame.Emulator, frame.BatteryPlugged, frame.BatteryTechnology, frame.BatteryChargeCounterUah, frame.BatteryEnergyCounterNwh, frame.MemoryCachedBytes, frame.MemoryBuffersBytes, frame.MemorySlabBytes, frame.MemoryDirtyBytes, frame.MemoryWritebackBytes, frame.GCCount, frame.GCTimeMs, frame.PSSBytes, frame.RSSBytes, frame.ThreadCount, frame.ProcessReadBytes, frame.ProcessWriteBytes, frame.NetworkMetered, frame.WifiRssiDbm, frame.WifiFrequencyMhz, frame.AppStorageAvailable, frame.UIDNetworkAvailable, frame.UIDNetworkRxBytes, frame.UIDNetworkTxBytes, frame.InstalledAppsAvailable, frame.InstalledAppCount, frame.WifiIdentityAvailable, frame.WifiSsid, frame.WifiBssid, frame.IPAddresses, frame.DNSServers, frame.CpuAvailable, frame.LoadAvailable, frame.ContainerNetworkAvailable, frame.SelinuxAvailable, frame.Latitude, frame.Longitude, frame.LocationAccuracyM, frame.LocationProvider, frame.LocationAt, frame.LocationAvailable, frame.LocationCountry, frame.LocationArea,
	)
	if err != nil {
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

// List retrieves telemetry entries for a device with pagination.
func (r *TelemetryRepository) List(ctx context.Context, deviceID string, limit int) ([]telemetry.TelemetryEntry, error) {
	if limit <= 0 {
		limit = 100
	}

	if limit > 5000 {
		limit = 5000
	}

	rows, err := r.queryRows(ctx,
		`SELECT id, device_id, received_at, frame_data, risk_score, buffer_level, thermal_temp, COALESCE(uptime, 0),
                        COALESCE(cpu_percent, 0), COALESCE(memory_percent, 0), COALESCE(app_heap_percent, 0),
                        COALESCE(battery_level, 0), COALESCE(battery_temp_c, 0),
                        COALESCE(network_rx_bps, 0), COALESCE(network_tx_bps, 0), COALESCE(network_utilization_percent, 0),
                        COALESCE(container_rx_bps, 0), COALESCE(container_tx_bps, 0), COALESCE(risk_tier, ''),
			COALESCE(thermal_status, 0),
			COALESCE(thermal_headroom, 0),
			COALESCE(storage_data_free_bytes, 0),
			COALESCE(storage_data_total_bytes, 0),
			COALESCE(storage_emulated_free_bytes, 0),
			COALESCE(storage_emulated_total_bytes, 0),
			COALESCE(power_save_mode, 0),
			COALESCE(device_idle_mode, 0),
			COALESCE(interactive, 0),
			COALESCE(display_width_px, 0),
			COALESCE(display_height_px, 0),
			COALESCE(display_density_dpi, 0),
			COALESCE(display_refresh_rate_hz, 0),
			COALESCE(low_ram_device, 0),
			COALESCE(device_locked, 0),
			COALESCE(root_detected, 0),
			COALESCE(selinux_enforcing, 0),
			COALESCE(emulator, 0),
			COALESCE(battery_plugged, ''),
			COALESCE(battery_technology, ''),
			COALESCE(battery_charge_counter_uah, 0),
			COALESCE(battery_energy_counter_nwh, 0),
			COALESCE(memory_cached_bytes, 0),
			COALESCE(memory_buffers_bytes, 0),
			COALESCE(memory_slab_bytes, 0),
			COALESCE(memory_dirty_bytes, 0),
			COALESCE(memory_writeback_bytes, 0),
			COALESCE(gc_count, 0),
			COALESCE(gc_time_ms, 0),
			COALESCE(pss_bytes, 0),
			COALESCE(rss_bytes, 0),
			COALESCE(thread_count, 0),
			COALESCE(process_read_bytes, 0),
			COALESCE(process_write_bytes, 0),
			COALESCE(network_metered, 0),
			COALESCE(wifi_rssi_dbm, 0),
			COALESCE(wifi_frequency_mhz, 0),
			COALESCE(app_storage_available, 0),
			COALESCE(uid_network_available, 0),
			COALESCE(uid_network_rx_bytes, 0),
			COALESCE(uid_network_tx_bytes, 0),
			COALESCE(installed_apps_available, 0),
			COALESCE(installed_app_count, 0),
			COALESCE(wifi_identity_available, 0),
			COALESCE(wifi_ssid, ''),
			COALESCE(wifi_bssid, ''),
			COALESCE(ip_addresses, ''),
			COALESCE(dns_servers, ''),
			COALESCE(cpu_available, 0),
			COALESCE(load_available, 0),
			COALESCE(container_network_available, 0),
			COALESCE(selinux_available, 0),
			COALESCE(latitude, 0), COALESCE(longitude, 0), COALESCE(location_accuracy_m, 0),
			COALESCE(location_provider, ''), COALESCE(location_at, 0), COALESCE(location_available, 0),
			COALESCE(location_country, ''), COALESCE(location_area, '') 
		 FROM telemetry WHERE device_id = ? ORDER BY received_at DESC LIMIT ?`,
		deviceID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var entries []telemetry.TelemetryEntry

	for rows.Next() {
		var e telemetry.TelemetryEntry

		var receivedAt int64
		var b6, b7, b8, b13, b14, b15, b16, b17, b34, b37, b38, b41, b43 int
		var avail0, avail1, avail2, avail3 int
		var locAvail0 int
		if err := rows.Scan(&e.ID, &e.DeviceID, &receivedAt, &e.Payload, &e.RiskScore, &e.BufferLevel, &e.ThermalTemp, &e.Uptime,
			&e.CPUPct, &e.MemoryPct, &e.AppHeapPct, &e.BatteryLevel, &e.BatteryTempC,
			&e.NetworkRxBps, &e.NetworkTxBps, &e.NetworkUtilizationPct, &e.ContainerRxBps, &e.ContainerTxBps, &e.RiskTier,
			&e.ThermalStatus, &e.ThermalHeadroom, &e.StorageDataFreeBytes, &e.StorageDataTotalBytes, &e.StorageEmulatedFreeBytes, &e.StorageEmulatedTotalBytes, &b6, &b7, &b8, &e.DisplayWidthPx, &e.DisplayHeightPx, &e.DisplayDensityDpi, &e.DisplayRefreshRateHz, &b13, &b14, &b15, &b16, &b17, &e.BatteryPlugged, &e.BatteryTechnology, &e.BatteryChargeCounterUah, &e.BatteryEnergyCounterNwh, &e.MemoryCachedBytes, &e.MemoryBuffersBytes, &e.MemorySlabBytes, &e.MemoryDirtyBytes, &e.MemoryWritebackBytes, &e.GCCount, &e.GCTimeMs, &e.PSSBytes, &e.RSSBytes, &e.ThreadCount, &e.ProcessReadBytes, &e.ProcessWriteBytes, &b34, &e.WifiRssiDbm, &e.WifiFrequencyMhz, &b37, &b38, &e.UIDNetworkRxBytes, &e.UIDNetworkTxBytes, &b41, &e.InstalledAppCount, &b43, &e.WifiSsid, &e.WifiBssid, &e.IPAddresses, &e.DNSServers, &avail0, &avail1, &avail2, &avail3,
			&e.Latitude, &e.Longitude, &e.LocationAccuracyM, &e.LocationProvider, &e.LocationAt, &locAvail0, &e.LocationCountry, &e.LocationArea); err != nil {
			return nil, err
		}
		e.PowerSaveMode = b6 != 0
		e.DeviceIdleMode = b7 != 0
		e.Interactive = b8 != 0
		e.LowRamDevice = b13 != 0
		e.DeviceLocked = b14 != 0
		e.RootDetected = b15 != 0
		e.SELinuxEnforcing = b16 != 0
		e.Emulator = b17 != 0
		e.NetworkMetered = b34 != 0
		e.AppStorageAvailable = b37 != 0
		e.UIDNetworkAvailable = b38 != 0
		e.InstalledAppsAvailable = b41 != 0
		e.WifiIdentityAvailable = b43 != 0
		e.CpuAvailable = avail0 != 0
		e.LoadAvailable = avail1 != 0
		e.ContainerNetworkAvailable = avail2 != 0
		e.SelinuxAvailable = avail3 != 0
		e.LocationAvailable = locAvail0 != 0

		e.ReceivedAt = time.UnixMilli(receivedAt).UTC()
		entries = append(entries, e)
	}

	return entries, rows.Err()
}

// ListSince retrieves telemetry entries since a given timestamp.
func (r *TelemetryRepository) ListSince(ctx context.Context, deviceID string, sinceTimestamp int64, limit int) ([]telemetry.TelemetryEntry, error) {
	if limit <= 0 {
		limit = 100
	}

	if limit > 5000 {
		limit = 5000
	}

	rows, err := r.queryRows(ctx,
		`SELECT id, device_id, received_at, frame_data, risk_score, buffer_level, thermal_temp, COALESCE(uptime, 0),
                        COALESCE(cpu_percent, 0), COALESCE(memory_percent, 0), COALESCE(app_heap_percent, 0),
                        COALESCE(battery_level, 0), COALESCE(battery_temp_c, 0),
                        COALESCE(network_rx_bps, 0), COALESCE(network_tx_bps, 0), COALESCE(network_utilization_percent, 0),
                        COALESCE(container_rx_bps, 0), COALESCE(container_tx_bps, 0), COALESCE(risk_tier, ''),
			COALESCE(thermal_status, 0),
			COALESCE(thermal_headroom, 0),
			COALESCE(storage_data_free_bytes, 0),
			COALESCE(storage_data_total_bytes, 0),
			COALESCE(storage_emulated_free_bytes, 0),
			COALESCE(storage_emulated_total_bytes, 0),
			COALESCE(power_save_mode, 0),
			COALESCE(device_idle_mode, 0),
			COALESCE(interactive, 0),
			COALESCE(display_width_px, 0),
			COALESCE(display_height_px, 0),
			COALESCE(display_density_dpi, 0),
			COALESCE(display_refresh_rate_hz, 0),
			COALESCE(low_ram_device, 0),
			COALESCE(device_locked, 0),
			COALESCE(root_detected, 0),
			COALESCE(selinux_enforcing, 0),
			COALESCE(emulator, 0),
			COALESCE(battery_plugged, ''),
			COALESCE(battery_technology, ''),
			COALESCE(battery_charge_counter_uah, 0),
			COALESCE(battery_energy_counter_nwh, 0),
			COALESCE(memory_cached_bytes, 0),
			COALESCE(memory_buffers_bytes, 0),
			COALESCE(memory_slab_bytes, 0),
			COALESCE(memory_dirty_bytes, 0),
			COALESCE(memory_writeback_bytes, 0),
			COALESCE(gc_count, 0),
			COALESCE(gc_time_ms, 0),
			COALESCE(pss_bytes, 0),
			COALESCE(rss_bytes, 0),
			COALESCE(thread_count, 0),
			COALESCE(process_read_bytes, 0),
			COALESCE(process_write_bytes, 0),
			COALESCE(network_metered, 0),
			COALESCE(wifi_rssi_dbm, 0),
			COALESCE(wifi_frequency_mhz, 0),
			COALESCE(app_storage_available, 0),
			COALESCE(uid_network_available, 0),
			COALESCE(uid_network_rx_bytes, 0),
			COALESCE(uid_network_tx_bytes, 0),
			COALESCE(installed_apps_available, 0),
			COALESCE(installed_app_count, 0),
			COALESCE(wifi_identity_available, 0),
			COALESCE(wifi_ssid, ''),
			COALESCE(wifi_bssid, ''),
			COALESCE(ip_addresses, ''),
			COALESCE(dns_servers, ''),
			COALESCE(cpu_available, 0),
			COALESCE(load_available, 0),
			COALESCE(container_network_available, 0),
			COALESCE(selinux_available, 0),
			COALESCE(latitude, 0), COALESCE(longitude, 0), COALESCE(location_accuracy_m, 0),
			COALESCE(location_provider, ''), COALESCE(location_at, 0), COALESCE(location_available, 0),
			COALESCE(location_country, ''), COALESCE(location_area, '') 
		 FROM telemetry WHERE device_id = ? AND received_at > ? ORDER BY received_at DESC LIMIT ?`,
		deviceID, sinceTimestamp, limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var entries []telemetry.TelemetryEntry

	for rows.Next() {
		var e telemetry.TelemetryEntry

		var receivedAt int64
		var b6, b7, b8, b13, b14, b15, b16, b17, b34, b37, b38, b41, b43 int
		var avail0, avail1, avail2, avail3 int
		var locAvail0 int
		if err := rows.Scan(&e.ID, &e.DeviceID, &receivedAt, &e.Payload, &e.RiskScore, &e.BufferLevel, &e.ThermalTemp, &e.Uptime,
			&e.CPUPct, &e.MemoryPct, &e.AppHeapPct, &e.BatteryLevel, &e.BatteryTempC,
			&e.NetworkRxBps, &e.NetworkTxBps, &e.NetworkUtilizationPct, &e.ContainerRxBps, &e.ContainerTxBps, &e.RiskTier,
			&e.ThermalStatus, &e.ThermalHeadroom, &e.StorageDataFreeBytes, &e.StorageDataTotalBytes, &e.StorageEmulatedFreeBytes, &e.StorageEmulatedTotalBytes, &b6, &b7, &b8, &e.DisplayWidthPx, &e.DisplayHeightPx, &e.DisplayDensityDpi, &e.DisplayRefreshRateHz, &b13, &b14, &b15, &b16, &b17, &e.BatteryPlugged, &e.BatteryTechnology, &e.BatteryChargeCounterUah, &e.BatteryEnergyCounterNwh, &e.MemoryCachedBytes, &e.MemoryBuffersBytes, &e.MemorySlabBytes, &e.MemoryDirtyBytes, &e.MemoryWritebackBytes, &e.GCCount, &e.GCTimeMs, &e.PSSBytes, &e.RSSBytes, &e.ThreadCount, &e.ProcessReadBytes, &e.ProcessWriteBytes, &b34, &e.WifiRssiDbm, &e.WifiFrequencyMhz, &b37, &b38, &e.UIDNetworkRxBytes, &e.UIDNetworkTxBytes, &b41, &e.InstalledAppCount, &b43, &e.WifiSsid, &e.WifiBssid, &e.IPAddresses, &e.DNSServers, &avail0, &avail1, &avail2, &avail3,
			&e.Latitude, &e.Longitude, &e.LocationAccuracyM, &e.LocationProvider, &e.LocationAt, &locAvail0, &e.LocationCountry, &e.LocationArea); err != nil {
			return nil, err
		}
		e.PowerSaveMode = b6 != 0
		e.DeviceIdleMode = b7 != 0
		e.Interactive = b8 != 0
		e.LowRamDevice = b13 != 0
		e.DeviceLocked = b14 != 0
		e.RootDetected = b15 != 0
		e.SELinuxEnforcing = b16 != 0
		e.Emulator = b17 != 0
		e.NetworkMetered = b34 != 0
		e.AppStorageAvailable = b37 != 0
		e.UIDNetworkAvailable = b38 != 0
		e.InstalledAppsAvailable = b41 != 0
		e.WifiIdentityAvailable = b43 != 0
		e.CpuAvailable = avail0 != 0
		e.LoadAvailable = avail1 != 0
		e.ContainerNetworkAvailable = avail2 != 0
		e.SelinuxAvailable = avail3 != 0
		e.LocationAvailable = locAvail0 != 0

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

	// Build query with placeholders for each device ID.
	placeholders := make([]string, len(deviceIDs))
	args := make([]interface{}, len(deviceIDs))
	for i, id := range deviceIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`DELETE FROM telemetry WHERE device_id IN (%s)`, strings.Join(placeholders, ","))

	result, err := r.exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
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
	result, err := r.exec(ctx, `DELETE FROM telemetry WHERE device_id = ?`, deviceID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
