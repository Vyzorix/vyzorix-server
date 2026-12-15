package device

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	devicedomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	domainprivacy "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

func int64Ptr(v int64) *int64 { return &v }

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.DeviceListResult
	_ openapi.DeviceDetailResult
	_ openapi.DeviceCountResult
	_ openapi.DeviceTagsResult
	_ openapi.SetDeviceTagsRequest
	_ openapi.DeviceTagAddedResult
	_ openapi.DeviceTagRemovedResult
	_ openapi.ErrorResponse
)

// UnmaskNotifier tells a member an administrator opened their personal device.
// The access log is the record; this is how the member hears about it.
type UnmaskNotifier interface {
	NotifyPersonalDeviceUnmasked(ctx context.Context, orgID, subjectUserID, actorEmail, deviceID, deviceName, severity string)
}

// ListHandler handles GET /v1/dashboard/devices.
type ListHandler struct {
	deviceService  *device.Service
	hub            *hub.Hub
	privacy        *privacyapp.Service
	authService    *auth.AuthService
	unmaskNotifier UnmaskNotifier
}

// unmaskNoticeInterval matches the step-up proof lifetime, so one proof produces
// one recorded unmask. The throttle is the access log itself, so a second API
// instance sees what the first already recorded.
const unmaskNoticeInterval = 5 * time.Minute

// SetPrivacy wires the access-transparency recorder.
func (h *ListHandler) SetPrivacy(service *privacyapp.Service) {
	h.privacy = service
}

// SetAuthService wires the forced step-up used before an admin unmasks a
// personal device.
func (h *ListHandler) SetAuthService(service *auth.AuthService) {
	h.authService = service
}

// SetUnmaskNotifier wires the access-transparency notification.
func (h *ListHandler) SetUnmaskNotifier(notifier UnmaskNotifier) {
	h.unmaskNotifier = notifier
}

// notifyUnmask tells the owner an administrator opened their personal device.
// Best-effort: the access event is already recorded, and a delivery failure must
// not fail a read the admin is entitled to.
func (h *ListHandler) notifyUnmask(ctx context.Context, orgID, ownerID, actorEmail, deviceID, deviceName string) {
	if h.unmaskNotifier == nil || ownerID == "" {
		return
	}
	h.unmaskNotifier.NotifyPersonalDeviceUnmasked(ctx, orgID, ownerID, actorEmail, deviceID, deviceName,
		h.unmaskSeverity(ctx, orgID))
}

// unmaskSeverity is critical unless the organisation turned the bypass off. A
// policy read failure stays critical: a notice that might be held back is the
// failure the setting exists to avoid.
func (h *ListHandler) unmaskSeverity(ctx context.Context, orgID string) string {
	if h.privacy == nil {
		return string(organization.SeverityCritical)
	}
	policy, err := h.privacy.Policy(ctx, orgID)
	if err != nil || policy.UnmaskCritical {
		return string(organization.SeverityCritical)
	}

	return string(organization.SeverityWarning)
}

// NewListHandler creates a new ListHandler.
func NewListHandler(deviceService *device.Service, hub *hub.Hub) *ListHandler {
	return &ListHandler{
		deviceService: deviceService,
		hub:           hub,
	}
}

