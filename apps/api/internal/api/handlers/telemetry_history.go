package handlers

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	telemetry "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/cache"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

func TelemetryHistoryEntries(in []telemetry.TelemetryEntry) []openapi.TelemetryHistoryEntry {
	out := make([]openapi.TelemetryHistoryEntry, len(in))
	for i, e := range in {
		out[i] = openapi.TelemetryHistoryEntry{
			ID:                        e.ID,
			DeviceID:                  e.DeviceID,
			ReceivedAt:                e.ReceivedAt.UnixMilli(),
			Payload:                   e.Payload,
			RiskScore:                 e.RiskScore,
			RiskTier:                  e.RiskTier,
			BufferLevel:               e.BufferLevel,
			ThermalTemp:               e.ThermalTemp,
			CpuPercent:                e.CPUPct,
			MemoryPercent:             e.MemoryPct,
			AppHeapPercent:            e.AppHeapPct,
			BatteryLevel:              e.BatteryLevel,
			BatteryTempC:              e.BatteryTempC,
			NetworkRxBps:              int64Ptr(e.NetworkRxBps),
			NetworkTxBps:              int64Ptr(e.NetworkTxBps),
			NetworkUtilizationPercent: e.NetworkUtilizationPct,
			ContainerRxBps:            int64Ptr(e.ContainerRxBps),
			ContainerTxBps:            int64Ptr(e.ContainerTxBps),
			ThermalStatus:             e.ThermalStatus,
			ThermalHeadroom:           e.ThermalHeadroom,
			StorageDataFreeBytes:      int64Ptr(e.StorageDataFreeBytes),
			StorageDataTotalBytes:     int64Ptr(e.StorageDataTotalBytes),
			StorageEmulatedFreeBytes:  int64Ptr(e.StorageEmulatedFreeBytes),
			StorageEmulatedTotalBytes: int64Ptr(e.StorageEmulatedTotalBytes),
			PowerSaveMode:             e.PowerSaveMode,
			DeviceIdleMode:            e.DeviceIdleMode,
			Interactive:               e.Interactive,
			DisplayWidthPx:            e.DisplayWidthPx,
			DisplayHeightPx:           e.DisplayHeightPx,
			DisplayDensityDpi:         e.DisplayDensityDpi,
			DisplayRefreshRateHz:      e.DisplayRefreshRateHz,
			LowRamDevice:              e.LowRamDevice,
			DeviceLocked:              e.DeviceLocked,
			RootDetected:              e.RootDetected,
			SelinuxEnforcing:          e.SELinuxEnforcing,
			Emulator:                  e.Emulator,
			BatteryPlugged:            e.BatteryPlugged,
			BatteryTechnology:         e.BatteryTechnology,
			BatteryChargeCounterUah:   e.BatteryChargeCounterUah,
			BatteryEnergyCounterNwh:   e.BatteryEnergyCounterNwh,
			MemoryCachedBytes:         int64Ptr(e.MemoryCachedBytes),
			MemoryBuffersBytes:        int64Ptr(e.MemoryBuffersBytes),
			MemorySlabBytes:           int64Ptr(e.MemorySlabBytes),
			MemoryDirtyBytes:          int64Ptr(e.MemoryDirtyBytes),
			MemoryWritebackBytes:      int64Ptr(e.MemoryWritebackBytes),
			GcCount:                   int64Ptr(e.GCCount),
			GcTimeMs:                  int64Ptr(e.GCTimeMs),
			PssBytes:                  int64Ptr(e.PSSBytes),
			RssBytes:                  int64Ptr(e.RSSBytes),
			ThreadCount:               e.ThreadCount,
			ProcessReadBytes:          int64Ptr(e.ProcessReadBytes),
			ProcessWriteBytes:         int64Ptr(e.ProcessWriteBytes),
			NetworkMetered:            e.NetworkMetered,
			WifiRssiDbm:               e.WifiRssiDbm,
			WifiFrequencyMhz:          e.WifiFrequencyMhz,
			AppStorageAvailable:       e.AppStorageAvailable,
			UidNetworkAvailable:       e.UIDNetworkAvailable,
			UidNetworkRxBytes:         int64Ptr(e.UIDNetworkRxBytes),
			UidNetworkTxBytes:         int64Ptr(e.UIDNetworkTxBytes),
			InstalledAppsAvailable:    e.InstalledAppsAvailable,
			InstalledAppCount:         e.InstalledAppCount,
			WifiIdentityAvailable:     e.WifiIdentityAvailable,
			WifiSsid:                  e.WifiSsid,
			WifiBssid:                 e.WifiBssid,
			IPAddresses:               e.IPAddresses,
			DNSServers:                e.DNSServers,
			CpuAvailable:              e.CpuAvailable,
			LoadAvailable:             e.LoadAvailable,
			ContainerNetworkAvailable: e.ContainerNetworkAvailable,
			SelinuxAvailable:          e.SelinuxAvailable,
			Latitude:                  e.Latitude,
			Longitude:                 e.Longitude,
			LocationAccuracyM:         e.LocationAccuracyM,
			LocationProvider:          e.LocationProvider,
			LocationAt:                int64Ptr(e.LocationAt),
			LocationAvailable:         e.LocationAvailable,
			LocationCountry:           e.LocationCountry,
			LocationArea:              e.LocationArea,
		}
	}
	return out
}

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.TelemetryHistoryQueryResult
	_ openapi.TelemetryHistoryResponse
	_ openapi.ErrorResponse
)

// TelemetryHistoryConfig holds configuration for telemetry history.
type TelemetryHistoryConfig struct {
	// MaxResults is the maximum number of results to return (default 1000).
	MaxResults int
	// CacheTTL is the cache TTL for recent queries (default 1 hour).
	CacheTTL time.Duration
	// EnableExport enables CSV/JSON export (default true).
	EnableExport bool
}

// DefaultTelemetryHistoryConfig returns the default configuration.
func DefaultTelemetryHistoryConfig() *TelemetryHistoryConfig {
	return &TelemetryHistoryConfig{
		MaxResults:   1000,
		CacheTTL:     1 * time.Hour,
		EnableExport: true,
	}
}

// Repo exposes the telemetry repository so the device overview aggregate can
// reuse the same latest/stats reads.
func (h *TelemetryHistoryHandler) Repo() telemetry.Repository {
	if h == nil {
		return nil
	}
	return h.telemetryRepo
}

// TelemetryHistoryHandler handles telemetry history requests.
type TelemetryHistoryHandler struct {
	log           *slog.Logger
	telemetryRepo telemetry.Repository
	deviceRepo    *storage.DeviceRepository
	config        *TelemetryHistoryConfig
	historyCache  *cache.Section
	privacy       *privacyapp.Service
}

// SetHistoryCache wires the cache for telemetry-history responses.
func (h *TelemetryHistoryHandler) SetHistoryCache(c *cache.Section) {
	h.historyCache = c
}

// SetPrivacy wires the member visibility policy used for location redaction.
func (h *TelemetryHistoryHandler) SetPrivacy(service *privacyapp.Service) {
	h.privacy = service
}

func telemetryHistoryCacheKey(base string, privacyWired, locationVisible bool) string {
	if !privacyWired {
		return base
	}
	if locationVisible {
		return base + ":full"
	}

	return base + ":redacted"
}

