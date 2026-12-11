package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

func TestRollupMetricsAreRecordedPerTier(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false

	set, err := OpenShards(cfg, 1)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	repo := NewShardedTelemetryRepository(set)
	ctx := context.Background()

	frame := telemetry.TelemetryFrame{CPUPct: 20, MemoryPct: 30, BatteryLevel: 90}
	if err := repo.Save(ctx, "device-rollup", []byte(`{"cpuPercent":20}`), frame); err != nil {
		t.Fatalf("Save: %v", err)
	}

	now := time.Now()
	if err := repo.RunRollupsOnce(ctx, now.Add(-time.Minute), now.Add(time.Minute)); err != nil {
		t.Fatalf("RunRollupsOnce: %v", err)
	}

	snap := repo.WorkerSnapshot()
	for _, tier := range []string{"1m", "15m", "1h", "1d"} {
		if _, ok := snap.RollupSeconds[tier]; !ok {
			t.Errorf("missing rollup duration for tier %q", tier)
		}
	}
	if got := snap.RollupRows["1m"]; got != 1 {
		t.Errorf("1m rollup rows = %d, want 1", got)
	}
	if snap.RollupSeconds["1m"] < 0 {
		t.Errorf("1m rollup duration = %v, want >= 0", snap.RollupSeconds["1m"])
	}
}
