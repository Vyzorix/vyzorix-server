// Package alert provides HTTP handlers for org-scoped alert rules.
package alert

import (
	"bytes"
	"encoding/csv"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	alertapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/alert"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// Compile-time references to the openapi DTO types referenced by the swaggo
// annotations above. The annotations live in comments so the Go compiler
// can't see them; these vars make the dependency real so `go build` doesn't
// flag the openapi import as unused. swag init then parses the
// `@Success`/`@Param` annotations into swagger.json definitions.
var (
	_ openapi.AlertRule
	_ openapi.AlertRuleRequest
	_ openapi.AlertRuleListResult
	_ openapi.AlertHistoryEvent
	_ openapi.AlertHistoryResult
	_ openapi.AlertEvaluateResult
	_ openapi.AlertInstanceEntry
	_ openapi.AlertInstanceListResult
	_ openapi.AlertSummaryResult
	_ openapi.AlertSilenceRequest
	_ openapi.AlertSilence
	_ openapi.AlertSilenceListResult
	_ openapi.AlertAssignRequest
	_ openapi.AlertPreviewResult
	_ openapi.AlertPreviewSeries
	_ openapi.SuccessResult
	_ openapi.DeletedResult
	_ openapi.ErrorResponse
)

// Handler processes alert rule CRUD and manual evaluation requests.
type Handler struct {
	service   *alertapp.Service
	evaluator *alertapp.Evaluator
	audit     *audit.Logger
}

// NewHandler creates a new alert Handler. auditLogger may be nil.
func NewHandler(service *alertapp.Service, evaluator *alertapp.Evaluator, auditLogger *audit.Logger) *Handler {
	return &Handler{service: service, evaluator: evaluator, audit: auditLogger}
}

// Service returns the underlying alert application service (used by GraphQL registration).
func (h *Handler) Service() *alertapp.Service {
	if h == nil {
		return nil
	}
	return h.service
}

type ruleRequest struct {
	Labels                map[string]string `json:"labels"`
	Annotations           map[string]string `json:"annotations"`
	WebhookURL            string            `json:"webhook_url"`
	Metric                string            `json:"metric"`
	GroupBy               string            `json:"group_by"`
	Kind                  string            `json:"kind"`
	OnError               string            `json:"on_error"`
	Severity              string            `json:"severity"`
	OnNoData              string            `json:"on_no_data"`
	Name                  string            `json:"name"`
	Condition             string            `json:"condition"`
	SLOWindowSeconds      int               `json:"slo_window_seconds"`
	SLOLongWindowSeconds  int               `json:"slo_long_window_seconds"`
	SLOShortWindowSeconds int               `json:"slo_short_window_seconds"`
	SLOTarget             float64           `json:"slo_target"`
	Threshold             float64           `json:"threshold"`
	ForSeconds            int               `json:"for_seconds"`
	NotifyIntervalSeconds int               `json:"notify_interval_seconds"`
	Enabled               bool              `json:"enabled"`
}

func (r *ruleRequest) toInput(orgID string) *alertapp.RuleInput {
	return &alertapp.RuleInput{
		OrgID:                 orgID,
		Name:                  r.Name,
		Metric:                alert.Metric(r.Metric),
		Severity:              alert.Severity(r.Severity),
		GroupBy:               alert.GroupBy(r.GroupBy),
		Kind:                  alert.RuleKind(r.Kind),
		SLOTarget:             r.SLOTarget,
		SLOWindowSeconds:      r.SLOWindowSeconds,
		SLOShortWindowSeconds: r.SLOShortWindowSeconds,
		SLOLongWindowSeconds:  r.SLOLongWindowSeconds,
		Labels:                r.Labels,
		Annotations:           r.Annotations,
		Condition:             alert.Condition(r.Condition),
		Threshold:             r.Threshold,
		ForSeconds:            r.ForSeconds,
		NotifyIntervalSeconds: r.NotifyIntervalSeconds,
		OnNoData:              alert.NoDataPolicy(r.OnNoData),
		OnError:               alert.ErrorPolicy(r.OnError),
		WebhookURL:            r.WebhookURL,
		Enabled:               r.Enabled,
	}
}

func ruleJSON(v *alertapp.RuleView) openapi.AlertRule {
	rule := v.Rule
	instances := make([]openapi.AlertInstance, 0, len(v.Instances))
	stateCounts := make(map[string]int)
	var lastEvaluated, silencedUntil time.Time
	for _, inst := range v.Instances {
		stateCounts[string(inst.State)]++
		if inst.EvaluatedAt.After(lastEvaluated) {
			lastEvaluated = inst.EvaluatedAt
		}
		if inst.SilencedUntil.After(silencedUntil) {
			silencedUntil = inst.SilencedUntil
		}
		instances = append(instances, openapi.AlertInstance{
			Labels:         inst.Labels,
			DeviceID:       inst.DeviceID,
			State:          string(inst.State),
			Value:          inst.Value,
			EvaluatedAt:    inst.EvaluatedAt.UnixMilli(),
			Since:          millis(inst.Since),
			AcknowledgedAt: millis(inst.AcknowledgedAt),
			AcknowledgedBy: inst.AcknowledgedBy,
			AssignedAt:     millis(inst.AssignedAt),
			AssignedTo:     inst.AssignedTo,
			SilencedUntil:  millis(inst.SilencedUntil),
		})
	}
	return openapi.AlertRule{
		ID:                    rule.ID,
		OrgID:                 rule.OrgID,
		Name:                  rule.Name,
		Metric:                string(rule.Metric),
		Severity:              string(rule.Severity.Effective()),
		GroupBy:               string(rule.GroupBy),
		Kind:                  string(rule.Kind.Effective()),
		SloTarget:             rule.SLOTarget,
		SloWindowSeconds:      rule.SLOWindowSeconds,
		SloShortWindowSeconds: rule.SLOShortWindowSeconds,
		SloLongWindowSeconds:  rule.SLOLongWindowSeconds,
		Labels:                emptyStringMap(rule.Labels),
		Annotations:           emptyStringMap(rule.Annotations),
		Condition:             string(rule.Condition),
		Threshold:             rule.Threshold,
		ForSeconds:            rule.ForSeconds,
		NotifyIntervalSeconds: rule.NotifyIntervalSeconds,
		Enabled:               rule.Enabled,
		WebhookURL:            rule.WebhookURL,
		CreatedAt:             rule.CreatedAt.UnixMilli(),
		UpdatedAt:             rule.UpdatedAt.UnixMilli(),
		OnNoData:              string(rule.OnNoData),
		OnError:               string(rule.OnError),
		Instances:             instances,
		SilencedUntil:         millis(silencedUntil),
		LastEvaluatedAt:       millis(lastEvaluated),
		StateCounts:           stateCounts,
	}
}

// List handles GET /v1/alerts/rules.
// @Summary      List alert rules
// @Description  Returns all org-scoped alert rules with their current instance states
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.AlertRuleListResult  "alert rules with instances"
// @Failure      400  {object}  openapi.ErrorResponse  "org context missing"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/rules [get]
func (h *Handler) List(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	views, err := h.service.ListRules(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list alert rules"))
		return
	}
	rules := make([]openapi.AlertRule, 0, len(views))
	for _, v := range views {
		rules = append(rules, ruleJSON(v))
	}
	c.JSON(http.StatusOK, openapi.AlertRuleListResult{Rules: rules})
}

// Create handles POST /v1/alerts/rules.
// @Summary      Create alert rule
// @Description  Creates a new org-scoped alert rule. Validated before persistence
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.AlertRuleRequest  true  "rule definition"
// @Success      201  {object}  openapi.AlertRule  "created rule with instances"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/rules [post]
func (h *Handler) Create(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req ruleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	rule, err := h.service.CreateRule(c.Request.Context(), req.toInput(orgID))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	view, err := h.service.GetRule(c.Request.Context(), orgID, rule.ID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to load created rule"))
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAlertRuleCreated, "alert_rule", rule.ID,
		"Created alert rule "+rule.Name, nil)
	c.JSON(http.StatusCreated, ruleJSON(view))
}

// Get handles GET /v1/alerts/rules/:id.
// @Summary      Get alert rule
// @Description  Returns one alert rule with its current instance states
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "rule ID"
// @Success      200  {object}  openapi.AlertRule  "rule with instances"
// @Failure      400  {object}  openapi.ErrorResponse  "not found / forbidden"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/rules/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	view, err := h.service.GetRule(c.Request.Context(), orgID, c.Param("id"))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, ruleJSON(view))
}