// Handle handles GET /v1/dashboard/devices.
// @Summary      List dashboard devices
// @Description  Returns paginated devices for the dashboard with cursor pagination
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        cursor   query int    false  "pagination cursor (offset)"
// @Param        limit    query int    false  "page size (default 50)"
// @Param        search   query string false  "search by IMEI/name"
// @Param        status   query string false  "filter by status"
// @Success      200  {object}  openapi.DeviceListResult  "devices"
// @Failure      400  {object}  openapi.ErrorResponse  "organization context required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /dashboard/devices [get]
func (h *ListHandler) Handle(c *gin.Context) {
	ctx := c.Request.Context()

	// Get organization ID from context.
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context is required"))
		return
	}

	// Parse pagination parameters.
	limit := 50

	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
			if limit > 100 {
				limit = 100
			}
		}
	}

	offset := 0

	if o := c.Query("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Parse online filter.
	var filterOnline *bool

	switch c.Query("online") {
	case "true":
		v := true
		filterOnline = &v
	case "false":
		v := false
		filterOnline = &v
	}

	user := middleware.GetUserFromContext(c)
	viewerID := ""
	if user != nil {
		viewerID = user.ID
	}
	viewerAdmin := false
	if membership := middleware.GetMembership(c); membership != nil {
		viewerAdmin = membership.Role.IsAdmin()
	}

	// Get paginated devices filtered by organization and viewer visibility. A guest
	// sees only the devices they own.
	response, err := h.deviceService.ListByOrganizationForViewer(ctx, orgID, viewerID, viewerAdmin, middleware.IsGuest(c), limit, offset)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "Invalid request"))
		return
	}

	// Build response with online status from hub.

	devices := make([]openapi.DeviceListItem, 0, len(response.Devices))

	for _, d := range response.Devices {
		// Check if device is online via WebSocket hub.
		isOnline := h.deviceOnline(d.ID, d.Online)

		// Apply online filter.
		if filterOnline != nil && isOnline != *filterOnline {
			continue
		}

		// Determine status string based on online state and lifecycle.
		status := "offline"
		if d.DeregisteredAt != nil {
			status = "deregistered"
		} else if isOnline {
			status = "online"
		}

		devices = append(devices, openapi.DeviceListItem{
			ID:           d.ID,
			IMEI:         d.ID, // ID field is the device IMEI.
			DeviceName:   d.DeviceName,
			Model:        d.Model,
			Manufacturer: d.Manufacturer,
			AppVersion:   d.AppVersion,
			Status:       status,
			LastSeen:     int64Ptr(d.LastSeen),
			RegisteredAt: int64Ptr(d.RegisteredAt),
		})

		// Stop if we have enough results.
		if len(devices) >= limit {
			break
		}
	}

	result := openapi.DeviceListResult{
		Devices: devices,
		Total:   int64(response.Pagination.Total),
	}
	if int64(response.Pagination.Total) > int64(offset+len(devices)) {
		result.NextCursor = offset + len(devices)
	}

	c.JSON(http.StatusOK, result)
}

// deviceOnline reports whether a device has a live WebSocket connection.
//
// The hub is authoritative when it is wired: the stored column is only written
// on connect/disconnect and can lag behind reality (a crash, a missed close).
// The column is a fallback only for a handler built without a hub.
func (h *ListHandler) deviceOnline(deviceID string, stored bool) bool {
	if h.hub == nil {
		return stored
	}

	return h.hub.Online(deviceID)
}

// ListByUser handles GET /v1/dashboard/devices?userId=<id>.
// @Summary      List devices by user
// @Description  Returns devices assigned to a specific user
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        userId  query string  false  "user ID"
// @Success      200  {object}  openapi.DeviceListResult  "devices"
// @Failure      400  {object}  openapi.ErrorResponse  "organization context required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /dashboard/devices/user [get]
func (h *ListHandler) ListByUser(c *gin.Context) {
	ctx := c.Request.Context()

	userID := c.Query("userId")
	if userID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "userId is required"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context is required"))
		return
	}
	// A guest's visibility is limited to their own devices, so this route must not
	// become a way to enumerate a colleague's estate.
	if middleware.IsGuest(c) {
		viewer := middleware.GetUserFromContext(c)
		if viewer == nil || viewer.ID != userID {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "devices not found"))
			return
		}
	}

	devices, err := h.deviceService.ListByUserEntity(ctx, userID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list devices by operator"))
		return
	}

	// This route has no device path param, so the group privacy guard cannot see
	// it. Apply the same rules here: another tenant's devices never appear, and a
	// personal device is visible only to its owner and admins.
	visible := make([]*devicedomain.Device, 0, len(devices))
	for _, d := range devices {
		if d.OrganizationID != orgID || !h.maySeeDevice(c, d) {
			continue
		}
		visible = append(visible, d)
	}
	devices = visible

	result := make([]openapi.DeviceListItem, len(devices))

	for i, d := range devices {
		isOnline := h.deviceOnline(d.ID, d.Online)

		// Determine status string based on online state and lifecycle.
		status := "offline"
		if d.DeregisteredAt != nil {
			status = "deregistered"
		} else if isOnline {
			status = "online"
		}

		result[i] = openapi.DeviceListItem{
			ID:           d.ID,
			IMEI:         d.ID,
			DeviceName:   d.DeviceName,
			Model:        d.Model,
			Manufacturer: d.Manufacturer,
			AppVersion:   d.AppVersion,
			Status:       status,
			LastSeen:     int64Ptr(d.LastSeen),
			RegisteredAt: int64Ptr(d.RegisteredAt),
		}
	}

	c.JSON(http.StatusOK, openapi.DeviceListResult{
		Devices: result,
		Total:   int64(len(result)),
	})
}

