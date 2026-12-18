package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

var (
	_ openapi.PrivacyResult
	_ openapi.PrivacyUpdateRequest
	_ openapi.PrivacyAccessResult
)

func privacyResult(settings privacy.Settings, policy privacy.Policy, dndActive bool) openapi.PrivacyResult {
	return openapi.PrivacyResult{
		Settings: openapi.PrivacySettings{
			HideIP:           settings.HideIP,
			HideLastSeen:     settings.HideLastSeen,
			HideActiveStatus: settings.HideActiveStatus,
			HideFromAudit:    settings.HideFromAudit,
			HideEmail:        settings.HideEmail,
			HideAvatar:       settings.HideAvatar,
			HideRole:         settings.HideRole,
			HideJoinedAt:     settings.HideJoinedAt,
			HideLocation:     settings.HideLocation,
			HideTerminal:     settings.HideTerminal,
			HideApps:         settings.HideApps,
			InvisibleUntil:   settings.InvisibleUntil,
			Status: openapi.PrivacyStatus{
				Text: settings.Status.Text, Emoji: settings.Status.Emoji, Until: settings.Status.Until,
			},
			Contact: openapi.PrivacyContact{
				DmPolicy: settings.Contact.DMPolicy, MentionPolicy: settings.Contact.MentionPolicy,
				AllowList:                settings.Contact.AllowList,
				MuteMentionsOutsideHours: settings.Contact.MuteMentionsOutsideHours,
			},
			Dnd: openapi.PrivacyDND{
				Enabled:     settings.DND.Enabled,
				StartMinute: settings.DND.StartMinute,
				EndMinute:   settings.DND.EndMinute,
				Days:        settings.DND.Days,
				Timezone:    settings.DND.Timezone,
				Channels:    settings.DND.Channels,
			},
		},
		Policy: openapi.PrivacyPolicy{
			MemberPrivacyOverrides: policy.AllowMemberOverrides,
			PresenceVisibility:     policy.PresenceVisibility,
			PresenceAllowList:      policy.PresenceAllowList,
			RedactMemberIps:        policy.RedactMemberIPs,
			RedactMemberEmails:     policy.RedactMemberEmails,
			RedactMemberLocations:  policy.RedactMemberLocations,
			RedactMemberTerminal:   policy.RedactMemberTerminal,
			RedactMemberApps:       policy.RedactMemberApps,
			HonourAuditHiding:      policy.HonourAuditHiding,
		},
		DndActive: dndActive,
		Invisible: settings.InvisibleAt(time.Now()),
	}
}

func applyPrivacyPatch(current privacy.Settings, patch openapi.PrivacySettingsPatch) privacy.Settings {
	if patch.HideIP != nil {
		current.HideIP = *patch.HideIP
	}
	if patch.HideLastSeen != nil {
		current.HideLastSeen = *patch.HideLastSeen
	}
	if patch.HideActiveStatus != nil {
		current.HideActiveStatus = *patch.HideActiveStatus
	}
	if patch.HideFromAudit != nil {
		current.HideFromAudit = *patch.HideFromAudit
	}
	if patch.HideEmail != nil {
		current.HideEmail = *patch.HideEmail
	}
	if patch.HideAvatar != nil {
		current.HideAvatar = *patch.HideAvatar
	}
	if patch.HideRole != nil {
		current.HideRole = *patch.HideRole
	}
	if patch.HideJoinedAt != nil {
		current.HideJoinedAt = *patch.HideJoinedAt
	}
	if patch.HideLocation != nil {
		current.HideLocation = *patch.HideLocation
	}
	if patch.HideTerminal != nil {
		current.HideTerminal = *patch.HideTerminal
	}
	if patch.HideApps != nil {
		current.HideApps = *patch.HideApps
	}
	if patch.InvisibleUntil != nil {
		current.InvisibleUntil = *patch.InvisibleUntil
	}
	if patch.Status != nil {
		if patch.Status.Text != nil {
			current.Status.Text = *patch.Status.Text
		}
		if patch.Status.Emoji != nil {
			current.Status.Emoji = *patch.Status.Emoji
		}
		if patch.Status.Until != nil {
			current.Status.Until = *patch.Status.Until
		}
	}
	if patch.Contact != nil {
		if patch.Contact.DmPolicy != nil {
			current.Contact.DMPolicy = *patch.Contact.DmPolicy
		}
		if patch.Contact.MentionPolicy != nil {
			current.Contact.MentionPolicy = *patch.Contact.MentionPolicy
		}
		if patch.Contact.AllowList != nil {
			current.Contact.AllowList = *patch.Contact.AllowList
		}
		if patch.Contact.MuteMentionsOutsideHours != nil {
			current.Contact.MuteMentionsOutsideHours = *patch.Contact.MuteMentionsOutsideHours
		}
	}

	if patch.Dnd != nil {
		if patch.Dnd.Enabled != nil {
			current.DND.Enabled = *patch.Dnd.Enabled
		}
		if patch.Dnd.StartMinute != nil {
			current.DND.StartMinute = *patch.Dnd.StartMinute
		}
		if patch.Dnd.EndMinute != nil {
			current.DND.EndMinute = *patch.Dnd.EndMinute
		}
		if patch.Dnd.Days != nil {
			current.DND.Days = *patch.Dnd.Days
		}
		if patch.Dnd.Timezone != nil {
			current.DND.Timezone = *patch.Dnd.Timezone
		}

		if patch.Dnd.Channels != nil {
			current.DND.Channels = *patch.Dnd.Channels
		}
	}

	return current.Normalise()
}

