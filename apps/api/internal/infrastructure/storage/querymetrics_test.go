package storage

import (
	"testing"
	"time"
)

func TestLatencyHistogramPercentiles(t *testing.T) {
	var h latencyHistogram
	// 90 samples at 5ms, 9 at 100ms, 1 at 5000ms => 100 total.
	for i := 0; i < 90; i++ {
		h.observe(5 * time.Millisecond)
	}
	for i := 0; i < 9; i++ {
		h.observe(100 * time.Millisecond)
	}
	h.observe(5000 * time.Millisecond)

	if got := h.total(); got != 100 {
		t.Fatalf("total = %d, want 100", got)
	}
	if p50, ok := h.percentile(0.50); !ok || p50 != 5 {
		t.Fatalf("p50 = %d (ok=%v), want 5", p50, ok)
	}
	if p95, _ := h.percentile(0.95); p95 != 100 {
		t.Fatalf("p95 = %d, want 100", p95)
	}
	if p99, _ := h.percentile(0.99); p99 != 100 {
		t.Fatalf("p99 = %d, want 100", p99)
	}
	if pmax, _ := h.percentile(1.0); pmax != 5000 {
		t.Fatalf("p100 = %d, want 5000", pmax)
	}
}

func TestQueryLatencySnapshotShape(t *testing.T) {
	s := QueryLatencySnapshot()
	for _, op := range []string{"query", "exec"} {
		if _, ok := s[op]; !ok {
			t.Fatalf("snapshot missing %q", op)
		}
	}
}
