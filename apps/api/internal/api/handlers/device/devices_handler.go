package device

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	devicedomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	domainprivacy "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.DeviceListResult
	_ openapi.DeviceDetailResult
	_ openapi.ErrorResponse
)

// DevicesHandler handles GET /v1/devices and GET /v1/devices/:imei.
type DevicesHandler struct {
	service *device.Service
	privacy *privacyapp.Service
}

// SetPrivacy wires the access-transparency recorder.
func (h *DevicesHandler) SetPrivacy(service *privacyapp.Service) {
	h.privacy = service
}

// NewDevicesHandler creates a new DevicesHandler.
func NewDevicesHandler(service *device.Service) *DevicesHandler {
	return &DevicesHandler{service: service}
}

// getOrganizationID extracts the organization ID from the Gin context.
func (h *DevicesHandler) getOrganizationID(c *gin.Context) string {
	return middleware.GetOrganizationID(c)
}

// GetDevices handles GET /v1/devices.
// @Summary      List devices
// @Description  Returns paginated devices for the organization
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        page    query int    false  "page number (default 1)"
// @Param        limit   query int    false  "page size (default 20)"
// @Param        search  query string false  "search by IMEI/name/model"
// @Param        status  query string false  "filter by status (online|offline|pending|all)"
// @Param        tag     query string false  "filter by tag"
// @Param        sort    query string false  "sort by name|last_seen|status|registered_at"
// @Param        order   query string false  "sort order (asc|desc)"
// @Success      200  {object}  openapi.DeviceListResult  "devices"
// @Failure      400  {object}  openapi.ErrorResponse  "organization_id required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices [get]
func (h *DevicesHandler) GetDevices(c *gin.Context) {
	orgID := h.getOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization_id is required"))
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	status := c.Query("status")
	search := c.Query("search")
	tag := c.Query("tag")
	sortBy := c.Query("sort")
	order := c.Query("order")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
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

	// A share is visibility: a personal device the owner shared with this viewer must
	// appear in this list too, not only in the dashboard list.
	shared := map[string]bool{}
	if h.service != nil && viewerID != "" && !viewerAdmin {
		if ids, err := h.service.SharedDeviceIDs(c.Request.Context(), viewerID); err == nil {
			shared = ids
		}
	}

	query := &device.ListQuery{
		OrganizationID:  orgID,
		ViewerID:        viewerID,
		ViewerAdmin:     viewerAdmin,
		OwnerOnly:       middleware.IsGuest(c),
		SharedDeviceIDs: shared,
		Status:          status,
		Tag:             tag,
		Sort:            sortBy,
		Order:           order,
		Search:          search,
		Page:            page,
		Limit:           limit,
	}

	result, err := h.service.GetDevices(c.Request.Context(), query)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to get devices"))
		return
	}

	items := make([]openapi.DeviceListItem, 0, len(result.Devices))
	for _, d := range result.Devices {
		item := openapi.DeviceListItem{
			ID:           d.ID,
			IMEI:         d.IMEI,
			DeviceName:   d.DeviceName,
			Model:        d.Model,
			Manufacturer: d.Manufacturer,
			AppVersion:   d.AppVersion,
			Status:       d.Status,
			Online:       d.Online,
			Tags:         d.Tags,
		}
		if d.LastSeen > 0 {
			v := d.LastSeen
			item.LastSeen = &v
		}
		if d.RegisteredAt > 0 {
			v := d.RegisteredAt
			item.RegisteredAt = &v
		}
		items = append(items, item)
	}

	c.JSON(http.StatusOK, openapi.DeviceListResult{
		Devices: items,
		Total:   int64(result.Pagination.Total),
	})
}

// maySeeDevice applies the personal-device rule with the share list: the owner,
// admins, and the members the owner shared it with may see it.
func (h *DevicesHandler) maySeeDevice(c *gin.Context, d *dto.DeviceDetailResponse) bool {
	if d == nil {
		return false
	}
	if canSeePersonalDevice(c, d.Personal, d.OwnerID) {
		return true
	}
	user := middleware.GetUserFromContext(c)
	if user == nil || h.service == nil {
		return false
	}
	allowed, err := h.service.HasACL(c.Request.Context(), d.ID, user.ID)

	return err == nil && allowed
}

// GetDeviceDetail handles GET /v1/devices/:imei.
// @Summary      Get device detail
// @Description  Returns a single device by IMEI within the organization
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.DeviceDetailResult  "device detail"
// @Failure      400  {object}  openapi.ErrorResponse  "IMEI required"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found in organization"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices/{imei} [get]
func (h *DevicesHandler) GetDeviceDetail(c *gin.Context) {
	orgID := h.getOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization_id is required"))
		return
	}

	imei := c.Param("imei")
	if imei == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "IMEI is required"))
		return
	}

	d, err := h.service.GetDeviceDetailByOrganization(c.Request.Context(), imei, orgID)
	if err != nil {
		if errors.Is(err, devicedomain.ErrNotFound) {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))
			return
		}
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to get device"))
		return
	}

	if !h.maySeeDevice(c, d) {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))
		return
	}

	user := middleware.GetUserFromContext(c)
	// The unmask proof, the unmask event and the owner's notice live in
	// PrivacyGuard, which runs for this route too. This records the ordinary view.
	if h.privacy != nil && user != nil && viewerIsAdmin(c) && d.OwnerID != "" && d.OwnerID != user.ID && !d.Personal {
		_ = h.privacy.RecordAccess(c.Request.Context(), domainprivacy.AccessEvent{
			OrgID: orgID, SubjectUserID: d.OwnerID, ActorUserID: user.ID, ActorEmail: user.Email,
			Action: domainprivacy.AccessViewDevice, ResourceType: "device", ResourceID: d.ID,
		})
	}
	c.JSON(http.StatusOK, deviceDetailOpenAPI(d, user))
}

