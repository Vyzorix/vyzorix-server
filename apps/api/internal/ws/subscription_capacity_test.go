package hub

import (
	"testing"
	"time"
)

func TestSubscriptionWorkerSizeOverride(t *testing.T) {
	SetSubscriptionWorkers(7)
	t.Cleanup(func() { SetSubscriptionWorkers(0) })

	if got := subscriptionWorkerSize(); got != 7 {
		t.Fatalf("subscriptionWorkerSize = %d, want 7", got)
	}
}

func TestTelemetrySubscribeFlushOverride(t *testing.T) {
	t.Cleanup(func() { telemetrySubscribeFlushOverride.Store(0) })

	SetTelemetrySubscribeFlush(2 * time.Second)
	if got := telemetrySubscribeFlush(); got != 2*time.Second {
		t.Fatalf("flush = %v, want 2s", got)
	}

	SetTelemetrySubscribeFlush(0)
	if got := telemetrySubscribeFlush(); got != 0 {
		t.Fatalf("flush after disable = %v, want 0", got)
	}
}
