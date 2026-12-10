// Package diagnostics provides DTOs for the diagnostics API.
package diagnostics

// InspectRequest represents the request for device inspection.
type InspectRequest struct {
	IMEI string `json:"imei"`
}

// TimelineRequest represents the request for device timeline.
type TimelineRequest struct {
	IMEI      string `json:"imei" form:"imei"`
	EventType string `json:"eventType" form:"eventType"`
	Cursor    string `json:"cursor" form:"cursor"`
	StartTime int64  `json:"startTime" form:"startTime"`
	EndTime   int64  `json:"endTime" form:"endTime"`
	Limit     int    `json:"limit" form:"limit"`
}

// TimelineResponse represents the response for device timeline.
type TimelineResponse struct {
	Events     []EventDTO    `json:"events"`
	Pagination PaginationDTO `json:"pagination"`
}

// EventDTO represents a timeline event in the response.
type EventDTO struct {
	Data      map[string]any `json:"data,omitempty"`
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Timestamp int64          `json:"timestamp"`
}

// PaginationDTO represents pagination info in the response.
type PaginationDTO struct {
	NextCursor string `json:"nextCursor,omitempty"`
	Limit      int    `json:"limit"`
	HasMore    bool   `json:"hasMore"`
}

// ErrorResponse represents an error response.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

// HTTP-specific response types with int64 timestamps per spec.

// HTTPInspectionResponse is the HTTP API response for device inspection.
type HTTPInspectionResponse struct {
	Performance     *HTTPPerformanceInfo `json:"performance,omitempty"`
	Identity        HTTPIdentityInfo     `json:"identity"`
	Software        HTTPSoftwareInfo     `json:"software"`
	Recommendations []HTTPRecommendation `json:"recommendations"`
	Connection      HTTPConnectionInfo   `json:"connection"`
	Registration    HTTPRegistrationInfo `json:"registration"`
	Telemetry       HTTPTelemetryInfo    `json:"telemetry"`
	// Online is the strict live state: the device's WebSocket is connected now.
	// Performance and Recommendations are only present when it is true, because
	// they are a live sample, not a stored fact.
	Online bool `json:"online"`
}

