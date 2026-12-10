// Package fs serves the container filesystem browser over REST.
package fs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

const maxWriteBytes = 256 * 1024

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.FsEntry
	_ openapi.FsList
	_ openapi.FsStat
	_ openapi.FsRead
	_ openapi.FsWriteResult
	_ openapi.FsCopyResult
	_ openapi.FsMkdirResult
	_ openapi.FsRemoveResult
	_ openapi.FsRenameResult
	_ openapi.FsPathRequest
	_ openapi.FsRenameRequest
	_ openapi.FsCopyRequest
	_ openapi.ErrorResponse
)

// Requester sends one filesystem op to a device and returns its result.
type Requester interface {
	Request(ctx context.Context, deviceID, op, path string, args map[string]any) (json.RawMessage, error)
}

// DeviceResolver resolves a device ID to the organization that owns it.
type DeviceResolver interface {
	DeviceOrganization(ctx context.Context, deviceID string) string
}

// Auditor records one filesystem operation.
type Auditor interface {
	FileAccess(ctx context.Context, e audit.FileAccessEvent)
}

// StepUpGuard is the action-scoped step-up gate shared with the command path.
type StepUpGuard interface {
	RequireStepUpAny(
		ctx context.Context,
		user *user.User,
		sess *session.Session,
		actions ...string,
	) (bool, *appauth.StepUpChallengeIssued, error)
}

// Handler serves the filesystem browser. Every op is relayed to the device, which
// runs it inside the container, so the browser sees the same tree the shell does.
type Handler struct {
	broker  Requester
	devices DeviceResolver
	stepUp  StepUpGuard
	audit   Auditor
	log     *slog.Logger
}

// NewHandler creates the filesystem handler.
func NewHandler(broker Requester, devices DeviceResolver, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}

	return &Handler{broker: broker, devices: devices, log: log}
}

// SetStepUpService attaches the step-up guard. When nil, destructive file
// actions are not gated (a wiring without the auth service, e.g. a test).
func (h *Handler) SetStepUpService(guard StepUpGuard) {
	h.stepUp = guard
}

// SetAuditService attaches the audit logger.
func (h *Handler) SetAuditService(auditor Auditor) {
	h.audit = auditor
}

// List handles GET /v1/dashboard/device/:imei/fs?path=/.
// @Summary      List a container folder
// @Description  Lists one directory of the device's container filesystem
// @Tags         files
// @Produce      json
// @Param        imei  path   string  true   "Device IMEI"
// @Param        path  query  string  false  "Container path"
// @Success      200  {object}  openapi.FsList  "folder listing"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found in organization"
// @Router       /dashboard/device/{imei}/fs [get]
func (h *Handler) List(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}

	path := c.Query("path")
	if path == "" {
		path = "/"
	}

	result, err := h.broker.Request(c.Request.Context(), deviceID, "list", path, nil)
	h.auditFile(c, deviceID, "list", path, false, err)
	respondJSON[openapi.FsList](h, c, result, err)
}

// Stat handles GET /v1/dashboard/device/:imei/fs/stat?path=….
// @Summary      Stat a container path
// @Description  Returns one path's type, size, mode and mtime
// @Tags         files
// @Produce      json
// @Param        imei  path   string  true  "Device IMEI"
// @Param        path  query  string  true  "Container path"
// @Success      200  {object}  openapi.FsStat  "path metadata"
// @Router       /dashboard/device/{imei}/fs/stat [get]
func (h *Handler) Stat(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}

	result, err := h.broker.Request(c.Request.Context(), deviceID, "stat", c.Query("path"), nil)
	h.auditFile(c, deviceID, "stat", c.Query("path"), false, err)
	respondJSON[openapi.FsStat](h, c, result, err)
}