// getMyPrivacy handles GET /v1/me/privacy.
// @Summary      Get my privacy settings
// @Description  Returns the member's privacy settings, the organisation policy that bounds them, and whether do-not-disturb is active.
// @Tags         settings
// @Produce      json
// @Success      200  {object}  openapi.PrivacyResult  "privacy settings"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to read privacy settings"
// @Failure      503  {object}  openapi.ErrorResponse  "privacy settings are not configured"
// @Router       /me/privacy [get]
func (s *Server) getMyPrivacy(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.Privacy == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	orgID := middleware.GetOrganizationID(c)
	settings, policy, dndActive, err := s.Privacy.Effective(c.Request.Context(), orgID, user.ID)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read privacy settings")
		return
	}

	c.JSON(http.StatusOK, privacyResult(settings, policy, dndActive))
}

// updateMyPrivacy handles PATCH /v1/me/privacy.
// @Summary      Update my privacy settings
// @Description  Applies a partial update to the member's privacy settings. Unknown fields, invalid timezones, minutes and days are rejected.
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.PrivacyUpdateRequest  true  "privacy settings"
// @Success      200  {object}  openapi.PrivacyResult  "updated privacy settings"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request body or value"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "privacy overrides are disabled"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to update privacy settings"
// @Failure      503  {object}  openapi.ErrorResponse  "privacy settings are not configured"
// @Router       /me/privacy [patch]
func (s *Server) updateMyPrivacy(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.Privacy == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	var req openapi.PrivacyUpdateRequest
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")
		return
	}

	orgID := middleware.GetOrganizationID(c)
	current, err := s.Privacy.GetMember(c.Request.Context(), user.ID)
	if err != nil {
		respondPrivacyError(c, err)
		return
	}

	next := applyPrivacyPatch(current, req.Settings)
	_, changed, err := s.Privacy.UpdateMember(c.Request.Context(), orgID, user.ID, next)
	if err != nil {
		respondPrivacyError(c, err)
		return
	}

	if len(changed) > 0 && s.AuditLogger != nil {
		s.AuditLogger.SettingsChanged(c.Request.Context(), user.ID, "privacy", "update",
			c.ClientIP(), c.GetHeader("User-Agent"), map[string]string{"changed": strings.Join(changed, ",")})
	}

	settings, policy, dndActive, err := s.Privacy.Effective(c.Request.Context(), orgID, user.ID)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read privacy settings")
		return
	}

	c.JSON(http.StatusOK, privacyResult(settings, policy, dndActive))
}

func respondPrivacyError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, privacy.ErrValidation):
		responses.RespondStructured(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, privacyapp.ErrOverridesDisabled):
		responses.RespondStructured(c, http.StatusForbidden, "privacy overrides are disabled by organisation policy")
	case errors.Is(err, privacyapp.ErrRepositoryMissing):
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
	default:
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to update privacy settings")
	}
}

