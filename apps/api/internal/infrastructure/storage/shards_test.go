package storage

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

func TestOpenShardsTenSQLiteDatabases(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "vyzorix.db")

	set, err := OpenShards(DefaultConfig(base), 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	if set.Count != 10 || len(set.Shards) != 10 {
		t.Fatalf("count = %d, shards = %d, want 10", set.Count, len(set.Shards))
	}

	for i := 0; i < 10; i++ {
		path := filepath.Join(dir, "vyzorix_shard_"+strconv.Itoa(i)+".db")
		if _, statErr := os.Stat(path); statErr != nil {
			t.Errorf("shard %d file %q: %v", i, path, statErr)
		}
	}
}

func TestShardForOrgIsStableAndInRange(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	seen := map[int]bool{}

	for i := 0; i < 200; i++ {
		org := "org-" + strconv.Itoa(i)
		got := set.ShardForOrg(org)
		if got < 0 || got >= 10 {
			t.Fatalf("ShardForOrg(%q) = %d, want 0..9", org, got)
		}
		if again := set.ShardForOrg(org); again != got {
			t.Fatalf("ShardForOrg(%q) not stable: %d then %d", org, got, again)
		}
		seen[got] = true
	}

	if len(seen) < 8 {
		t.Errorf("only %d of 10 shards used by 200 orgs", len(seen))
	}
	if set.ShardForOrg("") != 0 {
		t.Errorf("empty org must map to shard 0")
	}
}

func TestShardedTelemetrySaveBatchRoutesByOrg(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	repo := NewShardedTelemetryRepository(set)
	ctx := context.Background()

	orgA, orgB := "org-alpha", "org-beta"
	devA, devB := "dev-alpha", "dev-beta"

	err = repo.SaveBatch(ctx, []telemetry.Sample{
		{DeviceID: devA, OrgID: orgA, Raw: []byte(`{"type":"telemetry"}`)},
		{DeviceID: devB, OrgID: orgB, Raw: []byte(`{"type":"telemetry"}`)},
	})
	if err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}

	shardA := set.ShardForOrg(orgA)
	shardB := set.ShardForOrg(orgB)

	count := func(shard int, device string) int {
		var n int
		if queryErr := set.Shards[shard].DB().QueryRowContext(ctx,
			"SELECT COUNT(*) FROM telemetry WHERE device_id = ?", device).Scan(&n); queryErr != nil {
			t.Fatalf("count shard %d: %v", shard, queryErr)
		}
		return n
	}

	if got := count(shardA, devA); got != 1 {
		t.Errorf("org A device in its shard = %d, want 1", got)
	}
	if got := count(shardB, devB); got != 1 {
		t.Errorf("org B device in its shard = %d, want 1", got)
	}
	if shardA != shardB {
		if got := count(shardA, devB); got != 0 {
			t.Errorf("org B device leaked into org A's shard = %d, want 0", got)
		}
		if got := count(shardB, devA); got != 0 {
			t.Errorf("org A device leaked into org B's shard = %d, want 0", got)
		}
	}
}

