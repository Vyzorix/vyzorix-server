package storage

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

// ShardedTelemetryRepository routes telemetry to the shard that owns the
// device's organisation. Shard 0 holds the control plane (including the devices
// table), so it can resolve device -> organisation for callers that only have a
// device ID.
type ShardedTelemetryRepository struct {
	rollupSeconds      map[string]float64
	control            *sql.DB
	shards             *ShardSet
	rollupRows         map[string]int64
	repos              []*TelemetryRepository
	readRepos          []*TelemetryRepository
	retentionRaw       int64
	rollup1hRetention  time.Duration
	rollup1dRetention  time.Duration
	rollup15mRetention time.Duration
	rollup1mRetention  time.Duration
	lastRetentionNanos int64
	rawRetention       time.Duration
	retention1m        int64
	retention15m       int64
	retention1h        int64
	retention1d        int64
	workerMu           sync.RWMutex
}

// NewShardedTelemetryRepository builds one repository per shard.
func NewShardedTelemetryRepository(shards *ShardSet) *ShardedTelemetryRepository {
	repos := make([]*TelemetryRepository, shards.Count)
	readRepos := make([]*TelemetryRepository, shards.Count)
	for i, sh := range shards.Shards {
		repos[i] = NewTelemetryRepository(sh.DB())
		// Tolerant reads run against the embedded replica when configured; ReadDB
		// falls back to the primary, so this is safe with no replica.
		readRepos[i] = NewTelemetryRepository(sh.ReadDB())
	}

	return &ShardedTelemetryRepository{
		shards:             shards,
		repos:              repos,
		readRepos:          readRepos,
		control:            shards.Control(),
		rawRetention:       2 * time.Hour,
		rollup1mRetention:  24 * time.Hour,
		rollup15mRetention: 30 * 24 * time.Hour,
		rollup1hRetention:  90 * 24 * time.Hour,
		rollup1dRetention:  730 * 24 * time.Hour,
		rollupSeconds:      map[string]float64{},
		rollupRows:         map[string]int64{},
	}
}

func (r *ShardedTelemetryRepository) repoForOrg(orgID string) *TelemetryRepository {
	return r.repos[r.shards.ShardForOrg(orgID)]
}

// AllowShard reports whether the shard breaker permits a call.
func (r *ShardedTelemetryRepository) AllowShard(i int) bool { return r.shards.AllowShard(i) }

// ShardDegraded reports whether the shard breaker is open.
func (r *ShardedTelemetryRepository) ShardDegraded(i int) bool {
	return r.shards.BreakerState(i) == BreakerOpen
}

// RecordShardResult feeds a call result into the shard breaker.
func (r *ShardedTelemetryRepository) RecordShardResult(i int, err error) {
	r.shards.RecordShardResult(i, err)
}

// degradedRead reports whether a read against shard i should short-circuit to
// an empty result instead of blocking on a failing database.
func (r *ShardedTelemetryRepository) degradedRead(i int) bool {
	return !r.shards.AllowShard(i)
}

func (r *ShardedTelemetryRepository) orgForDevice(ctx context.Context, deviceID string) (string, error) {
	var org sql.NullString

	err := r.control.QueryRowContext(ctx,
		"SELECT organization_id FROM devices WHERE id = ?", deviceID).Scan(&org)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return org.String, nil
}

func (r *ShardedTelemetryRepository) Save(ctx context.Context, deviceID string, raw []byte, frame telemetry.TelemetryFrame) error {
	org, err := r.orgForDevice(ctx, deviceID)
	if err != nil {
		return err
	}

	idx := r.shards.ShardForDevice(org, deviceID)
	if !r.shards.AllowShard(idx) {
		return ErrShardUnavailable
	}
	err = r.repos[idx].Save(ctx, deviceID, raw, frame)
	r.shards.RecordShardResult(idx, err)
	return err
}