// HTTPPerformanceInfo is the latest device health sample.
type HTTPPerformanceInfo struct {
	DNSServers                string                 `json:"dnsServers,omitempty"`
	IPAddresses               string                 `json:"ipAddresses,omitempty"`
	BatteryHealth             string                 `json:"batteryHealth,omitempty"`
	LocationArea              string                 `json:"locationArea,omitempty"`
	LocationCountry           string                 `json:"locationCountry,omitempty"`
	LocationProvider          string                 `json:"locationProvider,omitempty"`
	BatteryTechnology         string                 `json:"batteryTechnology,omitempty"`
	RiskTier                  string                 `json:"riskTier,omitempty"`
	NetworkTransports         string                 `json:"networkTransports,omitempty"`
	WifiSsid                  string                 `json:"wifiSsid,omitempty"`
	WifiBssid                 string                 `json:"wifiBssid,omitempty"`
	BatteryPlugged            string                 `json:"batteryPlugged,omitempty"`
	CpuCorePercent            []float64              `json:"cpuCorePercent,omitempty"`
	NetworkInterfaces         []HTTPNetworkInterface `json:"networkInterfaces,omitempty"`
	ThermalZones              []HTTPThermalZone      `json:"thermalZones,omitempty"`
	CpuFreqKHz                []int64                `json:"cpuFreqKHz,omitempty"`
	AppStorage                []HTTPAppStorage       `json:"appStorage,omitempty"`
	InstalledApps             []string               `json:"installedApps,omitempty"`
	UIDNetworkTxBytes         int64                  `json:"uidNetworkTxBytes,omitempty"`
	GCTimeMs                  int64                  `json:"gcTimeMs,omitempty"`
	ContainerTxErrors         int64                  `json:"containerTxErrors,omitempty"`
	ContainerRxDropped        int64                  `json:"containerRxDropped,omitempty"`
	ContainerTxDropped        int64                  `json:"containerTxDropped,omitempty"`
	CPUCores                  int                    `json:"cpuCores,omitempty"`
	BatteryLevel              int                    `json:"batteryLevel,omitempty"`
	RiskScore                 int                    `json:"riskScore,omitempty"`
	CPUPct                    float64                `json:"cpuPercent,omitempty"`
	Load1                     float64                `json:"load1,omitempty"`
	LocationAt                int64                  `json:"locationAt,omitempty"`
	ThermalStatus             int                    `json:"thermalStatus,omitempty"`
	ThermalHeadroom           float64                `json:"thermalHeadroom,omitempty"`
	StorageDataFreeBytes      int64                  `json:"storageDataFreeBytes,omitempty"`
	StorageDataTotalBytes     int64                  `json:"storageDataTotalBytes,omitempty"`
	StorageEmulatedFreeBytes  int64                  `json:"storageEmulatedFreeBytes,omitempty"`
	StorageEmulatedTotalBytes int64                  `json:"storageEmulatedTotalBytes,omitempty"`
	Load5                     float64                `json:"load5,omitempty"`
	LocationAccuracyM         float64                `json:"locationAccuracyM,omitempty"`
	Longitude                 float64                `json:"longitude,omitempty"`
	DisplayWidthPx            int                    `json:"displayWidthPx,omitempty"`
	DisplayHeightPx           int                    `json:"displayHeightPx,omitempty"`
	DisplayDensityDpi         int                    `json:"displayDensityDpi,omitempty"`
	DisplayRefreshRateHz      float64                `json:"displayRefreshRateHz,omitempty"`
	Latitude                  float64                `json:"latitude,omitempty"`
	Load15                    float64                `json:"load15,omitempty"`
	MemoryPercent             float64                `json:"memoryPercent,omitempty"`
	AppHeapPercent            float64                `json:"appHeapPercent,omitempty"`
	GPUPercent                float64                `json:"gpuPercent,omitempty"`
	ContainerTxBps            int64                  `json:"containerTxBps,omitempty"`
	ContainerRxBps            int64                  `json:"containerRxBps,omitempty"`
	BatteryChargeCounterUah   int                    `json:"batteryChargeCounterUah,omitempty"`
	BatteryEnergyCounterNwh   int                    `json:"batteryEnergyCounterNwh,omitempty"`
	MemoryCachedBytes         int64                  `json:"memoryCachedBytes,omitempty"`
	MemoryBuffersBytes        int64                  `json:"memoryBuffersBytes,omitempty"`
	MemorySlabBytes           int64                  `json:"memorySlabBytes,omitempty"`
	MemoryDirtyBytes          int64                  `json:"memoryDirtyBytes,omitempty"`
	MemoryWritebackBytes      int64                  `json:"memoryWritebackBytes,omitempty"`
	GCCount                   int64                  `json:"gcCount,omitempty"`
	ContainerRxErrors         int64                  `json:"containerRxErrors,omitempty"`
	PSSBytes                  int64                  `json:"pssBytes,omitempty"`
	RSSBytes                  int64                  `json:"rssBytes,omitempty"`
	ThreadCount               int                    `json:"threadCount,omitempty"`
	ProcessReadBytes          int64                  `json:"processReadBytes,omitempty"`
	ProcessWriteBytes         int64                  `json:"processWriteBytes,omitempty"`
	BatteryTempC              float64                `json:"batteryTempC,omitempty"`
	WifiRssiDbm               int                    `json:"wifiRssiDbm,omitempty"`
	WifiFrequencyMhz          int                    `json:"wifiFrequencyMhz,omitempty"`
	NetworkUtilizationPercent float64                `json:"networkUtilizationPercent,omitempty"`
	MemoryUsedBytes           int64                  `json:"memoryUsedBytes,omitempty"`
	UIDNetworkRxBytes         int64                  `json:"uidNetworkRxBytes,omitempty"`
	NetworkTxBps              int64                  `json:"networkTxBps,omitempty"`
	MemoryTotalBytes          int64                  `json:"memoryTotalBytes,omitempty"`
	InstalledAppCount         int                    `json:"installedAppCount,omitempty"`
	NativeHeapUsedBytes       int64                  `json:"nativeHeapUsedBytes,omitempty"`
	NetworkRxBps              int64                  `json:"networkRxBps,omitempty"`
	LoadAvailable             bool                   `json:"loadAvailable"`
	ContainerNetworkAvailable bool                   `json:"containerNetworkAvailable"`
	UIDNetworkAvailable       bool                   `json:"uidNetworkAvailable,omitempty"`
	AppStorageAvailable       bool                   `json:"appStorageAvailable,omitempty"`
	NetworkMetered            bool                   `json:"networkMetered,omitempty"`
	Emulator                  bool                   `json:"emulator,omitempty"`
	SELinuxEnforcing          bool                   `json:"selinuxEnforcing,omitempty"`
	RootDetected              bool                   `json:"rootDetected,omitempty"`
	DeviceLocked              bool                   `json:"deviceLocked,omitempty"`
	CpuAvailable              bool                   `json:"cpuAvailable"`
	InstalledAppsAvailable    bool                   `json:"installedAppsAvailable,omitempty"`
	SelinuxAvailable          bool                   `json:"selinuxAvailable"`
	WifiIdentityAvailable     bool                   `json:"wifiIdentityAvailable,omitempty"`
	LowRamDevice              bool                   `json:"lowRamDevice,omitempty"`
	Interactive               bool                   `json:"interactive,omitempty"`
	DeviceIdleMode            bool                   `json:"deviceIdleMode,omitempty"`
	PowerSaveMode             bool                   `json:"powerSaveMode,omitempty"`
	NetworkConnected          bool                   `json:"networkConnected,omitempty"`
	LocationAvailable         bool                   `json:"locationAvailable,omitempty"`
	BatteryCharging           bool                   `json:"batteryCharging,omitempty"`
	GPUAvailable              bool                   `json:"gpuAvailable,omitempty"`
}