// Update handles PATCH /v1/alerts/rules/:id.
// @Summary      Update alert rule
// @Description  Replaces a rule's mutable fields. Disabling clears its instances
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "rule ID"
// @Param        body  body  openapi.AlertRuleRequest  true  "rule definition"
// @Success      200  {object}  openapi.AlertRule  "updated rule with instances"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input / not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/rules/{id} [patch]
func (h *Handler) Update(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req ruleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	rule, err := h.service.UpdateRule(c.Request.Context(), orgID, c.Param("id"), req.toInput(orgID))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	view, err := h.service.GetRule(c.Request.Context(), orgID, rule.ID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to load updated rule"))
		return
	}
	c.JSON(http.StatusOK, ruleJSON(view))
}

// Delete handles DELETE /v1/alerts/rules/:id.
// @Summary      Delete alert rule
// @Description  Removes the rule and its instances
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "rule ID"
// @Success      200  {object}  openapi.DeletedResult  "deleted confirmation"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/rules/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.DeleteRule(c.Request.Context(), orgID, c.Param("id")); err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAlertRuleDeleted, "alert_rule", c.Param("id"),
		"Deleted alert rule "+c.Param("id"), nil)
	c.JSON(http.StatusOK, openapi.DeletedResult{Deleted: true})
}

// History handles GET /v1/alerts/history.
// @Summary      Alert history
// @Description  Transition events for an org, optionally narrowed to one rule
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        rule_id  query  string  false  "rule ID filter"
// @Param        from_state  query  string  false  "from-state filter"
// @Param        to_state  query  string  false  "to-state filter"
// @Param        start  query  int  false  "start time (epoch millis)"
// @Param        end  query  int  false  "end time (epoch millis)"
// @Param        limit  query  int  false  "event limit (default 200)"
// @Param        offset  query  int  false  "event offset"
// @Success      200  {object}  openapi.AlertHistoryResult  "event entries"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/history [get]
func (h *Handler) History(c *gin.Context) {
	h.writeHistory(c, c.Query("rule_id"))
}

