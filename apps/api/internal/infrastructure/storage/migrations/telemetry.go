// Code in this file owns the telemetry, device logs and dashboard streams schema.
//
// Adding a table or column to this domain means appending a step to
// groupTelemetry below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
)

func migrateCreateTelemetry(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS telemetry (
			id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL,
			received_at INTEGER NOT NULL,
			frame_data TEXT,
			risk_score INTEGER,
			buffer_level INTEGER,
			thermal_temp REAL,
			uptime INTEGER DEFAULT 0,
			FOREIGN KEY(device_id) REFERENCES devices(id) ON DELETE CASCADE
		)
	`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_telemetry_device_time ON telemetry(device_id, received_at DESC)
	`)

	return err
}

// migrateCreateDeviceLogsAndEvents creates device_logs table.
// NOTE: device_events table is created by migration 034 (migrateDeviceEvents).
// to ensure consistent schema with timestamp and data columns (TEXT in SQLite).
func migrateCreateDeviceLogsAndEvents(tx *sql.Tx) error {
	// Create device_logs table.
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS device_logs (
			id              TEXT PRIMARY KEY,
			device_id       TEXT NOT NULL,
			event_type      TEXT NOT NULL,
			timestamp       INTEGER NOT NULL,
			data            TEXT
		)
	`)
	if err != nil {
		return err
	}

	// Create index for querying logs by device and timestamp (cursor-based pagination).
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_device_logs_device_timestamp 
		ON device_logs(device_id, timestamp DESC, id)
	`)
	if err != nil {
		return err
	}

	// Create index for querying logs by event type.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_device_logs_event_type 
		ON device_logs(event_type)
	`)
	if err != nil {
		return err
	}

	return err
}

// migrateDashboardDeviceLogs creates the device_logs table for dashboard logs API.
// This table stores device event logs with cursor-based pagination support.
func migrateDashboardDeviceLogs(tx *sql.Tx) error {
	// Create device_logs table for device event logs.
	// NOTE: Using INTEGER for timestamp (Unix milliseconds) for SQLite compatibility.
	// NOTE: Using TEXT for data (JSON) since SQLite doesn't have native JSONB.
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS device_logs (
			id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL,
			event_type TEXT NOT NULL,
			timestamp INTEGER NOT NULL,
			data TEXT,
			FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
		)
	`)
	if err != nil {
		return err
	}

	// Create index for querying logs by device with timestamp ordering.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_device_logs_device_timestamp
		ON device_logs(device_id, timestamp DESC)
	`)
	if err != nil {
		return err
	}

	// Create composite index for cursor-based pagination (device_id, timestamp, id).
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_device_logs_cursor
		ON device_logs(device_id, timestamp DESC, id)
	`)
	if err != nil {
		return err
	}

	// Create index for filtering by event type.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_device_logs_event_type
		ON device_logs(event_type)
	`)

	return err
}

// migrateTelemetryUptime adds uptime column to telemetry table.
// This enables the metrics API to return uptime statistics per spec.
func migrateTelemetryUptime(tx *sql.Tx) error {
	// Check if uptime column already exists.
	var count int
	err := tx.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM pragma_table_info('telemetry') WHERE name = 'uptime'",
	).Scan(&count)
	if err != nil {
		return err
	}

	// Column already exists, skip migration.
	if count > 0 {
		return nil
	}

	// Add uptime column as INTEGER (seconds).
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE telemetry ADD COLUMN uptime INTEGER DEFAULT 0
	`)

	return err
}

