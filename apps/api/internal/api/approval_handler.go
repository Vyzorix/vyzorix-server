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
	approvalapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/approval"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/approval"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

func approvalEntry(request *approval.Request) openapi.SensitiveActionApprovalEntry {
	entry := openapi.SensitiveActionApprovalEntry{
		ID: request.ID, Action: request.Action, ResourceID: request.ResourceID,
		Reason: request.Reason, Status: request.Status, RequestedBy: request.RequestedBy,
		ApprovedBy: request.ApprovedBy, CreatedAt: request.CreatedAt.UnixMilli(),
		ExpiresAt: request.ExpiresAt.UnixMilli(),
	}
	if request.ApprovedAt != nil {
		approvedAt := request.ApprovedAt.UnixMilli()
		entry.ApprovedAt = &approvedAt
	}
	if request.ConsumedAt != nil {
		consumedAt := request.ConsumedAt.UnixMilli()
		entry.ConsumedAt = &consumedAt
	}

	return entry
}

// requireApprovalAdmin refuses guests and non-administrators. The approval queue
// is an accountability surface, like the audit trail.
func (s *Server) requireApprovalAdmin(c *gin.Context) bool {
	if middleware.IsGuest(c) {
		responses.RespondStructured(c, http.StatusForbidden, "guest members cannot manage approvals")
		return false
	}
	if membership := middleware.GetMembership(c); membership == nil || !membership.Role.IsAdmin() {
		responses.RespondStructured(c, http.StatusForbidden, "administrator role required")
		return false
	}

	return true
}

// createApproval handles POST /v1/organizations/:id/approvals.
// @Summary      Request approval for a sensitive action
// @Description  Asks a second administrator to approve one terminal or secret action on one device.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id    path  string  true  "organization ID"
// @Param        body  body  openapi.SensitiveActionApprovalRequest  true  "action, device and reason"
// @Success      201  {object}  openapi.SensitiveActionApprovalEntry  "pending approval"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid action or reason"
// @Failure      503  {object}  openapi.ErrorResponse  "approvals are not configured"
// @Router       /organizations/{id}/approvals [post]
func (s *Server) createApproval(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	orgID := c.Param("id")
	if orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id is required")
		return
	}
	if resolved := middleware.GetOrganizationID(c); resolved != "" && resolved != orgID {
		responses.RespondStructured(c, http.StatusForbidden, "organization does not match the authenticated credential")
		return
	}
	if s.Approvals == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "approvals are not configured")
		return
	}

	var body openapi.SensitiveActionApprovalRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")
		return
	}

	request, err := s.Approvals.Request(c.Request.Context(), orgID, user.ID,
		strings.TrimSpace(body.Action), strings.TrimSpace(body.ResourceID), body.Reason)
	if err != nil {
		switch {
		case errors.Is(err, approval.ErrActionInvalid), errors.Is(err, approval.ErrReasonShort):
			responses.RespondStructured(c, http.StatusBadRequest, err.Error())
		default:
			responses.RespondStructured(c, http.StatusInternalServerError, "failed to record the approval request")
		}

		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "sensitive_approval_requested", "approval",
			request.ID, c.ClientIP(), map[string]string{"action": request.Action, "device": request.ResourceID})
	}

	// Tell the other administrators there is something to approve. A request the
	// requester never announced is a request nobody acts on.
	if s.Notifications != nil && s.memberHandler != nil {
		admins, adminErr := s.memberHandler.AdminUserIDs(c.Request.Context(), orgID)
		if adminErr == nil {
			body := fmt.Sprintf("%s needs approval for %s on %s: %s",
				user.Name, request.Action, request.ResourceID, request.Reason)
			for _, admin := range admins {
				if admin == user.ID {
					continue
				}
				_ = s.Notifications.SendNotification(c.Request.Context(), notification.EventData{
					Timestamp: time.Now(), UserID: admin, OrganizationID: orgID,
					EventType: notification.EventTypeApprovalRequested,
					AlertType: "Approval requested", ErrorMessage: body,
				})
			}
		}
	}

	c.JSON(http.StatusCreated, approvalEntry(request))
}