// getMyPrivacyAccess handles GET /v1/me/privacy/access.
// @Summary      Get my privacy access log
// @Description  Returns the admin views and unmask events recorded against the member's profile and devices.
// @Tags         settings
// @Produce      json
// @Success      200  {object}  openapi.PrivacyAccessResult  "access events"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to read access events"
// @Failure      503  {object}  openapi.ErrorResponse  "privacy settings are not configured"
// @Router       /me/privacy/access [get]
func (s *Server) getMyPrivacyAccess(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.Privacy == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	orgID := middleware.GetOrganizationID(c)
	events, err := s.Privacy.AccessLog(c.Request.Context(), orgID, user.ID, 100)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read access events")
		return
	}

	out := make([]openapi.PrivacyAccessEvent, len(events))
	for i, event := range events {
		out[i] = openapi.PrivacyAccessEvent{
			ID:           event.ID,
			ActorUserID:  event.ActorUserID,
			ActorEmail:   event.ActorEmail,
			Action:       string(event.Action),
			ResourceType: event.ResourceType,
			ResourceID:   event.ResourceID,
			CreatedAt:    event.CreatedAt.UnixMilli(),
		}
	}

	c.JSON(http.StatusOK, openapi.PrivacyAccessResult{Events: out})
}

// exportMyData handles POST /v1/me/privacy/export.
// @Summary      Export my personal data
// @Description  Returns the member's profile, privacy settings, access log, owned devices, sessions and recent audit entries.
// @Tags         settings
// @Produce      json
// @Success      200  {object}  openapi.PersonalDataExportResult  "personal data"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to build the export"
// @Failure      503  {object}  openapi.ErrorResponse  "privacy settings are not configured"
// @Router       /me/privacy/export [post]
func (s *Server) exportMyData(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.Privacy == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	ctx := c.Request.Context()
	orgID := middleware.GetOrganizationID(c)
	settings, policy, dndActive, err := s.Privacy.Effective(ctx, orgID, user.ID)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to build the export")
		return
	}
	events, err := s.Privacy.AccessLog(ctx, orgID, user.ID, 200)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to build the export")
		return
	}

	devices := []openapi.ExportedDevice{}
	if s.DeviceRepo != nil {
		if owned, listErr := s.DeviceRepo.ListByUser(ctx, user.ID); listErr == nil {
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
		if active, listErr := s.sessionManager.ListActiveSessions(ctx, user.ID); listErr == nil {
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
		if entries, listErr := s.AuditLogger.List(ctx, audit.Query{OrgID: orgID, UserID: user.ID, Limit: 200}); listErr == nil {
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

	accessEvents := make([]openapi.PrivacyAccessEvent, len(events))
	for i, event := range events {
		accessEvents[i] = openapi.PrivacyAccessEvent{
			ID: event.ID, ActorUserID: event.ActorUserID, ActorEmail: event.ActorEmail,
			Action: string(event.Action), ResourceType: event.ResourceType, ResourceID: event.ResourceID,
			CreatedAt: event.CreatedAt.UnixMilli(),
		}
	}

	if s.AuditLogger != nil {
		s.AuditLogger.SettingsChanged(ctx, user.ID, "privacy", "export", c.ClientIP(), c.GetHeader("User-Agent"),
			map[string]string{"devices": strconv.Itoa(len(devices)), "sessions": strconv.Itoa(len(sessions))})
	}

	c.JSON(http.StatusOK, openapi.PersonalDataExportResult{
		GeneratedAt:  time.Now().UnixMilli(),
		Profile:      openapi.ExportedProfile{ID: user.ID, Email: user.Email, Name: user.Name},
		Privacy:      privacyResult(settings, policy, dndActive),
		Devices:      devices,
		Sessions:     sessions,
		AccessEvents: accessEvents,
		AuditEntries: auditEntries,
	})
}

// requestMyErasure handles POST /v1/me/privacy/erasure.
// @Summary      Request erasure
// @Description  Records a request to erase the member's personal identifiers in the organisation.
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.ErasureRequestInput  false  "why erasure is requested"
// @Success      201  {object}  openapi.ErasureRequestResult  "request created"
// @Success      200  {object}  openapi.ErasureRequestResult  "an open request already exists"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to record the request"
// @Failure      503  {object}  openapi.ErrorResponse  "privacy settings are not configured"
// @Router       /me/privacy/erasure [post]
func (s *Server) requestMyErasure(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.Privacy == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	var body openapi.ErasureRequestInput
	_ = c.ShouldBindJSON(&body)
	reason := strings.TrimSpace(body.Reason)
	if len(reason) > 500 {
		reason = reason[:500]
	}

	request, created, err := s.Privacy.RequestErasure(c.Request.Context(), middleware.GetOrganizationID(c), user.ID, reason)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to record the request")
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
		if s.AuditLogger != nil {
			s.AuditLogger.SettingsChanged(c.Request.Context(), user.ID, "privacy", "erasure_requested",
				c.ClientIP(), c.GetHeader("User-Agent"), map[string]string{"request_id": request.ID})
		}
	}

	c.JSON(status, erasureRequestResult(request))
}

// listMyErasure handles GET /v1/me/privacy/erasure.
// @Summary      List my erasure requests
// @Description  Returns the member's erasure requests and their outcomes.
// @Tags         settings
// @Produce      json
// @Success      200  {object}  openapi.ErasureRequestListResult  "requests"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to read the requests"
// @Failure      503  {object}  openapi.ErrorResponse  "privacy settings are not configured"
// @Router       /me/privacy/erasure [get]
func (s *Server) listMyErasure(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.Privacy == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	requests, err := s.Privacy.ErasureRequests(c.Request.Context(), middleware.GetOrganizationID(c), user.ID, 100)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the requests")
		return
	}

	out := make([]openapi.ErasureRequestResult, len(requests))
	for i, request := range requests {
		out[i] = erasureRequestResult(request)
	}
	c.JSON(http.StatusOK, openapi.ErasureRequestListResult{Requests: out})
}

// listOrgErasureRequests handles GET /v1/organizations/:id/privacy/erasure-requests.
// @Summary      List erasure requests
// @Description  Returns the organisation's erasure requests for an administrator.
// @Tags         permissions
// @Produce      json
// @Param        id      path   string  true   "organization ID"
// @Param        status  query  string  false  "pending, anonymised or rejected"
// @Success      200  {object}  openapi.ErasureRequestListResult  "requests"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to read the requests"
// @Router       /organizations/{id}/privacy/erasure-requests [get]
func (s *Server) listOrgErasureRequests(c *gin.Context) {
	orgID := c.Param("id")
	if orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id is required")
		return
	}
	if resolved := middleware.GetOrganizationID(c); resolved != "" && resolved != orgID {
		responses.RespondStructured(c, http.StatusForbidden, "organization does not match the authenticated credential")
		return
	}
	if middleware.IsGuest(c) {
		responses.RespondStructured(c, http.StatusForbidden, "guest members cannot read the erasure queue")
		return
	}
	if membership := middleware.GetMembership(c); membership == nil || !membership.Role.IsAdmin() {
		responses.RespondStructured(c, http.StatusForbidden, "administrator role required")
		return
	}
	if s.Privacy == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	requests, err := s.Privacy.OrgErasureRequests(c.Request.Context(), orgID, strings.TrimSpace(c.Query("status")), 200)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the requests")
		return
	}

	out := make([]openapi.ErasureRequestResult, len(requests))
	for i, request := range requests {
		out[i] = erasureRequestResult(request)
	}
	c.JSON(http.StatusOK, openapi.ErasureRequestListResult{Requests: out})
}

