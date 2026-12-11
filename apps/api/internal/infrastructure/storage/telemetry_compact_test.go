package storage

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

func openSingleShardTelemetry(t *testing.T) (*TelemetryRepository, *ShardSet) {
	t.Helper()

	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false

	set, err := OpenShards(cfg, 1)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	t.Cleanup(func() { _ = set.Close() })

	return NewTelemetryRepository(set.Shards[0].DB()), set
}

func compactTestFrame() telemetry.TelemetryFrame {
	return telemetry.TelemetryFrame{
		CPUPct:               42.5,
		MemoryPct:            55.5,
		BatteryLevel:         77,
		BatteryTempC:         31.5,
		ThermalTemp:          38.5,
		NetworkRxBps:         1000,
		NetworkTxBps:         2000,
		RiskScore:            3,
		WifiSsid:             "lab-net",
		IPAddresses:          "10.0.0.5",
		GCCount:              12,
		ThreadCount:          34,
		DisplayWidthPx:       1080,
		ThermalStatus:        2,
		StorageDataFreeBytes: 900,
	}
}

func assertCompactRow(t *testing.T, repo *TelemetryRepository, device string) {
	t.Helper()

	entries, err := repo.List(context.Background(), device, 10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("List returned %d entries, want 1", len(entries))
	}

	e := entries[0]
	if e.CPUPct != 42.5 || e.MemoryPct != 55.5 || e.BatteryLevel != 77 {
		t.Fatalf("hot columns not restored: %+v", e)
	}
	if e.WifiSsid != "lab-net" || e.IPAddresses != "10.0.0.5" {
		t.Fatalf("payload fields not restored: ssid=%q ip=%q", e.WifiSsid, e.IPAddresses)
	}
	if e.GCCount != 12 || e.ThreadCount != 34 || e.DisplayWidthPx != 1080 {
		t.Fatalf("payload scalars not restored: gc=%d threads=%d width=%d", e.GCCount, e.ThreadCount, e.DisplayWidthPx)
	}
	if e.Payload == "" {
		t.Fatal("entry payload is empty")
	}
}

func TestSaveWritesCompactPayload(t *testing.T) {
	repo, set := openSingleShardTelemetry(t)
	ctx := context.Background()

	if err := repo.Save(ctx, "device-compact", []byte(`{"cpuPercent":42.5}`), compactTestFrame()); err != nil {
		t.Fatalf("Save: %v", err)
	}

	assertCompactRow(t, repo, "device-compact")

	// The non-hot column must be NULL: it lives in payload only.
	var wifiSsid *string
	var payload string
	if err := set.Shards[0].DB().QueryRow(
		`SELECT wifi_ssid, payload FROM telemetry WHERE device_id = ?`, "device-compact").Scan(&wifiSsid, &payload); err != nil {
		t.Fatalf("read raw row: %v", err)
	}
	if wifiSsid != nil {
		t.Fatalf("wifi_ssid column = %q, want NULL (payload only)", *wifiSsid)
	}
	if payload == "" {
		t.Fatal("payload column is empty")
	}
}

func TestSaveBatchJSONWritesCompactPayload(t *testing.T) {
	repo, _ := openSingleShardTelemetry(t)
	repo.WithJSONBatch(true)

	samples := []telemetry.Sample{
		{DeviceID: "device-json", Frame: compactTestFrame()},
		{DeviceID: "device-json-2", Frame: compactTestFrame()},
	}
	if err := repo.SaveBatch(context.Background(), samples); err != nil {
		t.Fatalf("SaveBatch(json): %v", err)
	}

	assertCompactRow(t, repo, "device-json")
}

func TestSaveBatchPreparedWritesCompactPayload(t *testing.T) {
	repo, _ := openSingleShardTelemetry(t)
	repo.WithJSONBatch(false)

	samples := []telemetry.Sample{{DeviceID: "device-prepared", Frame: compactTestFrame()}}
	if err := repo.SaveBatch(context.Background(), samples); err != nil {
		t.Fatalf("SaveBatch(prepared): %v", err)
	}

	assertCompactRow(t, repo, "device-prepared")
}
