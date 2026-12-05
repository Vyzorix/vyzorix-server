package command

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

const maxBulkDevices = 100

// BulkHandle handles POST /v1/devices/commands.
// It dispatches one command to up to 100 devices independently and returns a
// result per device; one failure never aborts the rest of the batch.
// @Summary      Send a command to many devices
// @Description  Dispatches one command to up to 100 devices independently and returns per-device results
// @Tags         commands
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.BulkDeviceCommandRequest  true  "bulk command request"
// @Success      200  {object}  openapi.BulkDeviceCommandResult  "per-device results"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices/commands [post]
func (h *ExecuteHandler) BulkHandle(c *gin.Context) {
	var req openapi.BulkDeviceCommandRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "invalid request body"))
		return
	}
	if len(req.DeviceIDs) == 0 {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "device_ids is required"))
		return
	}
	if len(req.DeviceIDs) > maxBulkDevices {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, "at most 100 devices per request"))
		return
	}
	if err := dto.ValidateCommand(req.Command); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeValidationFailed, err.Error()))
		return
	}

	body, err := json.Marshal(commandRequest{
		Command:           req.Command,
		Args:              req.Args,
		ConfirmationToken: req.ConfirmationToken,
	})
	if err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeInternalServerError, "failed to encode command"))
		return
	}

	results := make([]openapi.BulkDeviceCommandItem, 0, len(req.DeviceIDs))
	for _, imei := range req.DeviceIDs {
		results = append(results, h.dispatchOne(c, imei, body))
	}

	c.JSON(http.StatusOK, openapi.BulkDeviceCommandResult{Results: results})
}

// dispatchOne runs the single-device path in an isolated context so every device
// gets the same validation, signing, risk gate, delivery and audit, and one
// failure is recorded as that device's result instead of aborting the batch.
func (h *ExecuteHandler) dispatchOne(parent *gin.Context, imei string, body []byte) openapi.BulkDeviceCommandItem {
	rec := httptest.NewRecorder()
	sub, _ := gin.CreateTestContext(rec)
	sub.Request = parent.Request.Clone(parent.Request.Context())
	sub.Request.Body = io.NopCloser(bytes.NewReader(body))
	sub.Request.ContentLength = int64(len(body))
	sub.Params = gin.Params{{Key: "imei", Value: imei}}
	for key, value := range parent.Keys {
		sub.Set(key, value)
	}

	h.Handle(sub)

	item := openapi.BulkDeviceCommandItem{IMEI: imei}
	if len(sub.Errors) > 0 {
		item.Error = sub.Errors.Last().Error()
		return item
	}

	var dispatch openapi.CommandDispatchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &dispatch); err != nil {
		item.Error = "command was not dispatched"
		return item
	}
	item.DispatchID = dispatch.DispatchID
	item.Status = dispatch.Status

	return item
}