// GetDevice handles GET /v1/device/:imei.
// @Summary      Get device
// @Description  Returns a single device by IMEI
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.DeviceDetailResult  "device"
// @Failure      400  {object}  openapi.ErrorResponse  "IMEI required"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei} [get]
func requireUnmaskStepUp(c *gin.Context, authService *auth.AuthService) bool {
	if authService == nil {
		// Fail closed: a server that cannot issue the challenge cannot prove the
		// admin passed one, and the contract forbids a silent unmask.
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "step-up is not configured"))
		return false
	}
	return middleware.NewStepUpGuard(authService).Check(c, "privacy-change")
}

func viewerIsAdmin(c *gin.Context) bool {
	membership := middleware.GetMembership(c)
	return membership != nil && membership.Role.IsAdmin()
}

// PrivacyGuard rejects a device-scoped route when the device belongs to another
// organisation, or is personal and belongs to another member. Groups that carry
// an :imei or :deviceId param install it, so every device-scoped surface
// (terminal, files, logs, apps, commands, tags, telemetry) gets one rule instead
// of each handler remembering its own.
func (h *ListHandler) PrivacyGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		deviceID := c.Param("imei")
		if deviceID == "" {
			deviceID = c.Param("deviceId")
		}
		if deviceID == "" {
			// The telemetry history routes name the device in the query string.
			deviceID = c.Query("deviceId")
		}
		if deviceID == "" || h.deviceService == nil {
			c.Next()
			return
		}
		orgID := middleware.GetOrganizationID(c)
		if orgID == "" {
			// The handler owns the missing-org response.
			c.Next()
			return
		}
		d, err := h.deviceService.GetDevice(c.Request.Context(), deviceID)
		if err != nil {
			// Unknown device: let the handler answer with its own 404.
			c.Next()
			return
		}
		if d.OrganizationID != orgID || !h.maySeeDevice(c, d) {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))
			c.Abort()
			return
		}
		// An administrator opening another member's personal device is an unmask,
		// whichever surface they use: a fresh proof is required, and the member is
		// told once per proof rather than once per poll.
		user := middleware.GetUserFromContext(c)
		if d.Personal && user != nil && viewerIsAdmin(c) && d.UserID != "" && d.UserID != user.ID {
			if !requireUnmaskStepUp(c, h.authService) {
				c.Abort()
				return
			}
			recent, recentErr := h.privacy.RecentUnmask(c.Request.Context(), orgID, user.ID, d.ID, time.Now().Add(-unmaskNoticeInterval))
			if h.privacy != nil && recentErr == nil && !recent {
				_ = h.privacy.RecordAccess(c.Request.Context(), domainprivacy.AccessEvent{
					OrgID: d.OrganizationID, SubjectUserID: d.UserID, ActorUserID: user.ID, ActorEmail: user.Email,
					Action: domainprivacy.AccessUnmaskDevice, ResourceType: "device", ResourceID: d.ID,
				})
				h.notifyUnmask(c.Request.Context(), d.OrganizationID, d.UserID, user.Email, d.ID, d.DeviceName)
			}
		}
		// The surface guards run after this one; hand them the resolved row so a
		// second privacy check costs no second lookup.
		c.Set(deviceContextKey, d)
		c.Next()
	}
}