// resolveOrgErasureRequest handles POST /v1/organizations/:id/privacy/erasure-requests/:requestId/resolve.
// @Summary      Resolve an erasure request
// @Description  Marks a request anonymised or rejected. Anonymisation clears the member's access-log identifiers in this organisation.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id         path  string  true  "organization ID"
// @Param        requestId  path  string  true  "erasure request ID"
// @Param        body       body  openapi.ResolveErasureRequest  true  "resolution"
// @Success      200  {object}  openapi.SuccessResult  "resolved"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid resolution"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      409  {object}  openapi.ErrorResponse  "request is not pending"
// @Router       /organizations/{id}/privacy/erasure-requests/{requestId}/resolve [post]
func (s *Server) resolveOrgErasureRequest(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	orgID := c.Param("id")
	requestID := c.Param("requestId")
	if orgID == "" || requestID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id and request id are required")
		return
	}
	if resolved := middleware.GetOrganizationID(c); resolved != "" && resolved != orgID {
		responses.RespondStructured(c, http.StatusForbidden, "organization does not match the authenticated credential")
		return
	}
	if membership := middleware.GetMembership(c); membership == nil || !membership.Role.IsAdmin() {
		responses.RespondStructured(c, http.StatusForbidden, "administrator role required")
		return
	}
	if s.Privacy == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	var body openapi.ResolveErasureRequest
	if err := c.ShouldBindJSON(&body); err != nil || !privacy.ValidErasureStatus(body.Status) {
		responses.RespondStructured(c, http.StatusBadRequest, "status must be anonymised or rejected")
		return
	}
	resolution := strings.TrimSpace(body.Resolution)
	if len(resolution) > 500 {
		resolution = resolution[:500]
	}

	resolved, err := s.Privacy.ResolveErasure(c.Request.Context(), orgID, requestID, user.ID, body.Status, resolution)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to resolve the request")
		return
	}
	if !resolved {
		responses.RespondStructured(c, http.StatusConflict, "request is not pending")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "privacy_erasure_resolved", "privacy_erasure_request",
			requestID, c.ClientIP(), map[string]string{"status": body.Status, "resolution": body.Resolution})
	}

	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// mentionPattern finds an @handle in a message. A handle is the local part of a
