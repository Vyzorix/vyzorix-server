package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/anomaly"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// anomalyFindingJSON maps one stored finding to its wire shape.
func anomalyFindingJSON(finding anomaly.Finding) openapi.AnomalyFinding {
	out := openapi.AnomalyFinding{
		ID: finding.ID, Type: finding.Type, Severity: finding.Severity, ActorUserID: finding.ActorUserID,
		ResourceID: finding.ResourceID, Detail: finding.Detail, Count: finding.Count,
		FirstAt: finding.FirstAt.UnixMilli(), LastAt: finding.LastAt.UnixMilli(),
		AcknowledgedBy: finding.AcknowledgedBy, AcknowledgedNote: finding.AcknowledgedNote,
	}
	if finding.AcknowledgedAt != nil {
		acknowledgedAt := finding.AcknowledgedAt.UnixMilli()
		out.AcknowledgedAt = &acknowledgedAt
	}

	return out
}

// requireAnomalyAdmin refuses guests and non-administrators: the findings name
// administrators and the devices they touched.
func (s *Server) requireAnomalyAdmin(c *gin.Context, orgID string) bool {
	if resolved := middleware.GetOrganizationID(c); resolved != "" && resolved != orgID {
		responses.RespondStructured(c, http.StatusForbidden, "organization does not match the authenticated credential")
		return false
	}
	if middleware.IsGuest(c) {
		responses.RespondStructured(c, http.StatusForbidden, "guest members cannot scan for anomalies")
		return false
	}
	if membership := middleware.GetMembership(c); membership == nil || !membership.Role.IsAdmin() {
		responses.RespondStructured(c, http.StatusForbidden, "administrator role required")
		return false
	}

	return true
}

// scanAnomalies handles GET /v1/organizations/:id/anomalies.
// @Summary      Scan for anomalies
// @Description  Runs the export, access, unmask and rapid-login rules over a window and returns the findings. The scan is advisory: it never blocks anything. An acknowledged finding is omitted unless include_acknowledged=true.
// @Tags         permissions
// @Produce      json
// @Param        id                    path   string  true   "organization ID"
// @Param        window_hours          query  int     false  "hours to scan, default the organisation's window"
// @Param        include_acknowledged  query  bool    false  "include findings marked as expected"
// @Success      200  {object}  openapi.AnomalyScanResult  "findings"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      503  {object}  openapi.ErrorResponse  "anomaly detection is not configured"
// @Router       /organizations/{id}/anomalies [get]
func (s *Server) scanAnomalies(c *gin.Context) {
	orgID := c.Param("id")
	if !s.requireAnomalyAdmin(c, orgID) {
		return
	}
	if s.Anomalies == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "anomaly detection is not configured")
		return
	}

	window := time.Duration(0)
	if raw := c.Query("window_hours"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 720 {
			window = time.Duration(parsed) * time.Hour
		}
	}

	findings, err := s.Anomalies.Scan(c.Request.Context(), orgID, window)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to run the anomaly scan")
		return
	}

	includeAcknowledged := c.Query("include_acknowledged") == "1" || strings.EqualFold(c.Query("include_acknowledged"), "true")
	out := make([]openapi.AnomalyFinding, 0, len(findings))
	for _, finding := range findings {
		if finding.Acknowledged() && !includeAcknowledged {
			continue
		}
		out = append(out, anomalyFindingJSON(finding))
	}

	c.JSON(http.StatusOK, openapi.AnomalyScanResult{Findings: out})
}