// NotificationUnmaskNotifier delivers the access-transparency notice through the
// notification service. A nil service simply does nothing.
type NotificationUnmaskNotifier struct {
	Service *notification.Service
}

// NotifyPersonalDeviceUnmasked sends the member the unmask notice on the channels
// they enabled.
func (n NotificationUnmaskNotifier) NotifyPersonalDeviceUnmasked(ctx context.Context, orgID, subjectUserID, actorEmail, deviceID, deviceName, severity string) {
	if n.Service == nil || subjectUserID == "" {
		return
	}
	actor := "An administrator"
	if actorEmail != "" {
		actor = fmt.Sprintf("An administrator (%s)", actorEmail)
	}
	name := deviceName
	if name == "" {
		name = deviceID
	}
	body := fmt.Sprintf("%s opened your personal device %s at %s. This access is recorded in your privacy access log.",
		actor, name, time.Now().UTC().Format(time.RFC3339))

	_ = n.Service.SendNotification(ctx, notification.EventData{
		UserID:         subjectUserID,
		OrganizationID: orgID,
		EventType:      notification.EventTypePrivacyUnmask,
		AlertType:      "Personal device accessed",
		DeviceID:       deviceID,
		DeviceName:     name,
		ErrorMessage:   body,
		Severity:       severity,
	})
}

// deviceContextKey holds the device PrivacyGuard resolved for this request.
const deviceContextKey = "privacy_device"

// DeviceSurface names a member-controlled privacy surface that is independent
// of the personal-device flag: a member may keep a shared device visible while
// hiding its terminal or its apps.
type DeviceSurface int

const (
	SurfaceTerminal DeviceSurface = iota
	SurfaceApps
)

// SurfaceGuard refuses a device route whose owner hid that surface from other
// members. Personal devices already fall under PrivacyGuard, which hides the
// whole device; this covers shared devices, where the owner may still hide
// terminal or app data.
func (h *ListHandler) SurfaceGuard(surface DeviceSurface) gin.HandlerFunc {
	return func(c *gin.Context) {
		deviceID := c.Param("imei")
		if deviceID == "" {
			deviceID = c.Param("deviceId")
		}
		if deviceID == "" || h.deviceService == nil {
			c.Next()
			return
		}
		orgID := middleware.GetOrganizationID(c)
		user := middleware.GetUserFromContext(c)
		if orgID == "" || user == nil {
			c.Next()
			return
		}
		d := h.deviceFromContext(c, deviceID)
		if d == nil || d.OrganizationID != orgID {
			// PrivacyGuard owns the tenant answer.
			c.Next()
			return
		}
		if d.UserID == "" || d.UserID == user.ID || viewerIsAdmin(c) {
			c.Next()
			return
		}
		// Fail closed when the policy cannot be read: the route exists to protect
		// the owner's data, so "unknown" must not mean "visible".
		if h.privacy == nil {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))
			c.Abort()
			return
		}
		var visible bool
		var err error
		switch surface {
		case SurfaceApps:
			visible, err = h.privacy.AppsVisible(c.Request.Context(), orgID, user.ID, false, d.UserID)
		default:
			visible, err = h.privacy.TerminalVisible(c.Request.Context(), orgID, user.ID, false, d.UserID)
		}
		if err != nil || !visible {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// deviceFromContext returns the device PrivacyGuard already resolved, or loads
// it when this route is not behind that guard.
func (h *ListHandler) deviceFromContext(c *gin.Context, deviceID string) *devicedomain.Device {
	if value, ok := c.Get(deviceContextKey); ok {
		if d, ok := value.(*devicedomain.Device); ok && d.ID == deviceID {
			return d
		}
	}
	d, err := h.deviceService.GetDevice(c.Request.Context(), deviceID)
	if err != nil {
		return nil
	}

	return d
}

func canSeePersonalDevice(c *gin.Context, personal bool, ownerID string) bool {
	if !personal {
		return true
	}
	if user := middleware.GetUserFromContext(c); user != nil && ownerID != "" && ownerID == user.ID {
		return true
	}
	if membership := middleware.GetMembership(c); membership != nil && membership.Role.IsAdmin() {
		return true
	}

	return false
}

// maySeeDevice applies the personal-device rule with the share list: the owner,
// admins, and the members the owner shared it with may see it.
func (h *ListHandler) maySeeDevice(c *gin.Context, d *devicedomain.Device) bool {
	if d == nil {
		return false
	}
	if canSeePersonalDevice(c, d.Personal, d.UserID) {
		return true
	}
	user := middleware.GetUserFromContext(c)
	if user == nil || h.deviceService == nil {
		return false
	}
	allowed, err := h.deviceService.HasACL(c.Request.Context(), d.ID, user.ID)
	if err != nil {
		// Fail closed: an unreadable share list proves nothing.
		return false
	}

	return allowed
}

// aclDevice returns the device when the caller owns it or is an admin. Sharing
// is the owner's decision; an administrator may also manage it.
func (h *ListHandler) aclDevice(c *gin.Context) (*devicedomain.Device, bool) {
	deviceID := c.Param("imei")
	user := middleware.GetUserFromContext(c)
	if deviceID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "IMEI is required"))
		return nil, false
	}
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthTokenInvalid, "operator context required"))
		return nil, false
	}
	d := h.deviceFromContext(c, deviceID)
	if d == nil || d.OrganizationID != middleware.GetOrganizationID(c) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))
		return nil, false
	}
	if d.UserID != user.ID && !viewerIsAdmin(c) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions,
			"only the owner or an administrator may manage sharing"))
		return nil, false
	}

	return d, true
}

