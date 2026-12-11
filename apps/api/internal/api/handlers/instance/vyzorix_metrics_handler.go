// Package instance exposes deployment-scoped diagnostics to instance admins.
package instance

import (
	"net/http"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/capacity"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	infraMetrics "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/metrics"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// Compile-time reference for the swaggo-annotated DTO.
var _ openapi.InstanceMetricsResult

// MetricsHandler serves the runtime metrics snapshot to an instance admin. The
// Prometheus text endpoint remains for scraping; this JSON shape is what the
// console renders.
type MetricsHandler struct {
	metrics    *infraMetrics.Metrics
	cfg        config.Config
	shardCount int
}

// NewMetricsHandler creates the instance metrics handler.
func NewMetricsHandler(m *infraMetrics.Metrics, cfg config.Config, shardCount int) *MetricsHandler {
	return &MetricsHandler{metrics: m, cfg: cfg, shardCount: shardCount}
}

// Get handles GET /v1/instance/metrics.
// @Summary      Get instance metrics
// @Description  Returns WebSocket, telemetry, rollup, retention and per-shard runtime metrics for this deployment (instance admin only)
// @Tags         instance
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.InstanceMetricsResult  "instance metrics"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Router       /instance/metrics [get]
func (h *MetricsHandler) Get(c *gin.Context) {
	snap := h.metrics.Snapshot()
	limits := capacity.Detect()

	var submitted, persisted, dropped, queueDepth, writeErrors int64
	for _, s := range snap.Batcher {
		submitted += s.Submitted
		persisted += s.Persisted
		dropped += s.Dropped
		writeErrors += s.Errors
		queueDepth += int64(s.QueueDepth)
	}

	count := h.shardCount
	if len(snap.Batcher) > count {
		count = len(snap.Batcher)
	}

	shards := make([]openapi.InstanceShardMetrics, 0, count)
	for i := 0; i < count; i++ {
		var bs infraMetrics.BatcherShardStats
		if i < len(snap.Batcher) {
			bs = snap.Batcher[i]
		}
		up := false
		if i < len(snap.ShardUp) {
			up = snap.ShardUp[i]
		}
		breaker := ""
		if i < len(snap.ShardBreaker) {
			breaker = snap.ShardBreaker[i]
		}
		shards = append(shards, openapi.InstanceShardMetrics{
			Shard:         i,
			Up:            up,
			Breaker:       breaker,
			QueueDepth:    int64(bs.QueueDepth),
			Submitted:     bs.Submitted,
			Persisted:     bs.Persisted,
			Dropped:       bs.Dropped,
			Errors:        bs.Errors,
			LastBatchRows: bs.LastBatchRows,
			FlushSeconds:  bs.FlushSeconds,
			WriteSeconds:  bs.WriteSeconds,
		})
	}

	deleted := snap.Worker.RetentionDeleted
	if deleted == nil {
		deleted = map[string]int64{}
	}

	var rollupSeconds float64
	for _, v := range snap.Worker.RollupSeconds {
		rollupSeconds += v
	}
	var rollupRows int64
	for _, v := range snap.Worker.RollupRows {
		rollupRows += v
	}

	c.JSON(http.StatusOK, openapi.InstanceMetricsResult{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Limits: openapi.InstanceLimitMetrics{
			WSConnections:       snap.WSConnections,
			WSMaxConnections:    h.cfg.WSMaxConnections,
			WSGoroutines:        snap.WSGoroutines,
			WSSendQueueDepth:    snap.WSSendQueue,
			PtyMaxSessions:      h.cfg.PTYMaxSessions,
			AuthMaxConcurrent:   h.cfg.AuthMaxConcurrent,
			SubscriptionWorkers: h.cfg.SubscriptionWorkers,
			FdLimit:             int64(limits.FDs),
			Somaxconn:           capacity.ListenBacklog(),
			MemoryBytes:         limits.MemBytes,
			Cpus:                limits.CPUs,
		},
		Telemetry: openapi.InstanceTelemetryMetrics{
			Submitted:   submitted,
			Persisted:   persisted,
			Dropped:     dropped,
			QueueDepth:  queueDepth,
			WriteErrors: writeErrors,
		},
		Rollup: openapi.InstanceRollupMetrics{
			FlushSeconds: rollupSeconds,
			RowsTotal:    rollupRows,
		},
		Retention: openapi.InstanceRetentionMetrics{
			Seconds: snap.Worker.RetentionSeconds,
			Deleted: deleted,
		},
		Shards: shards,
	})
}
