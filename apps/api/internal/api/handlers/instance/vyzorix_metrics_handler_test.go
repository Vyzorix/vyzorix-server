package instance

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	infraMetrics "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/metrics"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

func TestMetricsHandlerReturnsSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)

	m := infraMetrics.New()
	m.RegisterLiveSources(infraMetrics.LiveSources{
		BatcherStats: func() []infraMetrics.BatcherShardStats {
			return []infraMetrics.BatcherShardStats{{
				Shard: 0, Submitted: 10, Persisted: 9, Dropped: 1, QueueDepth: 2,
				LastBatchRows: 8, FlushSeconds: 0.01, WriteSeconds: 0.005,
			}}
		},
		ShardUp:      func() []bool { return []bool{true} },
		ShardBreaker: func() []string { return []string{"closed"} },
		WorkerStats: func() infraMetrics.WorkerStats {
			return infraMetrics.WorkerStats{
				RollupSeconds:    map[string]float64{"1m": 0.2},
				RollupRows:       map[string]int64{"1m": 5},
				RetentionSeconds: 0.1,
				RetentionDeleted: map[string]int64{"raw": 3},
			}
		},
		WSConnections: func() int { return 7 },
		WSGoroutines:  func() int { return 11 },
		WSSendQueue:   func() int { return 2 },
		MQDepth:       func() (int, int64) { return 4, 1 },
	})

	h := NewMetricsHandler(m, config.Config{
		WSMaxConnections:    500000,
		PTYMaxSessions:      100,
		AuthMaxConcurrent:   4,
		SubscriptionWorkers: 64,
	}, 1)

	r := gin.New()
	r.GET("/v1/instance/metrics", h.Get)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/instance/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}

	var out openapi.InstanceMetricsResult
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Limits.WSConnections != 7 || out.Limits.WSMaxConnections != 500000 {
		t.Errorf("limits = %+v", out.Limits)
	}
	if out.Telemetry.Submitted != 10 || out.Telemetry.Persisted != 9 || out.Telemetry.Dropped != 1 {
		t.Errorf("telemetry = %+v", out.Telemetry)
	}
	if len(out.Shards) != 1 || !out.Shards[0].Up || out.Shards[0].Breaker != "closed" {
		t.Errorf("shards = %+v", out.Shards)
	}
	if out.Rollup.RowsTotal != 5 || out.Rollup.FlushSeconds != 0.2 {
		t.Errorf("rollup = %+v", out.Rollup)
	}
	if out.Retention.Deleted["raw"] != 3 {
		t.Errorf("retention = %+v", out.Retention)
	}
}