// ListACL handles GET /v1/devices/:imei/acl.
// @Summary      List device sharing
// @Description  Returns the members a device is shared with
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.DeviceACLResult  "shares"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "owner or admin required"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Router       /devices/{imei}/acl [get]
func (h *ListHandler) ListACL(c *gin.Context) {
	d, ok := h.aclDevice(c)
	if !ok {
		return
	}
	entries, err := h.deviceService.ListACL(c.Request.Context(), d.ID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to read device sharing"))
		return
	}
	out := make([]openapi.DeviceACLEntry, len(entries))
	for i, entry := range entries {
		out[i] = openapi.DeviceACLEntry{
			UserID:    entry.UserID,
			CreatedBy: entry.CreatedBy,
			CreatedAt: entry.CreatedAt.UnixMilli(),
		}
	}
	c.JSON(http.StatusOK, openapi.DeviceACLResult{Entries: out})
}

// GrantACL handles POST /v1/devices/:imei/acl.
// @Summary      Share a device
// @Description  Shares a device with another member of the organisation
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Param        body  body  openapi.GrantDeviceACLRequest  true  "member to share with"
// @Success      200  {object}  openapi.SuccessResult  "shared"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid body or member"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "owner or admin required"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Router       /devices/{imei}/acl [post]
func (h *ListHandler) GrantACL(c *gin.Context) {
	d, ok := h.aclDevice(c)
	if !ok {
		return
	}
	user := middleware.GetUserFromContext(c)
	var body openapi.GrantDeviceACLRequest
	if err := c.ShouldBindJSON(&body); err != nil || body.UserID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "user_id is required"))
		return
	}
	if body.UserID == user.ID {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "the owner already sees the device"))
		return
	}
	granted, err := h.deviceService.GrantACL(c.Request.Context(), d.ID, d.OrganizationID, body.UserID, user.ID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to share the device"))
		return
	}
	if !granted {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "member not found in organization"))
		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// RevokeACL handles DELETE /v1/devices/:imei/acl/:userId.
