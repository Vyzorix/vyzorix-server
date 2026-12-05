package device

import (
	"encoding/csv"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/metrics"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.GetTelemetryResponse
	_ openapi.ErrorResponse
)

// MetricsHandler handles device metrics endpoints.
type MetricsHandler struct {
	metricsSvc *metrics.Service
	devRepo    device.Repository
	logger     *slog.Logger
}

// NewMetricsHandler creates a new metrics handler.
func NewMetricsHandler(metricsSvc *metrics.Service, devRepo device.Repository, logger *slog.Logger) *MetricsHandler {
	return &MetricsHandler{
		metricsSvc: metricsSvc,
		devRepo:    devRepo,
		logger:     logger,
	}
}

// GetMetrics handles GET /v1/device/:imei/metrics.
// @Summary      Get device metrics
// @Description  Returns aggregated metrics for chart visualization
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei    path  string  true  "device IMEI"
// @Param        window  query string false  "time window (e.g. 1h, 24h)"
// @Success      200  {object}  openapi.GetTelemetryResponse  "device metrics"
// @Failure      400  {object}  openapi.ErrorResponse  "IMEI required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /dashboard/device/{imei}/metrics [get]
func (h *MetricsHandler) GetMetrics(c *gin.Context) {
	ctx := c.Request.Context()

	// Extract user for auth check.
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthTokenInvalid, "Operator context required"))
		return
	}

	// Get organization ID from context.
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))
		return
	}

	deviceID := c.Param("imei")
	if deviceID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "Device ID is required"))
		return
	}

	// Verify device belongs to this organization.
	dev, err := h.devRepo.FindByIDAndOrganization(ctx, deviceID, orgID)
	if err != nil {
		h.logger.Warn("Device not found in organization", "deviceID", deviceID, "organizationID", orgID, "error", err)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "Device not found"))
		return
	}

	req := &metrics.GetMetricsRequest{
		DeviceID:       dev.ID,
		OrganizationID: orgID,
		Range:          c.DefaultQuery("range", "6h"),
		Resolution:     c.Query("resolution"),
	}

	// Max allowed range: 90 days in milliseconds.
	const maxTimeWindowMs = 90 * 24 * 60 * 60 * 1000 // 7,776,000,000 ms.

	if st := c.Query("startTime"); st != "" {
		val, intErr := strconv.ParseInt(st, 10, 64)
		if intErr != nil || val < 0 {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid or negative startTime"))
			return
		}
		req.StartTime = val
	}
	if et := c.Query("endTime"); et != "" {
		val, intErr := strconv.ParseInt(et, 10, 64)
		if intErr != nil || val < 0 {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid or negative endTime"))
			return
		}
		req.EndTime = val
	}
	// Enforce max query window after both values are parsed.
	if req.StartTime > 0 && req.EndTime > 0 {
		if req.EndTime <= req.StartTime {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "endTime must be greater than startTime"))
			return
		}
		if req.EndTime-req.StartTime > maxTimeWindowMs {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "time range exceeds maximum allowed window of 90 days"))
			return
		}
	}

	response, err := h.metricsSvc.GetDeviceMetrics(ctx, req)
	if err != nil {
		h.logger.Error("Failed to get device metrics", "deviceID", deviceID, "error", err)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "Failed to retrieve metrics"))
		return
	}

	response.Device.IMEI = deviceID

	c.JSON(http.StatusOK, response)
}

// ExportMetrics handles GET /v1/device/:imei/metrics/export.
// @Summary      Export device metrics
// @Description  Exports metrics data in JSON or CSV format
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei    path  string  true  "device IMEI"
// @Param        format  query string false  "json or csv (default json)"
// @Success      200  {object}  openapi.GetTelemetryResponse  "exported metrics"
// @Failure      400  {object}  openapi.ErrorResponse  "IMEI required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /dashboard/device/{imei}/metrics/export [get]
func (h *MetricsHandler) ExportMetrics(c *gin.Context) {
	ctx := c.Request.Context()

	// Extract user for auth check.
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthTokenInvalid, "Operator context required"))
		return
	}

	// Get organization ID from context.
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))
		return
	}

	deviceID := c.Param("imei")
	if deviceID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "Device ID is required"))
		return
	}

	// Verify device belongs to this organization.
	_, err := h.devRepo.FindByIDAndOrganization(ctx, deviceID, orgID)
	if err != nil {
		h.logger.Warn("Device not found in organization", "deviceID", deviceID, "organizationID", orgID, "error", err)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "Device not found"))
		return
	}

	format := c.DefaultQuery("format", "json")

	// Calculate time range from range parameter (default: 24h).
	now := time.Now()
	var startTime, endTime time.Time

	if st := c.Query("startTime"); st != "" {
		startTime = time.UnixMilli(parseInt64(st))
		endTime = now
	} else if et := c.Query("endTime"); et != "" {
		endTime = time.UnixMilli(parseInt64(et))
		startTime = endTime.Add(-24 * time.Hour) // Default to 24h range.
	} else {
		// Default to last 24 hours as per spec.
		endTime = now
		startTime = endTime.Add(-24 * time.Hour)
	}

	req := &metrics.GetTelemetryRequest{
		DeviceID:  deviceID,
		StartTime: startTime.UnixMilli(),
		EndTime:   endTime.UnixMilli(),
		Limit:     10000,
	}

	response, err := h.metricsSvc.GetTelemetry(ctx, req)
	if err != nil {
		h.logger.Error("Failed to export metrics", "deviceID", deviceID, "error", err)
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "Failed to export metrics"))
		return
	}

	filename := fmt.Sprintf("metrics_%s_%s.%s", deviceID, time.Now().Format("20060102_150405"), format)

	switch format {
	case "csv":
		c.Header("Content-Type", "text/csv")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		h.writeCSV(c, response)
	default:
		// For JSON, still provide as file download.
		c.Header("Content-Type", "application/json")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		c.JSON(http.StatusOK, response)
	}
}

