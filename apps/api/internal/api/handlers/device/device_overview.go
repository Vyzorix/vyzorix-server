package device

import (
	"context"
	"log/slog"
	"net/http"

	apihandlers "github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/command"
	deviceapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/device"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/event"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// ActiveAlertCounter counts firing alert instances for one device.
type ActiveAlertCounter interface {
	CountActiveForDevice(ctx context.Context, orgID, deviceID string) (int, error)
}

// OverviewHandler serves the one-call device overview aggregate.
type OverviewHandler struct {
	deviceService  *deviceapp.Service
	telemetryRepo  telemetry.Repository
	commandService *command.Service
	eventRepo      event.Repository
	alertCounter   ActiveAlertCounter
	logger         *slog.Logger
}

// NewOverviewHandler creates a new OverviewHandler.
func NewOverviewHandler(
	deviceService *deviceapp.Service,
	telemetryRepo telemetry.Repository,
	commandService *command.Service,
	eventRepo event.Repository,
	alertCounter ActiveAlertCounter,
	logger *slog.Logger,
) *OverviewHandler {
	return &OverviewHandler{
		deviceService:  deviceService,
		telemetryRepo:  telemetryRepo,
		commandService: commandService,
		eventRepo:      eventRepo,
		alertCounter:   alertCounter,
		logger:         logger,
	}
}

// GetOverview handles GET /v1/devices/:imei/overview.
// Sections the caller cannot read are omitted rather than denied, so the page
// paints from one call while each tab keeps its own query for freshness.
// @Summary      Device overview aggregate
// @Description  Returns the device, status, connection, tags and the readable telemetry/command/event sections in one call
// @Tags         devices
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.DeviceOverviewResult  "device overview"
// @Failure      400  {object}  openapi.ErrorResponse  "organization or imei missing"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices/{imei}/overview [get]
func (h *OverviewHandler) GetOverview(c *gin.Context) {
	imei := c.Param("imei")
	if imei == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid overview request"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid overview request"))
		return
	}

	detail, err := h.deviceService.GetDeviceDetailByOrganization(c.Request.Context(), imei, orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found"))
		return
	}

	user := middleware.GetUserFromContext(c)
	evaluator := permissionEvaluator(c)

	canTelemetry := evaluatorGrants(evaluator, permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry))
	canCommands := evaluatorGrants(evaluator, permission.ActionDevicesCommandsRead, permission.WildcardScope(permission.ScopeDevices))
	canLogs := evaluatorGrants(evaluator, permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices))

	online := detail.Status == "online"
	status := &openapi.DeviceStatus{
		DeviceID:   imei,
		AppVersion: detail.AppVersion,
		LastSeen:   detail.LastSeen,
		Online:     online,
	}
	connection := &openapi.ConnectionStatusResult{
		DeviceID: imei,
		Status:   detail.Status,
		Online:   online,
	}

	response := openapi.DeviceOverviewResult{
		Device:     deviceDetailOpenAPI(detail, user),
		Status:     status,
		Connection: connection,
		Tags:       detail.Tags,
	}

	if canTelemetry {
		entries, listErr := h.telemetryRepo.List(c.Request.Context(), imei, 100)
		if listErr != nil {
			if h.logger != nil {
				h.logger.Warn("overview: telemetry read failed", "deviceId", imei, "err", listErr)
			}
		} else if len(entries) > 0 {
			latest := apihandlers.TelemetryHistoryEntries(entries[:1])[0]
			stats := apihandlers.TelemetryStatsFromEntries(imei, entries)
			response.Telemetry = &latest
			response.Metrics = &stats
		}
	}

	if canCommands && h.commandService != nil {
		if pending, pendingErr := h.commandService.GetPendingCommands(c.Request.Context(), imei); pendingErr == nil {
			response.PendingCommands = len(pending)
		}
	}

	if canLogs && h.eventRepo != nil {
		if result, eventErr := h.eventRepo.GetByDevice(c.Request.Context(), imei, &event.EventFilter{Limit: 5}); eventErr == nil {
			response.RecentEvents = openapiDeviceEvents(result.Events)
		}
	}

	if evaluatorGrants(evaluator, permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)) && h.alertCounter != nil {
		if count, countErr := h.alertCounter.CountActiveForDevice(c.Request.Context(), orgID, imei); countErr == nil {
			response.ActiveAlerts = count
		}
	}

	c.JSON(http.StatusOK, response)
}

func permissionEvaluator(c *gin.Context) *permission.Evaluator {
	value, ok := c.Get(middleware.ContextKeyPermissionEvaluator)
	if !ok {
		return nil
	}
	evaluator, _ := value.(*permission.Evaluator)

	return evaluator
}

func evaluatorGrants(evaluator *permission.Evaluator, action permission.Action, scope string) bool {
	return evaluator != nil && evaluator.Grants(action, scope)
}