// groupTelemetry is the telemetry, device logs and dashboard streams schema.
// migrateTelemetryMetricsV2 adds the device metrics the risk model, alerts and
// diagnostics read. Every column is nullable: an older device simply does not
// report it, and a missing value must stay distinguishable from a real zero.
func migrateTelemetryMetricsV2(tx *sql.Tx) error {
	columns := []struct {
		name string
		sql  string
	}{
		{"cpu_percent", `ALTER TABLE telemetry ADD COLUMN cpu_percent REAL`},
		{"memory_percent", `ALTER TABLE telemetry ADD COLUMN memory_percent REAL`},
		{"app_heap_percent", `ALTER TABLE telemetry ADD COLUMN app_heap_percent REAL`},
		{"battery_level", `ALTER TABLE telemetry ADD COLUMN battery_level INTEGER`},
		{"battery_temp_c", `ALTER TABLE telemetry ADD COLUMN battery_temp_c REAL`},
		{"network_rx_bps", `ALTER TABLE telemetry ADD COLUMN network_rx_bps INTEGER`},
		{"network_tx_bps", `ALTER TABLE telemetry ADD COLUMN network_tx_bps INTEGER`},
		{"network_utilization_percent", `ALTER TABLE telemetry ADD COLUMN network_utilization_percent REAL`},
		{"container_rx_bps", `ALTER TABLE telemetry ADD COLUMN container_rx_bps INTEGER`},
		{"container_tx_bps", `ALTER TABLE telemetry ADD COLUMN container_tx_bps INTEGER`},
		{"risk_tier", `ALTER TABLE telemetry ADD COLUMN risk_tier TEXT`},
	}
	for _, column := range columns {
		if err := addColumnIfMissing(tx, "telemetry", column.name, column.sql); err != nil {
			return err
		}
	}
	return nil
}

