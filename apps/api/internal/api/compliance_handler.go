package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	compliancesvc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/compliance"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// compliancePolicySource reads the organisation's DSAR deadline.
type compliancePolicySource struct {
	policies *orgapplication.PolicyService
}

func (c compliancePolicySource) DSARSLA(ctx context.Context, orgID string) (time.Duration, error) {
	const fallback = 30 * 24 * time.Hour
	if c.policies == nil {
		return fallback, nil
	}
	resolved, err := c.policies.Effective(ctx, orgID)
	if err != nil {
		return fallback, err
	}
	if days, ok := orgapplication.PolicyInt(resolved, policy.KeyDSARSLA); ok {
		return time.Duration(days) * 24 * time.Hour, nil
	}

	return fallback, nil
}

func consentRecordJSON(record legal.ConsentRecord) openapi.ConsentRecord {
	return openapi.ConsentRecord{
		UserID: record.UserID, Kind: record.Kind, Version: record.Version,
		AcceptedAt: record.AcceptedAt.UnixMilli(), ContentHash: record.ContentHash,
	}
}

// requireComplianceAdmin refuses guests and non-administrators: the consent
// ledger and a DSAR bundle are member data reads.
func (s *Server) requireComplianceAdmin(c *gin.Context) bool {
	if middleware.IsGuest(c) {
		responses.RespondStructured(c, http.StatusForbidden, "guest members cannot use the compliance workflow")
		return false
	}
	if membership := middleware.GetMembership(c); membership == nil || !membership.Role.IsAdmin() {
		responses.RespondStructured(c, http.StatusForbidden, "administrator role required")
		return false
	}

	return true
}

// listConsents handles GET /v1/organizations/:id/compliance/consents.
// @Summary      List the consent ledger
// @Description  Returns the legal document versions the organisation's active members accepted, newest first.
// @Tags         permissions
// @Produce      json
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.ConsentRecordListResult  "consent records"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      503  {object}  openapi.ErrorResponse  "compliance workflow is not configured"
// @Router       /organizations/{id}/compliance/consents [get]
func (s *Server) listConsents(c *gin.Context) {
	if !s.requireComplianceAdmin(c) {
		return
	}
	orgID := c.Param("id")
	if s.Compliance == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "compliance workflow is not configured")
		return
	}

	records, err := s.Compliance.Consents(c.Request.Context(), orgID, 500)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the consent ledger")
		return
	}

	out := make([]openapi.ConsentRecord, len(records))
	for i, record := range records {
		out[i] = consentRecordJSON(record)
	}
	c.JSON(http.StatusOK, openapi.ConsentRecordListResult{Records: out})
}

// errDsarMemberNotFound means the DSAR named a user who is not an active member.
var errDsarMemberNotFound = errors.New("member not found")

