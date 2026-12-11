package metrics

import (
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
)

// BatcherShardStats mirrors the ingest writer counters without importing the
// WebSocket package (which would invert the dependency direction).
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

// WorkerStats mirrors the rollup/retention worker counters from storage.
type WorkerStats struct {
	RollupSeconds    map[string]float64
	RollupRows       map[string]int64
	RetentionDeleted map[string]int64
	RetentionSeconds float64
}

// LiveSources are read on every scrape.
type LiveSources struct {
	BatcherStats  func() []BatcherShardStats
	ShardUp       func() []bool
	ShardBreaker  func() []string
	WorkerStats   func() WorkerStats
	WSConnections func() int
	WSGoroutines  func() int
	WSSendQueue   func() int
	MQDepth       func() (int, int64)
}

var (
	descTelemetrySubmitted = prometheus.NewDesc(namespace+"_telemetry_submitted_total", "Telemetry frames submitted to a shard writer.", []string{"shard"}, nil)
	descTelemetryPersisted = prometheus.NewDesc(namespace+"_telemetry_persisted_total", "Telemetry frames persisted by a shard writer.", []string{"shard"}, nil)
	descTelemetryDropped   = prometheus.NewDesc(namespace+"_telemetry_dropped_total", "Telemetry frames dropped by a shard writer.", []string{"shard"}, nil)
	descTelemetryErrors    = prometheus.NewDesc(namespace+"_telemetry_errors_total", "Telemetry batch write errors by shard.", []string{"shard"}, nil)
	descTelemetryQueue     = prometheus.NewDesc(namespace+"_telemetry_queue_depth", "In-memory telemetry queue depth by shard.", []string{"shard"}, nil)
	descTelemetryBatchRows = prometheus.NewDesc(namespace+"_telemetry_batch_rows", "Rows in the last persisted batch by shard.", []string{"shard"}, nil)
	descTelemetryFlush     = prometheus.NewDesc(namespace+"_telemetry_flush_seconds", "Duration of the last flush by shard.", []string{"shard"}, nil)
	descShardWrite         = prometheus.NewDesc(namespace+"_shard_write_seconds", "Duration of the last write to the shard.", []string{"shard"}, nil)
	descShardUp            = prometheus.NewDesc(namespace+"_shard_up", "1 when the shard is reachable.", []string{"shard"}, nil)
	descShardBreaker       = prometheus.NewDesc(namespace+"_shard_breaker_open", "1 when the shard circuit breaker is open.", []string{"shard"}, nil)
	descRollupSeconds      = prometheus.NewDesc(namespace+"_telemetry_rollup_flush_seconds", "Duration of the last rollup pass, by tier.", []string{"tier"}, nil)
	descRollupRows         = prometheus.NewDesc(namespace+"_telemetry_rollup_rows_total", "Rows written by rollup aggregation, by tier.", []string{"tier"}, nil)
	descRetentionSeconds   = prometheus.NewDesc(namespace+"_telemetry_retention_seconds", "Duration of the last retention sweep.", nil, nil)
	descRetentionDeleted   = prometheus.NewDesc(namespace+"_telemetry_retention_deleted_total", "Rows deleted by retention, by tier.", []string{"tier"}, nil)
	descWSConnections      = prometheus.NewDesc(namespace+"_ws_connections", "Connected device WebSockets.", nil, nil)
	descWSGoroutines       = prometheus.NewDesc(namespace+"_ws_goroutines", "Runtime goroutines.", nil, nil)
	descWSSendQueue        = prometheus.NewDesc(namespace+"_ws_send_queue_depth", "Queued outbound frames across clients.", nil, nil)
	descMQDepth            = prometheus.NewDesc(namespace+"_mq_depth", "In-memory queued messages.", nil, nil)
	descMQEvictions        = prometheus.NewDesc(namespace+"_mq_evictions_total", "Queued messages dropped.", nil, nil)
)

type liveCollector struct {
	src LiveSources
}

func (c *liveCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{
		descTelemetrySubmitted, descTelemetryPersisted, descTelemetryDropped,
		descTelemetryErrors, descTelemetryQueue, descTelemetryBatchRows,
		descTelemetryFlush, descShardWrite, descShardUp, descShardBreaker,
		descRollupSeconds, descRollupRows, descRetentionSeconds, descRetentionDeleted,
		descWSConnections, descWSGoroutines, descWSSendQueue,
		descMQDepth, descMQEvictions,
	} {
		ch <- d
	}
}