// member's email, or their name with the spaces replaced by dots.
var mentionPattern = regexp.MustCompile(`(?i)@([a-z0-9][a-z0-9._%+\-]*)`)

func mentionHandles(message string) []string {
	matches := mentionPattern.FindAllStringSubmatch(message, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		handle := strings.ToLower(match[1])
		if _, ok := seen[handle]; ok {
			continue
		}
		seen[handle] = struct{}{}
		out = append(out, handle)
	}
	return out
}

// memberHandles returns the handles a member answers to.
func memberHandles(member *organization.OrganizationMember) []string {
	handles := make([]string, 0, 2)
	if local, _, ok := strings.Cut(member.UserEmail, "@"); ok && local != "" {
		handles = append(handles, strings.ToLower(local))
	}
	if slug := strings.ToLower(strings.Join(strings.Fields(member.UserName), ".")); slug != "" {
		handles = append(handles, slug)
	}
	return handles
}

// resolveMentions maps the handles in a message to the members they name.
func resolveMentions(members []*organization.OrganizationMember, handles []string) []*organization.OrganizationMember {
	if len(handles) == 0 {
		return nil
	}
	wanted := make(map[string]struct{}, len(handles))
	for _, handle := range handles {
		wanted[handle] = struct{}{}
	}
	var out []*organization.OrganizationMember
	for _, member := range members {
		for _, handle := range memberHandles(member) {
			if _, ok := wanted[handle]; ok {
				out = append(out, member)
				break
			}
		}
	}
	return out
}

// listMemberHandles handles GET /v1/organizations/:id/members/handles.
// @Summary      List member mention handles
// @Description  Returns the handles a member answers to, for @ autocomplete. Email local parts are omitted when the member hides their email or the organisation redacts member emails from non-admin readers; a member who does not accept mentions from the caller is omitted.
// @Tags         permissions
// @Produce      json
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.MemberHandleListResult  "handles"
// @Failure      403  {object}  openapi.ErrorResponse  "guest members cannot list the directory"
// @Failure      503  {object}  openapi.ErrorResponse  "privacy settings are not configured"
// @Router       /organizations/{id}/members/handles [get]
func (s *Server) listMemberHandles(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	orgID := c.Param("id")
	if user == nil || orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id is required")
		return
	}
	if middleware.IsGuest(c) {
		responses.RespondStructured(c, http.StatusForbidden, "guest members cannot list the member directory")
		return
	}
	if s.Privacy == nil || s.memberHandler == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	members, err := s.memberHandler.Members(c.Request.Context(), orgID)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the members")
		return
	}

	isAdmin := false
	if membership := middleware.GetMembership(c); membership != nil {
		isAdmin = membership.Role.IsAdmin()
	}
	directoryAdminsOnly := false
	redactEmails := true
	if s.policyService != nil {
		if resolved, policyErr := s.policyService.Effective(c.Request.Context(), orgID); policyErr == nil {
			if value, ok := orgapplication.PolicyString(resolved, policy.KeyMemberDirectoryVisibility); ok && value == "admins" {
				directoryAdminsOnly = true
			}
			if value, ok := orgapplication.PolicyBool(resolved, policy.KeyRedactMemberEmails); ok {
				redactEmails = value
			}
		}
	}
	if directoryAdminsOnly && !isAdmin {
		members = nil
		if self, findErr := s.memberHandler.MemberByUserID(c.Request.Context(), orgID, user.ID); findErr == nil && self != nil {
			members = append(members, self)
		}
	}

	handles := make([]openapi.MemberHandle, 0, len(members))
	seen := make(map[string]struct{}, len(members)*2)
	for _, member := range members {
		if member.UserID == "" {
			continue
		}
		settings, settingsErr := s.Privacy.GetMember(c.Request.Context(), member.UserID)
		if settingsErr != nil {
			continue
		}
		if member.UserID != user.ID {
			// Invisibility hides a member from other members, not from an
			// administrator; the member list follows the same rule.
			if !isAdmin && settings.InvisibleAt(time.Now()) {
				continue
			}
			if !settings.Contact.Permits(user.ID, true) {
				continue
			}
		}

		nameHandle := strings.ToLower(strings.Join(strings.Fields(member.UserName), "."))
		candidates := []string{nameHandle}
		emailVisible := !settings.HideEmail && (isAdmin || !redactEmails)
		if emailVisible {
			if local, _, ok := strings.Cut(member.UserEmail, "@"); ok && local != "" {
				candidates = append(candidates, strings.ToLower(local))
			}
		}
		for _, handle := range candidates {
			if handle == "" {
				continue
			}
			if _, ok := seen[handle]; ok {
				continue
			}
			seen[handle] = struct{}{}
			handles = append(handles, openapi.MemberHandle{
				Handle: handle, UserID: member.UserID, Name: member.UserName,
			})
		}
	}

	c.JSON(http.StatusOK, openapi.MemberHandleListResult{Handles: handles})
}

