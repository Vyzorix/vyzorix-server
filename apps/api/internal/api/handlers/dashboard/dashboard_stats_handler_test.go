package dashboard

import (
	"testing"

	appdashboard "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dashboard"
)

// TestToOpenapiStatsIsFlat guards the contract shape: the service groups devices
// under a nested struct, but GET /v1/dashboard/stats returns the flat
// total_devices/online_devices/offline_devices/pending_devices fields the
// console reads. A regression here showed every estate count as zero.
func TestToOpenapiStatsIsFlat(t *testing.T) {
	got := toOpenapiStats(&appdashboard.DashboardStatsResponse{
		Devices: appdashboard.DevicesStats{
			Total:   7,
			Online:  3,
			Offline: 4,
			Pending: 2,
		},
	})

	if got.TotalDevices != 7 || got.OnlineDevices != 3 || got.OfflineDevices != 4 || got.PendingDevices != 2 {
		t.Fatalf("flat stats = %+v, want total=7 online=3 offline=4 pending=2", got)
	}
}