func (h *TelemetryHistoryHandler) locationVisible(c *gin.Context, d *device.Device) bool {
	user := middleware.GetUserFromContext(c)
	if user == nil || d == nil {
		return false
	}
	// Fail closed: without the policy there is no way to prove the viewer may see
	// this location.
	if h.privacy == nil {
		return false
	}
	orgID := middleware.GetOrganizationID(c)
	viewerAdmin := false
	if membership := middleware.GetMembership(c); membership != nil {
		viewerAdmin = membership.Role.IsAdmin()
	}
	visible, err := h.privacy.LocationVisible(c.Request.Context(), orgID, user.ID, viewerAdmin, d.UserID)
	if err != nil {
		return false
	}

	return visible
}

// telemetryPayloadLocationKeys are the frame keys that carry location or network
// identity. The stored payload is the device's raw frame JSON, so clearing the
// typed columns alone would leave the same values readable in the payload.
var telemetryPayloadLocationKeys = map[string]struct{}{
	"latitude": {}, "longitude": {}, "locationaccuracym": {}, "locationprovider": {},
	"locationat": {}, "locationavailable": {}, "locationcountry": {}, "locationarea": {},
	"wifissid": {}, "wifibssid": {}, "wifiidentityavailable": {},
	"ipaddresses": {}, "dnsservers": {}, "networkinterfaces": {},
}

// redactTelemetryPayload removes location and network identifiers from a stored
// frame. A payload that cannot be decoded is dropped: an opaque blob cannot be
// proven clean.
func redactTelemetryPayload(payload string) string {
	if strings.TrimSpace(payload) == "" {
		return ""
	}
	var frame map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &frame); err != nil {
		return ""
	}
	for key := range frame {
		if _, sensitive := telemetryPayloadLocationKeys[strings.ToLower(key)]; sensitive {
			delete(frame, key)
		}
	}
	encoded, err := json.Marshal(frame)
	if err != nil {
		return ""
	}

	return string(encoded)
}

func redactTelemetryHistoryLocation(entry *openapi.TelemetryHistoryEntry) {
	entry.Payload = redactTelemetryPayload(entry.Payload)
	entry.DNSServers = ""
	entry.IPAddresses = ""
	entry.WifiBssid = ""
	entry.WifiSsid = ""
	entry.LocationArea = ""
	entry.LocationAt = nil
	entry.LocationCountry = ""
	entry.LocationProvider = ""
	entry.Latitude = 0
	entry.Longitude = 0
	entry.LocationAccuracyM = 0
	entry.WifiIdentityAvailable = false
	entry.LocationAvailable = false
}

func redactTelemetryEntryLocation(entry *openapi.TelemetryEntry) {
	entry.DNSServers = ""
	entry.IPAddresses = ""
	entry.WifiBssid = ""
	entry.WifiSsid = ""
	entry.LocationArea = ""
	entry.LocationAt = nil
	entry.LocationCountry = ""
	entry.LocationProvider = ""
	entry.Latitude = 0
	entry.Longitude = 0
	entry.LocationAccuracyM = 0
	entry.WifiIdentityAvailable = false
	entry.LocationAvailable = false
}

func redactLegacyTelemetryLocation(entry *telemetryEntry) {
	entry.Payload = redactTelemetryPayload(entry.Payload)
	entry.DNSServers = ""
	entry.IPAddresses = ""
	entry.WifiBssid = ""
	entry.WifiSsid = ""
	entry.LocationArea = ""
	entry.LocationAt = 0
	entry.LocationCountry = ""
	entry.LocationProvider = ""
	entry.Latitude = 0
	entry.Longitude = 0
	entry.LocationAccuracyM = 0
}

// NewTelemetryHistoryHandler creates a new TelemetryHistoryHandler.
func NewTelemetryHistoryHandler(
	log *slog.Logger,
	telemetryRepo telemetry.Repository,
	deviceRepo *storage.DeviceRepository,
	cfg *TelemetryHistoryConfig,
) *TelemetryHistoryHandler {
	if cfg == nil {
		cfg = DefaultTelemetryHistoryConfig()
	}

	return &TelemetryHistoryHandler{
		log:           log,
		telemetryRepo: telemetryRepo,
		deviceRepo:    deviceRepo,
		config:        cfg,
	}
}

// verifyDeviceInOrganization verifies that a device belongs to the given organization.
func (h *TelemetryHistoryHandler) verifyDeviceInOrganization(c *gin.Context, deviceID, orgID string) bool {
	if h.deviceRepo == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "device repository not available"))

		return false
	}

	d, err := h.deviceRepo.FindByIDAndOrganization(c.Request.Context(), deviceID, orgID)
	if err != nil {
		if errors.Is(err, device.ErrNotFound) {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		} else {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to verify device"))

		}
		return false
	}

	// Verify the device ID matches (deviceID could be IMEI).
	if d.ID != deviceID {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		return false
	}

	return true
}

// viewerSeesPersonal reports whether the caller may see a device another member
// marked personal. The owner and organisation admins may; nobody else may.
func viewerSeesPersonal(c *gin.Context, ownerID string) bool {
	if user := middleware.GetUserFromContext(c); user != nil && ownerID != "" && ownerID == user.ID {
		return true
	}
	if membership := middleware.GetMembership(c); membership != nil && membership.Role.IsAdmin() {
		return true
	}

	return false
}

// visibleDevice resolves the device for a read. It combines the tenant check and
// the personal-device rule, and answers 404 for both so a refusal never confirms
// that the device exists.
func (h *TelemetryHistoryHandler) visibleDevice(c *gin.Context, deviceID, orgID string) (*device.Device, bool) {
	if h.deviceRepo == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "device repository not available"))

		return nil, false
	}
	d, err := h.deviceRepo.FindByIDAndOrganization(c.Request.Context(), deviceID, orgID)
	if err != nil || d.ID != deviceID {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		return nil, false
	}
	if d.Personal && !viewerSeesPersonal(c, d.UserID) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		return nil, false
	}

	return d, true
}

// QueryHistoryRequest represents a telemetry history query request.
type QueryHistoryRequest struct {
	DeviceID  string `json:"deviceId" form:"deviceId"`
	Format    string `json:"format" form:"format"`
	StartTime int64  `json:"startTime" form:"startTime"`
	EndTime   int64  `json:"endTime" form:"endTime"`
	Limit     int    `json:"limit" form:"limit"`
}

// QueryHistoryResponse represents the response for telemetry history.
type QueryHistoryResponse struct {
	DeviceID   string           `json:"deviceId"`
	Entries    []telemetryEntry `json:"entries"`
	TotalCount int              `json:"totalCount"`
	StartTime  int64            `json:"startTime"`
	EndTime    int64            `json:"endTime"`
	QueryTime  int64            `json:"queryTime"` // Server-side query duration in ms.
}