// listApprovals handles GET /v1/organizations/:id/approvals.
// @Summary      List sensitive-action approvals
// @Description  Returns the organisation's approval requests, newest first, optionally filtered by status.
// @Tags         permissions
// @Produce      json
// @Param        id      path   string  true   "organization ID"
// @Param        status  query  string  false  "pending, approved, rejected or consumed"
// @Success      200  {object}  openapi.SensitiveActionApprovalListResult  "approvals"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      503  {object}  openapi.ErrorResponse  "approvals are not configured"
// @Router       /organizations/{id}/approvals [get]
func (s *Server) listApprovals(c *gin.Context) {
	if !s.requireApprovalAdmin(c) {
		return
	}
	orgID := c.Param("id")
	if s.Approvals == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "approvals are not configured")
		return
	}

	requests, err := s.Approvals.List(c.Request.Context(), orgID, strings.TrimSpace(c.Query("status")), 200)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the approvals")
		return
	}

	out := make([]openapi.SensitiveActionApprovalEntry, len(requests))
	for i, request := range requests {
		out[i] = approvalEntry(request)
	}
	c.JSON(http.StatusOK, openapi.SensitiveActionApprovalListResult{Approvals: out})
}

// approveApproval handles POST /v1/organizations/:id/approvals/:approvalId/approve.
// @Summary      Approve a sensitive action
// @Description  Approves a pending request. The approver must be a different administrator from the requester.
// @Tags         permissions
// @Produce      json
// @Param        id          path  string  true  "organization ID"
// @Param        approvalId  path  string  true  "approval ID"
// @Success      200  {object}  openapi.SuccessResult  "approved"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required or self-approval"
// @Failure      409  {object}  openapi.ErrorResponse  "not pending"
// @Router       /organizations/{id}/approvals/{approvalId}/approve [post]
func (s *Server) approveApproval(c *gin.Context) {
	if !s.requireApprovalAdmin(c) {
		return
	}
	user := middleware.GetUserFromContext(c)
	orgID := c.Param("id")
	approvalID := c.Param("approvalId")
	if user == nil || orgID == "" || approvalID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id and approval id are required")
		return
	}
	if s.Approvals == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "approvals are not configured")
		return
	}

	request, _ := s.Approvals.Find(c.Request.Context(), approvalID)

	if err := s.Approvals.Approve(c.Request.Context(), orgID, approvalID, user.ID); err != nil {
		switch {
		case errors.Is(err, approval.ErrSelfApproval):
			responses.RespondStructured(c, http.StatusForbidden, "a different administrator must approve your own request")
		case errors.Is(err, approval.ErrNotPending):
			responses.RespondStructured(c, http.StatusConflict, "the approval is not pending")
		default:
			responses.RespondStructured(c, http.StatusInternalServerError, "failed to approve the request")
		}

		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "sensitive_approval_approved", "approval",
			approvalID, c.ClientIP(), nil)
	}
	s.notifyApprovalResolved(c.Request.Context(), orgID, request, "approved", user.Name)
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// rejectApproval handles POST /v1/organizations/:id/approvals/:approvalId/reject.
// @Summary      Reject a sensitive action
// @Description  Closes a pending approval request without granting anything.
// @Tags         permissions
// @Produce      json
// @Param        id          path  string  true  "organization ID"
// @Param        approvalId  path  string  true  "approval ID"
// @Success      200  {object}  openapi.SuccessResult  "rejected"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      409  {object}  openapi.ErrorResponse  "not pending"
// @Router       /organizations/{id}/approvals/{approvalId}/reject [post]
func (s *Server) rejectApproval(c *gin.Context) {
	if !s.requireApprovalAdmin(c) {
		return
	}
	user := middleware.GetUserFromContext(c)
	orgID := c.Param("id")
	approvalID := c.Param("approvalId")
	if user == nil || orgID == "" || approvalID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id and approval id are required")
		return
	}
	if s.Approvals == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "approvals are not configured")
		return
	}

	request, _ := s.Approvals.Find(c.Request.Context(), approvalID)

	if err := s.Approvals.Reject(c.Request.Context(), orgID, approvalID, user.ID); err != nil {
		if errors.Is(err, approvalapp.ErrRepositoryMissing) || errors.Is(err, approval.ErrNotPending) {
			responses.RespondStructured(c, http.StatusConflict, "the approval is not pending")
			return
		}
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to reject the request")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "sensitive_approval_rejected", "approval",
			approvalID, c.ClientIP(), nil)
	}
	s.notifyApprovalResolved(c.Request.Context(), orgID, request, "rejected", user.Name)
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// terminalApprovalStatus handles GET /v1/dashboard/device/:imei/terminal/approval.
// @Summary      Terminal approval status
// @Description  Reports whether opening a terminal needs a second administrator's approval and lists the caller's usable approvals for this device. It never consumes one.
// @Tags         devices
// @Produce      json
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.TerminalApprovalStatus  "approval status"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      503  {object}  openapi.ErrorResponse  "approvals are not configured"
// @Router       /dashboard/device/{imei}/terminal/approval [get]
func (s *Server) terminalApprovalStatus(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	orgID := middleware.GetOrganizationID(c)
	deviceID := c.Param("imei")
	if !s.sensitiveApprovalRequired(c, orgID, approval.ActionTerminal) {
		c.JSON(http.StatusOK, openapi.TerminalApprovalStatus{Required: false, Approvals: []openapi.SensitiveActionApprovalEntry{}})
		return
	}
	if s.Approvals == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "approvals are not configured")
		return
	}

	requests, err := s.Approvals.List(c.Request.Context(), orgID, approval.StatusApproved, 200)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the approvals")
		return
	}
	now := time.Now()
	out := make([]openapi.SensitiveActionApprovalEntry, 0, len(requests))
	for _, request := range requests {
		if request.RequestedBy != user.ID || request.Action != approval.ActionTerminal ||
			(request.ResourceID != "" && request.ResourceID != deviceID) ||
			request.ConsumedAt != nil || !now.Before(request.ExpiresAt) {
			continue
		}
		out = append(out, approvalEntry(request))
	}

	c.JSON(http.StatusOK, openapi.TerminalApprovalStatus{Required: true, Approvals: out})
}

