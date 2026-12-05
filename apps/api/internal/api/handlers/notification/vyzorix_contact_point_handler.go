// Package notification provides HTTP handlers for org-scoped contact points.
package notification

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notifications"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.ContactPoint
	_ openapi.ContactPointRequest
	_ openapi.ContactPointListResult
	_ openapi.ContactPointTestResult
	_ openapi.DeliveryChannelStatus
	_ openapi.DeliveryChannelsResult
	_ openapi.DeletedResult
	_ openapi.ErrorResponse
)

// deliveryChannelOrder keeps the availability response stable so clients can
// render channel rows without re-sorting a map.
var deliveryChannelOrder = []notificationdomain.ChannelType{
	notificationdomain.ChannelTypeEmail,
	notificationdomain.ChannelTypeWebhook,
	notificationdomain.ChannelTypeSlack,
	notificationdomain.ChannelTypePagerDuty,
	notificationdomain.ChannelTypeOpsgenie,
}

// channelUnavailableReason explains why a registered channel cannot deliver.
func channelUnavailableReason(channel notificationdomain.ChannelType) string {
	switch channel {
	case notificationdomain.ChannelTypeEmail:
		return "no email provider is configured on this server"
	default:
		return "this channel is not configured on this server"
	}
}

// Handler processes contact point CRUD and test deliveries.
type Handler struct {
	service    *appnotification.Service
	dispatcher *appnotification.Dispatcher
}

// NewHandler creates a new notification Handler.
func NewHandler(service *appnotification.Service, dispatcher *appnotification.Dispatcher) *Handler {
	return &Handler{service: service, dispatcher: dispatcher}
}

// Service returns the underlying application service (GraphQL wiring).
func (h *Handler) Service() *appnotification.Service { return h.service }

// Dispatcher returns the underlying dispatcher (GraphQL wiring).
func (h *Handler) Dispatcher() *appnotification.Dispatcher { return h.dispatcher }

type contactPointRequest struct {
	Name       string            `json:"name"`
	Channel    string            `json:"channel"`
	Secret     string            `json:"secret"`
	Config     map[string]string `json:"config"`
	TemplateID string            `json:"template_id"`
	Enabled    bool              `json:"enabled"`
}

func (r *contactPointRequest) toInput(orgID string) *appnotification.ContactPointInput {
	return &appnotification.ContactPointInput{
		OrgID:      orgID,
		Name:       r.Name,
		Channel:    notificationdomain.ChannelType(r.Channel),
		Secret:     r.Secret,
		Config:     r.Config,
		TemplateID: r.TemplateID,
		Enabled:    r.Enabled,
	}
}

func contactPointJSON(cp *notificationdomain.ContactPoint) openapi.ContactPoint {
	return openapi.ContactPoint{
		ID:         cp.ID,
		OrgID:      cp.OrgID,
		Name:       cp.Name,
		Channel:    string(cp.Channel),
		Config:     cp.Config,
		TemplateID: cp.TemplateID,
		Secret:     cp.Secret != "",
		Enabled:    cp.Enabled,
		CreatedAt:  cp.CreatedAt.UnixMilli(),
		UpdatedAt:  cp.UpdatedAt.UnixMilli(),
	}
}

// List handles GET /v1/notifications/contact-points.
// @Summary      List contact points
// @Description  Returns all org-scoped contact points
// @Tags         contact-points
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.ContactPointListResult  "contact points"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/contact-points [get]
func (h *Handler) List(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	points, err := h.service.List(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list contact points"))
		return
	}
	items := make([]openapi.ContactPoint, 0, len(points))
	for _, cp := range points {
		item := contactPointJSON(cp)
		if delivery, err := h.service.LatestDelivery(c.Request.Context(), orgID, cp.ID); err == nil && delivery != nil {
			item.LastDeliveryStatus = delivery.Status
			item.LastDeliveryError = delivery.Error
			item.LastDeliveryAt = delivery.CreatedAt.UnixMilli()
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, openapi.ContactPointListResult{
		ContactPoints:  items,
		EmailAvailable: h.dispatcher.EmailAvailable(),
	})
}

// Create handles POST /v1/notifications/contact-points.
// @Summary      Create contact point
// @Description  Creates a new org-scoped contact point
// @Tags         contact-points
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.ContactPointRequest  true  "contact point definition"
// @Success      201  {object}  openapi.ContactPoint  "created contact point"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/contact-points [post]
func (h *Handler) Create(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req contactPointRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	cp, err := h.service.Create(c.Request.Context(), req.toInput(orgID))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, contactPointJSON(cp))
}