// TelemetryEntry represents a single telemetry entry for the API response.
type telemetryEntry struct {
	ReceivedAt                time.Time `json:"receivedAt"`
	LocationCountry           string    `json:"locationCountry,omitempty"`
	DeviceID                  string    `json:"deviceId"`
	Payload                   string    `json:"payload,omitempty"`
	LocationArea              string    `json:"locationArea,omitempty"`
	RiskTier                  string    `json:"riskTier,omitempty"`
	BatteryPlugged            string    `json:"batteryPlugged,omitempty"`
	LocationProvider          string    `json:"locationProvider,omitempty"`
	DNSServers                string    `json:"dnsServers,omitempty"`
	IPAddresses               string    `json:"ipAddresses,omitempty"`
	WifiBssid                 string    `json:"wifiBssid,omitempty"`
	WifiSsid                  string    `json:"wifiSsid,omitempty"`
	ID                        string    `json:"id"`
	BatteryTechnology         string    `json:"batteryTechnology,omitempty"`
	BatteryChargeCounterUah   int       `json:"batteryChargeCounterUah,omitempty"`
	GCCount                   int64     `json:"gcCount,omitempty"`
	ContainerRxBps            int64     `json:"containerRxBps,omitempty"`
	ContainerTxBps            int64     `json:"containerTxBps,omitempty"`
	ThermalStatus             int       `json:"thermalStatus,omitempty"`
	ThermalHeadroom           float64   `json:"thermalHeadroom,omitempty"`
	StorageDataFreeBytes      int64     `json:"storageDataFreeBytes,omitempty"`
	StorageDataTotalBytes     int64     `json:"storageDataTotalBytes,omitempty"`
	StorageEmulatedFreeBytes  int64     `json:"storageEmulatedFreeBytes,omitempty"`
	StorageEmulatedTotalBytes int64     `json:"storageEmulatedTotalBytes,omitempty"`
	RiskScore                 int       `json:"riskScore,omitempty"`
	BufferLevel               int       `json:"bufferLevel,omitempty"`
	LocationAt                int64     `json:"locationAt,omitempty"`
	DisplayWidthPx            int       `json:"displayWidthPx,omitempty"`
	DisplayHeightPx           int       `json:"displayHeightPx,omitempty"`
	DisplayDensityDpi         int       `json:"displayDensityDpi,omitempty"`
	DisplayRefreshRateHz      float64   `json:"displayRefreshRateHz,omitempty"`
	ThermalTemp               float64   `json:"thermalTemp,omitempty"`
	LocationAccuracyM         float64   `json:"locationAccuracyM,omitempty"`
	Longitude                 float64   `json:"longitude,omitempty"`
	Latitude                  float64   `json:"latitude,omitempty"`
	CPUPct                    float64   `json:"cpuPercent,omitempty"`
	NetworkTxBps              int64     `json:"networkTxBps,omitempty"`
	NetworkRxBps              int64     `json:"networkRxBps,omitempty"`
	BatteryTempC              float64   `json:"batteryTempC,omitempty"`
	BatteryEnergyCounterNwh   int       `json:"batteryEnergyCounterNwh,omitempty"`
	MemoryCachedBytes         int64     `json:"memoryCachedBytes,omitempty"`
	MemoryBuffersBytes        int64     `json:"memoryBuffersBytes,omitempty"`
	MemorySlabBytes           int64     `json:"memorySlabBytes,omitempty"`
	MemoryDirtyBytes          int64     `json:"memoryDirtyBytes,omitempty"`
	MemoryWritebackBytes      int64     `json:"memoryWritebackBytes,omitempty"`
	NetworkUtilizationPct     float64   `json:"networkUtilizationPercent,omitempty"`
	GCTimeMs                  int64     `json:"gcTimeMs,omitempty"`
	PSSBytes                  int64     `json:"pssBytes,omitempty"`
	RSSBytes                  int64     `json:"rssBytes,omitempty"`
	ThreadCount               int       `json:"threadCount,omitempty"`
	ProcessReadBytes          int64     `json:"processReadBytes,omitempty"`
	ProcessWriteBytes         int64     `json:"processWriteBytes,omitempty"`
	MemoryPct                 float64   `json:"memoryPercent,omitempty"`
	WifiRssiDbm               int       `json:"wifiRssiDbm,omitempty"`
	WifiFrequencyMhz          int       `json:"wifiFrequencyMhz,omitempty"`
	AppHeapPct                float64   `json:"appHeapPercent,omitempty"`
	BatteryLevel              int       `json:"batteryLevel,omitempty"`
	UIDNetworkRxBytes         int64     `json:"uidNetworkRxBytes,omitempty"`
	UIDNetworkTxBytes         int64     `json:"uidNetworkTxBytes,omitempty"`
	InstalledAppCount         int       `json:"installedAppCount,omitempty"`
	ContainerNetworkAvailable bool      `json:"containerNetworkAvailable"`
	SELinuxEnforcing          bool      `json:"selinuxEnforcing,omitempty"`
	UIDNetworkAvailable       bool      `json:"uidNetworkAvailable,omitempty"`
	AppStorageAvailable       bool      `json:"appStorageAvailable,omitempty"`
	NetworkMetered            bool      `json:"networkMetered,omitempty"`
	Emulator                  bool      `json:"emulator,omitempty"`
	CpuAvailable              bool      `json:"cpuAvailable"`
	LoadAvailable             bool      `json:"loadAvailable"`
	WifiIdentityAvailable     bool      `json:"wifiIdentityAvailable,omitempty"`
	InstalledAppsAvailable    bool      `json:"installedAppsAvailable,omitempty"`
	SelinuxAvailable          bool      `json:"selinuxAvailable"`
	RootDetected              bool      `json:"rootDetected,omitempty"`
	DeviceLocked              bool      `json:"deviceLocked,omitempty"`
	LowRamDevice              bool      `json:"lowRamDevice,omitempty"`
	Interactive               bool      `json:"interactive,omitempty"`
	LocationAvailable         bool      `json:"locationAvailable,omitempty"`
	DeviceIdleMode            bool      `json:"deviceIdleMode,omitempty"`
	PowerSaveMode             bool      `json:"powerSaveMode,omitempty"`
}