// RuleHistory handles GET /v1/alerts/rules/:id/history.
// @Summary      Alert history for one rule
// @Description  Transition events for one rule
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "rule ID"
// @Param        from_state  query  string  false  "from-state filter"
// @Param        to_state  query  string  false  "to-state filter"
// @Param        start  query  int  false  "start time (epoch millis)"
// @Param        end  query  int  false  "end time (epoch millis)"
// @Param        limit  query  int  false  "event limit (default 200)"
// @Param        offset  query  int  false  "event offset"
// @Success      200  {object}  openapi.AlertHistoryResult  "event entries"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/rules/{id}/history [get]
func (h *Handler) RuleHistory(c *gin.Context) {
	h.writeHistory(c, c.Param("id"))
}

func (h *Handler) writeHistory(c *gin.Context, ruleID string) {
	orgID := middleware.GetOrganizationID(c)
	filter := alert.HistoryFilter{RuleID: ruleID, FromState: alert.State(c.Query("from_state")), ToState: alert.State(c.Query("to_state"))}
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			filter.Limit = n
		}
	}
	if v := c.Query("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			filter.Offset = n
		}
	}
	if v := c.Query("start"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			filter.Start = n
		}
	}
	if v := c.Query("end"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			filter.End = n
		}
	}
	events, total, err := h.service.HistoryFiltered(c.Request.Context(), orgID, filter)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to load alert history"))
		return
	}
	items := make([]openapi.AlertHistoryEvent, 0, len(events))
	for _, evt := range events {
		items = append(items, historyEventJSON(evt))
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 200
	}
	c.JSON(http.StatusOK, openapi.AlertHistoryResult{
		Events:  items,
		Total:   total,
		Limit:   limit,
		Offset:  filter.Offset,
		HasMore: filter.Offset+len(items) < total,
	})
}

// Evaluate handles POST /v1/alerts/rules/:id/evaluate — a manual, on-demand
// evaluation useful for testing rule definitions before they go live.
// @Summary      Manually evaluate a rule
// @Description  Triggers evaluation on the rule's metric immediately
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "rule ID"
// @Success      200  {object}  openapi.AlertEvaluateResult  "evaluation result (transitioned index)"
// @Failure      500  {object}  openapi.ErrorResponse  "evaluation failed"
// @Router       /alerts/rules/{id}/evaluate [post]
func (h *Handler) Evaluate(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	view, err := h.service.GetRule(c.Request.Context(), orgID, c.Param("id"))
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	transitioned, err := h.evaluator.EvaluateRule(c.Request.Context(), view.Rule.ID, time.Now())
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "evaluation failed"))
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAlertEvaluated, "alert_rule", view.Rule.ID,
		"Evaluated alert rule "+view.Rule.Name, nil)
	c.JSON(http.StatusOK, openapi.AlertEvaluateResult{RuleID: view.Rule.ID, Transitioned: transitioned})
}