// buildDsarBundle assembles one member's data for a data-subject request. It does
// not audit: the caller records why it asked.
func (s *Server) buildDsarBundle(ctx context.Context, orgID, userID string) (openapi.DsarBundle, error) {
	if s.Compliance == nil || s.Privacy == nil || s.memberHandler == nil {
		return openapi.DsarBundle{}, errors.New("compliance workflow is not configured")
	}

	member, err := s.memberHandler.MemberByUserID(ctx, orgID, userID)
	if err != nil {
		return openapi.DsarBundle{}, errDsarMemberNotFound
	}

	consents, err := s.Compliance.ConsentsForUser(ctx, orgID, userID)
	if err != nil {
		return openapi.DsarBundle{}, err
	}
	consentOut := make([]openapi.ConsentRecord, len(consents))
	for i, record := range consents {
		consentOut[i] = consentRecordJSON(record)
	}

	devices := []openapi.ExportedDevice{}
	if s.DeviceRepo != nil {
		if owned, listErr := s.DeviceRepo.ListByUser(ctx, userID); listErr == nil {
			for _, device := range owned {
				devices = append(devices, openapi.ExportedDevice{
					ID: device.ID, Name: device.DeviceName, Model: device.Model,
					RegisteredAt: device.RegisteredAt, Personal: device.Personal,
				})
			}
		}
	}

	sessions := []openapi.ExportedSession{}
	if s.sessionManager != nil {
		if active, listErr := s.sessionManager.ListActiveSessions(ctx, userID); listErr == nil {
			for _, sess := range active {
				sessions = append(sessions, openapi.ExportedSession{
					ID: sess.ID, CreatedAt: sess.CreatedAt.UnixMilli(),
					IPAddress: sess.IPAddress, UserAgent: sess.UserAgent,
				})
			}
		}
	}

	auditEntries := []openapi.AccessAuditEntry{}
	if s.AuditLogger != nil {
		if entries, listErr := s.AuditLogger.List(ctx, audit.Query{OrgID: orgID, UserID: userID, Limit: 200}); listErr == nil {
			for _, entry := range entries {
				auditEntries = append(auditEntries, openapi.AccessAuditEntry{
					ID: entry.ID, Message: entry.Message, CreatedAt: entry.CreatedAt.UnixMilli(),
					ActorID: entry.UserID, ActorEmail: entry.ActorEmail, ActorType: entry.ActorType,
					Action: string(entry.Action), ResourceType: entry.ResourceType, ResourceID: entry.ResourceID,
					Result: string(entry.Result), IPAddress: entry.IPAddress, OldValue: entry.OldValue,
					NewValue: entry.NewValue, Metadata: entry.Metadata, ImpersonatedBy: entry.ImpersonatedBy,
				})
			}
		}
	}

	events, err := s.Privacy.AccessLog(ctx, orgID, userID, 200)
	if err != nil {
		return openapi.DsarBundle{}, err
	}
	accessEvents := make([]openapi.PrivacyAccessEvent, len(events))
	for i, event := range events {
		accessEvents[i] = openapi.PrivacyAccessEvent{
			ID: event.ID, ActorUserID: event.ActorUserID, ActorEmail: event.ActorEmail,
			Action: string(event.Action), ResourceType: event.ResourceType, ResourceID: event.ResourceID,
			CreatedAt: event.CreatedAt.UnixMilli(),
		}
	}

	erasureRequests, err := s.Privacy.ErasureRequests(ctx, orgID, userID, 100)
	if err != nil {
		return openapi.DsarBundle{}, err
	}
	erasureOut := make([]openapi.ErasureRequestResult, len(erasureRequests))
	for i, request := range erasureRequests {
		erasureOut[i] = erasureRequestResult(request)
	}

	return openapi.DsarBundle{
		GeneratedAt: time.Now().UnixMilli(),
		Profile: openapi.ExportedProfile{
			ID: userID, Email: member.UserEmail, Name: member.UserName,
		},
		Consents: consentOut, Devices: devices, Sessions: sessions,
		AccessEvents: accessEvents, ErasureRequests: erasureOut, AuditEntries: auditEntries,
	}, nil
}

// dsarBundle handles GET /v1/organizations/:id/compliance/dsar/:userId.
// @Summary      Assemble a member's data bundle
// @Description  Returns one member's profile, consents, owned devices, active sessions, audit entries, access log and erasure requests for a data-subject request. The read is audited.
// @Tags         permissions
// @Produce      json
// @Param        id      path  string  true  "organization ID"
// @Param        userId  path  string  true  "member user ID"
// @Success      200  {object}  openapi.DsarBundle  "the member's data"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Failure      503  {object}  openapi.ErrorResponse  "compliance workflow is not configured"
// @Router       /organizations/{id}/compliance/dsar/{userId} [get]
func (s *Server) dsarBundle(c *gin.Context) {
	if !s.requireComplianceAdmin(c) {
		return
	}
	actor := middleware.GetUserFromContext(c)
	orgID := c.Param("id")
	userID := c.Param("userId")
	if actor == nil || orgID == "" || userID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id and user id are required")
		return
	}

	bundle, err := s.buildDsarBundle(c.Request.Context(), orgID, userID)
	if errors.Is(err, errDsarMemberNotFound) {
		responses.RespondStructured(c, http.StatusNotFound, "member not found")
		return
	}
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to assemble the bundle")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), actor.ID, "dsar_exported", "member", userID,
			c.ClientIP(), map[string]string{"target_user_id": userID})
	}

	c.JSON(http.StatusOK, bundle)
}