// DeregisterDevice handles DELETE /v1/devices/:imei.
// @Summary      Deregister device
// @Description  Deregisters a device from the organization. Use ?hard=true for permanent deletion
// @Tags         devices
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Param        hard  query bool   false  "hard delete (default false)"
// @Success      200  {object}  openapi.SuccessResult  "device deregistered"
// @Failure      400  {object}  openapi.ErrorResponse  "IMEI required"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found in organization"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices/{imei} [delete]
func (h *DevicesHandler) DeregisterDevice(c *gin.Context) {
	orgID := h.getOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization_id is required"))
		return
	}

	imei := c.Param("imei")
	if imei == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "IMEI is required"))
		return
	}

	hard := c.Query("hard") == "true"

	result, err := h.service.DeregisterDeviceByOrganization(c.Request.Context(), imei, orgID, hard)
	if err != nil {
		if errors.Is(err, devicedomain.ErrNotFound) {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))
			return
		}
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to deregister device"))
		return
	}

	c.JSON(http.StatusOK, result)
}

func derefInt64(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// ListDeregistered handles GET /v1/deregistered-devices.
// @Summary      List deregistered devices
// @Description  Devices retained after deregistration in the 30-day window
// @Tags         devices
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.DeregisteredDeviceListResult  "deregistered devices"
// @Failure      400  {object}  openapi.ErrorResponse  "organization_id is required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /deregistered-devices [get]
func (h *DevicesHandler) ListDeregistered(c *gin.Context) {
	orgID := h.getOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization_id is required"))
		return
	}

	devices, err := h.service.ListDeregisteredByOrganization(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list deregistered devices"))
		return
	}

	out := make([]openapi.DeregisteredDevice, len(devices))
	for i, d := range devices {
		out[i] = openapi.DeregisteredDevice{
			ID:                  d.ID,
			IMEI:                d.ID,
			DeviceName:          d.DeviceName,
			Model:               d.Model,
			Manufacturer:        d.Manufacturer,
			DeviceClass:         d.DeviceClass,
			OrganizationID:      d.OrganizationID,
			DeregisteredAt:      derefInt64(d.DeregisteredAt),
			DeletionScheduledAt: derefInt64(d.DeletionScheduledAt),
			LastSeen:            d.LastSeen,
		}
	}

	c.JSON(http.StatusOK, openapi.DeregisteredDeviceListResult{Devices: out})
}

// RestoreDevice handles POST /v1/deregistered-devices/:imei/restore.
// @Summary      Restore a deregistered device
// @Description  Clears the deregistration so the device returns to the estate
// @Tags         devices
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.SuccessResult  "restored"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found in retention"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /deregistered-devices/{imei}/restore [post]
func (h *DevicesHandler) RestoreDevice(c *gin.Context) {
	orgID := h.getOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization_id is required"))
		return
	}
	imei := c.Param("imei")
	if imei == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "IMEI is required"))
		return
	}

	if err := h.service.RestoreDevice(c.Request.Context(), imei, orgID); err != nil {
		if errors.Is(err, devicedomain.ErrNotFound) {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in retention"))
			return
		}
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to restore device"))
		return
	}

	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// deviceDetailOpenAPI maps the application DTO onto the wire DTO, including the
// owner flags the console uses to gate owner-only surfaces.
func deviceDetailOpenAPI(d *dto.DeviceDetailResponse, caller *user.User) openapi.DeviceDetailResult {
	out := openapi.DeviceDetailResult{
		ID:            d.ID,
		IMEI:          d.IMEI,
		DeviceName:    d.DeviceName,
		Model:         d.Model,
		Manufacturer:  d.Manufacturer,
		OSVersion:     d.OSVersion,
		AppVersion:    d.AppVersion,
		SecurityPatch: d.SecurityPatch,
		BuildID:       d.BuildID,
		SupportedAbis: d.SupportedABIs,
		Status:        d.Status,
		APILevel:      d.APIVersion,
		Tags:          d.Tags,
		OwnerName:     d.OwnerName,
		OwnerEmail:    d.OwnerEmail,
		OwnerID:       d.OwnerID,
		IsOwner:       caller != nil && d.OwnerID != "" && d.OwnerID == caller.ID,
		Personal:      d.Personal,
	}
	if d.RegisteredAt > 0 {
		v := d.RegisteredAt
		out.RegisteredAt = &v
	}
	if d.LastSeen > 0 {
		v := d.LastSeen
		out.LastSeen = &v
	}
	if d.RAMBytes > 0 {
		v := d.RAMBytes
		out.RamBytes = &v
	}
	if d.StorageBytes > 0 {
		v := d.StorageBytes
		out.StorageBytes = &v
	}
	return out
}
