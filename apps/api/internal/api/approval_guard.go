package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/gin-gonic/gin"
)

// approvalIDHeader is the header a client may use instead of ?approval= when the
// query string is awkward to build (a WebSocket-style URL, a CI job).
const approvalIDHeader = "X-Approval-Id"

// approvalPolicyEntry is one cached policy answer.
type approvalPolicyEntry struct {
	at       time.Time
	required bool
}

// approvalPolicyTTL is how long the answer is trusted. A policy change takes at
// most this long to reach a protected route.
const approvalPolicyTTL = 30 * time.Second

// sensitiveApprovalRequired reports whether the organisation requires a second
// administrator for this action. A policy read failure requires it: the action is
// the sensitive thing, so unknown must not mean "skip the control". The answer is
// cached for a short window so a polling route does not read the policy each time.
func (s *Server) sensitiveApprovalRequired(c *gin.Context, orgID, action string) bool {
	if s.policyService == nil || orgID == "" {
		return false
	}
	key := orgID + "|" + action
	now := time.Now()

	s.approvalPolicyMu.Lock()
	if entry, ok := s.approvalPolicyCache[key]; ok && now.Sub(entry.at) < approvalPolicyTTL {
		s.approvalPolicyMu.Unlock()

		return entry.required
	}
	s.approvalPolicyMu.Unlock()

	required := false
	resolved, err := s.policyService.Effective(c.Request.Context(), orgID)
	switch {
	case err != nil:
		required = true
	default:
		if actions, ok := orgapplication.PolicyStringList(resolved, policy.KeySensitiveApprovals); ok {
			for _, candidate := range actions {
				if candidate == action {
					required = true
					break
				}
			}
		}
	}

	s.approvalPolicyMu.Lock()
	if s.approvalPolicyCache == nil {
		s.approvalPolicyCache = make(map[string]approvalPolicyEntry, 8)
	}
	s.approvalPolicyCache[key] = approvalPolicyEntry{at: now, required: required}
	s.approvalPolicyMu.Unlock()

	return required
}

// sensitiveApprovalGuard refuses a sensitive route until a second administrator
// has approved it for this caller and this device. The approval is consumed, so
// it authorises one action.
func (s *Server) sensitiveApprovalGuard(action string) gin.HandlerFunc {
	return s.sensitiveApprovalGuardWithConsume(action, true)
}

// sensitiveApprovalGuardWithConsume is the guard with an explicit consume rule.
// A read that only lists secret names is still checked, but it does not spend the
// approval: otherwise opening the page would use up the proof needed to change
// anything.
func (s *Server) sensitiveApprovalGuardWithConsume(action string, consume bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID := middleware.GetOrganizationID(c)
		if !s.sensitiveApprovalRequired(c, orgID, action) {
			c.Next()

			return
		}
		if s.Approvals == nil {
			responses.RespondStructured(c, http.StatusServiceUnavailable, "approvals are not configured")
			c.Abort()

			return
		}

		approvalID := strings.TrimSpace(c.Query("approval"))
		if approvalID == "" {
			approvalID = strings.TrimSpace(c.GetHeader(approvalIDHeader))
		}
		if approvalID == "" {
			responses.RespondStructuredAbortDetails(c, http.StatusPreconditionRequired,
				"APPROVAL_REQUIRED",
				"this action needs a second administrator's approval",
				gin.H{"action": action, "device_id": c.Param("imei"), "header": approvalIDHeader})
			c.Abort()

			return
		}

		// A deploy credential has no session user; the credential's creator is the
		// administrator who asked for the approval.
		actorID := ""
		if user := middleware.GetUserFromContext(c); user != nil {
			actorID = user.ID
		} else if identity, ok := middleware.DeployCredentialFromContext(c); ok {
			actorID = identity.CreatedBy
		}
		if actorID == "" {
			responses.RespondStructured(c, http.StatusForbidden, "approvals need an identified caller")
			c.Abort()

			return
		}

		if consume {
			if err := s.Approvals.Consume(c.Request.Context(), orgID, approvalID, actorID, action, c.Param("imei")); err != nil {
				responses.RespondStructuredAbortDetails(c, http.StatusPreconditionRequired,
					"APPROVAL_REQUIRED",
					"the approval is missing, expired, already used, for another action, or not yours",
					gin.H{"action": action, "device_id": c.Param("imei")})
				c.Abort()

				return
			}
		} else {
			// A read is checked but not spent; it must still be a valid approval for
			// this caller, action and device.
			request, err := s.Approvals.Find(c.Request.Context(), approvalID)
			if err != nil || request == nil || request.OrgID != orgID ||
				request.Consumable(actorID, action, c.Param("imei"), time.Now()) != nil {
				responses.RespondStructuredAbortDetails(c, http.StatusPreconditionRequired,
					"APPROVAL_REQUIRED",
					"the approval is missing, expired, already used, for another action, or not yours",
					gin.H{"action": action, "device_id": c.Param("imei")})
				c.Abort()

				return
			}
		}

		c.Next()
	}
}