// Read handles GET /v1/dashboard/device/:imei/fs/read?path=…&offset=…&length=….
// @Summary      Read a container file
// @Description  Reads a ranged chunk of a non-secret file
// @Tags         files
// @Produce      json
// @Param        imei    path   string  true   "Device IMEI"
// @Param        path    query  string  true   "Container path"
// @Param        offset  query  int     false  "Byte offset"
// @Param        length  query  int     false  "Maximum bytes"
// @Success      200  {object}  openapi.FsRead  "file chunk"
// @Router       /dashboard/device/{imei}/fs/read [get]
func (h *Handler) Read(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}

	path := c.Query("path")
	result, err := h.broker.Request(c.Request.Context(), deviceID, "read", path, readArgs(c, false))
	h.auditFile(c, deviceID, "read", path, isSecretPath(path), err)
	respondJSON[openapi.FsRead](h, c, result, err)
}

// ReadSecret handles GET /v1/dashboard/device/:imei/fs/read-secret.
// @Summary      Read a secret container file
// @Description  Reads a secret file after the caller confirmed. Gated on shell write.
// @Tags         files
// @Produce      json
// @Param        imei    path   string  true   "Device IMEI"
// @Param        path    query  string  true   "Container path"
// @Param        offset  query  int     false  "Byte offset"
// @Param        length  query  int     false  "Maximum bytes"
// @Success      200  {object}  openapi.FsRead  "file chunk"
// @Router       /dashboard/device/{imei}/fs/read-secret [get]
func (h *Handler) ReadSecret(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}

	path := c.Query("path")
	result, err := h.broker.Request(c.Request.Context(), deviceID, "read", path, readArgs(c, true))
	h.auditFile(c, deviceID, "read", path, true, err)
	respondJSON[openapi.FsRead](h, c, result, err)
}

// Write handles PUT /v1/dashboard/device/:imei/fs/write?path=…&offset=…&truncate=…&append=….
// @Summary      Write a container file
// @Description  Writes raw bytes at an offset. A truncating write at offset zero is atomic.
// @Tags         files
// @Accept       octet-stream
// @Produce      json
// @Param        imei           path   string  true   "Device IMEI"
// @Param        path           query  string  true   "Container path"
// @Param        offset         query  int     false  "Byte offset"
// @Param        truncate       query  bool    false  "Replace the file"
// @Param        append         query  bool    false  "Append instead of seek"
// @Param        confirm        query  bool    false  "Confirm a secret write"
// @Param        expectedMtime  query  int     false  "Precondition: last mtime"
// @Param        expectedSize   query  int     false  "Precondition: last size"
// @Param        data           body   string  true   "Raw bytes"
// @Success      200  {object}  openapi.FsWriteResult  "write result"
// @Router       /dashboard/device/{imei}/fs/write [put]
func (h *Handler) Write(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}

	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxWriteBytes+1))
	if err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "could not read the request body")

		return
	}
	if len(body) > maxWriteBytes {
		responses.RespondStructured(c, http.StatusRequestEntityTooLarge, "write exceeds 256 KiB")

		return
	}

	path := c.Query("path")
	confirm := c.Query("confirm") == "true"
	args := map[string]any{
		"data":          base64.StdEncoding.EncodeToString(body),
		"offset":        int64Query(c, "offset", 0),
		"truncate":      c.Query("truncate") == "true",
		"append":        c.Query("append") == "true",
		"confirm":       confirm,
		"expectedMtime": int64Query(c, "expectedMtime", -1),
		"expectedSize":  int64Query(c, "expectedSize", -1),
	}

	result, err := h.broker.Request(c.Request.Context(), deviceID, "write", path, args)
	h.auditFile(c, deviceID, "write", path, confirm || isSecretPath(path), err)
	respondJSON[openapi.FsWriteResult](h, c, result, err)
}

// Mkdir handles POST /v1/dashboard/device/:imei/fs/mkdir.
// @Summary      Create a container folder
// @Description  Creates a directory inside the container
// @Tags         files
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "Device IMEI"
// @Param        body  body  openapi.FsPathRequest  true  "folder request"
// @Success      200  {object}  openapi.FsMkdirResult  "folder created"
// @Router       /dashboard/device/{imei}/fs/mkdir [post]
func (h *Handler) Mkdir(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}

	var body openapi.FsPathRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")

		return
	}

	recursive := body.Recursive

	result, err := h.broker.Request(
		c.Request.Context(),
		deviceID,
		"mkdir",
		body.Path,
		map[string]any{"recursive": recursive},
	)
	h.auditFile(c, deviceID, "mkdir", body.Path, false, err)
	respondJSON[openapi.FsMkdirResult](h, c, result, err)
}