// writeCSV writes telemetry data as CSV.
func (h *MetricsHandler) writeCSV(c *gin.Context, data *metrics.GetTelemetryResponse) {
	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	_ = writer.Write([]string{
		"timestamp", "riskScore", "thermalTemp", "bufferLevel", "uptime",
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
	})

	for _, frame := range data.Frames {
		_ = writer.Write([]string{
			strconv.FormatInt(frame.Timestamp, 10),
			strconv.FormatFloat(frame.RiskScore, 'f', 2, 64),
			strconv.FormatFloat(frame.ThermalTemp, 'f', 2, 64),
			strconv.FormatFloat(frame.BufferLevel, 'f', 2, 64),
			strconv.FormatInt(frame.Uptime, 10),
			strconv.Itoa(frame.ThermalStatus),
			fmt.Sprintf("%.2f", frame.ThermalHeadroom),
			strconv.FormatInt(frame.StorageDataFreeBytes, 10),
			strconv.FormatInt(frame.StorageDataTotalBytes, 10),
			strconv.FormatInt(frame.StorageEmulatedFreeBytes, 10),
			strconv.FormatInt(frame.StorageEmulatedTotalBytes, 10),
			strconv.FormatBool(frame.PowerSaveMode),
			strconv.FormatBool(frame.DeviceIdleMode),
			strconv.FormatBool(frame.Interactive),
			strconv.Itoa(frame.DisplayWidthPx),
			strconv.Itoa(frame.DisplayHeightPx),
			strconv.Itoa(frame.DisplayDensityDpi),
			fmt.Sprintf("%.2f", frame.DisplayRefreshRateHz),
			strconv.FormatBool(frame.LowRamDevice),
			strconv.FormatBool(frame.DeviceLocked),
			strconv.FormatBool(frame.RootDetected),
			strconv.FormatBool(frame.SELinuxEnforcing),
			strconv.FormatBool(frame.Emulator),
			frame.BatteryPlugged,
			frame.BatteryTechnology,
			strconv.Itoa(frame.BatteryChargeCounterUah),
			strconv.Itoa(frame.BatteryEnergyCounterNwh),
			strconv.FormatInt(frame.MemoryCachedBytes, 10),
			strconv.FormatInt(frame.MemoryBuffersBytes, 10),
			strconv.FormatInt(frame.MemorySlabBytes, 10),
			strconv.FormatInt(frame.MemoryDirtyBytes, 10),
			strconv.FormatInt(frame.MemoryWritebackBytes, 10),
			strconv.FormatInt(frame.GCCount, 10),
			strconv.FormatInt(frame.GCTimeMs, 10),
			strconv.FormatInt(frame.PSSBytes, 10),
			strconv.FormatInt(frame.RSSBytes, 10),
			strconv.Itoa(frame.ThreadCount),
			strconv.FormatInt(frame.ProcessReadBytes, 10),
			strconv.FormatInt(frame.ProcessWriteBytes, 10),
			strconv.FormatBool(frame.NetworkMetered),
			strconv.Itoa(frame.WifiRssiDbm),
			strconv.Itoa(frame.WifiFrequencyMhz),
			strconv.FormatBool(frame.AppStorageAvailable),
			strconv.FormatBool(frame.UIDNetworkAvailable),
			strconv.FormatInt(frame.UIDNetworkRxBytes, 10),
			strconv.FormatInt(frame.UIDNetworkTxBytes, 10),
			strconv.FormatBool(frame.InstalledAppsAvailable),
			strconv.Itoa(frame.InstalledAppCount),
			strconv.FormatBool(frame.WifiIdentityAvailable),
			frame.WifiSsid,
			frame.WifiBssid,
			frame.IPAddresses,
			frame.DNSServers,
			strconv.FormatBool(frame.CpuAvailable),
			strconv.FormatBool(frame.LoadAvailable),
			strconv.FormatBool(frame.ContainerNetworkAvailable),
			strconv.FormatBool(frame.SelinuxAvailable),
		})
	}
}
