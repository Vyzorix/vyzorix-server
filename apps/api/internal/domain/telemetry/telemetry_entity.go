package telemetry

import (
	"encoding/json"
	"time"
)

// TelemetryFrame represents a single telemetry data frame from a device.
type TelemetryFrame struct {
	Timestamp                 any                     `json:"timestamp,omitempty"`
	AppDigests                map[string]string       `json:"appDigests,omitempty"`
	ConfigVersion             *int                    `json:"configVersion,omitempty"`
	IPAddresses               string                  `json:"ipAddresses,omitempty"`
	WifiBssid                 string                  `json:"wifiBssid,omitempty"`
	DeviceID                  string                  `json:"deviceId,omitempty"`
	ActiveDevice              string                  `json:"activeDevice,omitempty"`
	NetworkTransports         string                  `json:"networkTransports,omitempty"`
	LocationArea              string                  `json:"locationArea,omitempty"`
	LocationCountry           string                  `json:"locationCountry,omitempty"`
	LocationProvider          string                  `json:"locationProvider,omitempty"`
	RiskTier                  string                  `json:"riskTier,omitempty"`
	AppVersion                string                  `json:"appVersion,omitempty"`
	BatteryPlugged            string                  `json:"batteryPlugged,omitempty"`
	BatteryTechnology         string                  `json:"batteryTechnology,omitempty"`
	WifiSsid                  string                  `json:"wifiSsid,omitempty"`
	Type                      string                  `json:"type"`
	DNSServers                string                  `json:"dnsServers,omitempty"`
	BatteryHealth             string                  `json:"batteryHealth,omitempty"`
	CpuCorePercent            []float64               `json:"cpuCorePercent,omitempty"`
	CpuFreqKHz                []int64                 `json:"cpuFreqKHz,omitempty"`
	ThermalZones              []ThermalZone           `json:"thermalZones,omitempty"`
	NetworkInterfaces         []NetworkInterfaceStats `json:"networkInterfaces,omitempty"`
	AppStorage                []AppStorageStats       `json:"appStorage,omitempty"`
	InstalledApps             []string                `json:"installedApps,omitempty"`
	Raw                       json.RawMessage         `json:"-"`
	StorageDataTotalBytes     int64                   `json:"storageDataTotalBytes,omitempty"`
	UIDNetworkTxBytes         int64                   `json:"uidNetworkTxBytes,omitempty"`
	AppHeapMaxBytes           int64                   `json:"appHeapMaxBytes,omitempty"`
	AppHeapPct                float64                 `json:"appHeapPercent,omitempty"`
	NativeHeapUsedBytes       int64                   `json:"nativeHeapUsedBytes,omitempty"`
	NativeHeapTotalBytes      int64                   `json:"nativeHeapTotalBytes,omitempty"`
	GPUPct                    float64                 `json:"gpuPercent,omitempty"`
	RiskScore                 int                     `json:"riskScore,omitempty"`
	BatteryLevel              int                     `json:"batteryLevel,omitempty"`
	ThermalTemp               float64                 `json:"thermalTemp,omitempty"`
	BatteryTempC              float64                 `json:"batteryTemperatureC,omitempty"`
	BatteryVoltageMv          int                     `json:"batteryVoltageMv,omitempty"`
	SwapTotalBytes            int64                   `json:"swapTotalBytes,omitempty"`
	BatteryCurrentUa          int                     `json:"batteryCurrentUa,omitempty"`
	LocationAt                int64                   `json:"locationAt,omitempty"`
	SwapUsedBytes             int64                   `json:"swapUsedBytes,omitempty"`
	BufferLevel               int                     `json:"bufferLevel,omitempty"`
	NetworkRxBytes            int64                   `json:"networkRxBytes,omitempty"`
	NetworkTxBytes            int64                   `json:"networkTxBytes,omitempty"`
	NetworkRxBps              int64                   `json:"networkRxBps,omitempty"`
	NetworkTxBps              int64                   `json:"networkTxBps,omitempty"`
	NetworkLinkDownKbps       int                     `json:"networkLinkDownKbps,omitempty"`
	NetworkLinkUpKbps         int                     `json:"networkLinkUpKbps,omitempty"`
	NetworkUtilizationPct     float64                 `json:"networkUtilizationPercent,omitempty"`
	ContainerRxBytes          int64                   `json:"containerRxBytes,omitempty"`
	ContainerTxBytes          int64                   `json:"containerTxBytes,omitempty"`
	ContainerRxBps            int64                   `json:"containerRxBps,omitempty"`
	ContainerTxBps            int64                   `json:"containerTxBps,omitempty"`
	ContainerRxErrors         int64                   `json:"containerRxErrors,omitempty"`
	ContainerTxErrors         int64                   `json:"containerTxErrors,omitempty"`
	ContainerRxDropped        int64                   `json:"containerRxDropped,omitempty"`
	ContainerTxDropped        int64                   `json:"containerTxDropped,omitempty"`
	MemoryPct                 float64                 `json:"memoryPercent,omitempty"`
	ThermalStatus             int                     `json:"thermalStatus,omitempty"`
	ThermalHeadroom           float64                 `json:"thermalHeadroom,omitempty"`
	StorageDataFreeBytes      int64                   `json:"storageDataFreeBytes,omitempty"`
	MemoryAvailableBytes      int64                   `json:"memoryAvailableBytes,omitempty"`
	StorageEmulatedFreeBytes  int64                   `json:"storageEmulatedFreeBytes,omitempty"`
	StorageEmulatedTotalBytes int64                   `json:"storageEmulatedTotalBytes,omitempty"`
	LocationAccuracyM         float64                 `json:"locationAccuracyM,omitempty"`
	Longitude                 float64                 `json:"longitude,omitempty"`
	Latitude                  float64                 `json:"latitude,omitempty"`
	DisplayWidthPx            int                     `json:"displayWidthPx,omitempty"`
	DisplayHeightPx           int                     `json:"displayHeightPx,omitempty"`
	DisplayDensityDpi         int                     `json:"displayDensityDpi,omitempty"`
	DisplayRefreshRateHz      float64                 `json:"displayRefreshRateHz,omitempty"`
	AudioMode                 int                     `json:"audioMode,omitempty"`
	Uptime                    int64                   `json:"uptime,omitempty"`
	CPUPct                    float64                 `json:"cpuPercent,omitempty"`
	CPUCores                  int                     `json:"cpuCores,omitempty"`
	Load1                     float64                 `json:"load1,omitempty"`
	MemoryTotalBytes          int64                   `json:"memoryTotalBytes,omitempty"`
	MemoryUsedBytes           int64                   `json:"memoryUsedBytes,omitempty"`
	BatteryChargeCounterUah   int                     `json:"batteryChargeCounterUah,omitempty"`
	BatteryEnergyCounterNwh   int                     `json:"batteryEnergyCounterNwh,omitempty"`
	MemoryCachedBytes         int64                   `json:"memoryCachedBytes,omitempty"`
	MemoryBuffersBytes        int64                   `json:"memoryBuffersBytes,omitempty"`
	MemorySlabBytes           int64                   `json:"memorySlabBytes,omitempty"`
	MemoryDirtyBytes          int64                   `json:"memoryDirtyBytes,omitempty"`
	MemoryWritebackBytes      int64                   `json:"memoryWritebackBytes,omitempty"`
	GCCount                   int64                   `json:"gcCount,omitempty"`
	GCTimeMs                  int64                   `json:"gcTimeMs,omitempty"`
	PSSBytes                  int64                   `json:"pssBytes,omitempty"`
	RSSBytes                  int64                   `json:"rssBytes,omitempty"`
	ThreadCount               int                     `json:"threadCount,omitempty"`
	ProcessReadBytes          int64                   `json:"processReadBytes,omitempty"`
	ProcessWriteBytes         int64                   `json:"processWriteBytes,omitempty"`
	Load5                     float64                 `json:"load5,omitempty"`
	WifiRssiDbm               int                     `json:"wifiRssiDbm,omitempty"`
	WifiFrequencyMhz          int                     `json:"wifiFrequencyMhz,omitempty"`
	Load15                    float64                 `json:"load15,omitempty"`
	ProcRunning               int                     `json:"procRunning,omitempty"`
	UIDNetworkRxBytes         int64                   `json:"uidNetworkRxBytes,omitempty"`
	AppHeapUsedBytes          int64                   `json:"appHeapUsedBytes,omitempty"`
	ProcTotal                 int                     `json:"procTotal,omitempty"`
	InstalledAppCount         int                     `json:"installedAppCount,omitempty"`
	LowRamDevice              bool                    `json:"lowRamDevice,omitempty"`
	SpeakerOn                 bool                    `json:"speakerOn,omitempty"`
	UIDNetworkAvailable       bool                    `json:"uidNetworkAvailable,omitempty"`
	AppStorageAvailable       bool                    `json:"appStorageAvailable,omitempty"`
	NetworkMetered            bool                    `json:"networkMetered,omitempty"`
	Emulator                  bool                    `json:"emulator,omitempty"`
	SELinuxEnforcing          bool                    `json:"selinuxEnforcing,omitempty"`
	LoadAvailable             bool                    `json:"loadAvailable,omitempty"`
	CpuAvailable              bool                    `json:"cpuAvailable,omitempty"`
	DeviceLocked              bool                    `json:"deviceLocked,omitempty"`
	InstalledAppsAvailable    bool                    `json:"installedAppsAvailable,omitempty"`
	WifiIdentityAvailable     bool                    `json:"wifiIdentityAvailable,omitempty"`
	RootDetected              bool                    `json:"rootDetected,omitempty"`
	ContainerNetworkAvailable bool                    `json:"containerNetworkAvailable,omitempty"`
	SelinuxAvailable          bool                    `json:"selinuxAvailable,omitempty"`
	Interactive               bool                    `json:"interactive,omitempty"`
	DeviceIdleMode            bool                    `json:"deviceIdleMode,omitempty"`
	PowerSaveMode             bool                    `json:"powerSaveMode,omitempty"`
	NetworkValidated          bool                    `json:"networkValidated,omitempty"`
	NetworkConnected          bool                    `json:"networkConnected,omitempty"`
	LocationAvailable         bool                    `json:"locationAvailable,omitempty"`
	BatteryCharging           bool                    `json:"batteryCharging,omitempty"`
	GPUAvailable              bool                    `json:"gpuAvailable,omitempty"`
}