// SaveBatch groups samples by their organisation's shard and writes each group
// in one transaction on that shard.
func (r *ShardedTelemetryRepository) SaveBatch(ctx context.Context, samples []telemetry.Sample) error {
	groups := make([][]telemetry.Sample, r.shards.Count)

	for _, s := range samples {
		org := s.OrgID
		if org == "" {
			resolved, err := r.orgForDevice(ctx, s.DeviceID)
			if err != nil {
				return err
			}
			org = resolved
		}
		idx := r.shards.ShardForDevice(org, s.DeviceID)
		groups[idx] = append(groups[idx], s)
	}

	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		if !r.shards.AllowShard(i) {
			continue
		}
		err := r.repos[i].SaveBatch(ctx, group)
		r.shards.RecordShardResult(i, err)
		if err != nil {
			return err
		}
	}

	return nil
}

func (r *ShardedTelemetryRepository) List(ctx context.Context, deviceID string, limit int) ([]telemetry.TelemetryEntry, error) {
	org, err := r.orgForDevice(ctx, deviceID)
	if err != nil {
		return nil, err
	}

	if r.shards.IsHotOrg(org) {
		var out []telemetry.TelemetryEntry
		for i, repo := range r.repos {
			if r.degradedRead(i) {
				continue
			}
			entries, listErr := repo.List(ctx, deviceID, limit)
			r.shards.RecordShardResult(i, listErr)
			if listErr != nil {
				return nil, listErr
			}
			out = append(out, entries...)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ReceivedAt.After(out[j].ReceivedAt) })
		if len(out) > limit {
			out = out[:limit]
		}
		return out, nil
	}

	idx := r.shards.ShardForOrg(org)
	if r.degradedRead(idx) {
		return []telemetry.TelemetryEntry{}, nil
	}
	entries, err := r.readRepos[idx].List(ctx, deviceID, limit)
	r.shards.RecordShardResult(idx, err)
	return entries, err
}

func (r *ShardedTelemetryRepository) ListSince(ctx context.Context, deviceID string, sinceTimestamp int64, limit int) ([]telemetry.TelemetryEntry, error) {
	org, err := r.orgForDevice(ctx, deviceID)
	if err != nil {
		return nil, err
	}

	if r.shards.IsHotOrg(org) {
		var out []telemetry.TelemetryEntry
		for i, repo := range r.repos {
			if r.degradedRead(i) {
				continue
			}
			entries, listErr := repo.ListSince(ctx, deviceID, sinceTimestamp, limit)
			r.shards.RecordShardResult(i, listErr)
			if listErr != nil {
				return nil, listErr
			}
			out = append(out, entries...)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ReceivedAt.Before(out[j].ReceivedAt) })
		if len(out) > limit {
			out = out[:limit]
		}
		return out, nil
	}

	idx := r.shards.ShardForOrg(org)
	if r.degradedRead(idx) {
		return []telemetry.TelemetryEntry{}, nil
	}
	entries, err := r.readRepos[idx].ListSince(ctx, deviceID, sinceTimestamp, limit)
	r.shards.RecordShardResult(idx, err)
	return entries, err
}

func (r *ShardedTelemetryRepository) Count(ctx context.Context, deviceID string) (int, error) {
	org, err := r.orgForDevice(ctx, deviceID)
	if err != nil {
		return 0, err
	}

	if r.shards.IsHotOrg(org) {
		total := 0
		for i, repo := range r.repos {
			if r.degradedRead(i) {
				continue
			}
			n, countErr := repo.Count(ctx, deviceID)
			r.shards.RecordShardResult(i, countErr)
			if countErr != nil {
				return 0, countErr
			}
			total += n
		}
		return total, nil
	}

	idx := r.shards.ShardForOrg(org)
	if r.degradedRead(idx) {
		return 0, nil
	}
	n, err := r.readRepos[idx].Count(ctx, deviceID)
	r.shards.RecordShardResult(idx, err)
	return n, err
}

func (r *ShardedTelemetryRepository) DeleteOlderThan(ctx context.Context, olderThanTimestamp int64) (int64, error) {
	start := time.Now()
	var total int64

	for i, repo := range r.repos {
		if r.degradedRead(i) {
			continue
		}
		n, err := repo.DeleteOlderThan(ctx, olderThanTimestamp)
		r.shards.RecordShardResult(i, err)
		if err != nil {
			return total, err
		}
		total += n
	}

	r.recordRetention("raw", total, time.Since(start))

	return total, nil
}

