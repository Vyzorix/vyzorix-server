package notification

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notifications"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.NotificationPolicy
	_ openapi.NotificationPolicyRequest
	_ openapi.NotificationPolicyListResult
	_ openapi.DeletedResult
	_ openapi.ErrorResponse
)

// PolicyHandler processes notification routing policy CRUD.
type PolicyHandler struct {
	service *appnotification.PolicyService
	audit   *audit.Logger
}

// NewPolicyHandler creates a PolicyHandler. auditLogger may be nil.
func NewPolicyHandler(service *appnotification.PolicyService, auditLogger *audit.Logger) *PolicyHandler {
	return &PolicyHandler{service: service, audit: auditLogger}
}

type policyRequest struct {
	Name               string            `json:"name"`
	RuleID             string            `json:"rule_id"`
	EscalationPolicyID string            `json:"escalation_policy_id"`
	Severities         []string          `json:"severities"`
	MatchLabels        map[string]string `json:"match_labels"`
	ContactPointIDs    []string          `json:"contact_point_ids"`
	Order              int               `json:"order"`
	Enabled            bool              `json:"enabled"`
}

func (r *policyRequest) toInput(orgID string) *appnotification.PolicyInput {
	return &appnotification.PolicyInput{
		OrgID:              orgID,
		Name:               r.Name,
		RuleID:             r.RuleID,
		EscalationPolicyID: r.EscalationPolicyID,
		Severities:         r.Severities,
		MatchLabels:        r.MatchLabels,
		ContactPointIDs:    r.ContactPointIDs,
		Order:              r.Order,
		Enabled:            r.Enabled,
	}
}

func policyJSON(policy *notificationdomain.Policy) openapi.NotificationPolicy {
	return openapi.NotificationPolicy{
		ID:                 policy.ID,
		OrgID:              policy.OrgID,
		Name:               policy.Name,
		RuleID:             policy.RuleID,
		EscalationPolicyID: policy.EscalationPolicyID,
		Severities:         emptyStrings(policy.Severities),
		MatchLabels:        emptyLabels(policy.MatchLabels),
		ContactPointIDs:    emptyStrings(policy.ContactPointIDs),
		Order:              policy.Order,
		Enabled:            policy.Enabled,
		CreatedAt:          policy.CreatedAt.UnixMilli(),
		UpdatedAt:          policy.UpdatedAt.UnixMilli(),
	}
}

// List handles GET /v1/notifications/policies.
// @Summary      List notification policies
// @Description  Returns the org's routing policies in evaluation order
// @Tags         notification-policies
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.NotificationPolicyListResult  "policies"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/policies [get]
func (h *PolicyHandler) List(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	policies, err := h.service.List(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list notification policies"))
		return
	}
	items := make([]openapi.NotificationPolicy, 0, len(policies))
	for _, policy := range policies {
		items = append(items, policyJSON(policy))
	}
	c.JSON(http.StatusOK, openapi.NotificationPolicyListResult{Policies: items})
}

// Create handles POST /v1/notifications/policies.
// @Summary      Create notification policy
// @Description  Creates an org-scoped routing policy
// @Tags         notification-policies
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.NotificationPolicyRequest  true  "policy definition"
// @Success      201  {object}  openapi.NotificationPolicy  "created policy"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/policies [post]
func (h *PolicyHandler) Create(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req policyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	policy, err := h.service.Create(c.Request.Context(), req.toInput(orgID))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionNotificationPolicyCreated, "notification_policy", policy.ID,
		"Created notification policy "+policy.Name, nil)
	c.JSON(http.StatusCreated, policyJSON(policy))
}

// Get handles GET /v1/notifications/policies/:id.
// @Summary      Get notification policy
// @Description  Returns one routing policy
// @Tags         notification-policies
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "policy ID"
// @Success      200  {object}  openapi.NotificationPolicy  "policy"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/policies/{id} [get]
func (h *PolicyHandler) Get(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	policy, err := h.service.Get(c.Request.Context(), orgID, c.Param("id"))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, policyJSON(policy))
}

// Update handles PATCH /v1/notifications/policies/:id.
// @Summary      Update notification policy
// @Description  Replaces a routing policy's mutable fields
// @Tags         notification-policies
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "policy ID"
// @Param        body  body  openapi.NotificationPolicyRequest  true  "policy definition"
// @Success      200  {object}  openapi.NotificationPolicy  "updated policy"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input / not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/policies/{id} [patch]
func (h *PolicyHandler) Update(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req policyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	policy, err := h.service.Update(c.Request.Context(), orgID, c.Param("id"), req.toInput(orgID))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionNotificationPolicyUpdated, "notification_policy", policy.ID,
		"Updated notification policy "+policy.Name, nil)
	c.JSON(http.StatusOK, policyJSON(policy))
}

// Delete handles DELETE /v1/notifications/policies/:id.
// @Summary      Delete notification policy
// @Description  Removes a routing policy
// @Tags         notification-policies
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "policy ID"
// @Success      200  {object}  openapi.DeletedResult  "deleted confirmation"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /notifications/policies/{id} [delete]
func (h *PolicyHandler) Delete(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.Delete(c.Request.Context(), orgID, c.Param("id")); err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionNotificationPolicyDeleted, "notification_policy", c.Param("id"),
		"Deleted notification policy "+c.Param("id"), nil)
	c.JSON(http.StatusOK, openapi.DeletedResult{Deleted: true})
}

// emptyStrings keeps wire arrays as [] rather than null.
func emptyStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// emptyLabels keeps wire maps as {} rather than null.
func emptyLabels(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}
	return values
}

func (h *PolicyHandler) writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appnotification.ErrPolicyNotFound):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "notification policy not found"))
	case errors.Is(err, appnotification.ErrInvalidPolicy):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
	default:
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "notification policy operation failed"))
	}
}