// Query handles GET /v1/telemetry/history.
// Query telemetry history for a device within a time range.
// @Tags         telemetry
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        deviceId   query   string  true   "device IMEI"
// @Param        startTime  query   int64   false  "epoch-millis lower bound"
// @Param        endTime    query   int64   false  "epoch-millis upper bound"
// @Param        limit      query   int     false  "result limit (default 1000)"
// @Param        format     query   string  false  "response format"
// @Success      200  {object}  openapi.TelemetryHistoryQueryResult  "telemetry history"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /telemetry/history [get]
func (h *TelemetryHistoryHandler) Query(c *gin.Context) {
	// Require organization context for multi-tenant isolation.
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return
	}

	var req QueryHistoryRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid query parameters"))

		return
	}

	// Verify the device belongs to the organization and the viewer may see it.
	visible, ok := h.visibleDevice(c, req.DeviceID, orgID)
	if !ok {
		return
	}
	locationVisible := h.locationVisible(c, visible)
	cacheKeyValue := telemetryHistoryCacheKey(cacheKey(orgID, req), h.privacy != nil, locationVisible)

	startTime := time.Now()

	// Serve from cache when present. The key includes the redaction state, so a full
	// response can never be served to a viewer who must see the redacted shape.
	if h.historyCache != nil {
		if cached, ok := h.historyCache.Get(cacheKeyValue); ok {
			switch data := cached.(type) {
			case openapi.TelemetryHistoryQueryResult:
				c.JSON(http.StatusOK, data)
				return
			case QueryHistoryResponse:
				c.JSON(http.StatusOK, data)
				return
			}
		}
	}

	// Query telemetry.
	entries, err := h.listTelemetry(
		c.Request.Context(),
		req.DeviceID,
		req.StartTime,
		req.EndTime,
		h.config.MaxResults,
	)
	if err != nil {
		h.log.Error("failed to query telemetry", "err", err)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to query telemetry"))

		return
	}

	responseEntries := toTelemetryEntries(entries)
	if !locationVisible {
		for i := range responseEntries {
			redactLegacyTelemetryLocation(&responseEntries[i])
		}
	}

	response := QueryHistoryResponse{
		DeviceID:   req.DeviceID,
		Entries:    responseEntries,
		TotalCount: len(entries),
		StartTime:  req.StartTime,
		EndTime:    req.EndTime,
		QueryTime:  time.Since(startTime).Milliseconds(),
	}
	if req.Format == "csv" {
		h.exportCSV(c, response)
		return
	}

	// The JSON shape is the OpenAPI DTO, not the legacy QueryHistoryResponse.
	// The annotation promised openapi.TelemetryHistoryQueryResult, and the
	// generated client decodes receivedAt as epoch millis.
	wire := openapi.TelemetryHistoryQueryResult{
		DeviceID:   req.DeviceID,
		Entries:    TelemetryHistoryEntries(entries),
		Count:      len(entries),
		TotalCount: len(entries),
		StartTime:  req.StartTime,
		EndTime:    req.EndTime,
		QueryTime:  time.Since(startTime).Milliseconds(),
		ExportedAt: time.Now().UnixMilli(),
	}
	if !locationVisible {
		for i := range wire.Entries {
			redactTelemetryHistoryLocation(&wire.Entries[i])
		}
	}
	if h.historyCache != nil {
		h.historyCache.Set(cacheKeyValue, wire)
	}
	c.JSON(http.StatusOK, wire)
}

// toTelemetryEntries converts stored telemetry rows into the CSV/legacy shape.
func toTelemetryEntries(entries []telemetry.TelemetryEntry) []telemetryEntry {
	responseEntries := make([]telemetryEntry, len(entries))
	for i, e := range entries {
		responseEntries[i] = telemetryEntry{
			ReceivedAt:                e.ReceivedAt,
			ID:                        e.ID,
			DeviceID:                  e.DeviceID,
			Payload:                   e.Payload,
			RiskScore:                 e.RiskScore,
			RiskTier:                  e.RiskTier,
			BufferLevel:               e.BufferLevel,
			ThermalTemp:               e.ThermalTemp,
			CPUPct:                    e.CPUPct,
			MemoryPct:                 e.MemoryPct,
			AppHeapPct:                e.AppHeapPct,
			BatteryLevel:              e.BatteryLevel,
			BatteryTempC:              e.BatteryTempC,
			NetworkRxBps:              e.NetworkRxBps,
			NetworkTxBps:              e.NetworkTxBps,
			NetworkUtilizationPct:     e.NetworkUtilizationPct,
			ContainerRxBps:            e.ContainerRxBps,
			ContainerTxBps:            e.ContainerTxBps,
			ThermalStatus:             e.ThermalStatus,
			ThermalHeadroom:           e.ThermalHeadroom,
			StorageDataFreeBytes:      e.StorageDataFreeBytes,
			StorageDataTotalBytes:     e.StorageDataTotalBytes,
			StorageEmulatedFreeBytes:  e.StorageEmulatedFreeBytes,
			StorageEmulatedTotalBytes: e.StorageEmulatedTotalBytes,
			PowerSaveMode:             e.PowerSaveMode,
			DeviceIdleMode:            e.DeviceIdleMode,
			Interactive:               e.Interactive,
			DisplayWidthPx:            e.DisplayWidthPx,
			DisplayHeightPx:           e.DisplayHeightPx,
			DisplayDensityDpi:         e.DisplayDensityDpi,
			DisplayRefreshRateHz:      e.DisplayRefreshRateHz,
			LowRamDevice:              e.LowRamDevice,
			DeviceLocked:              e.DeviceLocked,
			RootDetected:              e.RootDetected,
			SELinuxEnforcing:          e.SELinuxEnforcing,
			Emulator:                  e.Emulator,
			BatteryPlugged:            e.BatteryPlugged,
			BatteryTechnology:         e.BatteryTechnology,
			BatteryChargeCounterUah:   e.BatteryChargeCounterUah,
			BatteryEnergyCounterNwh:   e.BatteryEnergyCounterNwh,
			MemoryCachedBytes:         e.MemoryCachedBytes,
			MemoryBuffersBytes:        e.MemoryBuffersBytes,
			MemorySlabBytes:           e.MemorySlabBytes,
			MemoryDirtyBytes:          e.MemoryDirtyBytes,
			MemoryWritebackBytes:      e.MemoryWritebackBytes,
			GCCount:                   e.GCCount,
			GCTimeMs:                  e.GCTimeMs,
			PSSBytes:                  e.PSSBytes,
			RSSBytes:                  e.RSSBytes,
			ThreadCount:               e.ThreadCount,
			ProcessReadBytes:          e.ProcessReadBytes,
			ProcessWriteBytes:         e.ProcessWriteBytes,
			NetworkMetered:            e.NetworkMetered,
			WifiRssiDbm:               e.WifiRssiDbm,
			WifiFrequencyMhz:          e.WifiFrequencyMhz,
			AppStorageAvailable:       e.AppStorageAvailable,
			UIDNetworkAvailable:       e.UIDNetworkAvailable,
			UIDNetworkRxBytes:         e.UIDNetworkRxBytes,
			UIDNetworkTxBytes:         e.UIDNetworkTxBytes,
			InstalledAppsAvailable:    e.InstalledAppsAvailable,
			InstalledAppCount:         e.InstalledAppCount,
			WifiIdentityAvailable:     e.WifiIdentityAvailable,
			WifiSsid:                  e.WifiSsid,
			WifiBssid:                 e.WifiBssid,
			IPAddresses:               e.IPAddresses,
			DNSServers:                e.DNSServers,
			CpuAvailable:              e.CpuAvailable,
			LoadAvailable:             e.LoadAvailable,
			ContainerNetworkAvailable: e.ContainerNetworkAvailable,
			SelinuxAvailable:          e.SelinuxAvailable,
			Latitude:                  e.Latitude,
			Longitude:                 e.Longitude,
			LocationAccuracyM:         e.LocationAccuracyM,
			LocationProvider:          e.LocationProvider,
			LocationAt:                e.LocationAt,
			LocationAvailable:         e.LocationAvailable,
			LocationCountry:           e.LocationCountry,
			LocationArea:              e.LocationArea,
		}
	}
	return responseEntries
}

