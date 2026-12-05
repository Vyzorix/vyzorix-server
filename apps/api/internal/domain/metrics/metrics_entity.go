package metrics

import (
	"errors"
	"time"
)

// ErrNotFound is returned when a metric is not found.
var ErrNotFound = errors.New("metric not found")

// TelemetryFrame represents a raw telemetry data point from a device.
type TelemetryFrame struct {
	Timestamp                 time.Time `json:"timestamp"`
	BatteryPlugged            string    `json:"batteryPlugged,omitempty"`
	DeviceID                  string    `json:"deviceId"`
	RiskTier                  string    `json:"riskTier,omitempty"`
	DNSServers                string    `json:"dnsServers,omitempty"`
	IPAddresses               string    `json:"ipAddresses,omitempty"`
	WifiBssid                 string    `json:"wifiBssid,omitempty"`
	WifiSsid                  string    `json:"wifiSsid,omitempty"`
	BatteryTechnology         string    `json:"batteryTechnology,omitempty"`
	WifiRssiDbm               int       `json:"wifiRssiDbm,omitempty"`
	WifiFrequencyMhz          int       `json:"wifiFrequencyMhz,omitempty"`
	BatteryTempC              float64   `json:"batteryTempC,omitempty"`
	NetworkRxBps              int64     `json:"networkRxBps,omitempty"`
	NetworkTxBps              int64     `json:"networkTxBps,omitempty"`
	NetworkUtilizationPct     float64   `json:"networkUtilizationPercent,omitempty"`
	ContainerRxBps            int64     `json:"containerRxBps,omitempty"`
	ContainerTxBps            int64     `json:"containerTxBps,omitempty"`
	ThermalStatus             int       `json:"thermalStatus,omitempty"`
	ThermalHeadroom           float64   `json:"thermalHeadroom,omitempty"`
	StorageDataFreeBytes      int64     `json:"storageDataFreeBytes,omitempty"`
	StorageDataTotalBytes     int64     `json:"storageDataTotalBytes,omitempty"`
	StorageEmulatedFreeBytes  int64     `json:"storageEmulatedFreeBytes,omitempty"`
	StorageEmulatedTotalBytes int64     `json:"storageEmulatedTotalBytes,omitempty"`
	RiskScore                 float64   `json:"riskScore"`
	ThermalTemp               float64   `json:"thermalTemp"`
	BufferLevel               float64   `json:"bufferLevel"`
	DisplayWidthPx            int       `json:"displayWidthPx,omitempty"`
	DisplayHeightPx           int       `json:"displayHeightPx,omitempty"`
	DisplayDensityDpi         int       `json:"displayDensityDpi,omitempty"`
	DisplayRefreshRateHz      float64   `json:"displayRefreshRateHz,omitempty"`
	Uptime                    int64     `json:"uptime"`
	InstalledAppCount         int       `json:"installedAppCount,omitempty"`
	UIDNetworkTxBytes         int64     `json:"uidNetworkTxBytes,omitempty"`
	UIDNetworkRxBytes         int64     `json:"uidNetworkRxBytes,omitempty"`
	BatteryLevel              int       `json:"batteryLevel,omitempty"`
	AppHeapPct                float64   `json:"appHeapPercent,omitempty"`
	MemoryPct                 float64   `json:"memoryPercent,omitempty"`
	BatteryChargeCounterUah   int       `json:"batteryChargeCounterUah,omitempty"`
	BatteryEnergyCounterNwh   int       `json:"batteryEnergyCounterNwh,omitempty"`
	MemoryCachedBytes         int64     `json:"memoryCachedBytes,omitempty"`
	MemoryBuffersBytes        int64     `json:"memoryBuffersBytes,omitempty"`
	MemorySlabBytes           int64     `json:"memorySlabBytes,omitempty"`
	MemoryDirtyBytes          int64     `json:"memoryDirtyBytes,omitempty"`
	MemoryWritebackBytes      int64     `json:"memoryWritebackBytes,omitempty"`
	GCCount                   int64     `json:"gcCount,omitempty"`
	GCTimeMs                  int64     `json:"gcTimeMs,omitempty"`
	PSSBytes                  int64     `json:"pssBytes,omitempty"`
	RSSBytes                  int64     `json:"rssBytes,omitempty"`
	ThreadCount               int       `json:"threadCount,omitempty"`
	ProcessReadBytes          int64     `json:"processReadBytes,omitempty"`
	ProcessWriteBytes         int64     `json:"processWriteBytes,omitempty"`
	CPUPct                    float64   `json:"cpuPercent,omitempty"`
	WifiIdentityAvailable     bool      `json:"wifiIdentityAvailable,omitempty"`
	LowRamDevice              bool      `json:"lowRamDevice,omitempty"`
	AppStorageAvailable       bool      `json:"appStorageAvailable,omitempty"`
	UIDNetworkAvailable       bool      `json:"uidNetworkAvailable,omitempty"`
	SELinuxEnforcing          bool      `json:"selinuxEnforcing,omitempty"`
	RootDetected              bool      `json:"rootDetected,omitempty"`
	InstalledAppsAvailable    bool      `json:"installedAppsAvailable,omitempty"`
	DeviceLocked              bool      `json:"deviceLocked,omitempty"`
	Emulator                  bool      `json:"emulator,omitempty"`
	Interactive               bool      `json:"interactive,omitempty"`
	NetworkMetered            bool      `json:"networkMetered,omitempty"`
	DeviceIdleMode            bool      `json:"deviceIdleMode,omitempty"`
	PowerSaveMode             bool      `json:"powerSaveMode,omitempty"`
	CpuAvailable              bool      `json:"cpuAvailable,omitempty"`
	LoadAvailable             bool      `json:"loadAvailable,omitempty"`
	ContainerNetworkAvailable bool      `json:"containerNetworkAvailable,omitempty"`
	SelinuxAvailable          bool      `json:"selinuxAvailable,omitempty"`
}