// emptyStringMap keeps wire maps as {} rather than null.
func emptyStringMap(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}
	return values
}

// Instances handles GET /v1/alerts/instances.
// @Summary      List active alert instances
// @Description  Returns active instances across rules with state, rule, label and search filters
// @Tags         alerts
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        state  query  string  false  "state filter"
// @Param        rule_id  query  string  false  "rule filter"
// @Param        label_key  query  string  false  "label key filter"
// @Param        label_value  query  string  false  "label value filter"
// @Param        device_class  query  string  false  "device class filter"
// @Param        search  query  string  false  "rule name or label search"
// @Param        include_inactive  query  bool  false  "include inactive instances"
// @Success      200  {object}  openapi.AlertInstanceListResult  "active instances"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/instances [get]
func (h *Handler) Instances(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	entries, err := h.service.ListInstances(c.Request.Context(), orgID, alertapp.InstanceFilter{
		State:           c.Query("state"),
		RuleID:          c.Query("rule_id"),
		LabelKey:        c.Query("label_key"),
		LabelValue:      c.Query("label_value"),
		DeviceClass:     c.Query("device_class"),
		Search:          c.Query("search"),
		IncludeInactive: c.Query("include_inactive") == "true",
	})
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list alert instances"))
		return
	}
	items := make([]openapi.AlertInstanceEntry, 0, len(entries))
	for _, entry := range entries {
		items = append(items, instanceEntryJSON(entry))
	}
	c.JSON(http.StatusOK, openapi.AlertInstanceListResult{Instances: items, Total: len(items)})
}

// Summary handles GET /v1/alerts/summary.
// @Summary      Alert summary
// @Description  Returns counts by state, enabled/disabled rules and the last evaluation time
// @Tags         alerts
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.AlertSummaryResult  "alert summary"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/summary [get]
func (h *Handler) Summary(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	summary, err := h.service.Summary(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to load alert summary"))
		return
	}
	c.JSON(http.StatusOK, openapi.AlertSummaryResult{
		Firing:          summary.Firing,
		Pending:         summary.Pending,
		NoData:          summary.NoData,
		Error:           summary.Error,
		Silenced:        summary.Silenced,
		Acknowledged:    summary.Acknowledged,
		RulesEnabled:    summary.RulesEnabled,
		RulesDisabled:   summary.RulesDisabled,
		LastEvaluatedAt: millis(summary.LastEvaluatedAt),
	})
}

// SilenceRule handles POST /v1/alerts/rules/:id/silence.
// @Summary      Silence an alert rule
// @Description  Suppresses delivery for every instance of the rule until the silence ends
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "rule ID"
// @Param        body  body  openapi.AlertSilenceRequest  true  "silence window and reason"
// @Success      201  {object}  openapi.AlertSilence  "created silence"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/rules/{id}/silence [post]
func (h *Handler) SilenceRule(c *gin.Context) {
	h.createSilence(c, c.Param("id"), "")
}

// SilenceInstance handles POST /v1/alerts/instances/:id/silence.
// @Summary      Silence one alert instance
// @Description  Suppresses delivery for one labeled instance until the silence ends
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "instance ID"
// @Param        body  body  openapi.AlertSilenceRequest  true  "silence window and reason"
// @Success      201  {object}  openapi.AlertSilence  "created silence"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/instances/{id}/silence [post]
func (h *Handler) SilenceInstance(c *gin.Context) {
	ruleID, labelsHash, err := alertapp.ParseInstanceID(c.Param("id"))
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
		return
	}
	h.createSilence(c, ruleID, labelsHash)
}

func (h *Handler) createSilence(c *gin.Context, ruleID, labelsHash string) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	var req openapi.AlertSilenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	silence, err := h.service.CreateSilence(c.Request.Context(), orgID, &alertapp.SilenceInput{
		RuleID:     ruleID,
		LabelsHash: labelsHash,
		Reason:     req.Reason,
		StartsAt:   millisToTime(req.StartsAt),
		EndsAt:     millisToTime(req.EndsAt),
		CreatedBy:  user.ID,
	})
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAlertSilenced, "alert_silence", silence.ID,
		"Silenced alert "+ruleID, nil)
	c.JSON(http.StatusCreated, silenceJSON(silence))
}

