package api

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	accessAuditDefaultLimit = 50
	accessAuditMaxLimit     = 200
	accessAuditMaxExport    = 10000
	accessAuditDefaultRange = 30 * 24 * time.Hour
)

var errInvalidAuditQuery = errors.New("invalid audit query")

// accessAuditHandler handles GET /v1/organizations/:id/audit.
// @Summary      List organization access audit
// @Description  Returns access-change audit entries for the organization, newest first.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id        path   string  true   "organization ID"
// @Param        page      query  int     false  "page number"
// @Param        limit     query  int     false  "page size (max 200)"
// @Param        action    query  string  false  "access action"
// @Param        actor_id  query  string  false  "actor user ID"
// @Param        result    query  string  false  "success, failure, blocked or pending"
// @Param        from      query  int     false  "start time, epoch millis"
// @Param        to        query  int     false  "end time, epoch millis"
// @Param        q         query  string  false  "actor email or resource ID search"
// @Success      200  {object}  openapi.AccessAuditListResult  "audit entries"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid query"
// @Failure      403  {object}  openapi.ErrorResponse  "organization mismatch"
// @Failure      503  {object}  openapi.ErrorResponse  "audit store is not configured"
// @Router       /organizations/{id}/audit [get]
func (s *Server) accessAuditHandler(c *gin.Context) {
	orgID, ok := s.accessAuditOrg(c)
	if !ok {
		return
	}
	if s.AuditLogger == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "audit store is not configured")
		return
	}

	if middleware.IsGuest(c) {
		responses.RespondStructured(c, http.StatusForbidden, "guest members cannot read the audit trail")
		return
	}

	query, page, limit, err := parseAccessAuditQuery(c)
	if err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, err.Error())
		return
	}
	query.OrgID = orgID
	query.Limit = limit
	query.Offset = (page - 1) * limit

	entries, err := s.AuditLogger.List(c.Request.Context(), query)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read audit entries")
		return
	}
	total, err := s.AuditLogger.Count(c.Request.Context(), query)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to count audit entries")
		return
	}

	out := make([]openapi.AccessAuditEntry, 0, len(entries))
	redactor := s.auditRedactor(c, orgID, entries)
	for i := range entries {
		entry := &entries[i]
		actorID, actorEmail := redactor.actorFields(orgID, entry.UserID, entry.ActorEmail)
		out = append(out, openapi.AccessAuditEntry{
			ID:             entry.ID,
			Message:        redactor.text(entry.Message),
			CreatedAt:      entry.CreatedAt.UnixMilli(),
			ActorID:        actorID,
			ActorEmail:     actorEmail,
			ActorType:      entry.ActorType,
			ImpersonatedBy: entry.ImpersonatedBy,
			Action:         string(entry.Action),
			ResourceType:   entry.ResourceType,
			ResourceID:     redactor.text(entry.ResourceID),
			Result:         string(entry.Result),
			IPAddress:      redactor.ip(entry.UserID, entry.IPAddress),
			OldValue:       redactor.text(entry.OldValue),
			NewValue:       redactor.text(entry.NewValue),
			Metadata:       redactor.metadata(entry.Metadata),
		})
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	c.JSON(http.StatusOK, openapi.AccessAuditListResult{
		Entries:    out,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	})
}