// Get handles GET /v1/notifications/contact-points/:id.
// @Summary      Get contact point
// @Description  Returns one contact point by ID
// @Tags         contact-points
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "contact point ID"
// @Success      200  {object}  openapi.ContactPoint  "contact point"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/contact-points/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	cp, err := h.service.Get(c.Request.Context(), orgID, c.Param("id"))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, contactPointJSON(cp))
}

// Update handles PATCH /v1/notifications/contact-points/:id.
// @Summary      Update contact point
// @Description  Replaces a contact point's mutable fields
// @Tags         contact-points
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "contact point ID"
// @Param        body  body  openapi.ContactPointRequest  true  "contact point definition"
// @Success      200  {object}  openapi.ContactPoint  "updated contact point"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input / not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/contact-points/{id} [patch]
func (h *Handler) Update(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req contactPointRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	cp, err := h.service.Update(c.Request.Context(), orgID, c.Param("id"), req.toInput(orgID))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, contactPointJSON(cp))
}

// Delete handles DELETE /v1/notifications/contact-points/:id.
// @Summary      Delete contact point
// @Description  Removes a contact point
// @Tags         contact-points
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "contact point ID"
// @Success      200  {object}  openapi.DeletedResult  "deleted confirmation"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/contact-points/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.Delete(c.Request.Context(), orgID, c.Param("id")); err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, openapi.DeletedResult{Deleted: true})
}

// Test handles POST /v1/notifications/contact-points/:id/test.
// Sends a one-off test notification through the contact point.
// @Summary      Test contact point
// @Description  Sends a one-off test notification through the contact point
// @Tags         contact-points
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "contact point ID"
// @Success      200  {object}  openapi.ContactPointTestResult  "test result"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "delivery failed"
// @Router       /notifications/contact-points/{id}/test [post]
func (h *Handler) Test(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	cp, err := h.service.Get(c.Request.Context(), orgID, c.Param("id"))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	msg := &notificationdomain.Message{
		Subject: "Vyzorix contact point test",
		Body:    "This is a test notification from Vyzorix.",
		Event:   "test",
		Data:    map[string]string{"contactPointId": cp.ID, "channel": string(cp.Channel)},
	}
	if err := h.dispatcher.SendToPoint(c.Request.Context(), cp, msg); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "test delivery failed: "+err.Error()))
		return
	}
	c.JSON(http.StatusOK, openapi.ContactPointTestResult{Sent: true, TestedAt: time.Now().UnixMilli()})
}

// Channels handles GET /v1/auth/me/notifications/channels.
// Reports which delivery channels can send right now so the client can disable
// actions instead of letting a user trigger a delivery that is bound to fail.
// @Summary      Delivery channel availability
// @Description  Reports whether each notification delivery channel is configured on this server
// @Tags         notifications
// @Produce      json
// @Success      200  {object}  openapi.DeliveryChannelsResult  "channel availability"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /auth/me/notifications/channels [get]
func (h *Handler) Channels(c *gin.Context) {
	var availability map[notificationdomain.ChannelType]bool
	if h.dispatcher != nil {
		availability = h.dispatcher.AvailableChannels()
	}

	channels := make([]openapi.DeliveryChannelStatus, 0, len(deliveryChannelOrder))
	for _, channel := range deliveryChannelOrder {
		available, registered := availability[channel]
		status := openapi.DeliveryChannelStatus{
			Channel:   string(channel),
			Available: registered && available,
		}
		if !status.Available {
			status.Reason = channelUnavailableReason(channel)
		}
		channels = append(channels, status)
	}

	c.JSON(http.StatusOK, openapi.DeliveryChannelsResult{Channels: channels})
}

// Deliveries handles GET /v1/notifications/contact-points/:id/deliveries.
func (h *Handler) Deliveries(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	deliveries, err := h.service.ListDeliveries(c.Request.Context(), orgID, c.Param("id"), 50)
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	items := make([]map[string]any, 0, len(deliveries))
	for _, delivery := range deliveries {
		items = append(items, map[string]any{
			"id": delivery.ID, "status": delivery.Status, "error": delivery.Error,
			"channel": delivery.Channel, "created_at": delivery.CreatedAt.UnixMilli(),
		})
	}
	c.JSON(http.StatusOK, openapi.ContactPointTestResult{Deliveries: items})
}

func (h *Handler) writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appnotification.ErrContactPointNotFound):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "contact point not found"))
	case errors.Is(err, appnotification.ErrInvalidContactPoint), errors.Is(err, appnotification.ErrContactPointInUse):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
	default:
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "contact point operation failed"))
	}
}
