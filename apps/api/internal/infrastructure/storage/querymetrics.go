package storage

import (
	"context"
	"database/sql"
	"sync/atomic"
	"time"
)

// queryLatBucketsMs are the upper bounds (inclusive, milliseconds) of the
// latency histogram buckets. The final histogram slot is the overflow bucket
// for durations above the last bound. Buckets are coarse but enough to see
// p50/p95/p99 shift and to distinguish queueing from slow queries.
var queryLatBucketsMs = []int64{1, 2, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000}

const queryLatBucketCount = 13 // len(queryLatBucketsMs); +1 for overflow

type latencyHistogram struct {
	counts [queryLatBucketCount + 1]atomic.Int64
}

func (h *latencyHistogram) observe(d time.Duration) {
	ms := d.Milliseconds()
	idx := queryLatBucketCount
	for i, ub := range queryLatBucketsMs {
		if ms <= ub {
			idx = i
			break
		}
	}
	h.counts[idx].Add(1)
}

func (h *latencyHistogram) total() int64 {
	var t int64
	for i := range h.counts {
		t += h.counts[i].Load()
	}
	return t
}

// percentile returns the upper bound (ms) of the bucket holding the p-th
// percentile using the nearest-rank method.
func (h *latencyHistogram) percentile(p float64) (int64, bool) {
	total := h.total()
	if total == 0 {
		return 0, false
	}
	rank := int64(p*float64(total) + 0.999999)
	if rank < 1 {
		rank = 1
	}
	var cum int64
	for i := range h.counts {
		cum += h.counts[i].Load()
		if cum >= rank {
			if i < queryLatBucketCount {
				return queryLatBucketsMs[i], true
			}
			return queryLatBucketsMs[queryLatBucketCount-1], true
		}
	}
	return queryLatBucketsMs[queryLatBucketCount-1], true
}

var (
	queryLatencyHist latencyHistogram
	execLatencyHist  latencyHistogram
)

// QueryLatencySnapshot returns p50/p95/p99 (ms) and the sample count for reads
// ("query") and writes ("exec"). It is process-wide across all shards/backends.
func QueryLatencySnapshot() map[string]any {
	snap := func(h *latencyHistogram) map[string]any {
		p50, ok := h.percentile(0.50)
		if !ok {
			return map[string]any{"count": int64(0)}
		}
		p95, _ := h.percentile(0.95)
		p99, _ := h.percentile(0.99)
		return map[string]any{
			"count":  h.total(),
			"p50_ms": p50,
			"p95_ms": p95,
			"p99_ms": p99,
		}
	}
	return map[string]any{
		"query": snap(&queryLatencyHist),
		"exec":  snap(&execLatencyHist),
	}
}

// timedQuerier instruments a Querier, recording per-call latency. It sits above
// database/sql, so it works for both the sqlite and libsql drivers.
type timedQuerier struct{ q Querier }

// instrumentQuerier wraps q so every query/exec records latency.
func instrumentQuerier(q Querier) Querier { return timedQuerier{q: q} }

func (t timedQuerier) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	start := time.Now()
	res, err := t.q.ExecContext(ctx, query, args...)
	execLatencyHist.observe(time.Since(start))
	return res, err
}

func (t timedQuerier) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	start := time.Now()
	rows, err := t.q.QueryContext(ctx, query, args...)
	queryLatencyHist.observe(time.Since(start))
	return rows, err
}

func (t timedQuerier) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	start := time.Now()
	row := t.q.QueryRowContext(ctx, query, args...)
	queryLatencyHist.observe(time.Since(start))
	return row
}