func (r *ShardedTelemetryRepository) DeleteByDeviceIDs(ctx context.Context, deviceIDs []string) (int64, error) {
	groups := make([][]string, r.shards.Count)

	for _, id := range deviceIDs {
		org, err := r.orgForDevice(ctx, id)
		if err != nil {
			return 0, err
		}
		idx := r.shards.ShardForDevice(org, id)
		groups[idx] = append(groups[idx], id)
	}

	var total int64

	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		n, err := r.repos[i].DeleteByDeviceIDs(ctx, group)
		if err != nil {
			return total, err
		}
		total += n
	}

	return total, nil
}

func (r *ShardedTelemetryRepository) DeleteByDevice(ctx context.Context, deviceID string) (int64, error) {
	org, err := r.orgForDevice(ctx, deviceID)
	if err != nil {
		return 0, err
	}

	if r.shards.IsHotOrg(org) {
		var total int64
		for _, repo := range r.repos {
			n, delErr := repo.DeleteByDevice(ctx, deviceID)
			if delErr != nil {
				return total, delErr
			}
			total += n
		}
		return total, nil
	}

	return r.repoForOrg(org).DeleteByDevice(ctx, deviceID)
}

// LatestByOrganization reads the organisation's devices from the control shard
// and their latest telemetry from the organisation's shard, then merges them.
// The two tables live on different shards, so this cannot be a SQL join.
func (r *ShardedTelemetryRepository) LatestByOrganization(ctx context.Context, orgID string) ([]telemetry.EstateSample, error) {
	type deviceRow struct {
		id, name, model, class string
		online                 bool
		lastSeen               int64
	}

	rows, err := r.control.QueryContext(ctx, `
		SELECT id, COALESCE(device_name, ''), COALESCE(model, ''), COALESCE(device_class, ''),
		       COALESCE(online, 0), COALESCE(last_seen, 0)
		FROM devices
		WHERE organization_id = ? AND deregistered_at IS NULL
		ORDER BY device_name ASC, id ASC`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var devices []deviceRow

	for rows.Next() {
		var d deviceRow
		var online int
		if scanErr := rows.Scan(&d.id, &d.name, &d.model, &d.class, &online, &d.lastSeen); scanErr != nil {
			return nil, scanErr
		}
		d.online = online != 0
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	latest := make(map[string]telemetry.EstateSample)
	if len(devices) > 0 {
		indexes := []int{r.shards.ShardForOrg(orgID)}
		if r.shards.IsHotOrg(orgID) {
			indexes = nil
			for i := 0; i < r.shards.Count; i++ {
				indexes = append(indexes, i)
			}
		}

		for _, idx := range indexes {
			if r.degradedRead(idx) {
				continue
			}
			db := r.shards.Shards[idx].ReadDB()
			lrows, queryErr := db.QueryContext(ctx, `
				SELECT device_id, received_at, risk_score, risk_tier, cpu_percent, memory_percent,
				       app_heap_percent, battery_level, battery_temp_c, network_utilization_percent,
				       storage_data_free_bytes, storage_data_total_bytes, thermal_status,
				       cpu_available, load_available, container_network_available, selinux_available
				FROM telemetry_latest`)
			if queryErr != nil {
				r.shards.RecordShardResult(idx, queryErr)
				return nil, queryErr
			}

			for lrows.Next() {
				var s telemetry.EstateSample
				var cpuAvail, loadAvail, containerAvail, selinuxAvail int
				if scanErr := lrows.Scan(&s.DeviceID, &s.ReceivedAt, &s.RiskScore, &s.RiskTier,
					&s.CPUPct, &s.MemoryPct, &s.AppHeapPct, &s.BatteryLevel, &s.BatteryTempC,
					&s.NetworkUtilizationPct, &s.StorageDataFreeBytes, &s.StorageDataTotalBytes,
					&s.ThermalStatus, &cpuAvail, &loadAvail, &containerAvail, &selinuxAvail); scanErr != nil {
					_ = lrows.Close() //nolint:sqlclosecheck // close error is not actionable on a read path
					return nil, scanErr
				}
				s.CPUPctAvailable = cpuAvail != 0
				s.LoadAvailable = loadAvail != 0
				s.ContainerNetworkAvailable = containerAvail != 0
				s.SelinuxAvailable = selinuxAvail != 0
				s.HasTelemetry = s.ReceivedAt > 0
				latest[s.DeviceID] = s
			}
			if err := lrows.Err(); err != nil {
				_ = lrows.Close()
				r.shards.RecordShardResult(idx, err)
				return nil, err
			}
			_ = lrows.Close()
			r.shards.RecordShardResult(idx, nil)
		}
	}

	out := make([]telemetry.EstateSample, 0, len(devices))
	for _, d := range devices {
		s := latest[d.id]
		s.DeviceID = d.id
		s.Name = d.name
		s.Model = d.model
		s.DeviceClass = d.class
		s.Online = d.online
		s.LastSeen = d.lastSeen
		out = append(out, s)
	}

	return out, nil
}

func (r *ShardedTelemetryRepository) PruneDeviceTelemetry(ctx context.Context, deviceID string, maxEntries int) error {
	org, err := r.orgForDevice(ctx, deviceID)
	if err != nil {
		return err
	}

	if r.shards.IsHotOrg(org) {
		for _, repo := range r.repos {
			if pruneErr := repo.PruneDeviceTelemetry(ctx, deviceID, maxEntries); pruneErr != nil {
				return pruneErr
			}
		}
		return nil
	}
	return r.repoForOrg(org).PruneDeviceTelemetry(ctx, deviceID, maxEntries)
}

func (r *ShardedTelemetryRepository) PruneAllDevices(ctx context.Context, maxEntriesPerDevice int) error {
	for i, repo := range r.repos {
		if r.degradedRead(i) {
			continue
		}
		err := repo.PruneAllDevices(ctx, maxEntriesPerDevice)
		r.shards.RecordShardResult(i, err)
		if err != nil {
			return err
		}
	}

	return nil
}

// ShardForOrg exposes the router so the ingest batcher can pick a shard.
func (r *ShardedTelemetryRepository) ShardForOrg(orgID string) int {
	return r.shards.ShardForOrg(orgID)
}

// ShardCount exposes the number of shards.
func (r *ShardedTelemetryRepository) ShardCount() int {
	return r.shards.Count
}

// ShardForDevice routes one device, including hot organisations.
func (r *ShardedTelemetryRepository) ShardForDevice(orgID, deviceID string) int {
	return r.shards.ShardForDevice(orgID, deviceID)
}

// RepoForShard returns the repository for one shard, for a per-shard writer.
func (r *ShardedTelemetryRepository) RepoForShard(i int) telemetry.Repository {
	return r.repos[i]
}

// RollupSeries routes the rollup read to the organisation's shard.
func (r *ShardedTelemetryRepository) RollupSeries(ctx context.Context, deviceID string, from, to int64, tier string) ([]telemetry.TelemetryEntry, error) {
	org, err := r.orgForDevice(ctx, deviceID)
	if err != nil {
		return nil, err
	}

	if r.shards.IsHotOrg(org) {
		var out []telemetry.TelemetryEntry
		for i, repo := range r.repos {
			if r.degradedRead(i) {
				continue
			}
			entries, listErr := repo.RollupSeries(ctx, deviceID, from, to, tier)
			r.shards.RecordShardResult(i, listErr)
			if listErr != nil {
				return nil, listErr
			}
			out = append(out, entries...)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ReceivedAt.Before(out[j].ReceivedAt) })
		return out, nil
	}

	idx := r.shards.ShardForOrg(org)
	if r.degradedRead(idx) {
		return []telemetry.TelemetryEntry{}, nil
	}
	entries, err := r.readRepos[idx].RollupSeries(ctx, deviceID, from, to, tier)
	r.shards.RecordShardResult(idx, err)
	return entries, err
}

// WithRetention overrides the tier retention windows. Zero values keep the
// defaults.
func (r *ShardedTelemetryRepository) WithRetention(raw, r1m, r15m, r1h, r1d time.Duration) *ShardedTelemetryRepository {
	if raw > 0 {
		r.rawRetention = raw
	}
	if r1m > 0 {
		r.rollup1mRetention = r1m
	}
	if r15m > 0 {
		r.rollup15mRetention = r15m
	}
	if r1h > 0 {
		r.rollup1hRetention = r1h
	}
	if r1d > 0 {
		r.rollup1dRetention = r1d
	}
	return r
}
