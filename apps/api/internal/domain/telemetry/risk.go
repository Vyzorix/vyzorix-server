package telemetry

import "math"

// RiskTier classifies the health of a device from its latest telemetry sample.
type RiskTier string

const (
	RiskTierLow      RiskTier = "low"
	RiskTierMedium   RiskTier = "medium"
	RiskTierHigh     RiskTier = "high"
	RiskTierCritical RiskTier = "critical"
)

// Risk thresholds. A component contributes 0 at its warning line and 100 at its
// critical line; the score is the worst component. The device does not own this
// score: a device can report facts, but the server decides what they mean.
const (
	cpuWarn, cpuCrit             = 70.0, 90.0
	memWarn, memCrit             = 75.0, 90.0
	heapWarn, heapCrit           = 80.0, 95.0
	thermalWarn, thermalCrit     = 40.0, 45.0
	batteryWarn, batteryCrit     = 20.0, 10.0
	netUtilWarn, netUtilCrit     = 70.0, 90.0
	containerWarn, containerCrit = 1.0, 10.0

	headroomWarn, headroomCrit = 0.9, 1.0
	storageWarn, storageCrit   = 10.0, 5.0
)

// ComputeRisk returns the 0–100 score and tier for a telemetry sample. A metric
// that was not reported is skipped rather than treated as zero: an unsupported
// GPU or a missing battery must not look like a healthy (or critical) reading.
func ComputeRisk(f TelemetryFrame) (int, RiskTier) {
	worst := 0.0

	if f.CPUPct > 0 {
		worst = math.Max(worst, highRisk(f.CPUPct, cpuWarn, cpuCrit))
	}
	if f.MemoryPct > 0 {
		worst = math.Max(worst, highRisk(f.MemoryPct, memWarn, memCrit))
	}
	if f.AppHeapPct > 0 {
		worst = math.Max(worst, highRisk(f.AppHeapPct, heapWarn, heapCrit))
	}

	thermal := f.BatteryTempC
	if thermal <= 0 {
		thermal = f.ThermalTemp
	}
	if thermal > 0 {
		worst = math.Max(worst, highRisk(thermal, thermalWarn, thermalCrit))
	}

	if f.BatteryHealth != "" && f.BatteryLevel > 0 {
		worst = math.Max(worst, lowRisk(float64(f.BatteryLevel), batteryWarn, batteryCrit))
	}
	if f.NetworkUtilizationPct > 0 {
		worst = math.Max(worst, highRisk(f.NetworkUtilizationPct, netUtilWarn, netUtilCrit))
	}

	containerFaults := float64(f.ContainerRxErrors + f.ContainerTxErrors + f.ContainerRxDropped + f.ContainerTxDropped)
	if containerFaults > 0 {
		worst = math.Max(worst, highRisk(containerFaults, containerWarn, containerCrit))
	}

	if f.ThermalStatus > 0 {
		worst = math.Max(worst, thermalStatusRisk(f.ThermalStatus))
	}
	if f.ThermalHeadroom > 0 {
		worst = math.Max(worst, highRisk(f.ThermalHeadroom, headroomWarn, headroomCrit))
	}
	if f.StorageDataTotalBytes > 0 {
		freePercent := float64(f.StorageDataFreeBytes) * 100 / float64(f.StorageDataTotalBytes)
		worst = math.Max(worst, lowRisk(freePercent, storageWarn, storageCrit))
	}

	score := int(math.Round(worst))
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score, riskTier(score)
}

func riskTier(score int) RiskTier {
	switch {
	case score >= 90:
		return RiskTierCritical
	case score >= 70:
		return RiskTierHigh
	case score >= 40:
		return RiskTierMedium
	default:
		return RiskTierLow
	}
}

// highRisk maps "higher is worse" onto 0–100.
func highRisk(value, warn, crit float64) float64 {
	if crit <= warn {
		if value >= crit {
			return 100
		}
		return 0
	}
	if value <= warn {
		return 0
	}
	if value >= crit {
		return 100
	}
	return (value - warn) * 100 / (crit - warn)
}

// lowRisk maps "lower is worse" onto 0–100.
func lowRisk(value, warn, crit float64) float64 {
	if crit >= warn {
		return 0
	}
	if value >= warn {
		return 0
	}
	if value <= crit {
		return 100
	}
	return (warn - value) * 100 / (warn - crit)
}

// thermalStatusRisk maps PowerManager's thermal status (0 none .. 6 shutdown)
// onto the same 0-100 scale. LIGHT (1) is a warning, not a risk contribution.
func thermalStatusRisk(status int) float64 {
	switch {
	case status >= 6:
		return 100
	case status == 5:
		return 100
	case status == 4:
		return 90
	case status == 3:
		return 75
	case status == 2:
		return 50
	default:
		return 0
	}
}