// contactMember handles POST /v1/organizations/:id/members/:memberId/contact.
// @Summary      Send a member a direct message
// @Description  Sends one member a direct message or a mention. The recipient's contact controls decide whether it is accepted, and a mention can be held outside their working hours.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id        path  string  true  "organization ID"
// @Param        memberId  path  string  true  "member ID"
// @Param        body      body  openapi.MemberContactRequest  true  "message"
// @Success      200  {object}  openapi.MemberContactResult  "delivery outcome"
// @Failure      400  {object}  openapi.ErrorResponse  "empty message or self-contact"
// @Failure      403  {object}  openapi.ErrorResponse  "the member does not accept messages from you"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Failure      503  {object}  openapi.ErrorResponse  "privacy settings are not configured"
// @Router       /organizations/{id}/members/{memberId}/contact [post]
func (s *Server) contactMember(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	orgID := c.Param("id")
	memberID := c.Param("memberId")
	if orgID == "" || memberID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id and member id are required")
		return
	}
	if resolved := middleware.GetOrganizationID(c); resolved != "" && resolved != orgID {
		responses.RespondStructured(c, http.StatusForbidden, "organization does not match the authenticated credential")
		return
	}
	if s.Privacy == nil || s.memberHandler == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "privacy settings are not configured")
		return
	}

	target, err := s.memberHandler.MemberByID(c.Request.Context(), orgID, memberID)
	if err != nil {
		responses.RespondStructured(c, http.StatusNotFound, "member not found")
		return
	}
	if target.UserID == user.ID {
		responses.RespondStructured(c, http.StatusBadRequest, "you cannot message yourself")
		return
	}

	var body openapi.MemberContactRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")
		return
	}
	message := strings.TrimSpace(body.Message)
	if message == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "message is required")
		return
	}
	if len(message) > 2000 {
		message = message[:2000]
	}

	settings, err := s.Privacy.GetMember(c.Request.Context(), target.UserID)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the member's contact controls")
		return
	}
	if !settings.Contact.Permits(user.ID, body.Mention) {
		responses.RespondStructured(c, http.StatusForbidden, "this member does not accept messages from you")
		return
	}

	// A mention can be muted outside the member's working hours. Delivery is the
	// default when the window cannot be read: the setting narrows delivery, it does
	// not fail closed.
	if body.Mention && settings.Contact.MuteMentionsOutsideHours {
		if active, _, dndErr := s.Privacy.DNDState(c.Request.Context(), orgID, target.UserID, time.Now()); dndErr == nil && active {
			c.JSON(http.StatusOK, openapi.MemberContactResult{Delivered: false, Reason: "outside the member's working hours", Mentioned: []string{}})

			return
		}
	}

	if s.Notifications != nil {
		alert := "Message from " + user.Name
		if body.Mention {
			alert = user.Name + " mentioned you"
		}
		_ = s.Notifications.SendNotification(c.Request.Context(), notification.EventData{
			Timestamp: time.Now(), UserID: target.UserID, OrganizationID: orgID,
			EventType: notification.EventTypeMemberMessage, AlertType: alert,
			ErrorMessage: message, ActorUserID: user.ID,
		})
	}

	// An @handle in the text mentions another member. Each one is gated by their own
	// mention policy and quiet window, so a mention cannot bypass contact controls.
	mentioned := make([]string, 0)
	if handles := mentionHandles(message); len(handles) > 0 {
		if members, listErr := s.memberHandler.Members(c.Request.Context(), orgID); listErr == nil {
			for _, member := range resolveMentions(members, handles) {
				if member.UserID == "" || member.UserID == user.ID || member.UserID == target.UserID {
					continue
				}
				settings, settingsErr := s.Privacy.GetMember(c.Request.Context(), member.UserID)
				if settingsErr != nil || !settings.Contact.Permits(user.ID, true) {
					continue
				}
				if settings.Contact.MuteMentionsOutsideHours {
					if active, _, dndErr := s.Privacy.DNDState(c.Request.Context(), orgID, member.UserID, time.Now()); dndErr == nil && active {
						continue
					}
				}
				if s.Notifications != nil {
					_ = s.Notifications.SendNotification(c.Request.Context(), notification.EventData{
						Timestamp: time.Now(), UserID: member.UserID, OrganizationID: orgID,
						EventType: notification.EventTypeMemberMessage,
						AlertType: user.Name + " mentioned you", ErrorMessage: message, ActorUserID: user.ID,
					})
				}
				mentioned = append(mentioned, member.UserID)
			}
		}
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "member_contacted", "member", memberID,
			c.ClientIP(), map[string]string{
				"mention":   strconv.FormatBool(body.Mention),
				"mentioned": strconv.Itoa(len(mentioned)),
			})
	}

	c.JSON(http.StatusOK, openapi.MemberContactResult{Delivered: true, Mentioned: mentioned})
}