// telemetryCSVHeader is the CSV column order for telemetry exports.
func telemetryCSVHeader() []string {
	return []string{
		"id",
		"device_id",
		"received_at",
		"risk_score",
		"risk_tier",
		"buffer_level",
		"thermal_temp",
		"cpu_percent",
		"memory_percent",
		"app_heap_percent",
		"battery_level",
		"battery_temp_c",
		"network_rx_bps",
		"network_tx_bps",
		"network_utilization_percent",
		"container_rx_bps",
		"container_tx_bps",
		"thermal_status",
		"thermal_headroom",
		"storage_data_free_bytes",
		"storage_data_total_bytes",
		"storage_emulated_free_bytes",
		"storage_emulated_total_bytes",
		"power_save_mode",
		"device_idle_mode",
		"interactive",
		"display_width_px",
		"display_height_px",
		"display_density_dpi",
		"display_refresh_rate_hz",
		"low_ram_device",
		"device_locked",
		"root_detected",
		"selinux_enforcing",
		"emulator",
		"battery_plugged",
		"battery_technology",
		"battery_charge_counter_uah",
		"battery_energy_counter_nwh",
		"memory_cached_bytes",
		"memory_buffers_bytes",
		"memory_slab_bytes",
		"memory_dirty_bytes",
		"memory_writeback_bytes",
		"gc_count",
		"gc_time_ms",
		"pss_bytes",
		"rss_bytes",
		"thread_count",
		"process_read_bytes",
		"process_write_bytes",
		"network_metered",
		"wifi_rssi_dbm",
		"wifi_frequency_mhz",
		"app_storage_available",
		"uid_network_available",
		"uid_network_rx_bytes",
		"uid_network_tx_bytes",
		"installed_apps_available",
		"installed_app_count",
		"wifi_identity_available",
		"wifi_ssid",
		"wifi_bssid",
		"ip_addresses",
		"dns_servers",
		"cpu_available",
		"load_available",
		"container_network_available",
		"selinux_available",
		"latitude",
		"longitude",
		"location_accuracy_m",
		"location_provider",
		"location_at",
		"location_available",
		"location_country",
		"location_area",
	}
}

// telemetryCSVRow renders one telemetry entry as CSV columns.
func telemetryCSVRow(e telemetryEntry) []string {
	return []string{
		e.ID,
		e.DeviceID,
		e.ReceivedAt.Format(time.RFC3339),
		strconv.Itoa(e.RiskScore),
		e.RiskTier,
		strconv.Itoa(e.BufferLevel),
		fmt.Sprintf("%.2f", e.ThermalTemp),
		fmt.Sprintf("%.2f", e.CPUPct),
		fmt.Sprintf("%.2f", e.MemoryPct),
		fmt.Sprintf("%.2f", e.AppHeapPct),
		strconv.Itoa(e.BatteryLevel),
		fmt.Sprintf("%.2f", e.BatteryTempC),
		strconv.FormatInt(e.NetworkRxBps, 10),
		strconv.FormatInt(e.NetworkTxBps, 10),
		fmt.Sprintf("%.2f", e.NetworkUtilizationPct),
		strconv.FormatInt(e.ContainerRxBps, 10),
		strconv.FormatInt(e.ContainerTxBps, 10),
		strconv.Itoa(e.ThermalStatus),
		fmt.Sprintf("%.2f", e.ThermalHeadroom),
		strconv.FormatInt(e.StorageDataFreeBytes, 10),
		strconv.FormatInt(e.StorageDataTotalBytes, 10),
		strconv.FormatInt(e.StorageEmulatedFreeBytes, 10),
		strconv.FormatInt(e.StorageEmulatedTotalBytes, 10),
		strconv.FormatBool(e.PowerSaveMode),
		strconv.FormatBool(e.DeviceIdleMode),
		strconv.FormatBool(e.Interactive),
		strconv.Itoa(e.DisplayWidthPx),
		strconv.Itoa(e.DisplayHeightPx),
		strconv.Itoa(e.DisplayDensityDpi),
		fmt.Sprintf("%.2f", e.DisplayRefreshRateHz),
		strconv.FormatBool(e.LowRamDevice),
		strconv.FormatBool(e.DeviceLocked),
		strconv.FormatBool(e.RootDetected),
		strconv.FormatBool(e.SELinuxEnforcing),
		strconv.FormatBool(e.Emulator),
		e.BatteryPlugged,
		e.BatteryTechnology,
		strconv.Itoa(e.BatteryChargeCounterUah),
		strconv.Itoa(e.BatteryEnergyCounterNwh),
		strconv.FormatInt(e.MemoryCachedBytes, 10),
		strconv.FormatInt(e.MemoryBuffersBytes, 10),
		strconv.FormatInt(e.MemorySlabBytes, 10),
		strconv.FormatInt(e.MemoryDirtyBytes, 10),
		strconv.FormatInt(e.MemoryWritebackBytes, 10),
		strconv.FormatInt(e.GCCount, 10),
		strconv.FormatInt(e.GCTimeMs, 10),
		strconv.FormatInt(e.PSSBytes, 10),
		strconv.FormatInt(e.RSSBytes, 10),
		strconv.Itoa(e.ThreadCount),
		strconv.FormatInt(e.ProcessReadBytes, 10),
		strconv.FormatInt(e.ProcessWriteBytes, 10),
		strconv.FormatBool(e.NetworkMetered),
		strconv.Itoa(e.WifiRssiDbm),
		strconv.Itoa(e.WifiFrequencyMhz),
		strconv.FormatBool(e.AppStorageAvailable),
		strconv.FormatBool(e.UIDNetworkAvailable),
		strconv.FormatInt(e.UIDNetworkRxBytes, 10),
		strconv.FormatInt(e.UIDNetworkTxBytes, 10),
		strconv.FormatBool(e.InstalledAppsAvailable),
		strconv.Itoa(e.InstalledAppCount),
		strconv.FormatBool(e.WifiIdentityAvailable),
		e.WifiSsid,
		e.WifiBssid,
		e.IPAddresses,
		e.DNSServers,
		strconv.FormatBool(e.CpuAvailable),
		strconv.FormatBool(e.LoadAvailable),
		strconv.FormatBool(e.ContainerNetworkAvailable),
		strconv.FormatBool(e.SelinuxAvailable),
		fmt.Sprintf("%.6f", e.Latitude),
		fmt.Sprintf("%.6f", e.Longitude),
		fmt.Sprintf("%.2f", e.LocationAccuracyM),
		e.LocationProvider,
		strconv.FormatInt(e.LocationAt, 10),
		strconv.FormatBool(e.LocationAvailable),
		e.LocationCountry,
		e.LocationArea,
	}
}

// exportCSV exports telemetry history as CSV.
func (h *TelemetryHistoryHandler) exportCSV(c *gin.Context, data QueryHistoryResponse) {
	if !h.config.EnableExport {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "CSV export is disabled"))

		return
	}

	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf(
		"attachment; filename=telemetry_%s_%d_%d.csv",
		data.DeviceID,
		data.StartTime,
		data.EndTime,
	))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	// Write header.
	_ = writer.Write(telemetryCSVHeader())

	// Write data.
	for _, e := range data.Entries {
		_ = writer.Write(telemetryCSVRow(e))
	}
}