func TestShardedLatestByOrganizationMergesControlAndShard(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()
	now := time.Now().UnixMilli()
	userID, orgID, deviceID := "u-latest", "org-latest", "dev-latest"
	db := set.Shards[0].DB()

	exec := func(q string, args ...any) {
		if _, execErr := db.ExecContext(ctx, q, args...); execErr != nil {
			t.Fatalf("seed: %v", execErr)
		}
	}
	exec(`INSERT INTO users(id,email,name,email_verified,instance_role,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`,
		userID, "latest@test.local", "Latest", 1, "none", now, now)
	exec(`INSERT INTO organizations(id,name,created_by,created_at,updated_at,is_active,max_members) VALUES(?,?,?,?,?,?,?)`,
		orgID, "Latest Org", userID, now, now, 1, 1000)
	exec(`INSERT INTO devices(id,firebase_install_id,online,registered_at,last_seen,created_at,updated_at,organization_id,user_id,device_name,tier,public_key,app_version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		deviceID, "fcm-latest", 1, now, now, now, now, orgID, userID, "latest-device", 1, "", "0.0.0")

	repo := NewShardedTelemetryRepository(set)
	err = repo.SaveBatch(ctx, []telemetry.Sample{
		{DeviceID: deviceID, OrgID: orgID, Raw: []byte(`{}`), Frame: telemetry.TelemetryFrame{CPUPct: 1, BatteryLevel: 10}},
		{DeviceID: deviceID, OrgID: orgID, Raw: []byte(`{}`), Frame: telemetry.TelemetryFrame{CPUPct: 12.5, BatteryLevel: 77}},
	})
	if err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}

	got, err := repo.LatestByOrganization(ctx, orgID)
	if err != nil {
		t.Fatalf("LatestByOrganization: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("samples = %d, want 1", len(got))
	}
	if !got[0].HasTelemetry || got[0].CPUPct != 12.5 || got[0].BatteryLevel != 77 || got[0].Name != "latest-device" {
		t.Fatalf("merged sample = %+v", got[0])
	}
}

func TestRollupsAggregateAndRetain(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()
	repo := NewShardedTelemetryRepository(set)
	orgID, deviceID := "org-rollup", "dev-rollup"

	frame := telemetry.TelemetryFrame{CPUPct: 10, MemoryPct: 20, BatteryLevel: 50, ThermalTemp: 30, NetworkRxBps: 100, NetworkTxBps: 200}
	samples := make([]telemetry.Sample, 0, 3)
	for i := 0; i < 3; i++ {
		samples = append(samples, telemetry.Sample{DeviceID: deviceID, OrgID: orgID, Raw: []byte(`{}`), Frame: frame})
	}
	if err := repo.SaveBatch(ctx, samples); err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}

	now := time.Now().UTC()
	from := now.Add(-time.Minute).Truncate(time.Minute)
	to := from.Add(2 * time.Minute)
	if err := repo.RunRollupsOnce(ctx, from, to); err != nil {
		t.Fatalf("RunRollupsOnce: %v", err)
	}

	shard := set.ShardForOrg(orgID)
	var count int
	if err := set.Shards[shard].DB().QueryRowContext(ctx,
		"SELECT COALESCE(SUM(sample_count),0) FROM telemetry_rollup_1m WHERE device_id = ?", deviceID).Scan(&count); err != nil {
		t.Fatalf("1m rollup: %v", err)
	}
	if count != 3 {
		t.Errorf("1m sample_count = %d, want 3", count)
	}

	for _, tier := range []string{"telemetry_rollup_15m", "telemetry_rollup_1h", "telemetry_rollup_1d"} {
		var rows int
		if err := set.Shards[shard].DB().QueryRowContext(ctx,
			"SELECT COUNT(*) FROM "+tier+" WHERE device_id = ?", deviceID).Scan(&rows); err != nil {
			t.Fatalf("%s: %v", tier, err)
		}
		if rows < 1 {
			t.Errorf("%s has no rows", tier)
		}
	}

	if err := repo.DeleteRollupsBefore(ctx, "1m", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("DeleteRollupsBefore: %v", err)
	}
	if err := set.Shards[shard].DB().QueryRowContext(ctx,
		"SELECT COUNT(*) FROM telemetry_rollup_1m WHERE device_id = ?", deviceID).Scan(&count); err != nil {
		t.Fatalf("count after retention: %v", err)
	}
	if count != 0 {
		t.Errorf("1m rows after retention = %d, want 0", count)
	}
}

func seedOrgDevice(t *testing.T, set *ShardSet, orgID, deviceID string) {
	t.Helper()
	seedOrgDevices(t, set, orgID, []string{deviceID})
}

func seedOrgDevices(t *testing.T, set *ShardSet, orgID string, deviceIDs []string) {
	t.Helper()

	ctx := context.Background()
	now := time.Now().UnixMilli()
	db := set.Shards[0].DB()
	userID := "u-" + orgID

	exec := func(q string, args ...any) {
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec(`INSERT INTO users(id,email,name,email_verified,instance_role,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`,
		userID, userID+"@test.local", "Seed", 1, "none", now, now)
	exec(`INSERT INTO organizations(id,name,created_by,created_at,updated_at,is_active,max_members) VALUES(?,?,?,?,?,?,?)`,
		orgID, "Org "+orgID, userID, now, now, 1, 1000)

	for i, deviceID := range deviceIDs {
		exec(`INSERT INTO devices(id,firebase_install_id,online,registered_at,last_seen,created_at,updated_at,organization_id,user_id,device_name,tier,public_key,app_version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			deviceID, "fcm-"+deviceID, 1, now, now, now, now, orgID, userID, "seed-device-"+strconv.Itoa(i), 1, "", "0.0.0")
	}
}

func TestRollupSeriesServesAggregates(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()
	orgID, deviceID := "org-series", "dev-series"
	seedOrgDevice(t, set, orgID, deviceID)

	repo := NewShardedTelemetryRepository(set)
	frame := telemetry.TelemetryFrame{CPUPct: 10, MemoryPct: 20, BatteryLevel: 50, ThermalTemp: 30}
	if err := repo.SaveBatch(ctx, []telemetry.Sample{{DeviceID: deviceID, OrgID: orgID, Raw: []byte(`{}`), Frame: frame}}); err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}

	now := time.Now().UTC()
	from := now.Add(-time.Minute).Truncate(time.Minute)
	to := from.Add(2 * time.Minute)
	if err := repo.RunRollupsOnce(ctx, from, to); err != nil {
		t.Fatalf("RunRollupsOnce: %v", err)
	}

	series, err := repo.RollupSeries(ctx, deviceID, from.UnixMilli(), to.UnixMilli(), "1m")
	if err != nil {
		t.Fatalf("RollupSeries: %v", err)
	}
	if len(series) == 0 {
		t.Fatal("RollupSeries returned no points")
	}
	if series[0].CPUPct != 10 || series[0].MemoryPct != 20 {
		t.Fatalf("rollup point = %+v", series[0])
	}
}

