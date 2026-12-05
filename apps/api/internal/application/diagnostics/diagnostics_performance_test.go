package diagnostics

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

func hasCode(recs []HTTPRecommendation, code string) bool {
	for _, rec := range recs {
		if rec.Code == code {
			return true
		}
	}
	return false
}

func TestRecommendationsFor_HealthySampleHasNoWarnings(t *testing.T) {
	recs := recommendationsFor(telemetry.TelemetryFrame{
		CPUPct: 10, MemoryPct: 20, AppHeapPct: 10,
		BatteryLevel: 90, BatteryHealth: "good", BatteryTempC: 30,
		NetworkUtilizationPct: 5, GPUAvailable: true,
		CpuAvailable: true, LoadAvailable: true,
		ContainerNetworkAvailable: true, SelinuxAvailable: true,
		RiskTier: string(telemetry.RiskTierLow),
	})
	if len(recs) != 0 {
		t.Fatalf("healthy sample produced recommendations: %+v", recs)
	}
}

func TestRecommendationsFor_HighCPU(t *testing.T) {
	recs := recommendationsFor(telemetry.TelemetryFrame{CPUPct: 95})
	if !hasCode(recs, "cpu_high") {
		t.Fatalf("missing cpu_high in %+v", recs)
	}
	if recs[0].Severity != "critical" {
		t.Fatalf("severity = %s, want critical", recs[0].Severity)
	}
	if len(recs[0].Actions) == 0 {
		t.Fatal("recommendation must carry actions")
	}
}

func TestRecommendationsFor_LowBattery(t *testing.T) {
	recs := recommendationsFor(telemetry.TelemetryFrame{BatteryLevel: 5, BatteryHealth: "good"})
	if !hasCode(recs, "battery_low") {
		t.Fatalf("missing battery_low in %+v", recs)
	}
}

func TestRecommendationsFor_GPUUnavailable(t *testing.T) {
	recs := recommendationsFor(telemetry.TelemetryFrame{GPUAvailable: false})
	if !hasCode(recs, "gpu_unavailable") {
		t.Fatalf("missing gpu_unavailable in %+v", recs)
	}
}

func TestPerformanceFromTelemetry(t *testing.T) {
	perf := performanceFromTelemetry(telemetry.TelemetryFrame{
		CPUPct: 42.5, MemoryPct: 61, AppHeapPct: 25, BatteryLevel: 88,
		BatteryTempC: 31.5, NetworkRxBps: 1024, NetworkTxBps: 512,
		NetworkUtilizationPct: 12.5, GPUAvailable: false, RiskScore: 42, RiskTier: "medium",
	})
	if perf.CPUPct != 42.5 || perf.MemoryPercent != 61 || perf.BatteryLevel != 88 {
		t.Fatalf("performance mapping lost fields: %+v", perf)
	}
	if perf.GPUAvailable {
		t.Fatal("GPUAvailable should stay false")
	}
	if perf.RiskTier != "medium" || perf.RiskScore != 42 {
		t.Fatalf("risk mapping lost: %+v", perf)
	}
}

func TestRecommendationsFor_NetworkDrops(t *testing.T) {
	recs := recommendationsFor(telemetry.TelemetryFrame{
		CpuAvailable: true, ContainerNetworkAvailable: true, GPUAvailable: true,
		NetworkInterfaces: []telemetry.NetworkInterfaceStats{
			{Name: "wlan0", RxDropped: 2, TxDropped: 1},
		},
	})
	if !hasCode(recs, "network_drops") {
		t.Fatalf("missing network_drops in %+v", recs)
	}
}

func TestRecommendationsFor_CPUUnavailable(t *testing.T) {
	recs := recommendationsFor(telemetry.TelemetryFrame{
		CpuAvailable: false, ContainerNetworkAvailable: true, GPUAvailable: true,
	})
	if !hasCode(recs, "cpu_unavailable") {
		t.Fatalf("missing cpu_unavailable in %+v", recs)
	}
}