// ExportJSON exports telemetry history as JSON file.
// ExportJSON handles GET /v1/telemetry/history/export.
// @Summary      Export telemetry history
// @Description  Exports telemetry history for a device as JSON
// @Tags         telemetry
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        deviceId   query   string  true   "device IMEI"
// @Param        startTime  query   int64   false  "epoch-millis lower bound"
// @Param        endTime    query   int64   false  "epoch-millis upper bound"
// @Param        limit      query   int     false  "result limit (default 1000)"
// @Success      200  {object}  openapi.TelemetryHistoryQueryResult  "telemetry history export"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      403  {object}  openapi.ErrorResponse  "export disabled"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /telemetry/history/export [get]
func (h *TelemetryHistoryHandler) ExportJSON(c *gin.Context) {
	if !h.config.EnableExport {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "JSON export is disabled"))

		return
	}

	var req QueryHistoryRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid query parameters"))

		return
	}

	// The export is a full read of the device's history, so it needs the same
	// tenant and personal-device checks as the JSON query.
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return
	}
	visible, ok := h.visibleDevice(c, req.DeviceID, orgID)
	if !ok {
		return
	}
	locationVisible := h.locationVisible(c, visible)

	// Query telemetry.
	entries, err := h.listTelemetry(
		c.Request.Context(),
		req.DeviceID,
		req.StartTime,
		req.EndTime,
		h.config.MaxResults,
	)
	if err != nil {
		h.log.Error("failed to query telemetry for export", "err", err)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to query telemetry"))

		return
	}

	result := openapi.TelemetryHistoryQueryResult{
		DeviceID:   req.DeviceID,
		ExportedAt: time.Now().UnixMilli(),
		Count:      len(entries),
		Entries:    TelemetryHistoryEntries(entries),
	}
	if !locationVisible {
		for i := range result.Entries {
			redactTelemetryHistoryLocation(&result.Entries[i])
		}
	}

	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", fmt.Sprintf(
		"attachment; filename=telemetry_%s_%d_%d.json",
		req.DeviceID,
		req.StartTime,
		req.EndTime,
	))

	c.JSON(http.StatusOK, result)
}

// GetEstate handles GET /v1/telemetry/estate.
// Return one row per device in the organization with its latest telemetry sample.
// @Summary      Estate telemetry
// @Description  Returns one row per device in the organization with its latest telemetry sample
// @Tags         telemetry
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.EstateTelemetryResult  "estate telemetry"
// @Failure      400  {object}  openapi.ErrorResponse  "organization context required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /telemetry/estate [get]
func (h *TelemetryHistoryHandler) GetEstate(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return
	}

	samples, err := h.telemetryRepo.LatestByOrganization(c.Request.Context(), orgID)
	if err != nil {
		h.log.Error("failed to query estate telemetry", "err", err)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to query estate telemetry"))

		return
	}

	if h.deviceRepo != nil {
		devices, err := h.deviceRepo.ListByOrganization(c.Request.Context(), orgID)
		if err != nil {
			h.log.Error("failed to read device visibility", "err", err)
			_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to query estate telemetry"))

			return
		}
		personal := make(map[string]string)
		owned := make(map[string]bool)
		for _, d := range devices {
			if d.Personal {
				personal[d.ID] = d.UserID
			}
			if user := middleware.GetUserFromContext(c); user != nil && d.UserID == user.ID {
				owned[d.ID] = true
			}
		}
		user := middleware.GetUserFromContext(c)
		viewerAdmin := false
		if membership := middleware.GetMembership(c); membership != nil {
			viewerAdmin = membership.Role.IsAdmin()
		}
		shared := map[string]bool{}
		if user != nil && !viewerAdmin {
			if ids, sharedErr := h.deviceRepo.SharedDeviceIDs(c.Request.Context(), user.ID); sharedErr == nil {
				shared = ids
			}
		}
		guest := middleware.IsGuest(c)
		filtered := samples[:0]
		for _, sample := range samples {
			owner, hidden := personal[sample.DeviceID]
			if hidden && !viewerAdmin && (user == nil || owner != user.ID) && !shared[sample.DeviceID] {
				continue
			}
			// A guest sees only the estate they own.
			if guest && !owned[sample.DeviceID] {
				continue
			}
			filtered = append(filtered, sample)
		}
		samples = filtered
	}

	devices := make([]openapi.EstateTelemetryEntry, len(samples))
	for i, s := range samples {
		devices[i] = openapi.EstateTelemetryEntry{
			DeviceID:                  s.DeviceID,
			Name:                      s.Name,
			Model:                     s.Model,
			DeviceClass:               s.DeviceClass,
			Online:                    s.Online,
			LastSeen:                  s.LastSeen,
			RiskScore:                 s.RiskScore,
			RiskTier:                  s.RiskTier,
			CpuPercent:                s.CPUPct,
			MemoryPercent:             s.MemoryPct,
			AppHeapPercent:            s.AppHeapPct,
			BatteryLevel:              s.BatteryLevel,
			BatteryTempC:              s.BatteryTempC,
			NetworkUtilizationPercent: s.NetworkUtilizationPct,
			StorageDataFreeBytes:      s.StorageDataFreeBytes,
			StorageDataTotalBytes:     s.StorageDataTotalBytes,
			ThermalStatus:             s.ThermalStatus,
			CpuAvailable:              s.CPUPctAvailable,
			LoadAvailable:             s.LoadAvailable,
			ContainerNetworkAvailable: s.ContainerNetworkAvailable,
			SelinuxAvailable:          s.SelinuxAvailable,
			ReceivedAt:                s.ReceivedAt,
			HasTelemetry:              s.HasTelemetry,
		}
	}

	c.JSON(http.StatusOK, openapi.EstateTelemetryResult{Devices: devices})
}

