package notification

import (
	"errors"
	"net/http"
	"time"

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
	_ openapi.OnCallSchedule
	_ openapi.OnCallScheduleRequest
	_ openapi.OnCallScheduleListResult
	_ openapi.EscalationPolicy
	_ openapi.EscalationPolicyRequest
	_ openapi.EscalationPolicyListResult
	_ openapi.DeletedResult
	_ openapi.ErrorResponse
)

func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func millisToTime(value int64) time.Time {
	if value <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(value)
}

// OnCallHandler processes on-call schedule and escalation policy CRUD.
type OnCallHandler struct {
	onCall      *appnotification.OnCallService
	escalations *appnotification.EscalationPolicyService
	audit       *audit.Logger
}

// NewOnCallHandler creates an OnCallHandler. auditLogger may be nil.
func NewOnCallHandler(onCall *appnotification.OnCallService, escalations *appnotification.EscalationPolicyService, auditLogger *audit.Logger) *OnCallHandler {
	return &OnCallHandler{onCall: onCall, escalations: escalations, audit: auditLogger}
}

type onCallShiftRequest struct {
	UserID    string `json:"user_id"`
	UserName  string `json:"user_name"`
	UserEmail string `json:"user_email"`
	StartsAt  int64  `json:"starts_at"`
	EndsAt    int64  `json:"ends_at"`
}

type onCallScheduleRequest struct {
	Name     string               `json:"name"`
	Timezone string               `json:"timezone"`
	Shifts   []onCallShiftRequest `json:"shifts"`
	Enabled  bool                 `json:"enabled"`
}

func (r *onCallScheduleRequest) toInput(orgID string) *appnotification.OnCallScheduleInput {
	shifts := make([]notificationdomain.OnCallShift, 0, len(r.Shifts))
	for _, shift := range r.Shifts {
		shifts = append(shifts, notificationdomain.OnCallShift{
			UserID: shift.UserID, UserName: shift.UserName, UserEmail: shift.UserEmail,
			StartsAt: millisToTime(shift.StartsAt), EndsAt: millisToTime(shift.EndsAt),
		})
	}
	return &appnotification.OnCallScheduleInput{
		OrgID: orgID, Name: r.Name, Timezone: r.Timezone, Shifts: shifts, Enabled: r.Enabled,
	}
}

func onCallScheduleJSON(schedule *notificationdomain.OnCallSchedule) openapi.OnCallSchedule {
	shifts := make([]openapi.OnCallShift, 0, len(schedule.Shifts))
	for _, shift := range schedule.Shifts {
		shifts = append(shifts, openapi.OnCallShift{
			UserID: shift.UserID, UserName: shift.UserName, UserEmail: shift.UserEmail,
			StartsAt: millis(shift.StartsAt), EndsAt: millis(shift.EndsAt),
		})
	}
	return openapi.OnCallSchedule{
		ID: schedule.ID, OrgID: schedule.OrgID, Name: schedule.Name, Timezone: schedule.Timezone,
		Shifts: shifts, Enabled: schedule.Enabled,
		CreatedAt: millis(schedule.CreatedAt), UpdatedAt: millis(schedule.UpdatedAt),
	}
}

type escalationStepRequest struct {
	ScheduleID      string   `json:"schedule_id"`
	ContactPointIDs []string `json:"contact_point_ids"`
	DelaySeconds    int      `json:"delay_seconds"`
}

type escalationPolicyRequest struct {
	Name    string                  `json:"name"`
	Steps   []escalationStepRequest `json:"steps"`
	Enabled bool                    `json:"enabled"`
}

func (r *escalationPolicyRequest) toInput(orgID string) *appnotification.EscalationPolicyInput {
	steps := make([]notificationdomain.EscalationStep, 0, len(r.Steps))
	for _, step := range r.Steps {
		steps = append(steps, notificationdomain.EscalationStep{
			DelaySeconds: step.DelaySeconds, ContactPointIDs: step.ContactPointIDs, ScheduleID: step.ScheduleID,
		})
	}
	return &appnotification.EscalationPolicyInput{
		OrgID: orgID, Name: r.Name, Steps: steps, Enabled: r.Enabled,
	}
}

