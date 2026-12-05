package telemetry

import (
	"context"
)

// Repository defines the interface for telemetry data persistence.
type Repository interface {
	// Save saves a telemetry frame for a device.
	// Implements auto-pruning to keep only the latest 5000 entries.
	Save(ctx context.Context, deviceID string, raw []byte, frame TelemetryFrame) error

	// List retrieves telemetry entries for a device with pagination.
	List(ctx context.Context, deviceID string, limit int) ([]TelemetryEntry, error)

	// ListSince retrieves telemetry entries since a given timestamp.
	ListSince(ctx context.Context, deviceID string, sinceTimestamp int64, limit int) ([]TelemetryEntry, error)

	// Count returns the number of telemetry entries for a device.
	Count(ctx context.Context, deviceID string) (int, error)

	// DeleteOlderThan removes telemetry entries older than the given timestamp.
	DeleteOlderThan(ctx context.Context, olderThanTimestamp int64) (int64, error)

	// DeleteByDeviceIDs deletes all telemetry entries for the given device IDs.
	// This is used during organization deletion.
	DeleteByDeviceIDs(ctx context.Context, deviceIDs []string) (int64, error)

	// DeleteByDevice removes every telemetry sample for a device.
	DeleteByDevice(ctx context.Context, deviceID string) (int64, error)

	// LatestByOrganization returns one row per device in the organization, with
	// that device's latest telemetry sample (zeros when it has none).
	LatestByOrganization(ctx context.Context, orgID string) ([]EstateSample, error)
}

// EstateSample is one device's latest telemetry, used by the estate table.
type EstateSample struct {
	RiskTier                  string
	Name                      string
	Model                     string
	DeviceClass               string
	DeviceID                  string
	AppHeapPct                float64
	ReceivedAt                int64
	LastSeen                  int64
	CPUPct                    float64
	MemoryPct                 float64
	RiskScore                 int
	BatteryLevel              int
	BatteryTempC              float64
	NetworkUtilizationPct     float64
	StorageDataFreeBytes      int64
	StorageDataTotalBytes     int64
	ThermalStatus             int
	Online                    bool
	LoadAvailable             bool
	ContainerNetworkAvailable bool
	SelinuxAvailable          bool
	CPUPctAvailable           bool
	HasTelemetry              bool
}
