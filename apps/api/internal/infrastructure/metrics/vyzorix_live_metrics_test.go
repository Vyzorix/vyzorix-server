package metrics

import "testing"

func TestLiveCollectorExposesShardAndQueueMetrics(t *testing.T) {
	m := New()
	m.RegisterLiveSources(LiveSources{
		BatcherStats: func() []BatcherShardStats {
			return []BatcherShardStats{{
				Shard: 0, Submitted: 10, Persisted: 9, Dropped: 1, QueueDepth: 2,
				LastBatchRows: 8, FlushSeconds: 0.02, WriteSeconds: 0.01, CircuitOpen: true,
			}}
		},
		ShardUp:      func() []bool { return []bool{true, false} },
		ShardBreaker: func() []string { return []string{"open", "closed"} },
		WorkerStats: func() WorkerStats {
			return WorkerStats{
				RollupSeconds:    map[string]float64{"1m": 0.5, "15m": 0.2, "1h": 0.1, "1d": 0.05},
				RollupRows:       map[string]int64{"1m": 12, "15m": 4, "1h": 2, "1d": 1},
				RetentionSeconds: 0.1,
				RetentionDeleted: map[string]int64{"raw": 3, "1m": 2},
			}
		},
		WSConnections: func() int { return 5 },
		WSGoroutines:  func() int { return 100 },
		WSSendQueue:   func() int { return 3 },
		MQDepth:       func() (int, int64) { return 7, 2 },
	})

	families, err := m.Registry().Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	names := map[string]bool{}
	for _, f := range families {
		names[f.GetName()] = true
	}

	for _, want := range []string{
		"vyzorix_telemetry_submitted_total",
		"vyzorix_telemetry_persisted_total",
		"vyzorix_telemetry_dropped_total",
		"vyzorix_telemetry_queue_depth",
		"vyzorix_telemetry_batch_rows",
		"vyzorix_telemetry_flush_seconds",
		"vyzorix_shard_write_seconds",
		"vyzorix_shard_breaker_open",
		"vyzorix_telemetry_rollup_flush_seconds",
		"vyzorix_telemetry_rollup_rows_total",
		"vyzorix_telemetry_retention_seconds",
		"vyzorix_telemetry_retention_deleted_total",
		"vyzorix_shard_up",
		"vyzorix_ws_connections",
		"vyzorix_ws_goroutines",
		"vyzorix_ws_send_queue_depth",
		"vyzorix_mq_depth",
		"vyzorix_mq_evictions_total",
	} {
		if !names[want] {
			t.Errorf("missing metric %q", want)
		}
	}
}