func escalationPolicyJSON(policy *notificationdomain.EscalationPolicy) openapi.EscalationPolicy {
	steps := make([]openapi.EscalationStep, 0, len(policy.Steps))
	for _, step := range policy.Steps {
		steps = append(steps, openapi.EscalationStep{
			DelaySeconds: step.DelaySeconds, ContactPointIDs: emptyStrings(step.ContactPointIDs), ScheduleID: step.ScheduleID,
		})
	}
	return openapi.EscalationPolicy{
		ID: policy.ID, OrgID: policy.OrgID, Name: policy.Name, Steps: steps, Enabled: policy.Enabled,
		CreatedAt: millis(policy.CreatedAt), UpdatedAt: millis(policy.UpdatedAt),
	}
}

// ListSchedules handles GET /v1/oncall/schedules.
// @Summary      List on-call schedules
// @Description  Returns the org's on-call schedules and shifts
// @Tags         on-call
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.OnCallScheduleListResult  "schedules"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /oncall/schedules [get]
func (h *OnCallHandler) ListSchedules(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	schedules, err := h.onCall.List(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list on-call schedules"))
		return
	}
	items := make([]openapi.OnCallSchedule, 0, len(schedules))
	for _, schedule := range schedules {
		items = append(items, onCallScheduleJSON(schedule))
	}
	c.JSON(http.StatusOK, openapi.OnCallScheduleListResult{Schedules: items})
}

// CreateSchedule handles POST /v1/oncall/schedules.
// @Summary      Create on-call schedule
// @Tags         on-call
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.OnCallScheduleRequest  true  "schedule"
// @Success      201  {object}  openapi.OnCallSchedule  "created schedule"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Router       /oncall/schedules [post]
func (h *OnCallHandler) CreateSchedule(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req onCallScheduleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	schedule, err := h.onCall.Create(c.Request.Context(), req.toInput(orgID))
	if err != nil {
		h.writeError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionOnCallScheduleCreated, "oncall_schedule", schedule.ID,
		"Created on-call schedule "+schedule.Name, nil)
	c.JSON(http.StatusCreated, onCallScheduleJSON(schedule))
}

