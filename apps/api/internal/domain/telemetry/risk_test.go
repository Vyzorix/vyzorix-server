package telemetry

import "testing"

func TestComputeRisk_HealthySampleIsLow(t *testing.T) {
	score, tier := ComputeRisk(TelemetryFrame{
		CPUPct: 10, MemoryPct: 20, AppHeapPct: 10,
		BatteryLevel: 90, BatteryHealth: "good",
		BatteryTempC: 30, NetworkUtilizationPct: 5,
	})
	if score != 0 || tier != RiskTierLow {
		t.Fatalf("score=%d tier=%s, want 0/low", score, tier)
	}
}

func TestComputeRisk_HighCPUWins(t *testing.T) {
	score, tier := ComputeRisk(TelemetryFrame{CPUPct: 95})
	if score != 100 || tier != RiskTierCritical {
		t.Fatalf("score=%d tier=%s, want 100/critical", score, tier)
	}
}

func TestComputeRisk_LowBatteryIsInverted(t *testing.T) {
	score, tier := ComputeRisk(TelemetryFrame{BatteryLevel: 5, BatteryHealth: "good"})
	if score != 100 || tier != RiskTierCritical {
		t.Fatalf("score=%d tier=%s, want 100/critical", score, tier)
	}
}

func TestComputeRisk_MissingMetricsDoNotRaiseRisk(t *testing.T) {
	score, tier := ComputeRisk(TelemetryFrame{})
	if score != 0 || tier != RiskTierLow {
		t.Fatalf("score=%d tier=%s, want 0/low", score, tier)
	}
}

func TestComputeRisk_ContainerFaultsCount(t *testing.T) {
	score, _ := ComputeRisk(TelemetryFrame{ContainerRxDropped: 10})
	if score != 100 {
		t.Fatalf("score=%d, want 100", score)
	}
}

func TestComputeRisk_ThermalStatusIsCritical(t *testing.T) {
	score, tier := ComputeRisk(TelemetryFrame{ThermalStatus: 4})
	if score != 90 || tier != RiskTierCritical {
		t.Fatalf("score=%d tier=%s, want 90/critical", score, tier)
	}
}

func TestComputeRisk_ThermalHeadroomNearLimit(t *testing.T) {
	score, _ := ComputeRisk(TelemetryFrame{ThermalHeadroom: 1.0})
	if score != 100 {
		t.Fatalf("score=%d, want 100", score)
	}
}

func TestComputeRisk_StorageFreeIsInverted(t *testing.T) {
	// 4% free of 100 bytes is below the 5% critical line.
	score, tier := ComputeRisk(TelemetryFrame{StorageDataFreeBytes: 4, StorageDataTotalBytes: 100})
	if score != 100 || tier != RiskTierCritical {
		t.Fatalf("score=%d tier=%s, want 100/critical", score, tier)
	}
}

func TestComputeRisk_StorageHalfFreeIsHealthy(t *testing.T) {
	score, _ := ComputeRisk(TelemetryFrame{StorageDataFreeBytes: 50, StorageDataTotalBytes: 100})
	if score != 0 {
		t.Fatalf("score=%d, want 0", score)
	}
}