func TestShardedRetentionDeletesOrgTelemetry(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()
	orgID, deviceID := "org-ret", "dev-ret"
	seedOrgDevice(t, set, orgID, deviceID)

	repo := NewShardedTelemetryRepository(set)
	if err := repo.SaveBatch(ctx, []telemetry.Sample{{DeviceID: deviceID, OrgID: orgID, Raw: []byte(`{}`), Frame: telemetry.TelemetryFrame{CPUPct: 1}}}); err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}

	retention := NewRetentionRepositoryWithShards(set.Shards[0].DB(), set)
	deleted, err := retention.DeleteTelemetryBefore(ctx, orgID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("DeleteTelemetryBefore: %v", err)
	}
	if deleted < 1 {
		t.Fatalf("deleted = %d, want >= 1", deleted)
	}

	var count int
	if err := set.Shards[set.ShardForOrg(orgID)].DB().QueryRowContext(ctx,
		"SELECT COUNT(*) FROM telemetry WHERE device_id = ?", deviceID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("telemetry rows after retention = %d, want 0", count)
	}
}

func TestShardedRollupRetention(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()
	orgID, deviceID := "org-rollret", "dev-rollret"
	seedOrgDevice(t, set, orgID, deviceID)

	repo := NewShardedTelemetryRepository(set)
	if err := repo.SaveBatch(ctx, []telemetry.Sample{{DeviceID: deviceID, OrgID: orgID, Raw: []byte(`{}`), Frame: telemetry.TelemetryFrame{CPUPct: 10}}}); err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}

	now := time.Now().UTC()
	from := now.Add(-time.Minute).Truncate(time.Minute)
	to := from.Add(2 * time.Minute)
	if err := repo.RunRollupsOnce(ctx, from, to); err != nil {
		t.Fatalf("RunRollupsOnce: %v", err)
	}

	retention := NewRetentionRepositoryWithShards(set.Shards[0].DB(), set)
	deleted, err := retention.DeleteRollupsBefore(ctx, orgID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("DeleteRollupsBefore: %v", err)
	}
	if deleted < 1 {
		t.Fatalf("deleted rollups = %d, want >= 1", deleted)
	}

	shardDB := set.Shards[set.ShardForOrg(orgID)].DB()
	for _, table := range []string{"telemetry_rollup_1m", "telemetry_rollup_15m", "telemetry_rollup_1h", "telemetry_rollup_1d"} {
		var count int
		if err := shardDB.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM "+table+" WHERE device_id = ?", deviceID).Scan(&count); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if count != 0 {
			t.Errorf("%s rows after retention = %d, want 0", table, count)
		}
	}
}