// @Summary      Stop sharing a device
// @Description  Removes a member's share of a device
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei    path  string  true  "device IMEI"
// @Param        userId  path  string  true  "member user ID"
// @Success      200  {object}  openapi.SuccessResult  "share removed"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "owner or admin required"
// @Failure      404  {object}  openapi.ErrorResponse  "device or share not found"
// @Router       /devices/{imei}/acl/{userId} [delete]
func (h *ListHandler) RevokeACL(c *gin.Context) {
	d, ok := h.aclDevice(c)
	if !ok {
		return
	}
	userID := c.Param("userId")
	if userID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "user id is required"))
		return
	}
	removed, err := h.deviceService.RevokeACL(c.Request.Context(), d.ID, userID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to remove the share"))
		return
	}
	if !removed {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "share not found"))
		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

func (h *ListHandler) GetDevice(c *gin.Context) {
	imei := c.Param("imei")
	if imei == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "IMEI is required"))
		return
	}

	d, err := h.deviceService.GetDevice(c.Request.Context(), imei)
	if err != nil {
		if err == devicedomain.ErrNotFound {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found"))
			return
		}
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to retrieve device"))

		return
	}
	if !h.maySeeDevice(c, d) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found"))
		return
	}
	user := middleware.GetUserFromContext(c)
	// The unmask proof and the unmask event live in PrivacyGuard, which runs for
	// every device surface. This records the ordinary admin view.
	if h.privacy != nil && user != nil && viewerIsAdmin(c) && d.UserID != "" && d.UserID != user.ID && !d.Personal {
		_ = h.privacy.RecordAccess(c.Request.Context(), domainprivacy.AccessEvent{
			OrgID: d.OrganizationID, SubjectUserID: d.UserID, ActorUserID: user.ID, ActorEmail: user.Email,
			Action: domainprivacy.AccessViewDevice, ResourceType: "device", ResourceID: d.ID,
		})
	}

	isOnline := h.deviceOnline(d.ID, d.Online)

	// Determine status string based on online state and lifecycle.
	status := "offline"
	if d.DeregisteredAt != nil {
		status = "deregistered"
	} else if isOnline {
		status = "online"
	}

	c.JSON(http.StatusOK, openapi.DeviceDetailResult{
		ID:            d.ID,
		IMEI:          d.ID,
		DeviceName:    d.DeviceName,
		Model:         d.Model,
		Manufacturer:  d.Manufacturer,
		OSVersion:     d.OSVersion,
		APILevel:      d.APIVersion,
		BuildID:       d.BuildID,
		SecurityPatch: d.SecurityPatch,
		SupportedAbis: d.SupportedABIs,
		RamBytes:      int64Ptr(d.RAMBytes),
		StorageBytes:  int64Ptr(d.StorageBytes),
		AppVersion:    d.AppVersion,
		Status:        status,
		LastSeen:      int64Ptr(d.LastSeen),
		RegisteredAt:  int64Ptr(d.RegisteredAt),
		OwnerID:       d.UserID,
		IsOwner:       user != nil && d.UserID != "" && d.UserID == user.ID,
	})
}

// SetPersonal marks a device personal for the calling owner.
func (h *ListHandler) SetPersonal(c *gin.Context) {
	h.setPersonal(c, true)
}

// ClearPersonal removes the personal marker from a device.
func (h *ListHandler) ClearPersonal(c *gin.Context) {
	h.setPersonal(c, false)
}

func (h *ListHandler) setPersonal(c *gin.Context, personal bool) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthTokenInvalid, "operator context required"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context is required"))
		return
	}
	deviceID := c.Param("imei")
	if deviceID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "IMEI is required"))
		return
	}

	if err := h.deviceService.SetPersonal(c.Request.Context(), orgID, user.ID, deviceID, personal); err != nil {
		if errors.Is(err, devicedomain.ErrNotFound) {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found"))
			return
		}
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to update device privacy"))
		return
	}

	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// Count handles GET /v1/device/count.