// Remove handles DELETE /v1/dashboard/device/:imei/fs?path=…&recursive=….
// @Summary      Delete a container path
// @Description  Removes a file or a directory tree after confirmation
// @Tags         files
// @Produce      json
// @Param        imei       path   string  true   "Device IMEI"
// @Param        path       query  string  true   "Container path"
// @Param        recursive  query  bool    false  "Remove a directory tree"
// @Success      200  {object}  openapi.FsRemoveResult  "path removed"
// @Router       /dashboard/device/{imei}/fs [delete]
func (h *Handler) Remove(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}
	if !h.authorizeStepUp(c) {
		return
	}

	path := c.Query("path")
	result, err := h.broker.Request(
		c.Request.Context(),
		deviceID,
		"remove",
		path,
		map[string]any{"recursive": c.Query("recursive") == "true"},
	)
	h.auditFile(c, deviceID, "remove", path, isSecretPath(path), err)
	respondJSON[openapi.FsRemoveResult](h, c, result, err)
}

// Rename handles POST /v1/dashboard/device/:imei/fs/rename.
// @Summary      Rename a container path
// @Description  Moves a path after confirmation, optionally refusing a stale source
// @Tags         files
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "Device IMEI"
// @Param        body  body  openapi.FsRenameRequest  true  "rename request"
// @Success      200  {object}  openapi.FsRenameResult  "path renamed"
// @Router       /dashboard/device/{imei}/fs/rename [post]
func (h *Handler) Rename(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}
	if !h.authorizeStepUp(c) {
		return
	}

	var body openapi.FsRenameRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")

		return
	}

	args := map[string]any{
		"from":          body.From,
		"to":            body.To,
		"expectedMtime": optionalInt64(body.ExpectedMtime),
		"expectedSize":  optionalInt64(body.ExpectedSize),
	}
	result, err := h.broker.Request(c.Request.Context(), deviceID, "rename", "", args)
	h.auditFile(c, deviceID, "rename", body.From, isSecretPath(body.From), err)
	respondJSON[openapi.FsRenameResult](h, c, result, err)
}

// Copy handles POST /v1/dashboard/device/:imei/fs/copy.
// @Summary      Copy a container file
// @Description  Copies one regular file after confirmation
// @Tags         files
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "Device IMEI"
// @Param        body  body  openapi.FsCopyRequest  true  "copy request"
// @Success      200  {object}  openapi.FsCopyResult  "file copied"
// @Router       /dashboard/device/{imei}/fs/copy [post]
func (h *Handler) Copy(c *gin.Context) {
	deviceID, ok := h.scope(c)
	if !ok {
		return
	}
	if !h.authorizeStepUp(c) {
		return
	}

	var body openapi.FsCopyRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")

		return
	}

	overwrite := body.Overwrite
	confirm := body.Confirm
	args := map[string]any{
		"from":      body.From,
		"to":        body.To,
		"overwrite": overwrite,
		"confirm":   confirm,
	}
	result, err := h.broker.Request(c.Request.Context(), deviceID, "copy", "", args)
	h.auditFile(c, deviceID, "copy", body.From, confirm || isSecretPath(body.From), err)
	respondJSON[openapi.FsCopyResult](h, c, result, err)
}

