package command

import (
	"net/http"
	"strconv"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	domaincommand "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	defaultLogLines = 200
	maxLogLines     = 1000
	logFetchWait    = 15 * time.Second
)

// FetchLogs handles GET /v1/device/:imei/logs/fetch.
//
// It dispatches a LOGS_FETCH command and waits briefly for the device's result,
// so the Logs tab can show container output or logcat in one request. A device
// that is offline or slow gets 202 with the dispatch id to poll instead.
//
// @Summary      Fetch device container/logcat output
// @Description  Dispatches LOGS_FETCH and returns the device's recent logs
// @Tags         devices
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei   path  string  true  "device id"
// @Param        source query string  true  "container|logcat"
// @Param        lines  query int     false "line count (default 200)"
// @Success      200  {object}  map[string]any  "output"
// @Success      202  {object}  map[string]any  "dispatched, not yet answered"
// @Failure      400  {object}  map[string]any  "invalid input"
// @Failure      404  {object}  map[string]any  "device not found"
// @Router       /device/{imei}/logs/fetch [get]
//
//nolint:gocyclo // one branch per log source and validation failure.
func (h *ExecuteHandler) FetchLogs(c *gin.Context) {
	imei := c.Param("imei")
	if imei == "" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "device imei required"))

		return
	}

	source := c.Query("source")
	if source != "container" && source != "logcat" {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "source must be container or logcat"))

		return
	}

	lines := defaultLogLines
	if raw := c.Query("lines"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			lines = parsed
		}
	}
	if lines < 1 {
		lines = 1
	}
	if lines > maxLogLines {
		lines = maxLogLines
	}

	req := commandRequest{
		Command: domaincommand.TypeLogsFetch,
		Args:    map[string]interface{}{"source": source, "lines": lines},
		Nonce:   uuid.NewString(),
	}

	if verr := h.validateCommandRequest(imei, req.Command, req.Nonce); verr != nil {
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

	if !h.authorizeCommand(c, req, imei) {
		return
	}

	cmdResp, frame, err := h.sendCommandAndBuildFrame(c, imei, req)
	if err != nil {
		return
	}
	delivery := h.deliverCommand(c, imei, frame, cmdResp)

	deadline := time.Now().Add(logFetchWait)
	for {
		status, statusErr := h.commandService.GetCommandByDispatchID(c.Request.Context(), cmdResp.DispatchID)
		if statusErr == nil &&
			(status.Status == string(domaincommand.StatusCompleted) || status.Status == string(domaincommand.StatusFailed)) {
			c.JSON(http.StatusOK, gin.H{
				"source":     source,
				"status":     status.Status,
				"output":     status.Result,
				"dispatchId": cmdResp.DispatchID,
				"delivery":   delivery,
			})

			return
		}

		if time.Now().After(deadline) {
			c.JSON(http.StatusAccepted, gin.H{
				"source":     source,
				"status":     "pending",
				"dispatchId": cmdResp.DispatchID,
				"delivery":   delivery,
				"message":    "the device has not answered yet; poll the dispatch id",
			})

			return
		}

		select {
		case <-c.Request.Context().Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}