// migrateTelemetryMetricsV21 adds the richer device stats: thermal status and
// headroom, storage, power, display, posture, battery detail, extended memory,
// app health, own-process I/O and network detail. Separate from v2 so a database
// that already applied v2 still receives these columns.
func migrateTelemetryMetricsV21(tx *sql.Tx) error {
	columns := []struct {
		name string
		sql  string
	}{
		{"thermal_status", `ALTER TABLE telemetry ADD COLUMN thermal_status INTEGER`},
		{"thermal_headroom", `ALTER TABLE telemetry ADD COLUMN thermal_headroom REAL`},
		{"storage_data_free_bytes", `ALTER TABLE telemetry ADD COLUMN storage_data_free_bytes INTEGER`},
		{"storage_data_total_bytes", `ALTER TABLE telemetry ADD COLUMN storage_data_total_bytes INTEGER`},
		{"storage_emulated_free_bytes", `ALTER TABLE telemetry ADD COLUMN storage_emulated_free_bytes INTEGER`},
		{"storage_emulated_total_bytes", `ALTER TABLE telemetry ADD COLUMN storage_emulated_total_bytes INTEGER`},
		{"power_save_mode", `ALTER TABLE telemetry ADD COLUMN power_save_mode INTEGER`},
		{"device_idle_mode", `ALTER TABLE telemetry ADD COLUMN device_idle_mode INTEGER`},
		{"interactive", `ALTER TABLE telemetry ADD COLUMN interactive INTEGER`},
		{"display_width_px", `ALTER TABLE telemetry ADD COLUMN display_width_px INTEGER`},
		{"display_height_px", `ALTER TABLE telemetry ADD COLUMN display_height_px INTEGER`},
		{"display_density_dpi", `ALTER TABLE telemetry ADD COLUMN display_density_dpi INTEGER`},
		{"display_refresh_rate_hz", `ALTER TABLE telemetry ADD COLUMN display_refresh_rate_hz REAL`},
		{"low_ram_device", `ALTER TABLE telemetry ADD COLUMN low_ram_device INTEGER`},
		{"device_locked", `ALTER TABLE telemetry ADD COLUMN device_locked INTEGER`},
		{"root_detected", `ALTER TABLE telemetry ADD COLUMN root_detected INTEGER`},
		{"selinux_enforcing", `ALTER TABLE telemetry ADD COLUMN selinux_enforcing INTEGER`},
		{"emulator", `ALTER TABLE telemetry ADD COLUMN emulator INTEGER`},
		{"battery_plugged", `ALTER TABLE telemetry ADD COLUMN battery_plugged TEXT`},
		{"battery_technology", `ALTER TABLE telemetry ADD COLUMN battery_technology TEXT`},
		{"battery_charge_counter_uah", `ALTER TABLE telemetry ADD COLUMN battery_charge_counter_uah INTEGER`},
		{"battery_energy_counter_nwh", `ALTER TABLE telemetry ADD COLUMN battery_energy_counter_nwh INTEGER`},
		{"memory_cached_bytes", `ALTER TABLE telemetry ADD COLUMN memory_cached_bytes INTEGER`},
		{"memory_buffers_bytes", `ALTER TABLE telemetry ADD COLUMN memory_buffers_bytes INTEGER`},
		{"memory_slab_bytes", `ALTER TABLE telemetry ADD COLUMN memory_slab_bytes INTEGER`},
		{"memory_dirty_bytes", `ALTER TABLE telemetry ADD COLUMN memory_dirty_bytes INTEGER`},
		{"memory_writeback_bytes", `ALTER TABLE telemetry ADD COLUMN memory_writeback_bytes INTEGER`},
		{"gc_count", `ALTER TABLE telemetry ADD COLUMN gc_count INTEGER`},
		{"gc_time_ms", `ALTER TABLE telemetry ADD COLUMN gc_time_ms INTEGER`},
		{"pss_bytes", `ALTER TABLE telemetry ADD COLUMN pss_bytes INTEGER`},
		{"rss_bytes", `ALTER TABLE telemetry ADD COLUMN rss_bytes INTEGER`},
		{"thread_count", `ALTER TABLE telemetry ADD COLUMN thread_count INTEGER`},
		{"process_read_bytes", `ALTER TABLE telemetry ADD COLUMN process_read_bytes INTEGER`},
		{"process_write_bytes", `ALTER TABLE telemetry ADD COLUMN process_write_bytes INTEGER`},
		{"network_metered", `ALTER TABLE telemetry ADD COLUMN network_metered INTEGER`},
		{"wifi_rssi_dbm", `ALTER TABLE telemetry ADD COLUMN wifi_rssi_dbm INTEGER`},
		{"wifi_frequency_mhz", `ALTER TABLE telemetry ADD COLUMN wifi_frequency_mhz INTEGER`},
		{"app_storage_available", `ALTER TABLE telemetry ADD COLUMN app_storage_available INTEGER`},
		{"uid_network_available", `ALTER TABLE telemetry ADD COLUMN uid_network_available INTEGER`},
		{"uid_network_rx_bytes", `ALTER TABLE telemetry ADD COLUMN uid_network_rx_bytes INTEGER`},
		{"uid_network_tx_bytes", `ALTER TABLE telemetry ADD COLUMN uid_network_tx_bytes INTEGER`},
		{"installed_apps_available", `ALTER TABLE telemetry ADD COLUMN installed_apps_available INTEGER`},
		{"installed_app_count", `ALTER TABLE telemetry ADD COLUMN installed_app_count INTEGER`},
		{"wifi_identity_available", `ALTER TABLE telemetry ADD COLUMN wifi_identity_available INTEGER`},
		{"wifi_ssid", `ALTER TABLE telemetry ADD COLUMN wifi_ssid TEXT`},
		{"wifi_bssid", `ALTER TABLE telemetry ADD COLUMN wifi_bssid TEXT`},
		{"ip_addresses", `ALTER TABLE telemetry ADD COLUMN ip_addresses TEXT`},
		{"dns_servers", `ALTER TABLE telemetry ADD COLUMN dns_servers TEXT`},
	}
	for _, column := range columns {
		if err := addColumnIfMissing(tx, "telemetry", column.name, column.sql); err != nil {
			return err
		}
	}
	return nil
}

// migrateTelemetryAvailabilityFlags records whether a best-effort reading was
// actually available, so a real 0/false is distinguishable from a blocked or
// unsupported read (modern Android denies /proc/stat, /proc/loadavg,
// /proc/net/dev and /sys/fs/selinux/enforce to app UIDs).
func migrateTelemetryAvailabilityFlags(tx *sql.Tx) error {
	columns := []struct {
		name string
		sql  string
	}{
		{"cpu_available", `ALTER TABLE telemetry ADD COLUMN cpu_available INTEGER`},
		{"load_available", `ALTER TABLE telemetry ADD COLUMN load_available INTEGER`},
		{"container_network_available", `ALTER TABLE telemetry ADD COLUMN container_network_available INTEGER`},
		{"selinux_available", `ALTER TABLE telemetry ADD COLUMN selinux_available INTEGER`},
	}
	for _, column := range columns {
		if err := addColumnIfMissing(tx, "telemetry", column.name, column.sql); err != nil {
			return err
		}
	}
	return nil
}

