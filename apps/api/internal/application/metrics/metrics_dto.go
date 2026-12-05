package metrics

// TimeRange constants for metrics queries.
const (
	TimeRange1h  = "1h"
	TimeRange6h  = "6h"
	TimeRange24h = "24h"
	TimeRange7d  = "7d"

	Resolution1m   = "1m"
	Resolution5m   = "5m"
	Resolution15m  = "15m"
	Resolution1h   = "1h"
	ResolutionAuto = "auto"
)

// GetMetricsRequest represents the request for GET /v1/device/:imei/metrics.
type GetMetricsRequest struct {
	DeviceID       string `param:"imei" validate:"required"`
	OrganizationID string // Required for fetching user thresholds (organization-scoped).
	Range          string `query:"range"`
	Resolution     string `query:"resolution"`
	StartTime      int64  `query:"startTime"`
	EndTime        int64  `query:"endTime"`
}

// GetMetricsResponse represents the response for GET /v1/device/:imei/metrics.
type GetMetricsResponse struct {
	TimeRange TimeRangeResponse    `json:"timeRange"`
	Device    DeviceInfoResponse   `json:"device"`
	Events    []ThresholdEventDTO  `json:"events,omitempty"`
	Metrics   MetricsCollectionDTO `json:"metrics"`
}

// DeviceInfoResponse represents device identification in responses.
type DeviceInfoResponse struct {
	IMEI       string `json:"imei"`
	DeviceName string `json:"deviceName,omitempty"`
}

// TimeRangeResponse represents the time range in responses.
type TimeRangeResponse struct {
	Range      string `json:"range"`
	Resolution string `json:"resolution"`
	Start      int64  `json:"start"`
	End        int64  `json:"end"`
}

// MetricsCollectionDTO contains all metric types.
type MetricsCollectionDTO struct {
	RiskScore   MetricDataDTO `json:"riskScore"`
	ThermalTemp MetricDataDTO `json:"thermalTemp"`
	BufferLevel MetricDataDTO `json:"bufferLevel"`
	Uptime      MetricDataDTO `json:"uptime"`
}

// MetricDataDTO represents a complete metric with stats, chart data, and thresholds.
type MetricDataDTO struct {
	Unit      string           `json:"unit"`
	Chart     []MetricPointDTO `json:"chart"`
	Threshold ThresholdDTO     `json:"threshold"`
	Current   float64          `json:"current"`
	Avg       float64          `json:"avg"`
	Min       float64          `json:"min"`
	Max       float64          `json:"max"`
}

// MetricPointDTO represents a single data point in a chart.
type MetricPointDTO struct {
	Timestamp int64   `json:"timestamp"`
	Value     float64 `json:"value"`
}

// ThresholdDTO represents warning and critical thresholds.
type ThresholdDTO struct {
	Warning  float64 `json:"warning"`
	Critical float64 `json:"critical"`
}