// DeleteDevice handles DELETE /v1/telemetry/device/:deviceId.
// @Summary      Clear device telemetry
// @Description  Removes every stored telemetry sample for a device
// @Tags         telemetry
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        deviceId  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.SuccessResult  "cleared"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /telemetry/device/{deviceId} [delete]
func (h *TelemetryHistoryHandler) DeleteDevice(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))
		return
	}
	deviceID := c.Param("deviceId")
	if deviceID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "deviceId is required"))
		return
	}
	if !h.verifyDeviceInOrganization(c, deviceID, orgID) {
		return
	}
	if _, err := h.telemetryRepo.DeleteByDevice(c.Request.Context(), deviceID); err != nil {
		h.log.Error("failed to delete device telemetry", "err", err, "deviceId", deviceID)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to delete device telemetry"))
		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// GetLatest handles GET /v1/telemetry/latest/:deviceId.
// Gets the latest telemetry entry for a device.
// GetLatest handles GET /v1/telemetry/latest/:deviceId.
// @Summary      Get latest telemetry
// @Description  Returns the latest telemetry entry for a device
// @Tags         telemetry
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        deviceId   path   string  true  "device IMEI"
// @Success      200  {object}  openapi.TelemetryEntry  "latest telemetry"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /telemetry/latest/{deviceId} [get]
func (h *TelemetryHistoryHandler) GetLatest(c *gin.Context) {
	deviceID := c.Param("deviceId")
	if deviceID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "deviceId is required"))

		return
	}

	// Verify the device belongs to the caller's organization and the viewer may see it.
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return
	}
	visible, ok := h.visibleDevice(c, deviceID, orgID)
	if !ok {
		return
	}
	locationVisible := h.locationVisible(c, visible)

	entries, err := h.telemetryRepo.List(c.Request.Context(), deviceID, 1)
	if err != nil {
		h.log.Error("failed to get latest telemetry", "err", err, "deviceId", deviceID)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to get latest telemetry"))

		return
	}

	if len(entries) == 0 {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "no telemetry found for device"))

		return
	}

	e := entries[0]
	entry := openapi.TelemetryEntry{
		ID:                        e.ID,
		DeviceID:                  e.DeviceID,
		ReceivedAt:                e.ReceivedAt.UnixMilli(),
		RiskScore:                 e.RiskScore,
		RiskTier:                  e.RiskTier,
		BufferLevel:               e.BufferLevel,
		ThermalTemp:               int(e.ThermalTemp),
		CpuPercent:                e.CPUPct,
		MemoryPercent:             e.MemoryPct,
		AppHeapPercent:            e.AppHeapPct,
		BatteryLevel:              e.BatteryLevel,
		BatteryTempC:              e.BatteryTempC,
		NetworkRxBps:              int64Ptr(e.NetworkRxBps),
		NetworkTxBps:              int64Ptr(e.NetworkTxBps),
		NetworkUtilizationPercent: e.NetworkUtilizationPct,
		ContainerRxBps:            int64Ptr(e.ContainerRxBps),
		ContainerTxBps:            int64Ptr(e.ContainerTxBps),
		ThermalStatus:             e.ThermalStatus,
		ThermalHeadroom:           e.ThermalHeadroom,
		StorageDataFreeBytes:      int64Ptr(e.StorageDataFreeBytes),
		StorageDataTotalBytes:     int64Ptr(e.StorageDataTotalBytes),
		StorageEmulatedFreeBytes:  int64Ptr(e.StorageEmulatedFreeBytes),
		StorageEmulatedTotalBytes: int64Ptr(e.StorageEmulatedTotalBytes),
		PowerSaveMode:             e.PowerSaveMode,
		DeviceIdleMode:            e.DeviceIdleMode,
		Interactive:               e.Interactive,
		DisplayWidthPx:            e.DisplayWidthPx,
		DisplayHeightPx:           e.DisplayHeightPx,
		DisplayDensityDpi:         e.DisplayDensityDpi,
		DisplayRefreshRateHz:      e.DisplayRefreshRateHz,
		LowRamDevice:              e.LowRamDevice,
		DeviceLocked:              e.DeviceLocked,
		RootDetected:              e.RootDetected,
		SelinuxEnforcing:          e.SELinuxEnforcing,
		Emulator:                  e.Emulator,
		BatteryPlugged:            e.BatteryPlugged,
		BatteryTechnology:         e.BatteryTechnology,
		BatteryChargeCounterUah:   e.BatteryChargeCounterUah,
		BatteryEnergyCounterNwh:   e.BatteryEnergyCounterNwh,
		MemoryCachedBytes:         int64Ptr(e.MemoryCachedBytes),
		MemoryBuffersBytes:        int64Ptr(e.MemoryBuffersBytes),
		MemorySlabBytes:           int64Ptr(e.MemorySlabBytes),
		MemoryDirtyBytes:          int64Ptr(e.MemoryDirtyBytes),
		MemoryWritebackBytes:      int64Ptr(e.MemoryWritebackBytes),
		GcCount:                   int64Ptr(e.GCCount),
		GcTimeMs:                  int64Ptr(e.GCTimeMs),
		PssBytes:                  int64Ptr(e.PSSBytes),
		RssBytes:                  int64Ptr(e.RSSBytes),
		ThreadCount:               e.ThreadCount,
		ProcessReadBytes:          int64Ptr(e.ProcessReadBytes),
		ProcessWriteBytes:         int64Ptr(e.ProcessWriteBytes),
		NetworkMetered:            e.NetworkMetered,
		WifiRssiDbm:               e.WifiRssiDbm,
		WifiFrequencyMhz:          e.WifiFrequencyMhz,
		AppStorageAvailable:       e.AppStorageAvailable,
		UidNetworkAvailable:       e.UIDNetworkAvailable,
		UidNetworkRxBytes:         int64Ptr(e.UIDNetworkRxBytes),
		UidNetworkTxBytes:         int64Ptr(e.UIDNetworkTxBytes),
		InstalledAppsAvailable:    e.InstalledAppsAvailable,
		InstalledAppCount:         e.InstalledAppCount,
		WifiIdentityAvailable:     e.WifiIdentityAvailable,
		WifiSsid:                  e.WifiSsid,
		WifiBssid:                 e.WifiBssid,
		IPAddresses:               e.IPAddresses,
		DNSServers:                e.DNSServers,
		CpuAvailable:              e.CpuAvailable,
		LoadAvailable:             e.LoadAvailable,
		ContainerNetworkAvailable: e.ContainerNetworkAvailable,
		SelinuxAvailable:          e.SelinuxAvailable,
		Latitude:                  e.Latitude,
		Longitude:                 e.Longitude,
		LocationAccuracyM:         e.LocationAccuracyM,
		LocationProvider:          e.LocationProvider,
		LocationAt:                int64Ptr(e.LocationAt),
		LocationAvailable:         e.LocationAvailable,
		LocationCountry:           e.LocationCountry,
		LocationArea:              e.LocationArea,
	}
	if !locationVisible {
		redactTelemetryEntryLocation(&entry)
	}
	c.JSON(http.StatusOK, entry)
}

// GetStats handles GET /v1/telemetry/stats/:deviceId.
// Gets telemetry statistics for a device.
// GetStats handles GET /v1/telemetry/stats/:deviceId.
// @Summary      Get telemetry stats
// @Description  Returns aggregated telemetry statistics for a device
// @Tags         telemetry
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        deviceId   path   string  true  "device IMEI"
// @Success      200  {object}  openapi.TelemetryStatsResult  "telemetry stats"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /telemetry/stats/{deviceId} [get]
func (h *TelemetryHistoryHandler) GetStats(c *gin.Context) {
	deviceID := c.Param("deviceId")
	if deviceID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "deviceId is required"))

		return
	}

	// Verify the device belongs to the caller's organization and the viewer may see it.
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return
	}
	if _, ok := h.visibleDevice(c, deviceID, orgID); !ok {
		return
	}

	// Get last 100 entries for stats calculation.
	entries, err := h.telemetryRepo.List(c.Request.Context(), deviceID, 100)
	if err != nil {
		h.log.Error("failed to get telemetry for stats", "err", err, "deviceId", deviceID)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to get telemetry stats"))

		return
	}

	if len(entries) == 0 {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "no telemetry found for device"))

		return
	}

	c.JSON(http.StatusOK, TelemetryStatsFromEntries(deviceID, entries))

}

func int64Ptr(v int64) *int64 { return &v }

func metricAggregate(values []float64) openapi.MetricAggregateResult {
	if len(values) == 0 {
		return openapi.MetricAggregateResult{}
	}
	minVal, maxVal, sum := values[0], values[0], 0.0
	for _, value := range values {
		if value < minVal {
			minVal = value
		}
		if value > maxVal {
			maxVal = value
		}
		sum += value
	}
	return openapi.MetricAggregateResult{
		Avg: sum / float64(len(values)),
		Min: minVal,
		Max: maxVal,
	}
}