func dsarEntry(request *legal.DSARRequest) openapi.DsarRequestEntry {
	entry := openapi.DsarRequestEntry{
		ID: request.ID, UserID: request.UserID, Reason: request.Reason, Status: request.Status,
		RequestedBy: request.RequestedBy, ProcessedBy: request.ProcessedBy,
		Resolution: request.Resolution, RequestedAt: request.RequestedAt.UnixMilli(),
	}
	if request.ProcessedAt != nil {
		processedAt := request.ProcessedAt.UnixMilli()
		entry.ProcessedAt = &processedAt
	}
	if request.DueAt != nil {
		dueAt := request.DueAt.UnixMilli()
		entry.DueAt = &dueAt
	}

	return entry
}

// createDsarRequest handles POST /v1/organizations/:id/compliance/dsar.
// @Summary      Record a data-subject access request
// @Description  Records a request for one member's data bundle. An administrator fulfils or rejects it from the queue.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id    path  string  true  "organization ID"
// @Param        body  body  openapi.DsarRequestInput  true  "member and reason"
// @Success      201  {object}  openapi.DsarRequestEntry  "pending request"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid body"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      503  {object}  openapi.ErrorResponse  "compliance workflow is not configured"
// @Router       /organizations/{id}/compliance/dsar [post]
func (s *Server) createDsarRequest(c *gin.Context) {
	if !s.requireComplianceAdmin(c) {
		return
	}
	user := middleware.GetUserFromContext(c)
	orgID := c.Param("id")
	if user == nil || orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id is required")
		return
	}
	if s.Compliance == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "compliance workflow is not configured")
		return
	}

	var body openapi.DsarRequestInput
	if err := c.ShouldBindJSON(&body); err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")
		return
	}

	request, err := s.Compliance.RequestDSAR(c.Request.Context(), orgID, user.ID, body.UserID, body.Reason)
	if err != nil {
		if errors.Is(err, compliancesvc.ErrUserRequired) {
			responses.RespondStructured(c, http.StatusBadRequest, "user_id is required")
			return
		}
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to record the request")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "dsar_requested", "member", body.UserID,
			c.ClientIP(), map[string]string{"request_id": request.ID})
	}

	c.JSON(http.StatusCreated, dsarEntry(request))
}

// listDsarRequests handles GET /v1/organizations/:id/compliance/dsar.
// @Summary      List data-subject access requests
// @Description  Returns the organisation's data-subject access requests, newest first.
// @Tags         permissions
// @Produce      json
// @Param        id      path   string  true   "organization ID"
// @Param        status  query  string  false  "pending, fulfilled or rejected"
// @Success      200  {object}  openapi.DsarRequestListResult  "requests"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      503  {object}  openapi.ErrorResponse  "compliance workflow is not configured"
// @Router       /organizations/{id}/compliance/dsar [get]
func (s *Server) listDsarRequests(c *gin.Context) {
	if !s.requireComplianceAdmin(c) {
		return
	}
	orgID := c.Param("id")
	if s.Compliance == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "compliance workflow is not configured")
		return
	}

	requests, err := s.Compliance.DSARRequests(c.Request.Context(), orgID, strings.TrimSpace(c.Query("status")), 200)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the requests")
		return
	}

	out := make([]openapi.DsarRequestEntry, len(requests))
	for i, request := range requests {
		out[i] = dsarEntry(request)
	}
	c.JSON(http.StatusOK, openapi.DsarRequestListResult{Requests: out})
}

