package hub

import (
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

func TestTelemetryBatcherDropOldest(t *testing.T) {
	b := newTelemetryBatcher(nil, nil, 1, 10, time.Hour)
	b.dropPolicy = "oldest"

	b.Submit(telemetry.Sample{DeviceID: "a"})
	b.Submit(telemetry.Sample{DeviceID: "b"})
	b.Submit(telemetry.Sample{DeviceID: "c"})

	submitted, _, dropped, _ := b.Stats()
	if submitted != 3 {
		t.Errorf("submitted = %d, want 3", submitted)
	}
	if dropped != 2 {
		t.Errorf("dropped = %d, want 2", dropped)
	}
	if len(b.ch) != 1 {
		t.Errorf("queue length = %d, want 1", len(b.ch))
	}
}