// ThresholdEventDTO represents an event when a threshold is breached.
type ThresholdEventDTO struct {
	Type      string  `json:"type"`
	Metric    string  `json:"metric"`
	Timestamp int64   `json:"timestamp"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
}

// GetTelemetryRequest represents the request for GET /v1/device/:imei/telemetry.
type GetTelemetryRequest struct {
	DeviceID  string `param:"imei" validate:"required"`
	StartTime int64  `query:"startTime"`
	EndTime   int64  `query:"endTime"`
	Limit     int    `query:"limit"`
}

// GetTelemetryResponse represents the response for GET /v1/device/:imei/telemetry.
type GetTelemetryResponse struct {
	Frames []TelemetryFrameDTO `json:"frames"`
	Stats  TelemetryStatsDTO   `json:"stats"`
}

// TelemetryFrameDTO represents a raw telemetry data point.
type TelemetryFrameDTO struct {
	Timestamp                 int64   `json:"timestamp"`
	RiskTier                  string  `json:"riskTier,omitempty"`
	Uptime                    int64   `json:"uptime"`
	RiskScore                 float64 `json:"riskScore"`
	ThermalTemp               float64 `json:"thermalTemp"`
	BufferLevel               float64 `json:"bufferLevel"`
	CPUPct                    float64 `json:"cpuPercent,omitempty"`
	MemoryPct                 float64 `json:"memoryPercent,omitempty"`
	AppHeapPct                float64 `json:"appHeapPercent,omitempty"`
	BatteryLevel              int     `json:"batteryLevel,omitempty"`
	BatteryTempC              float64 `json:"batteryTempC,omitempty"`
	NetworkRxBps              int64   `json:"networkRxBps,omitempty"`
	NetworkTxBps              int64   `json:"networkTxBps,omitempty"`
	NetworkUtilizationPct     float64 `json:"networkUtilizationPercent,omitempty"`
	ContainerRxBps            int64   `json:"containerRxBps,omitempty"`
	ContainerTxBps            int64   `json:"containerTxBps,omitempty"`
	ThermalStatus             int     `json:"thermalStatus,omitempty"`
	ThermalHeadroom           float64 `json:"thermalHeadroom,omitempty"`
	StorageDataFreeBytes      int64   `json:"storageDataFreeBytes,omitempty"`
	StorageDataTotalBytes     int64   `json:"storageDataTotalBytes,omitempty"`
	StorageEmulatedFreeBytes  int64   `json:"storageEmulatedFreeBytes,omitempty"`
	StorageEmulatedTotalBytes int64   `json:"storageEmulatedTotalBytes,omitempty"`
	PowerSaveMode             bool    `json:"powerSaveMode,omitempty"`
	DeviceIdleMode            bool    `json:"deviceIdleMode,omitempty"`
	Interactive               bool    `json:"interactive,omitempty"`
	DisplayWidthPx            int     `json:"displayWidthPx,omitempty"`
	DisplayHeightPx           int     `json:"displayHeightPx,omitempty"`
	DisplayDensityDpi         int     `json:"displayDensityDpi,omitempty"`
	DisplayRefreshRateHz      float64 `json:"displayRefreshRateHz,omitempty"`
	LowRamDevice              bool    `json:"lowRamDevice,omitempty"`
	DeviceLocked              bool    `json:"deviceLocked,omitempty"`
	RootDetected              bool    `json:"rootDetected,omitempty"`
	SELinuxEnforcing          bool    `json:"selinuxEnforcing,omitempty"`
	Emulator                  bool    `json:"emulator,omitempty"`
	BatteryPlugged            string  `json:"batteryPlugged,omitempty"`
	BatteryTechnology         string  `json:"batteryTechnology,omitempty"`
	BatteryChargeCounterUah   int     `json:"batteryChargeCounterUah,omitempty"`
	BatteryEnergyCounterNwh   int     `json:"batteryEnergyCounterNwh,omitempty"`
	MemoryCachedBytes         int64   `json:"memoryCachedBytes,omitempty"`
	MemoryBuffersBytes        int64   `json:"memoryBuffersBytes,omitempty"`
	MemorySlabBytes           int64   `json:"memorySlabBytes,omitempty"`
	MemoryDirtyBytes          int64   `json:"memoryDirtyBytes,omitempty"`
	MemoryWritebackBytes      int64   `json:"memoryWritebackBytes,omitempty"`
	GCCount                   int64   `json:"gcCount,omitempty"`
	GCTimeMs                  int64   `json:"gcTimeMs,omitempty"`
	PSSBytes                  int64   `json:"pssBytes,omitempty"`
	RSSBytes                  int64   `json:"rssBytes,omitempty"`
	ThreadCount               int     `json:"threadCount,omitempty"`
	ProcessReadBytes          int64   `json:"processReadBytes,omitempty"`
	ProcessWriteBytes         int64   `json:"processWriteBytes,omitempty"`
	NetworkMetered            bool    `json:"networkMetered,omitempty"`
	WifiRssiDbm               int     `json:"wifiRssiDbm,omitempty"`
	WifiFrequencyMhz          int     `json:"wifiFrequencyMhz,omitempty"`
	AppStorageAvailable       bool    `json:"appStorageAvailable,omitempty"`
	UIDNetworkAvailable       bool    `json:"uidNetworkAvailable,omitempty"`
	UIDNetworkRxBytes         int64   `json:"uidNetworkRxBytes,omitempty"`
	UIDNetworkTxBytes         int64   `json:"uidNetworkTxBytes,omitempty"`
	InstalledAppsAvailable    bool    `json:"installedAppsAvailable,omitempty"`
	InstalledAppCount         int     `json:"installedAppCount,omitempty"`
	WifiIdentityAvailable     bool    `json:"wifiIdentityAvailable,omitempty"`
	WifiSsid                  string  `json:"wifiSsid,omitempty"`
	WifiBssid                 string  `json:"wifiBssid,omitempty"`
	IPAddresses               string  `json:"ipAddresses,omitempty"`
	DNSServers                string  `json:"dnsServers,omitempty"`
	CpuAvailable              bool    `json:"cpuAvailable"`
	LoadAvailable             bool    `json:"loadAvailable"`
	ContainerNetworkAvailable bool    `json:"containerNetworkAvailable"`
	SelinuxAvailable          bool    `json:"selinuxAvailable"`
}

// TelemetryStatsDTO represents statistics for telemetry data.
type TelemetryStatsDTO struct {
	RiskScore                 MetricStatsDTO `json:"riskScore"`
	ThermalTemp               MetricStatsDTO `json:"thermalTemp"`
	BufferLevel               MetricStatsDTO `json:"bufferLevel"`
	CPUPct                    MetricStatsDTO `json:"cpuPercent"`
	MemoryPct                 MetricStatsDTO `json:"memoryPercent"`
	AppHeapPct                MetricStatsDTO `json:"appHeapPercent"`
	BatteryLevel              MetricStatsDTO `json:"batteryLevel"`
	NetworkUtilizationPct     MetricStatsDTO `json:"networkUtilizationPercent"`
	ThermalHeadroom           MetricStatsDTO `json:"thermalHeadroom"`
	StorageDataFreeBytes      MetricStatsDTO `json:"storageDataFreeBytes"`
	StorageDataTotalBytes     MetricStatsDTO `json:"storageDataTotalBytes"`
	StorageEmulatedFreeBytes  MetricStatsDTO `json:"storageEmulatedFreeBytes"`
	StorageEmulatedTotalBytes MetricStatsDTO `json:"storageEmulatedTotalBytes"`
	GCTimeMs                  MetricStatsDTO `json:"gcTimeMs"`
	PSSBytes                  MetricStatsDTO `json:"pssBytes"`
	ThreadCount               MetricStatsDTO `json:"threadCount"`
}

// MetricStatsDTO represents statistical summary of a metric.
type MetricStatsDTO struct {
	Current float64 `json:"current"`
	Avg     float64 `json:"avg"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

// ExportMetricsRequest represents the request for GET /v1/device/:imei/metrics/export.
type ExportMetricsRequest struct {
	DeviceID string `param:"imei" validate:"required"`
	Format   string `query:"format"`
	Range    string `query:"range"`
	Metrics  string `query:"metrics"`
}

// ExportMetricsResponse represents the exported metrics data.
type ExportMetricsResponse struct {
	Format     string              `json:"format"`
	Filename   string              `json:"filename"`
	DeviceID   string              `json:"deviceId"`
	TimeRange  string              `json:"timeRange"`
	Data       []TelemetryFrameDTO `json:"data"`
	ExportedAt int64               `json:"exportedAt"`
}
