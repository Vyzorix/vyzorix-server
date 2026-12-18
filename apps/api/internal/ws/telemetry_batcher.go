package hub

import (
	"context"
	"errors"
	"log/slog"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

// errShardCircuitOpen means the shard's breaker is open. The batch is held in
// memory (and the shard queue fills, then drops by policy) instead of being
// written or discarded, so a slow or down shard degrades gracefully.
var errShardCircuitOpen = errors.New("telemetry shard circuit open")

// telemetryBatcher decouples frame ingestion from persistence. Reads enqueue; a
// single writer drains and persists in batches (one transaction per batch). The
// queue is large enough to absorb a fleet burst, and the drop policy decides
// what happens when it fills.
type telemetryBatcher struct {
	router         shardRouter
	repo           telemetry.Repository
	log            *slog.Logger
	ch             chan telemetry.Sample
	done           chan struct{}
	dropPolicy     string
	flushInterval  time.Duration
	shard          int
	retryMax       int
	batchSize      int
	submitted      int64
	persisted      int64
	dropped        int64
	errors         int64
	lastFlushNanos int64
	lastWriteNanos int64
	lastBatchRows  int64
	closeOnce      sync.Once
}

func newTelemetryBatcher(repo telemetry.Repository, log *slog.Logger, queueSize, batchSize int, flush time.Duration) *telemetryBatcher {
	if queueSize <= 0 {
		queueSize = 200000
	}
	if batchSize <= 0 {
		batchSize = 500
	}
	if flush <= 0 {
		flush = 100 * time.Millisecond
	}

	return &telemetryBatcher{
		repo:          repo,
		log:           log,
		ch:            make(chan telemetry.Sample, queueSize),
		batchSize:     batchSize,
		flushInterval: flush,
		retryMax:      5,
		done:          make(chan struct{}),
	}
}

func (b *telemetryBatcher) Start(ctx context.Context) {
	go b.run(ctx)
}

// Submit enqueues a sample according to the configured drop policy.
func (b *telemetryBatcher) Submit(s telemetry.Sample) {
	select {
	case <-b.done:
		atomic.AddInt64(&b.dropped, 1)
		return
	default:
	}

	if b.dropPolicy == "oldest" || b.dropPolicy == "drop" {
		select {
		case b.ch <- s:
			atomic.AddInt64(&b.submitted, 1)
		default:
			if b.dropPolicy == "oldest" {
				select {
				case <-b.ch:
					atomic.AddInt64(&b.dropped, 1)
				default:
				}
				select {
				case b.ch <- s:
					atomic.AddInt64(&b.submitted, 1)
				default:
					atomic.AddInt64(&b.dropped, 1)
				}
				return
			}
			atomic.AddInt64(&b.dropped, 1)
		}
		return
	}

	select {
	case <-b.done:
		atomic.AddInt64(&b.dropped, 1)
	case b.ch <- s:
		atomic.AddInt64(&b.submitted, 1)
	}
}

// WithDropPolicy sets the overload behaviour: "oldest" (drop the oldest queued
// sample), "drop" (drop the new sample), or "block" (backpressure, the default).
func (b *shardedTelemetryBatcher) WithDropPolicy(policy string) *shardedTelemetryBatcher {
	for _, batcher := range b.batchers {
		batcher.dropPolicy = policy
	}
	return b
}

func (b *telemetryBatcher) Stats() (submitted, persisted, dropped, errs int64) {
	return atomic.LoadInt64(&b.submitted), atomic.LoadInt64(&b.persisted),
		atomic.LoadInt64(&b.dropped), atomic.LoadInt64(&b.errors)
}

func (b *telemetryBatcher) run(ctx context.Context) {
	ticker := time.NewTicker(b.flushInterval)
	defer ticker.Stop()

	batch := make([]telemetry.Sample, 0, b.batchSize)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		start := time.Now()
		err := b.save(batch)
		atomic.StoreInt64(&b.lastFlushNanos, int64(time.Since(start)))

		switch {
		case err == nil:
			atomic.StoreInt64(&b.lastBatchRows, int64(len(batch)))
			atomic.AddInt64(&b.persisted, int64(len(batch)))
			batch = batch[:0]
		case errors.Is(err, errShardCircuitOpen):
		// Breaker open: keep the batch and let the queue fill so Submit's
		// drop policy applies instead of growing memory without bound.
		default:
			atomic.AddInt64(&b.errors, 1)
			if b.log != nil {
				b.log.Warn("telemetry batch save failed", "shard", b.shard, "count", len(batch), "err", err)
			}
			// Keep the batch for the next tick; idempotent inserts make the
			// retry safe. Cap growth so a permanently broken shard cannot OOM.
			if len(batch) > b.batchSize*4 {
				drop := len(batch) - b.batchSize
				batch = append(batch[:0], batch[drop:]...)
				atomic.AddInt64(&b.dropped, int64(drop))
			}
		}
	}

	for {
		// Stop pulling from the queue while the shard is open, so backpressure
		// reaches Submit (which drops by policy) rather than buffering forever.
		var recv <-chan telemetry.Sample = b.ch
		if b.router != nil && b.router.ShardDegraded(b.shard) && len(batch) > 0 {
			recv = nil
		}

		select {
		case <-ctx.Done():
			flush()
			b.closeOnce.Do(func() { close(b.done) })
			return
		case s := <-recv:
			batch = append(batch, s)
			if len(batch) >= b.batchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (b *telemetryBatcher) save(batch []telemetry.Sample) error {
	if b.router != nil && !b.router.AllowShard(b.shard) {
		return errShardCircuitOpen
	}

	attempts := b.retryMax
	if attempts <= 0 {
		attempts = 1
	}

	var lastErr error

	for attempt := 0; attempt < attempts; attempt++ {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if bs, ok := b.repo.(telemetry.BatchSaver); ok {
			lastErr = bs.SaveBatch(ctx, batch)
		} else {
			lastErr = nil
			for _, s := range batch {
				if err := b.repo.Save(ctx, s.DeviceID, s.Raw, s.Frame); err != nil {
					lastErr = err
					break
				}
			}
		}
		cancel()
		atomic.StoreInt64(&b.lastWriteNanos, int64(time.Since(start)))

		if b.router != nil {
			b.router.RecordShardResult(b.shard, lastErr)
		}
		if lastErr == nil {
			return nil
		}

		// Capped exponential backoff with jitter; SQLite has a single writer, so
		// a transient busy error usually clears within a few hundred ms.
		backoff := time.Duration(attempt+1) * 100 * time.Millisecond
		if backoff > 2*time.Second {
			backoff = 2 * time.Second
		}
		time.Sleep(backoff + time.Duration(rand.Int63n(int64(50*time.Millisecond))))
	}

	return lastErr
}

// shardRouter is implemented by a sharded telemetry repository.
type shardRouter interface {
	ShardForOrg(orgID string) int
	ShardForDevice(orgID, deviceID string) int
	ShardCount() int
	RepoForShard(i int) telemetry.Repository
	AllowShard(i int) bool
	ShardDegraded(i int) bool
	RecordShardResult(i int, err error)
}

// shardedTelemetryBatcher runs one writer per shard so the shards drain in
// parallel. A single-shard deployment gets exactly one writer.
type shardedTelemetryBatcher struct {
	router   shardRouter
	batchers []*telemetryBatcher
}

func newShardedTelemetryBatcher(repo telemetry.Repository, log *slog.Logger, queue, batch int, flush time.Duration) *shardedTelemetryBatcher {
	if router, ok := repo.(shardRouter); ok {
		n := router.ShardCount()
		perShard := queue / n
		if perShard < 10000 {
			perShard = 10000
		}
		batchers := make([]*telemetryBatcher, n)
		for i := 0; i < n; i++ {
			batchers[i] = newTelemetryBatcher(router.RepoForShard(i), log, perShard, batch, flush)
			batchers[i].router = router
			batchers[i].shard = i
		}
		return &shardedTelemetryBatcher{router: router, batchers: batchers}
	}
	return &shardedTelemetryBatcher{batchers: []*telemetryBatcher{newTelemetryBatcher(repo, log, queue, batch, flush)}}
}

func (b *shardedTelemetryBatcher) Start(ctx context.Context) {
	for _, batcher := range b.batchers {
		batcher.Start(ctx)
	}

	go b.logStats(ctx)
}

// SetRetryMax sets the per-flush retry budget for every shard writer.
func (b *shardedTelemetryBatcher) SetRetryMax(n int) {
	if n <= 0 {
		return
	}
	for _, batcher := range b.batchers {
		batcher.retryMax = n
	}
}

func (b *shardedTelemetryBatcher) logStats(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	type counters struct{ submitted, persisted, dropped, errs int64 }
	last := make([]counters, len(b.batchers))

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for i, batcher := range b.batchers {
				if batcher.log == nil {
					continue
				}
				submitted, persisted, dropped, errs := batcher.Stats()
				previous := last[i]
				last[i] = counters{submitted: submitted, persisted: persisted, dropped: dropped, errs: errs}
				// Stats are cumulative, so an idle deployment reports the same
				// numbers every tick. Logging that per shard every 30s drowned
				// every real event in the window; speak only when a counter moved.
				if submitted == previous.submitted && persisted == previous.persisted &&
					dropped == previous.dropped && errs == previous.errs {
					continue
				}
				batcher.log.Info("telemetry batcher stats",
					"shard", i, "submitted", submitted, "persisted", persisted,
					"dropped", dropped, "errors", errs)
			}
		}
	}
}

func (b *shardedTelemetryBatcher) Submit(s telemetry.Sample) {
	idx := 0
	if b.router != nil {
		idx = b.router.ShardForDevice(s.OrgID, s.DeviceID)
	}
	if idx < 0 || idx >= len(b.batchers) {
		idx = 0
	}
	b.batchers[idx].Submit(s)
}

// BatcherShardStats is one shard writer's counters and current queue depth.
type BatcherShardStats struct {
	Shard         int
	Submitted     int64
	Persisted     int64
	Dropped       int64
	Errors        int64
	QueueDepth    int
	LastBatchRows int
	FlushSeconds  float64
	WriteSeconds  float64
	CircuitOpen   bool
}

// Stats returns per-shard writer statistics.
func (b *shardedTelemetryBatcher) Stats() []BatcherShardStats {
	out := make([]BatcherShardStats, len(b.batchers))
	for i, batcher := range b.batchers {
		submitted, persisted, dropped, errs := batcher.Stats()
		out[i] = BatcherShardStats{
			Shard:         i,
			Submitted:     submitted,
			Persisted:     persisted,
			Dropped:       dropped,
			Errors:        errs,
			QueueDepth:    len(batcher.ch),
			LastBatchRows: int(atomic.LoadInt64(&batcher.lastBatchRows)),
			FlushSeconds:  float64(atomic.LoadInt64(&batcher.lastFlushNanos)) / float64(time.Second),
			WriteSeconds:  float64(atomic.LoadInt64(&batcher.lastWriteNanos)) / float64(time.Second),
			CircuitOpen:   batcher.router != nil && batcher.router.ShardDegraded(i),
		}
	}
	return out
}
