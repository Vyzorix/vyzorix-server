// Package websocket provides WebSocket handler implementations.
package websocket

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.TerminalRecording
	_ openapi.TerminalRecordingList
	_ openapi.ErrorResponse
)

// RecordingHandler serves terminal session recordings (asciinema casts).
//
// Without this, "recording" produced files nobody could retrieve. Access is
// deliberately narrow: the user must be a member of the device's
// organization, and the session ID must be a well-formed UUID, so a crafted ID
// cannot reach outside the recording directory.
type RecordingHandler struct {
	devices      PTYDeviceResolver
	log          *slog.Logger
	recordingDir string
}

// NewRecordingHandler creates the recording handler. A nil resolver or an empty
// directory disables the endpoint.
func NewRecordingHandler(devices PTYDeviceResolver, recordingDir string, log *slog.Logger) *RecordingHandler {
	if log == nil {
		log = slog.Default()
	}

	return &RecordingHandler{devices: devices, recordingDir: recordingDir, log: log}
}

// Enabled reports whether recording retrieval is available.
func (h *RecordingHandler) Enabled() bool {
	return h != nil && h.devices != nil && h.recordingDir != ""
}

// Handle serves GET /v1/dashboard/device/:imei/recordings/:sessionId.
//
// The device is in the path so the org check is the same one the terminal uses:
// a user may only read recordings for devices in their own organization.
// @Summary      Download a terminal recording
// @Description  Streams one session's asciinema v2 cast
// @Tags         terminal
// @Produce      application/x-asciicast
// @Param        imei       path  string  true  "Device IMEI"
// @Param        sessionId  path  string  true  "Session ID"
// @Success      200  {file}  file  "asciinema cast"
// @Failure      404  {object}  openapi.ErrorResponse  "recording not found"
// @Router       /dashboard/device/{imei}/recordings/{sessionId} [get]
func (h *RecordingHandler) Handle(c *gin.Context) {
	deviceID := c.Param("imei")
	sessionID := c.Param("sessionId")

	if deviceID == "" || sessionID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "device imei and session id are required"))

		return
	}

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return
	}

	// The device must belong to the caller's organization.
	if h.devices.DeviceOrganization(c.Request.Context(), deviceID) != orgID {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		return
	}

	// The session ID is the filename. Constrain it to a UUID so a value such as
	// "../../etc/passwd" cannot escape the directory, and resolve the final path
	// anyway as a second line of defence.
	if !hub.IsValidPTYSessionID(sessionID) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationInvalidFormat, "invalid session id"))

		return
	}

	path := filepath.Join(h.recordingDir, sessionID+".cast")

	// Defence in depth: confirm the resolved path is still inside the recording
	// directory before serving it.
	cleanDir := filepath.Clean(h.recordingDir)
	if !strings.HasPrefix(filepath.Clean(path), cleanDir+string(os.PathSeparator)) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationInvalidFormat, "invalid session id"))

		return
	}

	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "recording not found"))

		return
	}

	// Casts are plain text; serve them as a download with a stable filename so a
	// browser saves rather than renders them.
	c.Header("Content-Disposition", `attachment; filename="`+sessionID+`.cast"`)
	c.Header("Content-Type", "application/x-asciicast")
	c.File(path)
}

// ListForDevice serves GET /v1/dashboard/device/:imei/recordings.
//
// A recording is as sensitive as the terminal it captured, so the device must
// belong to the caller's organization and the sidecar must agree.
// @Summary      List terminal recordings
// @Description  Lists completed and in-progress recordings for one device
// @Tags         terminal
// @Produce      json
// @Param        imei  path  string  true  "Device IMEI"
// @Success      200  {object}  openapi.TerminalRecordingList  "recordings"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found in organization"
// @Router       /dashboard/device/{imei}/recordings [get]
func (h *RecordingHandler) ListForDevice(c *gin.Context) {
	deviceID := c.Param("imei")
	orgID := middleware.GetOrganizationID(c)
	if deviceID == "" || orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "device imei and organization context are required"))

		return
	}

	if h.devices.DeviceOrganization(c.Request.Context(), deviceID) != orgID {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		return
	}

	recordings := make([]openapi.TerminalRecording, 0)
	entries, err := os.ReadDir(h.recordingDir)
	if err != nil {
		c.JSON(http.StatusOK, openapi.TerminalRecordingList{Recordings: recordings})

		return
	}

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".cast") {
			continue
		}

		meta, readErr := hub.ReadRecordingMeta(filepath.Join(h.recordingDir, name+".json"))
		if readErr != nil || meta.OrgID != orgID || meta.DeviceID != deviceID {
			continue
		}

		var size int64
		if info, statErr := entry.Info(); statErr == nil {
			size = info.Size()
		}

		state := "complete"
		if meta.EndedAt == 0 {
			state = "recording"
		}

		recordings = append(recordings, openapi.TerminalRecording{
			SessionID:  meta.SessionID,
			DeviceID:   meta.DeviceID,
			Operator:   recordingOperator(meta),
			StartedAt:  meta.StartedAt,
			EndedAt:    meta.EndedAt,
			DurationMs: meta.DurationMs,
			SizeBytes:  size,
			State:      state,
		})
	}

	sort.Slice(recordings, func(i, j int) bool { return recordings[i].StartedAt > recordings[j].StartedAt })
	c.JSON(http.StatusOK, openapi.TerminalRecordingList{Recordings: recordings})
}

func recordingOperator(meta hub.RecordingMeta) string {
	if meta.UserName != "" {
		return meta.UserName
	}
	if meta.UserEmail != "" {
		return meta.UserEmail
	}

	return meta.UserID
}