// migrateTelemetryLocation adds the device's last known precise location.
func migrateTelemetryLocation(tx *sql.Tx) error {
	columns := []struct {
		name string
		sql  string
	}{
		{"latitude", `ALTER TABLE telemetry ADD COLUMN latitude REAL`},
		{"longitude", `ALTER TABLE telemetry ADD COLUMN longitude REAL`},
		{"location_accuracy_m", `ALTER TABLE telemetry ADD COLUMN location_accuracy_m REAL`},
		{"location_provider", `ALTER TABLE telemetry ADD COLUMN location_provider TEXT`},
		{"location_at", `ALTER TABLE telemetry ADD COLUMN location_at INTEGER`},
		{"location_available", `ALTER TABLE telemetry ADD COLUMN location_available INTEGER`},
	}
	for _, column := range columns {
		if err := addColumnIfMissing(tx, "telemetry", column.name, column.sql); err != nil {
			return err
		}
	}
	return nil
}

// migrateTelemetryLocationArea adds the reverse-geocoded country and area.
func migrateTelemetryLocationArea(tx *sql.Tx) error {
	for _, column := range []struct {
		name string
		sql  string
	}{
		{"location_country", `ALTER TABLE telemetry ADD COLUMN location_country TEXT`},
		{"location_area", `ALTER TABLE telemetry ADD COLUMN location_area TEXT`},
	} {
		if err := addColumnIfMissing(tx, "telemetry", column.name, column.sql); err != nil {
			return err
		}
	}
	return nil
}

