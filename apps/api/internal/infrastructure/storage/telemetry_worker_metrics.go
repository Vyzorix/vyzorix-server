package storage

import (
	"sync/atomic"
	"time"
)

// TelemetryWorkerSnapshot is a point-in-time view of the rollup and retention
// workers, exported for the metrics surface.
type TelemetryWorkerSnapshot struct {
	RollupSeconds    map[string]float64
	RollupRows       map[string]int64
	RetentionDeleted map[string]int64
	RetentionSeconds float64
}

// recordRollup stores the duration of the last rollup pass for one tier and
// adds that pass's rows to the tier's running total.
func (r *ShardedTelemetryRepository) recordRollup(tier string, d time.Duration, rows int64) {
	r.workerMu.Lock()
	defer r.workerMu.Unlock()

	if r.rollupSeconds == nil {
		r.rollupSeconds = map[string]float64{}
	}
	if r.rollupRows == nil {
		r.rollupRows = map[string]int64{}
	}
	r.rollupSeconds[tier] = d.Seconds()
	if rows > 0 {
		r.rollupRows[tier] += rows
	}
}

func (r *ShardedTelemetryRepository) recordRetention(tier string, deleted int64, d time.Duration) {
	atomic.StoreInt64(&r.lastRetentionNanos, int64(d))
	if deleted <= 0 {
		return
	}
	switch tier {
	case "raw":
		atomic.AddInt64(&r.retentionRaw, deleted)
	case "1m":
		atomic.AddInt64(&r.retention1m, deleted)
	case "15m":
		atomic.AddInt64(&r.retention15m, deleted)
	case "1h":
		atomic.AddInt64(&r.retention1h, deleted)
	case "1d":
		atomic.AddInt64(&r.retention1d, deleted)
	}
}

// WorkerSnapshot returns the rollup/retention worker counters.
func (r *ShardedTelemetryRepository) WorkerSnapshot() TelemetryWorkerSnapshot {
	r.workerMu.RLock()
	seconds := make(map[string]float64, len(r.rollupSeconds))
	for tier, v := range r.rollupSeconds {
		seconds[tier] = v
	}
	rows := make(map[string]int64, len(r.rollupRows))
	for tier, v := range r.rollupRows {
		rows[tier] = v
	}
	r.workerMu.RUnlock()

	return TelemetryWorkerSnapshot{
		RollupSeconds:    seconds,
		RollupRows:       rows,
		RetentionSeconds: float64(atomic.LoadInt64(&r.lastRetentionNanos)) / float64(time.Second),
		RetentionDeleted: map[string]int64{
			"raw": atomic.LoadInt64(&r.retentionRaw),
			"1m":  atomic.LoadInt64(&r.retention1m),
			"15m": atomic.LoadInt64(&r.retention15m),
			"1h":  atomic.LoadInt64(&r.retention1h),
			"1d":  atomic.LoadInt64(&r.retention1d),
		},
	}
}