func (c *liveCollector) Collect(ch chan<- prometheus.Metric) {
	if c.src.BatcherStats != nil {
		for _, s := range c.src.BatcherStats() {
			shard := strconv.Itoa(s.Shard)
			ch <- prometheus.MustNewConstMetric(descTelemetrySubmitted, prometheus.CounterValue, float64(s.Submitted), shard)
			ch <- prometheus.MustNewConstMetric(descTelemetryPersisted, prometheus.CounterValue, float64(s.Persisted), shard)
			ch <- prometheus.MustNewConstMetric(descTelemetryDropped, prometheus.CounterValue, float64(s.Dropped), shard)
			ch <- prometheus.MustNewConstMetric(descTelemetryErrors, prometheus.CounterValue, float64(s.Errors), shard)
			ch <- prometheus.MustNewConstMetric(descTelemetryQueue, prometheus.GaugeValue, float64(s.QueueDepth), shard)
			ch <- prometheus.MustNewConstMetric(descTelemetryBatchRows, prometheus.GaugeValue, float64(s.LastBatchRows), shard)
			ch <- prometheus.MustNewConstMetric(descTelemetryFlush, prometheus.GaugeValue, s.FlushSeconds, shard)
			ch <- prometheus.MustNewConstMetric(descShardWrite, prometheus.GaugeValue, s.WriteSeconds, shard)
		}
	}

	if c.src.ShardUp != nil {
		for i, up := range c.src.ShardUp() {
			v := 0.0
			if up {
				v = 1
			}
			ch <- prometheus.MustNewConstMetric(descShardUp, prometheus.GaugeValue, v, strconv.Itoa(i))
		}
	}

	if c.src.ShardBreaker != nil {
		for i, state := range c.src.ShardBreaker() {
			v := 0.0
			if state == "open" {
				v = 1
			}
			ch <- prometheus.MustNewConstMetric(descShardBreaker, prometheus.GaugeValue, v, strconv.Itoa(i))
		}
	}

	if c.src.WorkerStats != nil {
		w := c.src.WorkerStats()
		for tier, seconds := range w.RollupSeconds {
			ch <- prometheus.MustNewConstMetric(descRollupSeconds, prometheus.GaugeValue, seconds, tier)
		}
		for tier, n := range w.RollupRows {
			ch <- prometheus.MustNewConstMetric(descRollupRows, prometheus.CounterValue, float64(n), tier)
		}
		ch <- prometheus.MustNewConstMetric(descRetentionSeconds, prometheus.GaugeValue, w.RetentionSeconds)
		for tier, n := range w.RetentionDeleted {
			ch <- prometheus.MustNewConstMetric(descRetentionDeleted, prometheus.CounterValue, float64(n), tier)
		}
	}

	if c.src.WSConnections != nil {
		ch <- prometheus.MustNewConstMetric(descWSConnections, prometheus.GaugeValue, float64(c.src.WSConnections()))
	}
	if c.src.WSGoroutines != nil {
		ch <- prometheus.MustNewConstMetric(descWSGoroutines, prometheus.GaugeValue, float64(c.src.WSGoroutines()))
	}
	if c.src.WSSendQueue != nil {
		ch <- prometheus.MustNewConstMetric(descWSSendQueue, prometheus.GaugeValue, float64(c.src.WSSendQueue()))
	}
	if c.src.MQDepth != nil {
		depth, evictions := c.src.MQDepth()
		ch <- prometheus.MustNewConstMetric(descMQDepth, prometheus.GaugeValue, float64(depth))
		ch <- prometheus.MustNewConstMetric(descMQEvictions, prometheus.CounterValue, float64(evictions))
	}
}

// LiveSnapshot is a structured read of the same sources the Prometheus
// collector exposes, for the instance admin's JSON view.
type LiveSnapshot struct {
	Worker        WorkerStats
	Batcher       []BatcherShardStats
	ShardUp       []bool
	ShardBreaker  []string
	WSConnections int
	WSGoroutines  int
	WSSendQueue   int
	MQDepth       int
	MQEvictions   int64
}

// Snapshot reads the registered live sources. It is safe to call while the
// server is serving; every source is a cheap in-memory read.
func (m *Metrics) Snapshot() LiveSnapshot {
	snap := LiveSnapshot{}
	if m == nil {
		return snap
	}

	src := m.live
	if src.BatcherStats != nil {
		snap.Batcher = src.BatcherStats()
	}
	if src.ShardUp != nil {
		snap.ShardUp = src.ShardUp()
	}
	if src.ShardBreaker != nil {
		snap.ShardBreaker = src.ShardBreaker()
	}
	if src.WorkerStats != nil {
		snap.Worker = src.WorkerStats()
	}
	if src.WSConnections != nil {
		snap.WSConnections = src.WSConnections()
	}
	if src.WSGoroutines != nil {
		snap.WSGoroutines = src.WSGoroutines()
	}
	if src.WSSendQueue != nil {
		snap.WSSendQueue = src.WSSendQueue()
	}
	if src.MQDepth != nil {
		snap.MQDepth, snap.MQEvictions = src.MQDepth()
	}
	return snap
}

// RegisterLiveSources registers the live collector on the instance registry.
func (m *Metrics) RegisterLiveSources(src LiveSources) {
	m.live = src
	m.registry.MustRegister(&liveCollector{src: src})
}