// ListSilences handles GET /v1/alerts/silences.
// @Summary      List alert silences
// @Description  Returns active and upcoming silences for the organization
// @Tags         alerts
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.AlertSilenceListResult  "silences"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/silences [get]
func (h *Handler) ListSilences(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	silences, err := h.service.ListSilences(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list alert silences"))
		return
	}
	items := make([]openapi.AlertSilence, 0, len(silences))
	for _, silence := range silences {
		items = append(items, silenceJSON(silence))
	}
	c.JSON(http.StatusOK, openapi.AlertSilenceListResult{Silences: items})
}

// DeleteSilence handles DELETE /v1/alerts/silences/:id.
// @Summary      End an alert silence
// @Description  Removes a silence before its natural expiry
// @Tags         alerts
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "silence ID"
// @Success      200  {object}  openapi.DeletedResult  "deleted confirmation"
// @Failure      400  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/silences/{id} [delete]
func (h *Handler) DeleteSilence(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.DeleteSilence(c.Request.Context(), orgID, c.Param("id")); err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAlertUnsilenced, "alert_silence", c.Param("id"),
		"Ended alert silence "+c.Param("id"), nil)
	c.JSON(http.StatusOK, openapi.DeletedResult{Deleted: true})
}

// Acknowledge handles POST /v1/alerts/instances/:id/acknowledge.
// @Summary      Acknowledge an alert instance
// @Description  Records who acknowledged one instance; state is unchanged
// @Tags         alerts
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "instance ID"
// @Success      200  {object}  openapi.SuccessResult  "acknowledged"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input / not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/instances/{id}/acknowledge [post]
func (h *Handler) Acknowledge(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.AcknowledgeInstance(c.Request.Context(), orgID, c.Param("id"), user.ID); err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAlertAcknowledged, "alert_instance", c.Param("id"),
		"Acknowledged alert instance "+c.Param("id"), nil)
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// Assign handles POST /v1/alerts/instances/:id/assign.
// @Summary      Assign an alert instance
// @Description  Assigns one instance to a user; an empty user_id assigns it to the caller
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "instance ID"
// @Param        body  body  openapi.AlertAssignRequest  true  "assignee"
// @Success      200  {object}  openapi.SuccessResult  "assigned"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input / not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/instances/{id}/assign [post]
func (h *Handler) Assign(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	var req openapi.AlertAssignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	assignee := req.UserID
	if assignee == "" {
		assignee = user.ID
	}
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.AssignInstance(c.Request.Context(), orgID, c.Param("id"), assignee); err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAlertAssigned, "alert_instance", c.Param("id"),
		"Assigned alert instance "+c.Param("id")+" to "+assignee, nil)
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// Unassign handles DELETE /v1/alerts/instances/:id/assign.
// @Summary      Unassign an alert instance
// @Description  Clears instance ownership
// @Tags         alerts
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "instance ID"
// @Success      200  {object}  openapi.SuccessResult  "unassigned"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input / not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/instances/{id}/assign [delete]
func (h *Handler) Unassign(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.AssignInstance(c.Request.Context(), orgID, c.Param("id"), ""); err != nil {
		h.writeServiceError(c, err)
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionAlertUnassigned, "alert_instance", c.Param("id"),
		"Unassigned alert instance "+c.Param("id"), nil)
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// HistoryExport handles GET /v1/alerts/history/export.
// @Summary      Export alert history
// @Description  Exports transition history as CSV (default) or JSON
// @Tags         alerts
// @Produce      text/csv
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        format  query  string  false  "csv (default) or json"
// @Param        rule_id  query  string  false  "rule ID filter"
// @Param        limit  query  int  false  "event limit (default 200)"
// @Success      200  {string}  string  "CSV or JSON history"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /alerts/history/export [get]
func (h *Handler) HistoryExport(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	limit := 0
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	events, err := h.service.History(c.Request.Context(), orgID, c.Query("rule_id"), limit)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to load alert history"))
		return
	}
	if c.DefaultQuery("format", "csv") == "json" {
		items := make([]openapi.AlertHistoryEvent, 0, len(events))
		for _, evt := range events {
			items = append(items, historyEventJSON(evt))
		}
		c.JSON(http.StatusOK, openapi.AlertHistoryResult{Events: items})
		return
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{"time", "rule_id", "rule_name", "severity", "labels", "from_state", "to_state", "value", "reason"})
	for _, evt := range events {
		_ = writer.Write([]string{
			time.UnixMilli(evt.CreatedAt).UTC().Format(time.RFC3339),
			evt.RuleID,
			evt.RuleName,
			string(evt.Severity.Effective()),
			csvLabels(evt.Labels),
			string(evt.FromState),
			string(evt.ToState),
			strconv.FormatFloat(evt.Value, 'f', -1, 64),
			evt.Reason,
		})
	}
	writer.Flush()
	c.Header("Content-Disposition", `attachment; filename="alert-history.csv"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}

func csvLabels(labels map[string]string) string {
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := ""
	for i, key := range keys {
		if i > 0 {
			out += ";"
		}
		out += key + "=" + labels[key]
	}
	return out
}

func historyEventJSON(evt *alert.Event) openapi.AlertHistoryEvent {
	return openapi.AlertHistoryEvent{
		ID:        evt.ID,
		RuleID:    evt.RuleID,
		RuleName:  evt.RuleName,
		Severity:  string(evt.Severity.Effective()),
		Reason:    evt.Reason,
		Labels:    emptyStringMap(evt.Labels),
		FromState: string(evt.FromState),
		ToState:   string(evt.ToState),
		Value:     evt.Value,
		CreatedAt: evt.CreatedAt,
	}
}

func instanceEntryJSON(entry alertapp.InstanceEntry) openapi.AlertInstanceEntry {
	return openapi.AlertInstanceEntry{
		ID:             entry.ID,
		RuleID:         entry.RuleID,
		RuleName:       entry.RuleName,
		Severity:       string(entry.Severity),
		Labels:         emptyStringMap(entry.Labels),
		DeviceID:       entry.DeviceID,
		State:          string(entry.State),
		Value:          entry.Value,
		Since:          millis(entry.Since),
		EvaluatedAt:    millis(entry.EvaluatedAt),
		AcknowledgedAt: millis(entry.AcknowledgedAt),
		AcknowledgedBy: entry.AcknowledgedBy,
		AssignedAt:     millis(entry.AssignedAt),
		AssignedTo:     entry.AssignedTo,
		SilencedUntil:  millis(entry.SilencedUntil),
	}
}

func silenceJSON(silence *alert.Silence) openapi.AlertSilence {
	return openapi.AlertSilence{
		ID:         silence.ID,
		RuleID:     silence.RuleID,
		LabelsHash: silence.LabelsHash,
		Reason:     silence.Reason,
		CreatedBy:  silence.CreatedBy,
		StartsAt:   millis(silence.StartsAt),
		EndsAt:     millis(silence.EndsAt),
		CreatedAt:  millis(silence.CreatedAt),
	}
}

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

// Preview handles POST /v1/alerts/preview.
// @Summary      Preview an alert rule
// @Description  Evaluates a rule against current metrics without persisting state or history
// @Tags         alerts
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.AlertRuleRequest  true  "rule definition"
// @Success      200  {object}  openapi.AlertPreviewResult  "preview series"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid rule"
// @Failure      500  {object}  openapi.ErrorResponse  "evaluation failed"
// @Router       /alerts/preview [post]
func (h *Handler) Preview(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	var req ruleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	in := req.toInput(orgID)
	rule := &alert.Rule{
		ID: "preview", OrgID: orgID, Name: in.Name, Metric: in.Metric,
		Condition: in.Condition, Threshold: in.Threshold, ForSeconds: in.ForSeconds,
		NotifyIntervalSeconds: in.NotifyIntervalSeconds, OnNoData: in.OnNoData,
		OnError: in.OnError, Severity: in.Severity.Effective(), GroupBy: in.GroupBy,
		Labels: in.Labels, Annotations: in.Annotations, Enabled: in.Enabled,
	}
	if err := rule.Validate(); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
		return
	}
	result := h.evaluator.Preview(c.Request.Context(), rule, time.Now())
	series := make([]openapi.AlertPreviewSeries, 0, len(result.Series))
	for _, item := range result.Series {
		series = append(series, openapi.AlertPreviewSeries{
			Labels: item.Labels, Value: item.Value, Breached: item.Breached, NoData: item.NoData,
		})
	}
	c.JSON(http.StatusOK, openapi.AlertPreviewResult{
		Series: series, Error: result.Err, EvaluatedAt: millis(result.EvaluatedAt),
	})
}

func (h *Handler) writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, alertapp.ErrRuleNotFound):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "alert rule not found"))
	case errors.Is(err, alertapp.ErrInvalidRule), errors.Is(err, alertapp.ErrRuleInUse),
		errors.Is(err, alertapp.ErrInvalidSilence):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
	case errors.Is(err, alertapp.ErrInstanceNotFound), errors.Is(err, alertapp.ErrSilenceNotFound):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, err.Error()))
	default:
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "alert rule operation failed"))
	}
}