// listAnomalyFindings handles GET /v1/organizations/:id/anomalies/findings.
// @Summary      List stored anomaly findings
// @Description  Returns the findings the scans have stored, newest first, so an administrator can review or un-acknowledge one after the activity stopped.
// @Tags         permissions
// @Produce      json
// @Param        id                    path   string  true   "organization ID"
// @Param        include_acknowledged  query  bool    false  "include findings marked as expected"
// @Success      200  {object}  openapi.AnomalyScanResult  "findings"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      503  {object}  openapi.ErrorResponse  "anomaly detection is not configured"
// @Router       /organizations/{id}/anomalies/findings [get]
func (s *Server) listAnomalyFindings(c *gin.Context) {
	orgID := c.Param("id")
	if !s.requireAnomalyAdmin(c, orgID) {
		return
	}
	if s.Anomalies == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "anomaly detection is not configured")
		return
	}

	includeAcknowledged := c.Query("include_acknowledged") == "1" || strings.EqualFold(c.Query("include_acknowledged"), "true")
	findings, err := s.Anomalies.Findings(c.Request.Context(), orgID, includeAcknowledged, 200)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the findings")
		return
	}

	out := make([]openapi.AnomalyFinding, len(findings))
	for i, finding := range findings {
		out[i] = anomalyFindingJSON(finding)
	}
	c.JSON(http.StatusOK, openapi.AnomalyScanResult{Findings: out})
}

// acknowledgeAnomaly handles POST /v1/organizations/:id/anomalies/:findingId/acknowledge.
// @Summary      Mark an anomaly as expected
// @Description  Suppresses the finding's notices and hides it from the default list until it is un-acknowledged. The finding is still stored.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id         path  string  true   "organization ID"
// @Param        findingId  path  string  true   "finding ID"
// @Param        body       body  openapi.AnomalyAcknowledgeRequest  false  "why it is expected"
// @Success      200  {object}  openapi.SuccessResult  "acknowledged"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      404  {object}  openapi.ErrorResponse  "finding not found"
// @Router       /organizations/{id}/anomalies/{findingId}/acknowledge [post]
func (s *Server) acknowledgeAnomaly(c *gin.Context) {
	orgID := c.Param("id")
	if !s.requireAnomalyAdmin(c, orgID) {
		return
	}
	user := middleware.GetUserFromContext(c)
	findingID := c.Param("findingId")
	if user == nil || findingID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "finding id is required")
		return
	}
	if s.Anomalies == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "anomaly detection is not configured")
		return
	}

	var body openapi.AnomalyAcknowledgeRequest
	_ = c.ShouldBindJSON(&body)

	acknowledged, err := s.Anomalies.Acknowledge(c.Request.Context(), orgID, findingID, user.ID, body.Note)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to acknowledge the finding")
		return
	}
	if !acknowledged {
		responses.RespondStructured(c, http.StatusNotFound, "finding not found")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "anomaly_acknowledged", "anomaly_finding", findingID,
			c.ClientIP(), map[string]string{"note": body.Note})
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// unacknowledgeAnomaly handles DELETE /v1/organizations/:id/anomalies/:findingId/acknowledge.
// @Summary      Re-open an anomaly
// @Description  Clears the expected mark, so the finding is reported and listed again.
// @Tags         permissions
// @Produce      json
// @Param        id         path  string  true  "organization ID"
// @Param        findingId  path  string  true  "finding ID"
// @Success      200  {object}  openapi.SuccessResult  "re-opened"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      404  {object}  openapi.ErrorResponse  "finding not found"
// @Router       /organizations/{id}/anomalies/{findingId}/acknowledge [delete]
func (s *Server) unacknowledgeAnomaly(c *gin.Context) {
	orgID := c.Param("id")
	if !s.requireAnomalyAdmin(c, orgID) {
		return
	}
	user := middleware.GetUserFromContext(c)
	findingID := c.Param("findingId")
	if user == nil || findingID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "finding id is required")
		return
	}
	if s.Anomalies == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "anomaly detection is not configured")
		return
	}

	unacknowledged, err := s.Anomalies.Unacknowledge(c.Request.Context(), orgID, findingID)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to re-open the finding")
		return
	}
	if !unacknowledged {
		responses.RespondStructured(c, http.StatusNotFound, "finding not found")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "anomaly_unacknowledged", "anomaly_finding", findingID, c.ClientIP(), nil)
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}