// authorizeStepUp enforces the confirm_destructive policy on a destructive file
// action. It writes the 428 challenge and returns false when a fresh proof is
// required, matching the command path's response so the client's step-up
// interceptor can open the modal and retry.
func (h *Handler) authorizeStepUp(c *gin.Context) bool {
	if h.stepUp == nil {
		return true
	}

	allowed, issued, err := h.stepUp.RequireStepUpAny(
		c.Request.Context(),
		middleware.GetUserFromContext(c),
		middleware.GetSession(c),
		appauth.StepUpDestructive,
	)
	if err != nil || !allowed {
		if err == nil && issued != nil {
			responses.RespondStructuredAbortDetails(c, http.StatusPreconditionRequired,
				domainerrors.CodeStepUpRequired, "step-up verification required",
				gin.H{
					"action":       issued.Action,
					"methods":      issued.Methods,
					"challenge_id": issued.ChallengeID,
					"expires_at":   issued.ExpiresAt.UnixMilli(),
				})
		} else {
			responses.RespondStructuredAbortDetails(c, http.StatusForbidden,
				domainerrors.CodeAuthzInsufficientPermissions,
				"could not verify the confirmation policy", nil)
		}

		return false
	}

	return true
}

func (h *Handler) scope(c *gin.Context) (string, bool) {
	deviceID := c.Param("imei")
	if deviceID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "device imei required")

		return "", false
	}

	if middleware.GetUserFromContext(c) == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")

		return "", false
	}

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization context required")

		return "", false
	}

	if h.devices != nil && h.devices.DeviceOrganization(c.Request.Context(), deviceID) != orgID {
		responses.RespondStructured(c, http.StatusNotFound, "device not found in organization")

		return "", false
	}

	return deviceID, true
}

func (h *Handler) auditFile(c *gin.Context, deviceID, op, path string, secret bool, err error) {
	if h.audit == nil {
		return
	}

	result := audit.ResultSuccess
	reason := ""
	if err != nil {
		result = audit.ResultFailure
		reason = err.Error()
	}

	var userID string
	if u := middleware.GetUserFromContext(c); u != nil {
		userID = u.ID
	}

	h.audit.FileAccess(c.Request.Context(), audit.FileAccessEvent{
		UserID:    userID,
		DeviceID:  deviceID,
		Path:      path,
		Op:        op,
		IPAddress: c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		Reason:    reason,
		Result:    result,
		Secret:    secret,
	})
}

func (h *Handler) fail(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}

	status := http.StatusBadRequest
	switch {
	case errors.Is(err, hub.ErrFsDeviceOffline):
		status = http.StatusServiceUnavailable
	case errors.Is(err, hub.ErrFsTimeout):
		status = http.StatusGatewayTimeout
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		status = http.StatusRequestTimeout
	}

	h.log.Debug("filesystem request failed", "deviceId", c.Param("imei"), "err", err)
	responses.RespondStructured(c, status, err.Error())

	return true
}

func respondJSON[T any](h *Handler, c *gin.Context, result json.RawMessage, err error) {
	if h.fail(c, err) {
		return
	}

	var out T
	if len(result) > 0 {
		if decodeErr := json.Unmarshal(result, &out); decodeErr != nil {
			h.log.Error("filesystem result could not be decoded", "deviceId", c.Param("imei"), "err", decodeErr)
			responses.RespondStructured(c, http.StatusBadGateway, "device returned an unexpected filesystem result")

			return
		}
	}

	c.JSON(http.StatusOK, out)
}

func readArgs(c *gin.Context, confirm bool) map[string]any {
	return map[string]any{
		"offset":  int64Query(c, "offset", 0),
		"length":  intQuery(c, "length", 0),
		"confirm": confirm,
	}
}

func int64Query(c *gin.Context, key string, fallback int64) int64 {
	value, err := strconv.ParseInt(c.Query(key), 10, 64)
	if err != nil {
		return fallback
	}

	return value
}

func intQuery(c *gin.Context, key string, fallback int) int {
	value, err := strconv.Atoi(c.Query(key))
	if err != nil {
		return fallback
	}

	return value
}

func optionalInt64(value *int64) int64 {
	if value == nil {
		return -1
	}

	return *value
}

func isSecretPath(path string) bool {
	base := path
	if index := strings.LastIndex(path, "/"); index >= 0 {
		base = path[index+1:]
	}

	return base == ".env" || strings.HasPrefix(base, ".env.")
}