func TestDeleteByDeviceRemovesLatestAndRollups(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()
	orgID, deviceID := "org-del", "dev-del"
	seedOrgDevice(t, set, orgID, deviceID)

	repo := NewShardedTelemetryRepository(set)
	if err := repo.SaveBatch(ctx, []telemetry.Sample{{DeviceID: deviceID, OrgID: orgID, Raw: []byte(`{}`), Frame: telemetry.TelemetryFrame{CPUPct: 5}}}); err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}
	now := time.Now().UTC()
	from := now.Add(-time.Minute).Truncate(time.Minute)
	to := from.Add(2 * time.Minute)
	if err := repo.RunRollupsOnce(ctx, from, to); err != nil {
		t.Fatalf("RunRollupsOnce: %v", err)
	}

	if _, err := repo.DeleteByDevice(ctx, deviceID); err != nil {
		t.Fatalf("DeleteByDevice: %v", err)
	}

	shardDB := set.Shards[set.ShardForOrg(orgID)].DB()
	for _, table := range []string{"telemetry", "telemetry_latest", "telemetry_rollup_1m", "telemetry_rollup_15m", "telemetry_rollup_1h", "telemetry_rollup_1d"} {
		var count int
		if err := shardDB.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM "+table+" WHERE device_id = ?", deviceID).Scan(&count); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if count != 0 {
			t.Errorf("%s rows after delete = %d, want 0", table, count)
		}
	}
}

func TestOrgShardPinOverride(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()
	orgID, deviceID := "org-pin", "dev-pin"
	seedOrgDevice(t, set, orgID, deviceID)

	if err := set.SetOverride(ctx, orgID, 7, "pin"); err != nil {
		t.Fatalf("SetOverride: %v", err)
	}
	if got := set.ShardForOrg(orgID); got != 7 {
		t.Fatalf("shard = %d, want 7", got)
	}

	repo := NewShardedTelemetryRepository(set)
	if err := repo.SaveBatch(ctx, []telemetry.Sample{{DeviceID: deviceID, OrgID: orgID, Raw: []byte(`{}`), Frame: telemetry.TelemetryFrame{CPUPct: 1}}}); err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}
	var count int
	if err := set.Shards[7].DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM telemetry WHERE device_id = ?", deviceID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("shard 7 rows = %d, want 1", count)
	}

	if err := set.LoadOverrides(ctx); err != nil {
		t.Fatalf("LoadOverrides: %v", err)
	}
	if got := set.ShardForOrg(orgID); got != 7 {
		t.Fatalf("after reload shard = %d, want 7", got)
	}
}

func TestHotOrgSplitsByDeviceAndReadsMerge(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 10)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()
	orgID := "org-hot"
	devices := []string{"dev-hot-0", "dev-hot-1", "dev-hot-2"}
	seedOrgDevices(t, set, orgID, devices)

	if err := set.SetOverride(ctx, orgID, -1, "hot"); err != nil {
		t.Fatalf("SetOverride: %v", err)
	}

	repo := NewShardedTelemetryRepository(set)
	samples := make([]telemetry.Sample, 0, len(devices))
	for _, d := range devices {
		samples = append(samples, telemetry.Sample{DeviceID: d, OrgID: orgID, Raw: []byte(`{}`), Frame: telemetry.TelemetryFrame{CPUPct: 10}})
	}
	if err := repo.SaveBatch(ctx, samples); err != nil {
		t.Fatalf("SaveBatch: %v", err)
	}

	for _, d := range devices {
		want := set.ShardForDevice(orgID, d)
		var count int
		if err := set.Shards[want].DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM telemetry WHERE device_id = ?", d).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", d, err)
		}
		if count != 1 {
			t.Errorf("device %s shard %d rows = %d, want 1", d, want, count)
		}
	}

	got, err := repo.LatestByOrganization(ctx, orgID)
	if err != nil {
		t.Fatalf("LatestByOrganization: %v", err)
	}
	if len(got) != len(devices) {
		t.Fatalf("latest samples = %d, want %d", len(got), len(devices))
	}
	for _, s := range got {
		if !s.HasTelemetry {
			t.Errorf("device %s has no telemetry", s.DeviceID)
		}
	}

	list, err := repo.List(ctx, devices[0], 10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("List = %d entries, want 1", len(list))
	}

	if _, err := repo.DeleteByDevice(ctx, devices[0]); err != nil {
		t.Fatalf("DeleteByDevice: %v", err)
	}
	var remaining int
	if err := set.Shards[set.ShardForDevice(orgID, devices[0])].DB().QueryRowContext(ctx,
		"SELECT COUNT(*) FROM telemetry WHERE device_id = ?", devices[0]).Scan(&remaining); err != nil {
		t.Fatalf("remaining: %v", err)
	}
	if remaining != 0 {
		t.Errorf("rows after delete = %d, want 0", remaining)
	}
}