// fulfilDsarRequest handles POST /v1/organizations/:id/compliance/dsar/:requestId/fulfil.
// @Summary      Fulfil a data-subject access request
// @Description  Closes a pending request and returns the member's data bundle. The read is audited.
// @Tags         permissions
// @Produce      json
// @Param        id         path  string  true  "organization ID"
// @Param        requestId  path  string  true  "request ID"
// @Success      200  {object}  openapi.DsarBundle  "the member's data"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      409  {object}  openapi.ErrorResponse  "request is not pending"
// @Router       /organizations/{id}/compliance/dsar/{requestId}/fulfil [post]
func (s *Server) fulfilDsarRequest(c *gin.Context) {
	if !s.requireComplianceAdmin(c) {
		return
	}
	user := middleware.GetUserFromContext(c)
	orgID := c.Param("id")
	requestID := c.Param("requestId")
	if user == nil || orgID == "" || requestID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id and request id are required")
		return
	}
	if s.Compliance == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "compliance workflow is not configured")
		return
	}

	request, resolved, err := s.Compliance.ResolveDSAR(c.Request.Context(), orgID, requestID, user.ID, legal.DSARFulfilled, "")
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to fulfil the request")
		return
	}
	if !resolved || request == nil {
		responses.RespondStructured(c, http.StatusConflict, "request is not pending")
		return
	}

	bundle, err := s.buildDsarBundle(c.Request.Context(), orgID, request.UserID)
	if errors.Is(err, errDsarMemberNotFound) {
		responses.RespondStructured(c, http.StatusNotFound, "member not found")
		return
	}
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to assemble the bundle")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "dsar_fulfilled", "member", request.UserID,
			c.ClientIP(), map[string]string{"request_id": request.ID})
	}
	s.notifyDSARResolved(c.Request.Context(), orgID, request, "fulfilled", "")

	c.JSON(http.StatusOK, bundle)
}

// rejectDsarRequest handles POST /v1/organizations/:id/compliance/dsar/:requestId/reject.
// @Summary      Reject a data-subject access request
// @Description  Closes a pending request with a resolution and no bundle.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id         path  string  true  "organization ID"
// @Param        requestId  path  string  true  "request ID"
// @Param        body       body  openapi.RejectDsarRequest  false  "why it was rejected"
// @Success      200  {object}  openapi.SuccessResult  "rejected"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      409  {object}  openapi.ErrorResponse  "request is not pending"
// @Router       /organizations/{id}/compliance/dsar/{requestId}/reject [post]
func (s *Server) rejectDsarRequest(c *gin.Context) {
	if !s.requireComplianceAdmin(c) {
		return
	}
	user := middleware.GetUserFromContext(c)
	orgID := c.Param("id")
	requestID := c.Param("requestId")
	if user == nil || orgID == "" || requestID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id and request id are required")
		return
	}
	if s.Compliance == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "compliance workflow is not configured")
		return
	}

	var body openapi.RejectDsarRequest
	_ = c.ShouldBindJSON(&body)

	request, resolved, err := s.Compliance.ResolveDSAR(c.Request.Context(), orgID, requestID, user.ID, legal.DSARRejected, body.Resolution)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to reject the request")
		return
	}
	if !resolved {
		responses.RespondStructured(c, http.StatusConflict, "request is not pending")
		return
	}

	if s.AuditLogger != nil && request != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "dsar_rejected", "member", request.UserID,
			c.ClientIP(), map[string]string{"request_id": request.ID, "resolution": body.Resolution})
	}
	if request != nil {
		s.notifyDSARResolved(c.Request.Context(), orgID, request, "rejected", body.Resolution)
	}

	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// notifyDSARResolved tells the subject the decision, so they do not have to
// re-check the list. A failed send is not a failed resolution: the request row
// and the audit entry are the record.
func (s *Server) notifyDSARResolved(ctx context.Context, orgID string, request *legal.DSARRequest, status, resolution string) {
	if s.Notifications == nil || request == nil || request.UserID == "" {
		return
	}
	body := fmt.Sprintf("Your data-subject request was %s.", status)
	if resolution != "" {
		body += " " + resolution
	}
	_ = s.Notifications.SendNotification(ctx, notification.EventData{
		Timestamp: time.Now(), UserID: request.UserID, OrganizationID: orgID,
		EventType: notification.EventTypeDSARResolved,
		AlertType: "Data-subject request " + status, ErrorMessage: body,
	})
}