func migrateCreateTelemetryLatestAndRollups(tx *sql.Tx) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS telemetry_latest (
			device_id TEXT PRIMARY KEY,
			received_at INTEGER NOT NULL DEFAULT 0,
			risk_score INTEGER NOT NULL DEFAULT 0,
			risk_tier TEXT NOT NULL DEFAULT '',
			cpu_percent REAL NOT NULL DEFAULT 0,
			memory_percent REAL NOT NULL DEFAULT 0,
			app_heap_percent REAL NOT NULL DEFAULT 0,
			battery_level INTEGER NOT NULL DEFAULT 0,
			battery_temp_c REAL NOT NULL DEFAULT 0,
			network_utilization_percent REAL NOT NULL DEFAULT 0,
			storage_data_free_bytes INTEGER NOT NULL DEFAULT 0,
			storage_data_total_bytes INTEGER NOT NULL DEFAULT 0,
			thermal_status INTEGER NOT NULL DEFAULT 0,
			cpu_available INTEGER NOT NULL DEFAULT 0,
			load_available INTEGER NOT NULL DEFAULT 0,
			container_network_available INTEGER NOT NULL DEFAULT 0,
			selinux_available INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS telemetry_rollup_1m (
			device_id TEXT NOT NULL, bucket_ts INTEGER NOT NULL, sample_count INTEGER NOT NULL DEFAULT 0,
			cpu_avg REAL NOT NULL DEFAULT 0, cpu_min REAL NOT NULL DEFAULT 0, cpu_max REAL NOT NULL DEFAULT 0,
			mem_avg REAL NOT NULL DEFAULT 0, battery_last INTEGER NOT NULL DEFAULT 0, temp_max REAL NOT NULL DEFAULT 0,
			net_rx_sum INTEGER NOT NULL DEFAULT 0, net_tx_sum INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (device_id, bucket_ts)
		)`,
		`CREATE TABLE IF NOT EXISTS telemetry_rollup_15m (
			device_id TEXT NOT NULL, bucket_ts INTEGER NOT NULL, sample_count INTEGER NOT NULL DEFAULT 0,
			cpu_avg REAL NOT NULL DEFAULT 0, cpu_min REAL NOT NULL DEFAULT 0, cpu_max REAL NOT NULL DEFAULT 0,
			mem_avg REAL NOT NULL DEFAULT 0, battery_last INTEGER NOT NULL DEFAULT 0, temp_max REAL NOT NULL DEFAULT 0,
			net_rx_sum INTEGER NOT NULL DEFAULT 0, net_tx_sum INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (device_id, bucket_ts)
		)`,
		`CREATE TABLE IF NOT EXISTS telemetry_rollup_1h (
			device_id TEXT NOT NULL, bucket_ts INTEGER NOT NULL, sample_count INTEGER NOT NULL DEFAULT 0,
			cpu_avg REAL NOT NULL DEFAULT 0, cpu_min REAL NOT NULL DEFAULT 0, cpu_max REAL NOT NULL DEFAULT 0,
			mem_avg REAL NOT NULL DEFAULT 0, battery_last INTEGER NOT NULL DEFAULT 0, temp_max REAL NOT NULL DEFAULT 0,
			net_rx_sum INTEGER NOT NULL DEFAULT 0, net_tx_sum INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (device_id, bucket_ts)
		)`,
		`CREATE TABLE IF NOT EXISTS telemetry_rollup_1d (
			device_id TEXT NOT NULL, bucket_ts INTEGER NOT NULL, sample_count INTEGER NOT NULL DEFAULT 0,
			cpu_avg REAL NOT NULL DEFAULT 0, cpu_min REAL NOT NULL DEFAULT 0, cpu_max REAL NOT NULL DEFAULT 0,
			mem_avg REAL NOT NULL DEFAULT 0, battery_last INTEGER NOT NULL DEFAULT 0, temp_max REAL NOT NULL DEFAULT 0,
			net_rx_sum INTEGER NOT NULL DEFAULT 0, net_tx_sum INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (device_id, bucket_ts)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_telemetry_rollup_1m_bucket ON telemetry_rollup_1m(bucket_ts)`,
		`CREATE INDEX IF NOT EXISTS idx_telemetry_rollup_15m_bucket ON telemetry_rollup_15m(bucket_ts)`,
		`CREATE INDEX IF NOT EXISTS idx_telemetry_rollup_1h_bucket ON telemetry_rollup_1h(bucket_ts)`,
		`CREATE INDEX IF NOT EXISTS idx_telemetry_rollup_1d_bucket ON telemetry_rollup_1d(bucket_ts)`,
	}

	for _, stmt := range stmts {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			return err
		}
	}

	return nil
}

func migrateCreateOrgShardMap(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `CREATE TABLE IF NOT EXISTS org_shard_map (
		org_id TEXT PRIMARY KEY,
		shard_id INTEGER NOT NULL,
		reason TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL DEFAULT 0
	)`)

	return err
}

// migrateAddTelemetryPayload adds the compact payload column. New rows store
// the full frame JSON here and only the hot rollup columns in their own
// columns; older rows keep the wide columns and frame_data, so reads fall back
// to frame_data when payload is empty.
func migrateAddTelemetryPayload(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "telemetry", "payload", `ALTER TABLE telemetry ADD COLUMN payload TEXT`)
}

var groupTelemetry = Group{
	Name: "telemetry",
	Steps: []Step{
		{ID: "create_telemetry_table", Seq: 2, Apply: migrateCreateTelemetry},
		{ID: "create_device_logs_and_events_tables", Seq: 22, Apply: migrateCreateDeviceLogsAndEvents},
		{ID: "create_dashboard_device_logs_table", Seq: 29, Apply: migrateDashboardDeviceLogs},
		{ID: "add_telemetry_uptime_column", Seq: 30, Apply: migrateTelemetryUptime},
		{ID: "add_telemetry_metrics_v2", Apply: migrateTelemetryMetricsV2},
		{ID: "add_telemetry_metrics_v21", Apply: migrateTelemetryMetricsV21},
		{ID: "add_telemetry_availability_flags", Apply: migrateTelemetryAvailabilityFlags},
		{ID: "add_telemetry_location", Apply: migrateTelemetryLocation},
		{ID: "add_telemetry_location_area", Apply: migrateTelemetryLocationArea},
		{ID: "create_telemetry_latest_and_rollups", Apply: migrateCreateTelemetryLatestAndRollups},
		{ID: "create_org_shard_map", Apply: migrateCreateOrgShardMap},
		{ID: "add_telemetry_payload", Apply: migrateAddTelemetryPayload},
	},
}
