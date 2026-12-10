package websocket

import (
	"context"
	"net/http"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references so swag emits the DTOs these routes answer with.
var (
	_ openapi.TerminalLocalRevocationList
	_ openapi.TerminalLocalAuditBatch
	_ openapi.TerminalLocalAuditAccepted
)

// maxLocalAuditBatch bounds one flush. The device caps its own buffer, so this is
// a defence against a malformed or hostile batch, not the normal size.
const maxLocalAuditBatch = 512

// LocalDeviceHandler serves the two device-signed calls local mode needs.
//
// Both exist because the browser talks to the device's loopback port directly:
// the server is not in the data path, so it must be told (a) which leases it has
// revoked, and (b) what happened while the device had no network.
type LocalDeviceHandler struct {
	revocations *hub.LocalGrantRevocations
	audit       LocalAudit
	log         PTYLog
}

// LocalAudit is the audit surface a buffered flush needs: a session event or a
// filesystem event. *audit.Logger and audit.NoOpLogger both satisfy it.
type LocalAudit interface {
	PTYSession(ctx context.Context, e audit.PTYSessionEvent)
	FileAccess(ctx context.Context, e audit.FileAccessEvent)
}

// PTYLog is the tiny logging surface the handler needs; *slog.Logger satisfies it.
type PTYLog interface {
	Warn(msg string, args ...any)
}

// NewLocalDeviceHandler creates the handler. A nil store or audit logger makes
// the matching route answer 503 rather than silently accepting and dropping.
func NewLocalDeviceHandler(
	revocations *hub.LocalGrantRevocations,
	auditLogger LocalAudit,
	log PTYLog,
) *LocalDeviceHandler {
	return &LocalDeviceHandler{revocations: revocations, audit: auditLogger, log: log}
}

// ListRevocations handles GET /v1/device/:imei/terminal/local-revocations.
//
// A device calls this on every reconnect. A revocation pushed while it was
// offline would otherwise never reach it, and the lease would keep working until
// its own expiry — the one hole in a lease model that revocation is meant to close.
// @Summary      List revoked local terminal grants
// @Description  Leases the device must stop honouring, for a device that reconnects
// @Tags         terminal
// @Produce      json
// @Param        imei  path  string  true  "Device IMEI"
// @Success      200  {object}  openapi.TerminalLocalRevocationList  "revocations"
// @Failure      503  {object}  openapi.ErrorResponse  "local mode not configured"
// @Router       /device/{imei}/terminal/local-revocations [get]
func (h *LocalDeviceHandler) ListRevocations(c *gin.Context) {
	if h.revocations == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "local mode revocation is not available"))

		return
	}

	entries := h.revocations.ForDevice(c.Param("imei"))
	revocations := make([]openapi.TerminalLocalRevocation, 0, len(entries))
	for _, entry := range entries {
		revocations = append(revocations, openapi.TerminalLocalRevocation{
			GrantID:   entry.GrantID,
			DeviceID:  entry.DeviceID,
			UserID:    entry.UserID,
			RevokedAt: entry.RevokedAt,
		})
	}

	c.JSON(http.StatusOK, openapi.TerminalLocalRevocationList{Revocations: revocations})
}

// ReportLocalAudit handles POST /v1/device/:imei/terminal/local-audit.
//
// The device buffers what happened on its loopback data plane and flushes it here
// on reconnect, so an offline session or file mutation still lands in the audit
// trail (R-L-11). The device is authenticated by the same HMAC signature as every
// other device call, which is what makes a buffered event trustworthy: only the
// device could have written it.
// @Summary      Flush buffered local-mode audit events
// @Description  Accepts the device's buffered local session and file events
// @Tags         terminal
// @Accept       json
// @Produce      json
// @Param        imei  path  string                      true  "Device IMEI"
// @Param        body  body  openapi.TerminalLocalAuditBatch  true  "buffered events"
// @Success      200  {object}  openapi.TerminalLocalAuditAccepted  "accepted"
// @Failure      503  {object}  openapi.ErrorResponse  "audit store not configured"
// @Router       /device/{imei}/terminal/local-audit [post]
func (h *LocalDeviceHandler) ReportLocalAudit(c *gin.Context) {
	if h.audit == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "audit is not configured"))

		return
	}

	deviceID := c.Param("imei")

	var body openapi.TerminalLocalAuditBatch
	if err := c.ShouldBindJSON(&body); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid audit batch"))

		return
	}
	if len(body.Events) > maxLocalAuditBatch {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "too many events in one flush"))

		return
	}

	accepted := 0
	for _, event := range body.Events {
		if h.recordLocalEvent(c.Request.Context(), deviceID, event) {
			accepted++
		}
	}

	c.JSON(http.StatusOK, openapi.TerminalLocalAuditAccepted{Accepted: accepted})
}

// recordLocalEvent writes one buffered event and reports whether it was
// understood. An unknown kind is skipped rather than failing the whole flush: a
// newer device must not lose its other events because this server predates one.
func (h *LocalDeviceHandler) recordLocalEvent(ctx context.Context, deviceID string, event openapi.TerminalLocalAuditEvent) bool {
	// The lease is bound to one user; an event that names nobody cannot be
	// attributed and is dropped. The audit trail is worthless without an actor.
	userID := strings.TrimSpace(event.UserID)
	if userID == "" {
		return false
	}

	var result audit.Result
	switch strings.ToLower(strings.TrimSpace(event.Result)) {
	case "", "success":
		result = audit.ResultSuccess
	case "denied", "blocked":
		result = audit.ResultBlocked
	default:
		result = audit.ResultFailure
	}

	mode := strings.TrimSpace(event.Mode)
	if mode == "" {
		mode = "local"
	}

	switch strings.ToLower(strings.TrimSpace(event.Kind)) {
	case "session":
		opened := !strings.EqualFold(event.Op, "close")
		h.audit.PTYSession(ctx, audit.PTYSessionEvent{
			SessionID: event.SessionID,
			DeviceID:  deviceID,
			UserID:    userID,
			Reason:    event.Reason,
			Result:    result,
			Opened:    opened,
			Recording: event.Recording,
			Mode:      mode,
			GrantID:   event.GrantID,
		})

		return true
	case "file":
		op := strings.ToLower(strings.TrimSpace(event.Op))
		if op == "" || event.Path == "" {
			return false
		}
		// A secret read is a read of a restricted path, not a separate action: the
		// audit trail's `file_read` plus `restricted` is how the relayed path records
		// it, so a buffered one must look the same.
		secret := op == "read-secret"
		if secret {
			op = "read"
		}
		h.audit.FileAccess(ctx, audit.FileAccessEvent{
			UserID:   userID,
			DeviceID: deviceID,
			Path:     event.Path,
			Op:       op,
			Reason:   event.Reason,
			Result:   result,
			Secret:   secret,
			Mode:     mode,
		})

		return true
	default:
		if h.log != nil {
			at := int64(0)
			if event.At != nil {
				at = *event.At
			}
			h.log.Warn("dropped a buffered local event of unknown kind",
				"deviceId", deviceID, "kind", event.Kind, "at", at)
		}

		return false
	}
}