// CleanupOld handles DELETE /v1/telemetry/cleanup.
// Cleans up telemetry older than the specified timestamp.
// CleanupOld handles DELETE /v1/telemetry/cleanup.
// @Summary      Clean up old telemetry
// @Description  Deletes telemetry entries older than the retention window
// @Tags         telemetry
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.TelemetryCleanupResult  "cleanup result"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /telemetry/cleanup [delete]
func (h *TelemetryHistoryHandler) CleanupOld(c *gin.Context) {
	// Require admin or user role.
	user := middleware.GetUserFromContext(c)
	if user == nil || (!user.IsAdmin() && !user.IsUser()) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))

		return
	}

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" || !user.IsAdminIn(orgID) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "admin role required"))

		return
	}

	var req struct {
		OlderThan int64 `json:"olderThan" form:"olderThan"`
	}

	if err := c.ShouldBindQuery(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "olderThan timestamp required"))

		return
	}

	if req.OlderThan <= 0 {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "olderThan must be a positive timestamp"))

		return
	}

	deleted, err := h.telemetryRepo.DeleteOlderThan(c.Request.Context(), req.OlderThan)
	if err != nil {
		h.log.Error("failed to cleanup old telemetry", "err", err)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to cleanup old telemetry"))

		return
	}

	h.log.Info("telemetry cleanup completed",
		"deletedCount", deleted,
		"userId", user.ID,
	)

	c.JSON(http.StatusOK, openapi.TelemetryCleanupResult{
		Deleted:   int(deleted),
		OlderThan: req.OlderThan,
	})
}

// cacheKey builds a stable cache key for telemetry queries.
func cacheKey(orgID string, req QueryHistoryRequest) string {
	return fmt.Sprintf("%s|%s|%d|%d|%s|%d", orgID, req.DeviceID, req.StartTime, req.EndTime, req.Format, req.Limit)
}

// TelemetryStatsFromEntries computes the stats DTO from recent entries. It is
// exported so the device overview aggregate can reuse the exact same numbers.
func TelemetryStatsFromEntries(deviceID string, entries []telemetry.TelemetryEntry) openapi.TelemetryStatsResult {
	// Calculate statistics.
	var totalRisk, totalBuffer, totalTemp int

	minRisk, maxRisk := 999, -1
	minTemp, maxTemp := 999.0, -999.0
	capacity := len(entries)
	cpuVals := make([]float64, 0, capacity)
	memVals := make([]float64, 0, capacity)
	heapVals := make([]float64, 0, capacity)
	batteryVals := make([]float64, 0, capacity)
	netVals := make([]float64, 0, capacity)
	thermalHeadroomVals := make([]float64, 0, capacity)
	storageDataFreeVals := make([]float64, 0, capacity)
	storageDataTotalVals := make([]float64, 0, capacity)
	storageEmulatedFreeVals := make([]float64, 0, capacity)
	storageEmulatedTotalVals := make([]float64, 0, capacity)
	gcTimeVals := make([]float64, 0, capacity)
	pssVals := make([]float64, 0, capacity)
	threadVals := make([]float64, 0, capacity)

	for _, e := range entries {
		totalRisk += e.RiskScore
		totalBuffer += e.BufferLevel
		totalTemp += int(e.ThermalTemp * 100)
		cpuVals = append(cpuVals, e.CPUPct)
		memVals = append(memVals, e.MemoryPct)
		heapVals = append(heapVals, e.AppHeapPct)
		batteryVals = append(batteryVals, float64(e.BatteryLevel))
		netVals = append(netVals, e.NetworkUtilizationPct)
		thermalHeadroomVals = append(thermalHeadroomVals, e.ThermalHeadroom)
		storageDataFreeVals = append(storageDataFreeVals, float64(e.StorageDataFreeBytes))
		storageDataTotalVals = append(storageDataTotalVals, float64(e.StorageDataTotalBytes))
		storageEmulatedFreeVals = append(storageEmulatedFreeVals, float64(e.StorageEmulatedFreeBytes))
		storageEmulatedTotalVals = append(storageEmulatedTotalVals, float64(e.StorageEmulatedTotalBytes))
		gcTimeVals = append(gcTimeVals, float64(e.GCTimeMs))
		pssVals = append(pssVals, float64(e.PSSBytes))
		threadVals = append(threadVals, float64(e.ThreadCount))

		if e.RiskScore < minRisk {
			minRisk = e.RiskScore
		}

		if e.RiskScore > maxRisk {
			maxRisk = e.RiskScore
		}

		if e.ThermalTemp < minTemp {
			minTemp = e.ThermalTemp
		}

		if e.ThermalTemp > maxTemp {
			maxTemp = e.ThermalTemp
		}
	}

	count := len(entries)
	if count == 0 {
		return openapi.TelemetryStatsResult{DeviceID: deviceID}
	}
	return openapi.TelemetryStatsResult{
		DeviceID:    deviceID,
		SampleCount: count,
		LatestEntry: entries[0].ReceivedAt.UnixMilli(),
		OldestEntry: entries[count-1].ReceivedAt.UnixMilli(),
		RiskScore: openapi.MetricAggregateResult{
			Avg: float64(totalRisk) / float64(count),
			Min: float64(minRisk),
			Max: float64(maxRisk),
		},
		BufferLevel: openapi.MetricAggregateResult{
			Avg: float64(totalBuffer) / float64(count),
		},
		ThermalTemp: openapi.MetricAggregateResult{
			Avg: float64(totalTemp) / float64(count) / 100,
			Min: minTemp,
			Max: maxTemp,
		},
		CpuPercent:                metricAggregate(cpuVals),
		MemoryPercent:             metricAggregate(memVals),
		AppHeapPercent:            metricAggregate(heapVals),
		BatteryLevel:              metricAggregate(batteryVals),
		NetworkUtilizationPercent: metricAggregate(netVals),
		ThermalHeadroom:           metricAggregate(thermalHeadroomVals),
		StorageDataFreeBytes:      metricAggregate(storageDataFreeVals),
		StorageDataTotalBytes:     metricAggregate(storageDataTotalVals),
		StorageEmulatedFreeBytes:  metricAggregate(storageEmulatedFreeVals),
		StorageEmulatedTotalBytes: metricAggregate(storageEmulatedTotalVals),
		GcTimeMs:                  metricAggregate(gcTimeVals),
		PssBytes:                  metricAggregate(pssVals),
		ThreadCount:               metricAggregate(threadVals),
	}
}

// listTelemetry serves raw samples for the recent window and the coarsest
// useful rollup tier for older ranges.
func (h *TelemetryHistoryHandler) listTelemetry(ctx context.Context, deviceID string, start, end int64, limit int) ([]telemetry.TelemetryEntry, error) {
	if end <= 0 {
		end = time.Now().UnixMilli()
	}
	if start > 0 && start < time.Now().Add(-2*time.Hour).UnixMilli() {
		if reader, ok := h.telemetryRepo.(telemetry.RollupReader); ok {
			return reader.RollupSeries(ctx, deviceID, start, end, telemetry.ChooseRollupTier(start, end))
		}
	}
	return h.telemetryRepo.ListSince(ctx, deviceID, start, limit)
}
