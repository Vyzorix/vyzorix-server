package storage

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

const rollupUpsert = ` ON CONFLICT(device_id, bucket_ts) DO UPDATE SET
sample_count=excluded.sample_count, cpu_avg=excluded.cpu_avg, cpu_min=excluded.cpu_min,
cpu_max=excluded.cpu_max, mem_avg=excluded.mem_avg, battery_last=excluded.battery_last,
temp_max=excluded.temp_max, net_rx_sum=excluded.net_rx_sum, net_tx_sum=excluded.net_tx_sum`

func rowsAffected(res interface{ RowsAffected() (int64, error) }) int64 {
	n, err := res.RowsAffected()
	if err != nil {
		return 0
	}
	return n
}

// rollupTierStat is one tier's contribution to a rollup pass.
type rollupTierStat struct {
	tier     string
	rows     int64
	duration time.Duration
}

// RunRollupsOnce aggregates raw telemetry into 1-minute rollups for [from,to)
// on every shard, then derives the 15-minute, 1-hour and 1-day tiers from the
// finer tier. Every write is an upsert, so rerunning a window is safe.
func (r *ShardedTelemetryRepository) RunRollupsOnce(ctx context.Context, from, to time.Time) error {
	durations := map[string]time.Duration{}
	rows := map[string]int64{}

	for i, repo := range r.repos {
		if r.degradedRead(i) {
			continue
		}
		stats, err := repo.rollupWindow(ctx, from, to)
		r.shards.RecordShardResult(i, err)
		if err != nil {
			return err
		}
		for _, s := range stats {
			durations[s.tier] += s.duration
			rows[s.tier] += s.rows
		}
	}

	for tier, d := range durations {
		r.recordRollup(tier, d, rows[tier])
	}

	return nil
}

func (r *TelemetryRepository) rollupWindow(ctx context.Context, from, to time.Time) ([]rollupTierStat, error) {
	fromMs, toMs := from.UnixMilli(), to.UnixMilli()
	stats := make([]rollupTierStat, 0, 4)

	start := time.Now()
	res, err := r.exec(ctx, `
INSERT INTO telemetry_rollup_1m(device_id, bucket_ts, sample_count, cpu_avg, cpu_min, cpu_max, mem_avg, battery_last, temp_max, net_rx_sum, net_tx_sum)
SELECT device_id, (received_at/60000)*60000, COUNT(*), AVG(cpu_percent), MIN(cpu_percent), MAX(cpu_percent),
       AVG(memory_percent), MAX(battery_level), MAX(thermal_temp), SUM(network_rx_bps), SUM(network_tx_bps)
FROM telemetry
WHERE received_at >= ? AND received_at < ?
GROUP BY device_id, (received_at/60000)*60000`+rollupUpsert,
		fromMs, toMs)
	if err != nil {
		return stats, err
	}
	stats = append(stats, rollupTierStat{tier: "1m", rows: rowsAffected(res), duration: time.Since(start)})

	start = time.Now()
	res, err = r.exec(ctx, `
INSERT INTO telemetry_rollup_15m(device_id, bucket_ts, sample_count, cpu_avg, cpu_min, cpu_max, mem_avg, battery_last, temp_max, net_rx_sum, net_tx_sum)
SELECT device_id, (bucket_ts/900000)*900000, SUM(sample_count), AVG(cpu_avg), MIN(cpu_min), MAX(cpu_max),
       AVG(mem_avg), MAX(battery_last), MAX(temp_max), SUM(net_rx_sum), SUM(net_tx_sum)
FROM telemetry_rollup_1m
WHERE bucket_ts >= ? AND bucket_ts < ?
GROUP BY device_id, (bucket_ts/900000)*900000`+rollupUpsert,
		fromMs-int64(15*time.Minute/time.Millisecond), toMs)
	if err != nil {
		return stats, err
	}
	stats = append(stats, rollupTierStat{tier: "15m", rows: rowsAffected(res), duration: time.Since(start)})

	start = time.Now()
	res, err = r.exec(ctx, `
INSERT INTO telemetry_rollup_1h(device_id, bucket_ts, sample_count, cpu_avg, cpu_min, cpu_max, mem_avg, battery_last, temp_max, net_rx_sum, net_tx_sum)
SELECT device_id, (bucket_ts/3600000)*3600000, SUM(sample_count), AVG(cpu_avg), MIN(cpu_min), MAX(cpu_max),
       AVG(mem_avg), MAX(battery_last), MAX(temp_max), SUM(net_rx_sum), SUM(net_tx_sum)
FROM telemetry_rollup_15m
WHERE bucket_ts >= ? AND bucket_ts < ?
GROUP BY device_id, (bucket_ts/3600000)*3600000`+rollupUpsert,
		fromMs-int64(time.Hour/time.Millisecond), toMs)
	if err != nil {
		return stats, err
	}
	stats = append(stats, rollupTierStat{tier: "1h", rows: rowsAffected(res), duration: time.Since(start)})

	start = time.Now()
	res, err = r.exec(ctx, `
INSERT INTO telemetry_rollup_1d(device_id, bucket_ts, sample_count, cpu_avg, cpu_min, cpu_max, mem_avg, battery_last, temp_max, net_rx_sum, net_tx_sum)
SELECT device_id, (bucket_ts/86400000)*86400000, SUM(sample_count), AVG(cpu_avg), MIN(cpu_min), MAX(cpu_max),
       AVG(mem_avg), MAX(battery_last), MAX(temp_max), SUM(net_rx_sum), SUM(net_tx_sum)
FROM telemetry_rollup_1h
WHERE bucket_ts >= ? AND bucket_ts < ?
GROUP BY device_id, (bucket_ts/86400000)*86400000`+rollupUpsert,
		fromMs-int64(24*time.Hour/time.Millisecond), toMs)
	if err != nil {
		return stats, err
	}
	stats = append(stats, rollupTierStat{tier: "1d", rows: rowsAffected(res), duration: time.Since(start)})

	return stats, nil
}

