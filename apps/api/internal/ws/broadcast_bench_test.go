package hub

import (
	"fmt"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
)

// BenchmarkBroadcastTelemetryToFilteredNoSubscribers measures the common device
// fleet case: many connected devices, none subscribed to each other. The cost
// must be O(1) per frame, not O(clients).
func BenchmarkBroadcastTelemetryToFilteredNoSubscribers(b *testing.B) {
	for _, n := range []int{1000, 10000, 50000} {
		b.Run(fmt.Sprintf("clients=%d", n), func(b *testing.B) {
			h := newTestHub()
			for i := 0; i < n; i++ {
				id := fmt.Sprintf("dev-%d", i)
				h.putClient(id, &Client{
					DeviceID: id,
					Send:     make(chan command.CommandFrame, 1),
					Hub:      h,
				})
			}

			payload := []byte(`{"type":"telemetry"}`)
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				h.BroadcastTelemetryToFiltered("sender", payload)
			}
		})
	}
}
