package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/devicestore"
)

// DevicesHandler serves the account's known-browser list and its trust state.
type DevicesHandler struct {
	authService *auth.AuthService
	auditLogger *audit.Logger
	presenter   *response.Presenter
}

// NewDevicesHandler creates a DevicesHandler.
func NewDevicesHandler(authService *auth.AuthService, auditLogger *audit.Logger, presenter *response.Presenter) *DevicesHandler {
	return &DevicesHandler{authService: authService, auditLogger: auditLogger, presenter: presenter}
}

type knownDeviceResult struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Browser      string `json:"browser"`
	OS           string `json:"os"`
	LastIP       string `json:"last_ip"`
	FirstSeenAt  int64  `json:"first_seen_at"`
	LastSeenAt   int64  `json:"last_seen_at"`
	Trusted      bool   `json:"trusted"`
	Blocked      bool   `json:"blocked"`
	TrustedUntil *int64 `json:"trusted_until,omitempty"`
	Current      bool   `json:"current"`
}

type knownDevicesResult struct {
	Devices []knownDeviceResult `json:"devices"`
}

func (h *DevicesHandler) userID(c *gin.Context) (string, bool) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return "", false
	}
	return user.ID, true
}

// List handles GET /v1/auth/devices.
func (h *DevicesHandler) List(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	devices, err := h.authService.ListKnownDevices(c.Request.Context(), user.ID)
	if err != nil {
		h.presenter.InternalError(c, "could not read known browsers")
		return
	}

	// The current browser is the session's recorded fingerprint. A legacy session
	// without one is not guessed at from request headers.
	currentFingerprint := ""
	if sess := middleware.GetSession(c); sess != nil {
		currentFingerprint = sess.DeviceFingerprint
	}
	out := make([]knownDeviceResult, 0, len(devices))
	for _, d := range devices {
		result := knownDeviceResult{
			ID:          d.Fingerprint,
			Label:       d.Label,
			Browser:     d.Browser,
			OS:          d.OS,
			LastIP:      d.LastIP,
			FirstSeenAt: d.FirstSeenAt.UnixMilli(),
			LastSeenAt:  d.LastSeenAt.UnixMilli(),
			Trusted:     d.Trusted,
			Blocked:     d.Blocked,
			Current:     d.Fingerprint == currentFingerprint,
		}
		if d.TrustedUntil != nil {
			v := d.TrustedUntil.UnixMilli()
			result.TrustedUntil = &v
		}
		out = append(out, result)
	}

	h.presenter.OK(c, knownDevicesResult{Devices: out})
}

// Forget handles DELETE /v1/auth/devices/:id.
func (h *DevicesHandler) Forget(c *gin.Context) {
	userID, ok := h.userID(c)
	if !ok {
		return
	}

	fingerprint := c.Param("id")
	device, err := h.authService.GetKnownDevice(c.Request.Context(), userID, fingerprint)
	if err != nil {
		h.writeDeviceError(c, err)
		return
	}
	if err := h.authService.ForgetKnownDevice(c.Request.Context(), userID, fingerprint); err != nil {
		h.writeDeviceError(c, err)
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionDeviceForgotten, "device", shortFingerprint(fingerprint),
			"Forgot browser "+device.Label, map[string]string{"browser": device.Browser, "os": device.OS})
	}

	c.Status(http.StatusNoContent)
}

// Trust handles POST /v1/auth/devices/:id/trust. The window is the user's
// personal trusted_browser_days preference; the client cannot lengthen it.
func (h *DevicesHandler) Trust(c *gin.Context) {
	userID, ok := h.userID(c)
	if !ok {
		return
	}

	fingerprint := c.Param("id")
	device, err := h.authService.GetKnownDevice(c.Request.Context(), userID, fingerprint)
	if err != nil {
		h.writeDeviceError(c, err)
		return
	}

	until := h.authService.TrustWindowUntil(c.Request.Context(), userID)
	if err := h.authService.TrustKnownDevice(c.Request.Context(), userID, fingerprint, &until); err != nil {
		h.writeDeviceError(c, err)
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionDeviceTrusted, "device", shortFingerprint(fingerprint),
			"Trusted browser "+device.Label, map[string]string{"browser": device.Browser, "os": device.OS})
	}

	c.Status(http.StatusNoContent)
}

// Untrust handles DELETE /v1/auth/devices/:id/trust.
func (h *DevicesHandler) Untrust(c *gin.Context) {
	userID, ok := h.userID(c)
	if !ok {
		return
	}

	fingerprint := c.Param("id")
	device, err := h.authService.GetKnownDevice(c.Request.Context(), userID, fingerprint)
	if err != nil {
		h.writeDeviceError(c, err)
		return
	}
	if err := h.authService.UntrustKnownDevice(c.Request.Context(), userID, fingerprint); err != nil {
		h.writeDeviceError(c, err)
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionDeviceUntrusted, "device", shortFingerprint(fingerprint),
			"Withdrew trust from browser "+device.Label, map[string]string{"browser": device.Browser, "os": device.OS})
	}

	c.Status(http.StatusNoContent)
}