// @Summary      Count devices
// @Description  Returns the device count for the current organization
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.DeviceCountResult  "device count"
// @Failure      400  {object}  openapi.ErrorResponse  "organization context required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/count [get]
func (h *ListHandler) Count(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context is required"))
		return
	}

	user := middleware.GetUserFromContext(c)
	viewerID := ""
	if user != nil {
		viewerID = user.ID
	}
	viewerAdmin := false
	if membership := middleware.GetMembership(c); membership != nil {
		viewerAdmin = membership.Role.IsAdmin()
	}
	count, err := h.deviceService.CountByOrganizationForViewer(c.Request.Context(), orgID, viewerID, viewerAdmin, middleware.IsGuest(c))
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to count devices"))
		return
	}

	c.JSON(http.StatusOK, openapi.DeviceCountResult{
		Count:      count,
		ServerTime: int64Ptr(c.GetInt64("serverTime")),
	})
}

// GetTags handles GET /v1/devices/:imei/tags.
// @Summary      Get device tags
// @Description  Returns the tags for a device
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.DeviceTagsResult  "tags"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Router       /devices/{imei}/tags [get]
func (h *ListHandler) GetTags(c *gin.Context) {
	imei := c.Param("imei")
	d, err := h.deviceService.GetDevice(c.Request.Context(), imei)
	if err != nil {
		c.JSON(http.StatusNotFound, openapi.ErrorResponse{
			Error: "device not found",
		})
		return
	}
	c.JSON(http.StatusOK, openapi.DeviceTagsResult{Tags: d.Tags})
}

// SetTags handles PUT /v1/devices/:imei/tags.
// @Summary      Set device tags
// @Description  Replaces all tags for a device
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "device IMEI"
// @Param        body  body  openapi.SetDeviceTagsRequest  true  "tags"
// @Success      200  {object}  openapi.DeviceTagsResult  "tags"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid body"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices/{imei}/tags [put]
func (h *ListHandler) SetTags(c *gin.Context) {
	imei := c.Param("imei")
	var body struct {
		Tags []string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, openapi.ErrorResponse{
			Error: "invalid body",
		})
		return
	}
	if err := h.deviceService.SetDeviceTags(c.Request.Context(), imei, body.Tags); err != nil {
		c.JSON(http.StatusInternalServerError, openapi.ErrorResponse{
			Error: "failed to set tags",
		})
		return
	}
	c.JSON(http.StatusOK, openapi.DeviceTagsResult{Tags: body.Tags})
}

// AddTag handles POST /v1/devices/:imei/tags/:tag.
// @Summary      Add device tag
// @Description  Adds a single tag to a device
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "device IMEI"
// @Param        tag   path  string  true  "tag to add"
// @Success      200  {object}  openapi.DeviceTagAddedResult  "added"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices/{imei}/tags/{tag} [post]
func (h *ListHandler) AddTag(c *gin.Context) {
	imei := c.Param("imei")
	tag := c.Param("tag")
	if err := h.deviceService.AddDeviceTag(c.Request.Context(), imei, tag); err != nil {
		c.JSON(http.StatusInternalServerError, openapi.ErrorResponse{
			Error: "failed to add tag",
		})
		return
	}
	c.JSON(http.StatusOK, openapi.DeviceTagAddedResult{Added: tag})
}

// RemoveTag handles DELETE /v1/devices/:imei/tags/:tag.
// @Summary      Remove device tag
// @Description  Removes a single tag from a device
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "device IMEI"
// @Param        tag   path  string  true  "tag to remove"
// @Success      200  {object}  openapi.DeviceTagRemovedResult  "removed"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices/{imei}/tags/{tag} [delete]
func (h *ListHandler) RemoveTag(c *gin.Context) {
	imei := c.Param("imei")
	tag := c.Param("tag")
	if err := h.deviceService.RemoveDeviceTag(c.Request.Context(), imei, tag); err != nil {
		c.JSON(http.StatusInternalServerError, openapi.ErrorResponse{
			Error: "failed to remove tag",
		})
		return
	}
	c.JSON(http.StatusOK, openapi.DeviceTagRemovedResult{Removed: tag})
}