// accessAuditExportHandler handles GET /v1/organizations/:id/audit/export.
// @Summary      Export organization access audit
// @Description  Exports the filtered access audit as CSV.
// @Tags         permissions
// @Produce      text/csv
// @Param        id        path   string  true   "organization ID"
// @Param        action    query  string  false  "access action"
// @Param        actor_id  query  string  false  "actor user ID"
// @Param        result    query  string  false  "success, failure, blocked or pending"
// @Param        from      query  int     false  "start time, epoch millis"
// @Param        to        query  int     false  "end time, epoch millis"
// @Param        q         query  string  false  "actor email or resource ID search"
// @Success      200  {string}  string  "CSV export"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid query or too many rows"
// @Failure      403  {object}  openapi.ErrorResponse  "organization mismatch"
// @Failure      503  {object}  openapi.ErrorResponse  "audit store is not configured"
// @Router       /organizations/{id}/audit/export [get]
func (s *Server) accessAuditExportHandler(c *gin.Context) {
	orgID, ok := s.accessAuditOrg(c)
	if !ok {
		return
	}
	if s.AuditLogger == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "audit store is not configured")
		return
	}

	query, _, _, err := parseAccessAuditQuery(c)
	if err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, err.Error())
		return
	}
	if middleware.IsGuest(c) {
		responses.RespondStructured(c, http.StatusForbidden, "guest members cannot export the audit trail")
		return
	}
	if user := middleware.GetUserFromContext(c); user != nil {
		if !s.consumeExportApproval(c, orgID, user.ID) {
			return
		}
	}

	query.OrgID = orgID
	query.Limit = 1000

	total, err := s.AuditLogger.Count(c.Request.Context(), query)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to count audit entries")
		return
	}
	if total > accessAuditMaxExport {
		responses.RespondStructured(c, http.StatusBadRequest,
			fmt.Sprintf("audit export is limited to %d rows; narrow the date range", accessAuditMaxExport))
		return
	}

	entries := make([]audit.Entry, 0, total)
	for offset := 0; offset < total; offset += query.Limit {
		query.Offset = offset
		batch, err := s.AuditLogger.List(c.Request.Context(), query)
		if err != nil {
			responses.RespondStructured(c, http.StatusInternalServerError, "failed to read audit entries")
			return
		}
		entries = append(entries, batch...)
		if len(batch) == 0 {
			break
		}
	}

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="vyzorix-access-audit-%s-%s.csv"`,
		safeFilename(orgID), time.Now().UTC().Format("2006-01-02")))

	writer := csv.NewWriter(c.Writer)
	_ = writer.Write([]string{
		"when", "actor_email", "actor_id", "actor_type", "impersonated_by", "action", "resource_type",
		"resource_id", "result", "ip_address", "old_value", "new_value", "metadata_json",
	})
	redactor := s.auditRedactor(c, orgID, entries)
	for i := range entries {
		entry := &entries[i]
		metadataJSON := ""
		if len(entry.Metadata) > 0 {
			if encoded, err := json.Marshal(entry.Metadata); err == nil {
				metadataJSON = string(encoded)
			}
		}
		actorID, actorEmail := redactor.actorFields(orgID, entry.UserID, entry.ActorEmail)
		_ = writer.Write([]string{
			csvCell(entry.CreatedAt.UTC().Format(time.RFC3339)),
			csvCell(actorEmail),
			csvCell(actorID),
			csvCell(entry.ActorType),
			csvCell(entry.ImpersonatedBy),
			csvCell(string(entry.Action)),
			csvCell(entry.ResourceType),
			csvCell(redactor.text(entry.ResourceID)),
			csvCell(string(entry.Result)),
			csvCell(redactor.ip(entry.UserID, entry.IPAddress)),
			csvCell(redactor.text(entry.OldValue)),
			csvCell(redactor.text(entry.NewValue)),
			csvCell(redactor.text(metadataJSON)),
		})
	}
	writer.Flush()
}

func (s *Server) accessAuditOrg(c *gin.Context) (string, bool) {
	orgID := c.Param("id")
	if orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization id is required")
		return "", false
	}
	if resolved := middleware.GetOrganizationID(c); resolved != "" && resolved != orgID {
		responses.RespondStructured(c, http.StatusForbidden, "organization does not match the authenticated credential")
		return "", false
	}
	return orgID, true
}

func parseAccessAuditQuery(c *gin.Context) (audit.Query, int, int, error) {
	var query audit.Query

	page, err := parseNonNegativeInt(c.Query("page"), 1)
	if err != nil || page < 1 {
		return query, 0, 0, fmt.Errorf("%w: page must be a positive integer", errInvalidAuditQuery)
	}
	limit, err := parseNonNegativeInt(c.Query("limit"), accessAuditDefaultLimit)
	if err != nil {
		return query, 0, 0, fmt.Errorf("%w: limit must be an integer", errInvalidAuditQuery)
	}
	if limit < 1 {
		return query, 0, 0, fmt.Errorf("%w: limit must be positive", errInvalidAuditQuery)
	}
	if limit > accessAuditMaxLimit {
		limit = accessAuditMaxLimit
	}

	action := strings.TrimSpace(c.Query("action"))
	if action != "" && !audit.IsAccessAction(action) {
		return query, 0, 0, fmt.Errorf("%w: unknown audit action", errInvalidAuditQuery)
	}
	query.Action = audit.Action(action)

	result := strings.TrimSpace(c.Query("result"))
	switch audit.Result(result) {
	case "", audit.ResultSuccess, audit.ResultFailure, audit.ResultBlocked, audit.ResultPending:
		query.Result = audit.Result(result)
	default:
		return query, 0, 0, fmt.Errorf("%w: unknown audit result", errInvalidAuditQuery)
	}

	from, err := parseEpochMillis(c.Query("from"))
	if err != nil {
		return query, 0, 0, fmt.Errorf("%w: from must be epoch millis", errInvalidAuditQuery)
	}
	to, err := parseEpochMillis(c.Query("to"))
	if err != nil {
		return query, 0, 0, fmt.Errorf("%w: to must be epoch millis", errInvalidAuditQuery)
	}
	now := time.Now()
	if from.IsZero() && to.IsZero() {
		from = now.Add(-accessAuditDefaultRange)
		to = now
	} else if from.IsZero() {
		from = to.Add(-accessAuditDefaultRange)
	} else if to.IsZero() {
		to = now
	}
	if from.After(to) {
		return query, 0, 0, fmt.Errorf("%w: from must not be after to", errInvalidAuditQuery)
	}
	query.StartTime = from
	query.EndTime = to
	query.UserID = strings.TrimSpace(c.Query("actor_id"))
	query.Search = strings.TrimSpace(c.Query("q"))

	return query, page, limit, nil
}

func parseNonNegativeInt(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	return value, nil
}

func parseEpochMillis(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.UnixMilli(value), nil
}

type auditRedactor struct {
	viewerID    string
	viewerAdmin bool
	resolved    map[string]privacy.Redaction
}

func (s *Server) auditRedactor(c *gin.Context, orgID string, entries []audit.Entry) auditRedactor {
	redactor := auditRedactor{}
	if viewer := middleware.GetUserFromContext(c); viewer != nil {
		redactor.viewerID = viewer.ID
	}
	if membership := middleware.GetMembership(c); membership != nil {
		redactor.viewerAdmin = membership.Role.IsAdmin()
	}
	if s.Privacy == nil || len(entries) == 0 {
		return redactor
	}

	actors := make([]string, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for i := range entries {
		actor := entries[i].UserID
		if _, ok := seen[actor]; ok {
			continue
		}
		seen[actor] = struct{}{}
		actors = append(actors, actor)
	}

	resolved, err := s.Privacy.AuditRedaction(c.Request.Context(), orgID, redactor.viewerID, redactor.viewerAdmin, actors)
	if err != nil {
		return redactor
	}
	redactor.resolved = resolved

	return redactor
}

func (r auditRedactor) redaction(actor string) privacy.Redaction {
	if redaction, ok := r.resolved[actor]; ok {
		return redaction
	}
	isSelf := actor != "" && actor == r.viewerID
	hide := !r.viewerAdmin && !isSelf

	return privacy.Redaction{HideActor: hide, HideIP: hide}
}

// emailPattern finds an address inside free text. Older writers put a member's
// email into audit messages and resource labels, so a non-admin read scrubs it
// even where the writer has since been changed to use an ID.
var emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)

// text removes member emails from a field a non-admin reader is about to see.
func (r auditRedactor) text(value string) string {
	if r.viewerAdmin || value == "" {
		return value
	}

	return emailPattern.ReplaceAllString(value, "[redacted-email]")
}

func (r auditRedactor) metadata(values map[string]string) map[string]string {
	if r.viewerAdmin || len(values) == 0 {
		return values
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = r.text(value)
	}

	return out
}

func (r auditRedactor) actorFields(orgID, actor, email string) (string, string) {
	if !r.redaction(actor).HideActor {
		return actor, email
	}
	if actor == "" {
		return "", ""
	}

	return privacy.Pseudonym(orgID, actor), ""
}

func (r auditRedactor) ip(actor, address string) string {
	if r.redaction(actor).HideIP {
		return ""
	}

	return address
}

func csvCell(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

func safeFilename(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "organization"
	}
	return b.String()
}

// accessAuditVerifyHandler handles GET /v1/organizations/:id/audit/verify.
// @Summary      Verify the audit chain
// @Description  Recomputes the audit tamper-evidence chain and reports the first entry that no longer verifies. It resumes from the last verified entry unless full=true.
// @Tags         permissions
// @Produce      json
// @Param        id    path   string  true   "organization ID"
// @Param        full  query  bool    false  "verify the whole trail instead of resuming from the checkpoint"
// @Success      200  {object}  openapi.AuditChainResult  "chain status"
// @Failure      403  {object}  openapi.ErrorResponse  "organization mismatch"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to verify the chain"
// @Failure      503  {object}  openapi.ErrorResponse  "audit store is not configured"
// @Router       /organizations/{id}/audit/verify [get]
func (s *Server) accessAuditVerifyHandler(c *gin.Context) {
	orgID, ok := s.accessAuditOrg(c)
	if !ok {
		return
	}
	// Verifying the trail is an accountability read, not a member read: an
	// administrator role is required even for a caller with audit.read.
	if middleware.IsGuest(c) {
		responses.RespondStructured(c, http.StatusForbidden, "guest members cannot verify the audit trail")
		return
	}
	if membership := middleware.GetMembership(c); membership == nil || !membership.Role.IsAdmin() {
		responses.RespondStructured(c, http.StatusForbidden, "administrator role required")
		return
	}
	if s.AuditLogger == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "audit store is not configured")
		return
	}

	full := c.Query("full") == "1" || strings.EqualFold(c.Query("full"), "true")
	var (
		checked  int
		brokenAt string
		fromSeq  int64
	)
	if full {
		var err error
		checked, brokenAt, err = s.AuditLogger.VerifyChain(c.Request.Context(), orgID)
		if err != nil {
			responses.RespondStructured(c, http.StatusInternalServerError, "failed to verify the audit chain")
			return
		}
	} else {
		verification, err := s.AuditLogger.VerifyChainIncremental(c.Request.Context(), orgID)
		if err != nil {
			responses.RespondStructured(c, http.StatusInternalServerError, "failed to verify the audit chain")
			return
		}
		checked, brokenAt, fromSeq = verification.Checked, verification.BrokenAt, verification.FromSeq
	}

	result := openapi.AuditChainResult{
		Ok: brokenAt == "", Checked: checked, BrokenAt: brokenAt, Full: full,
	}
	// from_seq is a pointer so a full scan can omit it entirely; a resumed run
	// reports the checkpoint it picked up from.
	if fromSeq > 0 {
		result.FromSeq = &fromSeq
	}

	c.JSON(http.StatusOK, result)
}

// auditExportApprovalRequired reports whether the organisation requires a second
// administrator to approve a bulk export. A policy read failure requires it: the
// export is the sensitive action, so unknown must not mean "skip the control". A
// deployment with no policy service at all leaves the feature off, because there
// would be no way to read or set the switch.
func (s *Server) auditExportApprovalRequired(c *gin.Context, orgID string) bool {
	if s.policyService == nil {
		return false
	}
	resolved, err := s.policyService.Effective(c.Request.Context(), orgID)
	if err != nil {
		return true
	}
	required, ok := orgapplication.PolicyBool(resolved, policy.KeyAuditExportApproval)
	if !ok {
		return false
	}

	return required
}

// consumeExportApproval enforces the dual-control gate on the export. It writes
// the error response and reports false when the export must not proceed.
func (s *Server) consumeExportApproval(c *gin.Context, orgID, userID string) bool {
	if !s.auditExportApprovalRequired(c, orgID) {
		return true
	}
	if s.ExportRequests == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "export approvals are not configured")
		return false
	}

	approvalID := strings.TrimSpace(c.Query("approval"))
	if approvalID == "" {
		responses.RespondStructured(c, http.StatusPreconditionRequired, "an approved export request is required")
		return false
	}

	request, err := s.ExportRequests.Find(c.Request.Context(), approvalID)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the export approval")
		return false
	}
	if request == nil || request.OrgID != orgID || !audit.ApprovalSatisfied(request, userID, time.Now()) {
		responses.RespondStructured(c, http.StatusForbidden, "export approval is missing, expired, already used or not yours")
		return false
	}

	consumed, err := s.ExportRequests.Consume(c.Request.Context(), approvalID, orgID, time.Now())
	if err != nil || !consumed {
		responses.RespondStructured(c, http.StatusConflict, "export approval could not be consumed")
		return false
	}

	return true
}

// listAuditExportRequestsHandler handles GET /v1/organizations/:id/audit/export/requests.
// @Summary      List bulk audit export approvals
// @Description  Returns the organisation's export requests, newest first, so an administrator can see what is waiting for approval.
// @Tags         permissions
// @Produce      json
// @Param        id      path   string  true   "organization ID"
// @Param        status  query  string  false  "pending, approved or consumed"
// @Success      200  {object}  openapi.AuditExportRequestListResult  "requests"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      503  {object}  openapi.ErrorResponse  "export approvals are not configured"
// @Router       /organizations/{id}/audit/export/requests [get]
func (s *Server) listAuditExportRequestsHandler(c *gin.Context) {
	orgID, ok := s.accessAuditOrg(c)
	if !ok {
		return
	}
	if membership := middleware.GetMembership(c); membership == nil || !membership.Role.IsAdmin() {
		responses.RespondStructured(c, http.StatusForbidden, "administrator role required")
		return
	}
	if s.ExportRequests == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "export approvals are not configured")
		return
	}

	requests, err := s.ExportRequests.ListByOrg(c.Request.Context(), orgID, strings.TrimSpace(c.Query("status")), 200)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to read the export requests")
		return
	}

	out := make([]openapi.AuditExportRequestEntry, len(requests))
	for i, request := range requests {
		entry := openapi.AuditExportRequestEntry{
			ID: request.ID, Status: request.Status, Reason: request.Reason,
			RequestedBy: request.RequestedBy, ApprovedBy: request.ApprovedBy,
			CreatedAt: request.CreatedAt.UnixMilli(), ExpiresAt: request.ExpiresAt.UnixMilli(),
		}
		if request.ConsumedAt != nil {
			consumed := request.ConsumedAt.UnixMilli()
			entry.ConsumedAt = &consumed
		}
		out[i] = entry
	}
	c.JSON(http.StatusOK, openapi.AuditExportRequestListResult{Requests: out})
}

// createAuditExportRequestHandler handles POST /v1/organizations/:id/audit/export/requests.
// @Summary      Request a bulk audit export
// @Description  Creates a pending approval that a second administrator must approve before the export runs.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id    path  string  true  "organization ID"
// @Param        body  body  openapi.CreateAuditExportRequest  false  "why the export is needed"
// @Success      201  {object}  openapi.AuditExportRequestResult  "pending request"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "organization mismatch"
// @Failure      500  {object}  openapi.ErrorResponse  "failed to create the request"
// @Failure      503  {object}  openapi.ErrorResponse  "export approvals are not configured"
// @Router       /organizations/{id}/audit/export/requests [post]
func (s *Server) createAuditExportRequestHandler(c *gin.Context) {
	orgID, ok := s.accessAuditOrg(c)
	if !ok {
		return
	}
	if s.ExportRequests == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "export approvals are not configured")
		return
	}
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}

	var body openapi.CreateAuditExportRequest
	_ = c.ShouldBindJSON(&body)
	reason := strings.TrimSpace(body.Reason)
	if len(reason) > 500 {
		reason = reason[:500]
	}

	now := time.Now()
	request := &audit.ExportRequest{
		ID:          uuid.NewString(),
		OrgID:       orgID,
		RequestedBy: user.ID,
		Reason:      reason,
		Status:      audit.ExportPending,
		CreatedAt:   now,
		ExpiresAt:   now.Add(24 * time.Hour),
	}
	if err := s.ExportRequests.Create(c.Request.Context(), request); err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to create the export request")
		return
	}

	c.JSON(http.StatusCreated, openapi.AuditExportRequestResult{
		ID: request.ID, Status: request.Status, ExpiresAt: request.ExpiresAt.UnixMilli(),
	})
}

// approveAuditExportRequestHandler handles POST /v1/organizations/:id/audit/export/requests/:requestId/approve.
// @Summary      Approve a bulk audit export
// @Description  Approves a pending export request. The approver must be a different administrator.
// @Tags         permissions
// @Produce      json
// @Param        id         path  string  true  "organization ID"
// @Param        requestId  path  string  true  "export request ID"
// @Success      200  {object}  openapi.SuccessResult  "approved"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "administrator role required"
// @Failure      409  {object}  openapi.ErrorResponse  "request is not pending or is the caller's own"
// @Failure      503  {object}  openapi.ErrorResponse  "export approvals are not configured"
// @Router       /organizations/{id}/audit/export/requests/{requestId}/approve [post]
func (s *Server) approveAuditExportRequestHandler(c *gin.Context) {
	orgID, ok := s.accessAuditOrg(c)
	if !ok {
		return
	}
	if s.ExportRequests == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "export approvals are not configured")
		return
	}
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if membership := middleware.GetMembership(c); membership == nil || !membership.Role.IsAdmin() {
		responses.RespondStructured(c, http.StatusForbidden, "administrator role required")
		return
	}

	requestID := c.Param("requestId")
	if requestID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "export request id is required")
		return
	}

	approved, err := s.ExportRequests.Approve(c.Request.Context(), requestID, orgID, user.ID, time.Now())
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to approve the export request")
		return
	}
	if !approved {
		responses.RespondStructured(c, http.StatusConflict, "request is not pending, is already approved, or is your own")
		return
	}

	if s.AuditLogger != nil {
		s.AuditLogger.AdminAction(c.Request.Context(), user.ID, "audit_export_approved", "audit_export_request",
			requestID, c.ClientIP(), nil)
	}

	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}