// GetSchedule handles GET /v1/oncall/schedules/:id.
// @Summary      Get on-call schedule
// @Tags         on-call
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "schedule ID"
// @Success      200  {object}  openapi.OnCallSchedule  "schedule"
// @Router       /oncall/schedules/{id} [get]
func (h *OnCallHandler) GetSchedule(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	schedule, err := h.onCall.Get(c.Request.Context(), orgID, c.Param("id"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, onCallScheduleJSON(schedule))
}

// UpdateSchedule handles PATCH /v1/oncall/schedules/:id.
// @Summary      Update on-call schedule
// @Tags         on-call
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "schedule ID"
// @Param        body  body  openapi.OnCallScheduleRequest  true  "schedule"
// @Success      200  {object}  openapi.OnCallSchedule  "updated schedule"
// @Router       /oncall/schedules/{id} [patch]
func (h *OnCallHandler) UpdateSchedule(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req onCallScheduleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	schedule, err := h.onCall.Update(c.Request.Context(), orgID, c.Param("id"), req.toInput(orgID))
	if err != nil {
		h.writeError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionOnCallScheduleUpdated, "oncall_schedule", schedule.ID,
		"Updated on-call schedule "+schedule.Name, nil)
	c.JSON(http.StatusOK, onCallScheduleJSON(schedule))
}

// DeleteSchedule handles DELETE /v1/oncall/schedules/:id.
// @Summary      Delete on-call schedule
// @Tags         on-call
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "schedule ID"
// @Success      200  {object}  openapi.DeletedResult  "deleted confirmation"
// @Router       /oncall/schedules/{id} [delete]
func (h *OnCallHandler) DeleteSchedule(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if err := h.onCall.Delete(c.Request.Context(), orgID, c.Param("id")); err != nil {
		h.writeError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionOnCallScheduleDeleted, "oncall_schedule", c.Param("id"),
		"Deleted on-call schedule "+c.Param("id"), nil)
	c.JSON(http.StatusOK, openapi.DeletedResult{Deleted: true})
}

// ListEscalationPolicies handles GET /v1/oncall/escalation-policies.
// @Summary      List escalation policies
// @Tags         on-call
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.EscalationPolicyListResult  "policies"
// @Router       /oncall/escalation-policies [get]
func (h *OnCallHandler) ListEscalationPolicies(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	policies, err := h.escalations.List(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list escalation policies"))
		return
	}
	items := make([]openapi.EscalationPolicy, 0, len(policies))
	for _, policy := range policies {
		items = append(items, escalationPolicyJSON(policy))
	}
	c.JSON(http.StatusOK, openapi.EscalationPolicyListResult{Policies: items})
}

// CreateEscalationPolicy handles POST /v1/oncall/escalation-policies.
// @Summary      Create escalation policy
// @Tags         on-call
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.EscalationPolicyRequest  true  "policy"
// @Success      201  {object}  openapi.EscalationPolicy  "created policy"
// @Router       /oncall/escalation-policies [post]
func (h *OnCallHandler) CreateEscalationPolicy(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req escalationPolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	policy, err := h.escalations.Create(c.Request.Context(), req.toInput(orgID))
	if err != nil {
		h.writeError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionEscalationPolicyCreated, "escalation_policy", policy.ID,
		"Created escalation policy "+policy.Name, nil)
	c.JSON(http.StatusCreated, escalationPolicyJSON(policy))
}

// GetEscalationPolicy handles GET /v1/oncall/escalation-policies/:id.
// @Summary      Get escalation policy
// @Tags         on-call
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "policy ID"
// @Success      200  {object}  openapi.EscalationPolicy  "policy"
// @Router       /oncall/escalation-policies/{id} [get]
func (h *OnCallHandler) GetEscalationPolicy(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	policy, err := h.escalations.Get(c.Request.Context(), orgID, c.Param("id"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, escalationPolicyJSON(policy))
}

// UpdateEscalationPolicy handles PATCH /v1/oncall/escalation-policies/:id.
// @Summary      Update escalation policy
// @Tags         on-call
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "policy ID"
// @Param        body  body  openapi.EscalationPolicyRequest  true  "policy"
// @Success      200  {object}  openapi.EscalationPolicy  "updated policy"
// @Router       /oncall/escalation-policies/{id} [patch]
func (h *OnCallHandler) UpdateEscalationPolicy(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req escalationPolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	policy, err := h.escalations.Update(c.Request.Context(), orgID, c.Param("id"), req.toInput(orgID))
	if err != nil {
		h.writeError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionEscalationPolicyUpdated, "escalation_policy", policy.ID,
		"Updated escalation policy "+policy.Name, nil)
	c.JSON(http.StatusOK, escalationPolicyJSON(policy))
}

// DeleteEscalationPolicy handles DELETE /v1/oncall/escalation-policies/:id.
// @Summary      Delete escalation policy
// @Tags         on-call
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "policy ID"
// @Success      200  {object}  openapi.DeletedResult  "deleted confirmation"
// @Router       /oncall/escalation-policies/{id} [delete]
func (h *OnCallHandler) DeleteEscalationPolicy(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if err := h.escalations.Delete(c.Request.Context(), orgID, c.Param("id")); err != nil {
		h.writeError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionEscalationPolicyDeleted, "escalation_policy", c.Param("id"),
		"Deleted escalation policy "+c.Param("id"), nil)
	c.JSON(http.StatusOK, openapi.DeletedResult{Deleted: true})
}

func (h *OnCallHandler) writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appnotification.ErrOnCallNotFound), errors.Is(err, appnotification.ErrEscalationPolicyNotFound):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, err.Error()))
	case errors.Is(err, appnotification.ErrInvalidOnCall), errors.Is(err, appnotification.ErrInvalidEscalationPolicy):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
	default:
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "on-call operation failed"))
	}
}