// Block handles POST /v1/auth/devices/:id/block. It refuses sign-in from the
// browser key and revokes its sessions. Best-effort: a client fingerprint can be
// reset, so a block is a deterrent, not a credential.
func (h *DevicesHandler) Block(c *gin.Context) {
	userID, ok := h.userID(c)
	if !ok {
		return
	}

	fingerprint := c.Param("id")
	device, err := h.authService.GetKnownDevice(c.Request.Context(), userID, fingerprint)
	if err != nil {
		h.writeDeviceError(c, err)
		return
	}
	if err := h.authService.BlockKnownDevice(c.Request.Context(), userID, fingerprint); err != nil {
		h.writeDeviceError(c, err)
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionDeviceBlocked, "device", shortFingerprint(fingerprint),
			"Blocked browser "+device.Label, map[string]string{"browser": device.Browser, "os": device.OS})
	}

	c.Status(http.StatusNoContent)
}

// Unblock handles DELETE /v1/auth/devices/:id/block.
func (h *DevicesHandler) Unblock(c *gin.Context) {
	userID, ok := h.userID(c)
	if !ok {
		return
	}

	fingerprint := c.Param("id")
	device, err := h.authService.GetKnownDevice(c.Request.Context(), userID, fingerprint)
	if err != nil {
		h.writeDeviceError(c, err)
		return
	}
	if err := h.authService.UnblockKnownDevice(c.Request.Context(), userID, fingerprint); err != nil {
		h.writeDeviceError(c, err)
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionDeviceUnblocked, "device", shortFingerprint(fingerprint),
			"Unblocked browser "+device.Label, map[string]string{"browser": device.Browser, "os": device.OS})
	}

	c.Status(http.StatusNoContent)
}

// Report handles POST /v1/auth/devices/:id/report. It is the "this wasn't me"
// path: the browser is forgotten and every session and refresh token is revoked.
func (h *DevicesHandler) Report(c *gin.Context) {
	userID, ok := h.userID(c)
	if !ok {
		return
	}

	fingerprint := c.Param("id")
	// The device only labels the audit entry; the account is secured even if the
	// row was already gone.
	device, _ := h.authService.GetKnownDevice(c.Request.Context(), userID, fingerprint)
	if err := h.authService.ReportKnownDeviceCompromised(c.Request.Context(), userID, fingerprint); err != nil {
		h.presenter.InternalError(c, "could not secure the account")
		return
	}

	if h.auditLogger != nil {
		meta := map[string]string{"reason": "device_compromised"}
		label := "a browser"
		if device != nil {
			label = device.Label
			meta["browser"] = device.Browser
			meta["os"] = device.OS
		}
		h.auditLogger.Record(c.Request.Context(), audit.ActionSessionRevoked, "device", shortFingerprint(fingerprint),
			"Revoked every session after "+label+" was reported as unrecognised", meta)
	}

	h.presenter.OK(c, gin.H{"password_reset_required": true})
}

func (h *DevicesHandler) writeDeviceError(c *gin.Context, err error) {
	if errors.Is(err, devicestore.ErrNotFound) {
		h.presenter.NotFound(c, "known browser not found")
		return
	}
	h.presenter.InternalError(c, "could not update known browser")
}

// deviceKeyFromRequest returns the key used to identify a known device. When the
// client supplies a stable fingerprint, it is hashed and used as the key so an IP
// or header change does not create a new row; otherwise the server-derived login
// fingerprint is used. The raw client value is returned so it can be recorded as
// a browser signal.
func deviceKeyFromRequest(c *gin.Context, email string) (key, clientFingerprint string) {
	serverFingerprint := deviceFingerprintFromRequest(c, email)
	clientFingerprint = strings.TrimSpace(c.GetHeader("X-Device-Fingerprint"))
	if clientFingerprint == "" {
		return serverFingerprint, ""
	}
	return auth.HashFingerprint("client:" + clientFingerprint), clientFingerprint
}

// deviceKeyFromRequestOrEmpty is the convenience form for call sites that do not
// need the raw client signal.
func deviceKeyFromRequestOrEmpty(c *gin.Context, email string) string {
	key, _ := deviceKeyFromRequest(c, email)
	return key
}

// deviceFingerprintFromRequest derives the same fingerprint the login path uses,
// so the list can mark the current browser. It is a signal, never a credential.
func deviceFingerprintFromRequest(c *gin.Context, email string) string {
	combined := c.ClientIP() + "|" + email + "|" + c.GetHeader("User-Agent") + "|" +
		c.GetHeader("Accept-Language") + "|" + c.GetHeader("Accept-Encoding")
	return auth.HashFingerprint(combined)
}

func boolPreference(prefs map[string]any, key string, def bool) bool {
	v, ok := prefs[key]
	if !ok {
		return def
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	case float64:
		return t != 0
	case int:
		return t != 0
	}
	return def
}

// shortFingerprint keeps the audit trail useful without logging the full
// fingerprint, which the security guidance forbids.
func shortFingerprint(fingerprint string) string {
	sum := sha256.Sum256([]byte(fingerprint))
	return hex.EncodeToString(sum[:])[:12]
}
