package command

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/fcm"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// presetCommand maps a console preset name to the command type the device knows.
//
// The names are the ones the dashboard shows ("status", "wake updater", "wake up"),
// normalised so a hyphen or an underscore is the same preset.
var presetCommand = map[string]string{
	"status":       command.TypeDeviceStatus,
	"wake":         command.TypeWakeUp,
	"wake_up":      command.TypeWakeUp,
	"wake-up":      command.TypeWakeUp,
	"wake_updater": command.TypeWakeUpUpdater,
	"wake-updater": command.TypeWakeUpUpdater,
	"wakeupdater":  command.TypeWakeUpUpdater,
}

// presetRequest is the body of POST /v1/device/:imei/preset.
type presetRequest struct {
	Args   map[string]interface{} `json:"args,omitempty"`
	Preset string                 `json:"preset"`
}

// HandlePreset dispatches a preset command to a device over FCM.
//
// This is the push-only path: unlike Handle, it does not prefer the device
// WebSocket. A preset is the operator asking a device that may be asleep to do
// something, so the whole point is to reach it when it has no socket. The frame
// is signed exactly as for the socket path and travels verbatim in the FCM data
// payload, so the device verifies it the same way.
// @Summary      Dispatch a preset command over FCM
// @Description  Sends status / wake / wake-updater to a device as a signed FCM data message
// @Tags         commands
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Param        body  body  presetRequest  true  "preset name"
// @Success      202  {object}  openapi.CommandDispatchResult  "dispatch result"
// @Failure      400  {object}  openapi.ErrorResponse  "unknown preset"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/preset [post]
func (h *ExecuteHandler) HandlePreset(c *gin.Context) {
	imei := c.Param("imei")
	if imei == "" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "device imei required"))
		return
	}

	var req presetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "invalid request body"))
		return
	}

	key := strings.ToLower(strings.TrimSpace(req.Preset))
	cmdType, ok := presetCommand[key]
	if !ok {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed,
			"unknown preset; expected status, wake_up or wake_updater"))
		return
	}

	// Reuse the socket path's request shape so validation, the org check, the
	// signing policy and the risk gate are literally the same code.
	creq := commandRequest{Command: cmdType, Args: req.Args}
	if verr := h.validateCommandRequest(imei, creq.Command, creq.Nonce); verr != nil {
		_ = c.Error(verr)
		return
	}

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "organization context required"))
		return
	}

	if err := h.verifyDeviceInOrganization(c.Request.Context(), imei, orgID); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeResourceNotFound, "device not found"))
		return
	}

	if !h.signingPolicyAllows(c.Request.Context(), imei) {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed,
			"this device requires signed commands but has no registered signing key"))
		return
	}

	if !h.authorizeCommand(c, creq, imei) {
		return
	}

	cmdResp, frame, err := h.sendCommandAndBuildFrame(c, imei, creq)
	if err != nil {
		return
	}

	delivery := h.deliverPresetPush(c, imei, frame, cmdResp)

	user := middleware.GetUserFromContext(c)
	actorType, actorEmail := "user", ""
	if user != nil {
		actorEmail = user.Email
	}

	h.audit.CommandExecuted(c.Request.Context(), audit.CommandExecutedEvent{
		UserID:     userIDFromContext(c),
		DeviceID:   imei,
		Command:    cmdType,
		DispatchID: cmdResp.DispatchID,
		IPAddress:  c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TraceID:    middleware.GetTraceID(c),
		RiskTier:   string(command.LookupRiskProfile(cmdType).Tier),
		Result:     audit.ResultSuccess,
		ActorType:  actorType,
		ActorEmail: actorEmail,
		OldValue:   "",
		NewValue:   delivery,
	})

	c.JSON(http.StatusAccepted, openapi.CommandDispatchResult{
		Status:       delivery,
		DeviceOnline: false,
		DispatchID:   cmdResp.DispatchID,
		CommandID:    cmdResp.CommandID,
		ServerTime:   time.Now().Unix(),
	})
}

// deliverPresetPush sends the signed frame over FCM and marks the command
// delivered when the push is accepted by FCM.
//
// A device with no token is not an error: the command is still recorded and stays
// queued, so the device receives it the next time it connects. The returned string
// says which of those happened.
func (h *ExecuteHandler) deliverPresetPush(c *gin.Context, imei string, frame command.CommandFrame, cmdResp *dto.SendCommandResponse) string {
	if h.fcmNotifier == nil {
		return "queued"
	}

	device, err := h.deviceService.GetDevice(c.Request.Context(), imei)
	if err != nil || device.FCMToken == "" {
		return "queued_no_token"
	}

	frameJSON, err := json.Marshal(frame)
	if err != nil {
		h.log.Warn("failed to marshal command frame for push", "error", err, "deviceId", imei)
		return "queued"
	}

	push := fcm.CommandPush{
		Token:      device.FCMToken,
		FrameJSON:  string(frameJSON),
		Command:    frame.Command,
		DispatchID: cmdResp.DispatchID,
		DeviceID:   imei,
	}

	if err := h.fcmNotifier.SendCommandPush(c.Request.Context(), push); err != nil {
		h.log.Warn("fcm command push failed", "deviceId", imei, "err", err)
		return "queued"
	}

	if err := h.commandService.MarkDelivered(c.Request.Context(), cmdResp.CommandID); err != nil {
		h.log.Warn("failed to mark command delivered", "error", err)
	}

	if h.hub != nil {
		h.hub.PublishCommandStatusForDevice(c.Request.Context(), cmdResp.DispatchID, imei, "delivered")
	}

	return "sent_fcm"
}