// RunRollups runs the aggregation every interval and prunes the tiers hourly.
func (r *ShardedTelemetryRepository) RunRollups(ctx context.Context, log *slog.Logger, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	ticks := 0

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now().UTC()
			to := now.Truncate(time.Minute)
			from := to.Add(-time.Minute)

			if err := r.RunRollupsOnce(ctx, from, to); err != nil && log != nil {
				log.Warn("telemetry rollup failed", "err", err)
			}

			ticks++
			if ticks%60 == 0 {
				// Raw samples are the 2-hour tier; rollups carry the long tail.
				if _, err := r.DeleteOlderThan(ctx, now.Add(-r.rawRetention).UnixMilli()); err != nil && log != nil {
					log.Warn("telemetry raw retention failed", "err", err)
				}
				if err := r.PruneRollups(ctx, now); err != nil && log != nil {
					log.Warn("telemetry rollup prune failed", "err", err)
				}
			}
		}
	}
}

var rollupTables = map[string]string{
	"1m":  "telemetry_rollup_1m",
	"15m": "telemetry_rollup_15m",
	"1h":  "telemetry_rollup_1h",
	"1d":  "telemetry_rollup_1d",
}

// DeleteRollupsBefore removes rollup rows older than cutoff for one tier on
// every shard.
func (r *ShardedTelemetryRepository) DeleteRollupsBefore(ctx context.Context, tier string, cutoff time.Time) error {
	table, ok := rollupTables[tier]
	if !ok {
		return fmt.Errorf("storage: unknown rollup tier %q", tier)
	}

	start := time.Now()
	var deleted int64

	for i, repo := range r.repos {
		if r.degradedRead(i) {
			continue
		}
		res, err := repo.exec(ctx, "DELETE FROM "+table+" WHERE bucket_ts < ?", cutoff.UnixMilli())
		r.shards.RecordShardResult(i, err)
		if err != nil {
			return err
		}
		deleted += rowsAffected(res)
	}

	r.recordRetention(tier, deleted, time.Since(start))

	return nil
}

// PruneRollups applies the default per-tier retention windows.
func (r *ShardedTelemetryRepository) PruneRollups(ctx context.Context, now time.Time) error {
	windows := map[string]time.Duration{
		"1m":  r.rollup1mRetention,
		"15m": r.rollup15mRetention,
		"1h":  r.rollup1hRetention,
		"1d":  r.rollup1dRetention,
	}

	for tier, window := range windows {
		if err := r.DeleteRollupsBefore(ctx, tier, now.Add(-window)); err != nil {
			return err
		}
	}

	return nil
}