// MetricDataPoint represents an aggregated metric data point for charts.
type MetricDataPoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
}

// MetricStats represents statistical summary of a metric.
type MetricStats struct {
	Current float64 `json:"current"`
	Avg     float64 `json:"avg"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

// MetricThreshold represents warning and critical thresholds.
type MetricThreshold struct {
	Warning  float64 `json:"warning"`
	Critical float64 `json:"critical"`
}

// MetricData represents a complete metric with stats, chart data, and thresholds.
type MetricData struct {
	Unit      string            `json:"unit"`
	Chart     []MetricDataPoint `json:"chart"`
	Stats     MetricStats       `json:"stats"`
	Threshold MetricThreshold   `json:"threshold"`
}

// DeviceMetrics represents all metrics for a device.
type DeviceMetrics struct {
	TimeRange TimeRangeInfo          `json:"timeRange"`
	Device    DeviceInfo             `json:"device"`
	Events    []MetricThresholdEvent `json:"events,omitempty"`
	Metrics   MetricsCollection      `json:"metrics"`
}

// DeviceInfo contains device identification.
type DeviceInfo struct {
	IMEI       string `json:"imei"`
	DeviceName string `json:"deviceName,omitempty"`
}

// TimeRangeInfo contains the time range parameters.
type TimeRangeInfo struct {
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	Range      string    `json:"range"`
	Resolution string    `json:"resolution"`
}

// MetricsCollection contains all metric types.
type MetricsCollection struct {
	RiskScore   MetricData `json:"riskScore"`
	ThermalTemp MetricData `json:"thermalTemp"`
	BufferLevel MetricData `json:"bufferLevel"`
	Uptime      MetricData `json:"uptime"`
}

// MetricThresholdEvent represents an event when a threshold is breached.
type MetricThresholdEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Metric    string    `json:"metric"`
	Value     float64   `json:"value"`
	Threshold float64   `json:"threshold"`
}

// ThresholdPreset represents user-specific threshold settings.
type ThresholdPreset struct {
	RiskScoreWarning  float64 `json:"riskScoreWarning"`
	RiskScoreCritical float64 `json:"riskScoreCritical"`
	ThermalWarning    float64 `json:"thermalWarning"`
	ThermalCritical   float64 `json:"thermalCritical"`
	BufferWarning     float64 `json:"bufferWarning"`
	BufferCritical    float64 `json:"bufferCritical"`
}