func erasureRequestResult(request *privacy.ErasureRequest) openapi.ErasureRequestResult {
	result := openapi.ErasureRequestResult{
		ID: request.ID, Status: string(request.Status), UserID: request.UserID,
		Reason: request.Reason, RequestedAt: request.RequestedAt.UnixMilli(),
		Resolution: request.Resolution, ProcessedBy: request.ProcessedBy,
	}
	if request.ProcessedAt != nil {
		processedAt := request.ProcessedAt.UnixMilli()
		result.ProcessedAt = &processedAt
	}

	return result
}

// requestMyDsar handles POST /v1/me/privacy/dsar.
// @Summary      Request my data
// @Description  Records a data-subject access request for the member. An administrator fulfils or rejects it from the compliance queue.
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.SelfDsarRequestInput  false  "why the data is requested"
// @Success      201  {object}  openapi.DsarRequestEntry  "pending request"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to record the request"
// @Failure      503  {object}  openapi.ErrorResponse  "compliance workflow is not configured"
// @Router       /me/privacy/dsar [post]
func (s *Server) requestMyDsar(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.Compliance == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "compliance workflow is not configured")
		return
	}

	var body openapi.SelfDsarRequestInput
	_ = c.ShouldBindJSON(&body)

	request, err := s.Compliance.RequestDSAR(c.Request.Context(), middleware.GetOrganizationID(c), user.ID, user.ID, body.Reason)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to record the request")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.SettingsChanged(c.Request.Context(), user.ID, "privacy", "dsar_requested",
			c.ClientIP(), c.GetHeader("User-Agent"), map[string]string{"request_id": request.ID})
	}

	c.JSON(http.StatusCreated, dsarEntry(request))
}

// listMyDsar handles GET /v1/me/privacy/dsar.
// @Summary      List my data requests
// @Description  Returns the member's own data-subject access requests and their outcomes.
// @Tags         settings
// @Produce      json
// @Success      200  {object}  openapi.DsarRequestListResult  "requests"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to read the requests"
// @Failure      503  {object}  openapi.ErrorResponse  "compliance workflow is not configured"
// @Router       /me/privacy/dsar [get]
func (s *Server) listMyDsar(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.Compliance == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "compliance workflow is not configured")
		return
	}

	requests, err := s.Compliance.MyDSARRequests(c.Request.Context(), middleware.GetOrganizationID(c), user.ID, 100)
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