// notifyApprovalResolved tells the requester the decision, so they do not have
// to re-check the queue or the Audit tab. A failed send is not a failed
// decision: the row and the audit entry are the record.
func (s *Server) notifyApprovalResolved(ctx context.Context, orgID string, request *approval.Request, status, approverName string) {
	if s.Notifications == nil || request == nil || request.RequestedBy == "" {
		return
	}
	body := fmt.Sprintf("Your approval request for %s on %s was %s by %s.",
		request.Action, request.ResourceID, status, approverName)
	_ = s.Notifications.SendNotification(ctx, notification.EventData{
		Timestamp: time.Now(), UserID: request.RequestedBy, OrganizationID: orgID,
		EventType: notification.EventTypeApprovalResolved,
		AlertType: "Approval " + status, ErrorMessage: body,
	})
}

// deploySecretApprovalStatus handles GET /v1/deploy/:imei/secrets/approval.
// @Summary      Secret approval status
// @Description  Reports whether setting or removing an app secret needs a second administrator's approval and lists the caller's usable approvals for this device. It never consumes one.
// @Tags         deploy
// @Produce      json
// @Param        imei  path  string  true  "device IMEI"
// @Success      200  {object}  openapi.TerminalApprovalStatus  "approval status"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      503  {object}  openapi.ErrorResponse  "approvals are not configured"
// @Router       /deploy/{imei}/secrets/approval [get]
func (s *Server) deploySecretApprovalStatus(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	deviceID := c.Param("imei")
	actorID := ""
	if user := middleware.GetUserFromContext(c); user != nil {
		actorID = user.ID
	} else if identity, ok := middleware.DeployCredentialFromContext(c); ok {
		actorID = identity.CreatedBy
	}
	if actorID == "" {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if !s.sensitiveApprovalRequired(c, orgID, approval.ActionSecrets) {
		c.JSON(http.StatusOK, openapi.TerminalApprovalStatus{Required: false, Approvals: []openapi.SensitiveActionApprovalEntry{}})
		return
	}
	if s.Approvals == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "approvals are not configured")
		return
	}

	requests, err := s.Approvals.List(c.Request.Context(), orgID, approval.StatusApproved, 200)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the approvals")
		return
	}
	now := time.Now()
	out := make([]openapi.SensitiveActionApprovalEntry, 0, len(requests))
	for _, request := range requests {
		if request.RequestedBy != actorID || request.Action != approval.ActionSecrets ||
			(request.ResourceID != "" && request.ResourceID != deviceID) ||
			request.ConsumedAt != nil || !now.Before(request.ExpiresAt) {
			continue
		}
		out = append(out, approvalEntry(request))
	}

	c.JSON(http.StatusOK, openapi.TerminalApprovalStatus{Required: true, Approvals: out})
}