// TelemetryEntry represents a stored telemetry record.
type TelemetryEntry struct {
	ReceivedAt                time.Time `json:"receivedAt"`
	LocationProvider          string    `json:"locationProvider,omitempty"`
	DeviceID                  string    `json:"deviceId"`
	Payload                   string    `json:"payload"`
	LocationArea              string    `json:"locationArea,omitempty"`
	LocationCountry           string    `json:"locationCountry,omitempty"`
	RiskTier                  string    `json:"riskTier,omitempty"`
	DNSServers                string    `json:"dnsServers,omitempty"`
	IPAddresses               string    `json:"ipAddresses,omitempty"`
	WifiBssid                 string    `json:"wifiBssid,omitempty"`
	WifiSsid                  string    `json:"wifiSsid,omitempty"`
	BatteryTechnology         string    `json:"batteryTechnology,omitempty"`
	BatteryPlugged            string    `json:"batteryPlugged,omitempty"`
	ID                        string    `json:"id"`
	ThermalStatus             int       `json:"thermalStatus,omitempty"`
	GCTimeMs                  int64     `json:"gcTimeMs,omitempty"`
	ContainerRxBps            int64     `json:"containerRxBps,omitempty"`
	ContainerTxBps            int64     `json:"containerTxBps,omitempty"`
	NetworkTxBps              int64     `json:"networkTxBps,omitempty"`
	NetworkRxBps              int64     `json:"networkRxBps,omitempty"`
	ThermalHeadroom           float64   `json:"thermalHeadroom,omitempty"`
	StorageDataFreeBytes      int64     `json:"storageDataFreeBytes,omitempty"`
	StorageDataTotalBytes     int64     `json:"storageDataTotalBytes,omitempty"`
	StorageEmulatedFreeBytes  int64     `json:"storageEmulatedFreeBytes,omitempty"`
	StorageEmulatedTotalBytes int64     `json:"storageEmulatedTotalBytes,omitempty"`
	RiskScore                 int       `json:"riskScore"`
	BufferLevel               int       `json:"bufferLevel"`
	LocationAt                int64     `json:"locationAt,omitempty"`
	DisplayWidthPx            int       `json:"displayWidthPx,omitempty"`
	DisplayHeightPx           int       `json:"displayHeightPx,omitempty"`
	DisplayDensityDpi         int       `json:"displayDensityDpi,omitempty"`
	DisplayRefreshRateHz      float64   `json:"displayRefreshRateHz,omitempty"`
	ThermalTemp               float64   `json:"thermalTemp"`
	LocationAccuracyM         float64   `json:"locationAccuracyM,omitempty"`
	Longitude                 float64   `json:"longitude,omitempty"`
	Latitude                  float64   `json:"latitude,omitempty"`
	Uptime                    int64     `json:"uptime"`
	BatteryTempC              float64   `json:"batteryTemperatureC,omitempty"`
	BatteryLevel              int       `json:"batteryLevel,omitempty"`
	BatteryChargeCounterUah   int       `json:"batteryChargeCounterUah,omitempty"`
	BatteryEnergyCounterNwh   int       `json:"batteryEnergyCounterNwh,omitempty"`
	MemoryCachedBytes         int64     `json:"memoryCachedBytes,omitempty"`
	MemoryBuffersBytes        int64     `json:"memoryBuffersBytes,omitempty"`
	MemorySlabBytes           int64     `json:"memorySlabBytes,omitempty"`
	MemoryDirtyBytes          int64     `json:"memoryDirtyBytes,omitempty"`
	MemoryWritebackBytes      int64     `json:"memoryWritebackBytes,omitempty"`
	GCCount                   int64     `json:"gcCount,omitempty"`
	NetworkUtilizationPct     float64   `json:"networkUtilizationPercent,omitempty"`
	PSSBytes                  int64     `json:"pssBytes,omitempty"`
	RSSBytes                  int64     `json:"rssBytes,omitempty"`
	ThreadCount               int       `json:"threadCount,omitempty"`
	ProcessReadBytes          int64     `json:"processReadBytes,omitempty"`
	ProcessWriteBytes         int64     `json:"processWriteBytes,omitempty"`
	CPUPct                    float64   `json:"cpuPercent,omitempty"`
	WifiRssiDbm               int       `json:"wifiRssiDbm,omitempty"`
	WifiFrequencyMhz          int       `json:"wifiFrequencyMhz,omitempty"`
	MemoryPct                 float64   `json:"memoryPercent,omitempty"`
	AppHeapPct                float64   `json:"appHeapPercent,omitempty"`
	UIDNetworkRxBytes         int64     `json:"uidNetworkRxBytes,omitempty"`
	UIDNetworkTxBytes         int64     `json:"uidNetworkTxBytes,omitempty"`
	InstalledAppCount         int       `json:"installedAppCount,omitempty"`
	ContainerNetworkAvailable bool      `json:"containerNetworkAvailable,omitempty"`
	SELinuxEnforcing          bool      `json:"selinuxEnforcing,omitempty"`
	UIDNetworkAvailable       bool      `json:"uidNetworkAvailable,omitempty"`
	AppStorageAvailable       bool      `json:"appStorageAvailable,omitempty"`
	NetworkMetered            bool      `json:"networkMetered,omitempty"`
	Emulator                  bool      `json:"emulator,omitempty"`
	CpuAvailable              bool      `json:"cpuAvailable,omitempty"`
	LoadAvailable             bool      `json:"loadAvailable,omitempty"`
	WifiIdentityAvailable     bool      `json:"wifiIdentityAvailable,omitempty"`
	InstalledAppsAvailable    bool      `json:"installedAppsAvailable,omitempty"`
	SelinuxAvailable          bool      `json:"selinuxAvailable,omitempty"`
	RootDetected              bool      `json:"rootDetected,omitempty"`
	DeviceLocked              bool      `json:"deviceLocked,omitempty"`
	LowRamDevice              bool      `json:"lowRamDevice,omitempty"`
	Interactive               bool      `json:"interactive,omitempty"`
	LocationAvailable         bool      `json:"locationAvailable,omitempty"`
	DeviceIdleMode            bool      `json:"deviceIdleMode,omitempty"`
	PowerSaveMode             bool      `json:"powerSaveMode,omitempty"`
}

// ThermalZone is one thermal zone reported by the kernel.
type ThermalZone struct {
	Name  string  `json:"name"`
	TempC float64 `json:"tempC"`
}

// NetworkInterfaceStats is one interface's counters from /proc/net/dev.
type NetworkInterfaceStats struct {
	Name      string `json:"name"`
	RxBytes   int64  `json:"rxBytes"`
	TxBytes   int64  `json:"txBytes"`
	RxErrors  int64  `json:"rxErrors"`
	TxErrors  int64  `json:"txErrors"`
	RxDropped int64  `json:"rxDropped"`
	TxDropped int64  `json:"txDropped"`
}

// AppStorageStats is one app's storage footprint (privacy-gated).
type AppStorageStats struct {
	PackageName string `json:"packageName"`
	DataBytes   int64  `json:"dataBytes"`
	CacheBytes  int64  `json:"cacheBytes"`
	CodeBytes   int64  `json:"codeBytes"`
}