// HTTPRecommendation is one actionable diagnostic suggestion.
type HTTPRecommendation struct {
	Code     string   `json:"code"`
	Severity string   `json:"severity"`
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	Actions  []string `json:"actions"`
}

// HTTPIdentityInfo contains device identity for HTTP API.
type HTTPIdentityInfo struct {
	IMEI         string `json:"imei"`
	DeviceName   string `json:"deviceName,omitempty"`
	Model        string `json:"model,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
}

// HTTPSoftwareInfo contains device software info for HTTP API.
type HTTPSoftwareInfo struct {
	OSVersion     string `json:"osVersion"`
	AppVersion    string `json:"appVersion"`
	SecurityPatch string `json:"securityPatch,omitempty"`
	BuildID       string `json:"buildId,omitempty"`
}

// HTTPRegistrationInfo contains registration info for HTTP API with int64 timestamps.
type HTTPRegistrationInfo struct {
	Status              string `json:"status"`
	RegisteredAt        int64  `json:"registeredAt,omitempty"`
	FCMTokenRefreshedAt int64  `json:"fcmTokenRefreshedAt,omitempty"`
	FCMTokenValid       bool   `json:"fcmTokenValid"`
}

// HTTPConnectionInfo contains connection info for HTTP API with int64 timestamps.
type HTTPConnectionInfo struct {
	WebSocketStatus string `json:"webSocketStatus"`
	FCMStatus       string `json:"fcmStatus"`
	ClientIP        string `json:"clientIp,omitempty"`
	Protocol        string `json:"protocol"`
	ConnectedAt     int64  `json:"connectedAt,omitempty"`
	LastSeen        int64  `json:"lastSeen,omitempty"`
}

// HTTPTelemetryInfo contains telemetry stats for HTTP API with int64 timestamps.
type HTTPTelemetryInfo struct {
	LastTimestamp   int64 `json:"lastTimestamp"`
	FramesToday     int   `json:"framesToday"`
	AvgLatencyMs    int   `json:"avgLatencyMs,omitempty"`
	TotalBytesToday int64 `json:"totalBytesToday"`
	SessionsToday   int   `json:"sessionsToday"`
}

// HTTPThermalZone is one thermal zone in the diagnostics performance section.
type HTTPThermalZone struct {
	Name  string  `json:"name"`
	TempC float64 `json:"tempC"`
}

// HTTPNetworkInterface is one interface's counters in the performance section.
type HTTPNetworkInterface struct {
	Name      string `json:"name"`
	RxBytes   int64  `json:"rxBytes"`
	TxBytes   int64  `json:"txBytes"`
	RxErrors  int64  `json:"rxErrors"`
	TxErrors  int64  `json:"txErrors"`
	RxDropped int64  `json:"rxDropped"`
	TxDropped int64  `json:"txDropped"`
}

// HTTPAppStorage is one app's storage footprint in the performance section.
type HTTPAppStorage struct {
	PackageName string `json:"packageName"`
	DataBytes   int64  `json:"dataBytes"`
	CacheBytes  int64  `json:"cacheBytes"`
	CodeBytes   int64  `json:"codeBytes"`
}
