package organization

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appOrganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	domainprivacy "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

const memberActiveWindow = 5 * time.Minute

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.OrganizationMember
	_ openapi.OrganizationMemberListResult
	_ openapi.UpdateMemberRoleRequest
	_ openapi.MessageResult
	_ openapi.ErrorResponse
)

// MemberHandler handles organization member-related HTTP requests.
type MemberHandler struct {
	memberService *appOrganization.MemberService
	presenter     *response.Presenter
	privacy       *privacyapp.Service
}

// NewMemberHandler creates a new MemberHandler.
func NewMemberHandler(
	memberService *appOrganization.MemberService,
	presenter *response.Presenter,
) *MemberHandler {
	return &MemberHandler{
		memberService: memberService,
		presenter:     presenter,
	}
}

// SetPrivacy wires member visibility controls.
func (h *MemberHandler) SetPrivacy(service *privacyapp.Service) {
	h.privacy = service
}

// MemberByID resolves one membership of the organisation. The contact endpoint
// uses it to find the recipient without a second member service.
func (h *MemberHandler) MemberByID(ctx context.Context, orgID, memberID string) (*organization.OrganizationMember, error) {
	return h.memberService.FindMember(ctx, orgID, memberID)
}

// EraseUser soft-deletes every membership of one user.
func (h *MemberHandler) EraseUser(ctx context.Context, userID string) error {
	return h.memberService.EraseUser(ctx, userID)
}

// Members lists the organisation's active members. It is used to resolve the
// handles in a message into people.
func (h *MemberHandler) Members(ctx context.Context, orgID string) ([]*organization.OrganizationMember, error) {
	return h.memberService.ListMembers(ctx, orgID)
}

// AdminUserIDs lists the organisation's active administrators.
func (h *MemberHandler) AdminUserIDs(ctx context.Context, orgID string) ([]string, error) {
	return h.memberService.AdminUserIDs(ctx, orgID)
}

// MemberByUserID resolves one membership of the organisation by user ID.
func (h *MemberHandler) MemberByUserID(ctx context.Context, orgID, userID string) (*organization.OrganizationMember, error) {
	return h.memberService.GetMembership(ctx, userID, orgID)
}

// MembershipChecker returns an adapter that implements the OrganizationMembershipChecker interface.
// This allows the handler's memberService to be used by the org membership middleware.
func (h *MemberHandler) MembershipChecker() *MemberServiceAdapter {
	return &MemberServiceAdapter{memberService: h.memberService}
}

// MemberServiceAdapter implements middleware.OrganizationMembershipChecker.
// using the organization's member service.
type MemberServiceAdapter struct {
	memberService *appOrganization.MemberService
}

// GetMembership checks if a user is a member of an organization.
func (a *MemberServiceAdapter) GetMembership(ctx context.Context, userID, orgID string) (interface{}, error) {
	if a.memberService == nil {
		return nil, errors.New("member service not configured")
	}
	return a.memberService.GetMembership(ctx, userID, orgID)
}

// TouchPresence stamps the caller's last-seen time for the organisation. The
// membership middleware calls it through an optional interface, so a checker
// that cannot record presence (a test double, another implementation) still works.
func (a *MemberServiceAdapter) TouchPresence(ctx context.Context, userID, orgID string) {
	if a.memberService == nil {
		return
	}
	_ = a.memberService.TouchPresence(ctx, userID, orgID)
}

// OrganizationLifecycle reports the organisation's lifecycle so the membership
// middleware can refuse a paused organisation. It is wired through the member service
// so there is one reader of organisation state rather than a second repository path.
func (a *MemberServiceAdapter) OrganizationLifecycle(ctx context.Context, orgID string) (string, error) {
	if a.memberService == nil {
		return "", errors.New("member service not configured")
	}
	return a.memberService.OrganizationLifecycle(ctx, orgID)
}

// List handles GET /v1/organizations/:id/members.
// @Summary      List organization members
// @Description  Returns all members of an organization
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true   "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Param        status  query  string  false  "Membership status: active, suspended, all"
// @Success      200  {object}  openapi.OrganizationMemberListResult  "members"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/members [get]
func (h *MemberHandler) List(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgID := c.Param("id")
	if orgID == "" {
		h.presenter.BadRequest(c, "organization id is required")
		return
	}

	// Use membership from context (set by OrganizationMembership middleware).
	// If middleware didn't run, fall back to service call.
	viewer := middleware.GetMembership(c)
	if viewer == nil {
		fetched, err := h.memberService.GetMembership(c.Request.Context(), user.ID, orgID)
		if err != nil {
			h.presenter.Forbidden(c, "access denied")
			return
		}
		viewer = fetched
	}
	if viewer.Role.Level() < organization.RoleOperator.Level() {
		h.presenter.Forbidden(c, "insufficient permissions: operator role required")
		return
	}
	if viewer.Guest {
		h.presenter.Forbidden(c, "guest members cannot browse the member directory")
		return
	}
	if !memberIsAdmin(viewer) && h.directoryAdminsOnly(c.Request.Context(), orgID) {
		h.presenter.Forbidden(c, "member directory is restricted to administrators")
		return
	}

	status, ok := parseMemberStatusFilter(c.Query("status"))
	if !ok {
		h.presenter.BadRequest(c, "invalid status filter")
		return
	}

	members, err := h.memberService.ListMembersByStatus(c.Request.Context(), orgID, status)
	if err != nil {
		h.presenter.InternalError(c, "failed to list members")
		return
	}

	visibility := h.memberVisibility(c.Request.Context(), orgID, user.ID, memberIsAdmin(viewer), members)

	result := make([]openapi.OrganizationMember, len(members))
	for i, m := range members {
		result[i] = memberJSON(m, visibility[m.UserID])
	}

	h.presenter.OK(c, openapi.OrganizationMemberListResult{
		Members: result,
	})
}

// Get handles GET /v1/organizations/:id/members/:memberId.
// @Summary      Get organization member
// @Description  Returns a single organization member by ID
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id        path  string  true  "organization ID"
// @Param        memberId  path  string  true  "member ID"
// @Success      200  {object}  openapi.OrganizationMember  "member"
// @Failure      400  {object}  openapi.ErrorResponse  "org id and member id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/members/{memberId} [get]
func (h *MemberHandler) Get(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgID := c.Param("id")
	memberID := c.Param("memberId")

	if orgID == "" || memberID == "" {
		h.presenter.BadRequest(c, "organization id and member id are required")
		return
	}

	// Use membership from context (set by OrganizationMembership middleware).
	// If middleware didn't run, fall back to service call.
	viewer := middleware.GetMembership(c)
	if viewer == nil {
		fetched, err := h.memberService.GetMembership(c.Request.Context(), user.ID, orgID)
		if err != nil {
			h.presenter.Forbidden(c, "access denied")
			return
		}
		viewer = fetched
	}

	member, err := h.memberService.GetMember(c.Request.Context(), memberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			h.presenter.NotFound(c, "member not found")
			return
		}
		h.presenter.InternalError(c, "failed to get member")
		return
	}

	// Verify member belongs to the org.
	if member.OrganizationID != orgID {
		h.presenter.NotFound(c, "member not found")
		return
	}

	// A guest sees only their own record, and the organisation may restrict other
	// members' records to admins. The subject always sees their own record.
	if viewer.Guest && member.UserID != user.ID {
		h.presenter.Forbidden(c, "guest members cannot read other members")
		return
	}
	if member.UserID != user.ID && !memberIsAdmin(viewer) && h.directoryAdminsOnly(c.Request.Context(), orgID) {
		h.presenter.Forbidden(c, "member directory is restricted to administrators")
		return
	}

	visibility := h.memberVisibility(c.Request.Context(), orgID, user.ID, memberIsAdmin(viewer), []*organization.OrganizationMember{member})
	if h.privacy != nil && memberIsAdmin(viewer) && member.UserID != user.ID {
		_ = h.privacy.RecordAccess(c.Request.Context(), domainprivacy.AccessEvent{
			OrgID: orgID, SubjectUserID: member.UserID, ActorUserID: user.ID, ActorEmail: user.Email,
			Action: domainprivacy.AccessViewProfile, ResourceType: "member", ResourceID: member.ID,
		})
	}
	h.presenter.OK(c, memberJSON(member, visibility[member.UserID]))
}

func (h *MemberHandler) memberVisibility(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	members []*organization.OrganizationMember,
) map[string]privacyapp.MemberVisibility {
	out := make(map[string]privacyapp.MemberVisibility, len(members))
	subjects := make([]string, 0, len(members))
	for _, member := range members {
		subjects = append(subjects, member.UserID)
		visible := member.UserID == viewerID || viewerAdmin
		out[member.UserID] = privacyapp.MemberVisibility{
			LastSeen: visible,
			Active:   visible,
			Email:    visible,
			Avatar:   visible,
			Role:     visible,
			JoinedAt: visible,
		}
	}
	if h.privacy == nil {
		return out
	}
	resolved, err := h.privacy.MemberVisibility(ctx, orgID, viewerID, viewerAdmin, subjects)
	if err != nil {
		return out
	}

	return resolved
}

// directoryAdminsOnly reports whether the organisation restricts other members'
// records to administrators. Without a privacy service the server keeps the
// permissive default rather than guessing.
func (h *MemberHandler) directoryAdminsOnly(ctx context.Context, orgID string) bool {
	if h.privacy == nil {
		return false
	}

	return h.privacy.MemberDirectoryAdminsOnly(ctx, orgID)
}

func memberIsAdmin(member *organization.OrganizationMember) bool {
	return member != nil && member.Role.Level() >= organization.RoleAdmin.Level()
}

// memberJSON maps a membership to its wire shape. One mapper for the list and
// the single read, so the two cannot report different fields.
func memberJSON(member *organization.OrganizationMember, visibility privacyapp.MemberVisibility) openapi.OrganizationMember {
	item := openapi.OrganizationMember{
		ID:             member.ID,
		OrganizationID: member.OrganizationID,
		UserID:         member.UserID,
		Status:         string(member.Lifecycle),
		UserName:       member.UserName,
		UserHandle:     member.Handle,
		Guest:          member.Guest || member.Role == organization.RoleGuest,
		Active:         visibility.Active && member.LastSeenAt != nil && time.Since(*member.LastSeenAt) <= memberActiveWindow,
	}
	if visibility.Role {
		item.Role = string(member.Role)
	}
	if visibility.Email {
		item.UserEmail = member.UserEmail
	}
	if visibility.Avatar {
		item.AvatarURL = member.AvatarURL
	}
	if member.InvitedBy != nil && visibility.Role {
		item.InvitedBy = *member.InvitedBy
	}
	if visibility.JoinedAt && !member.JoinedAt.IsZero() {
		item.JoinedAt = int64Ptr(member.JoinedAt.UnixMilli())
	}
	if member.RemovedAt != nil {
		item.RemovedAt = int64Ptr(member.RemovedAt.UnixMilli())
	}
	if member.SuspendedAt != nil {
		item.SuspendedAt = int64Ptr(member.SuspendedAt.UnixMilli())
	}
	if visibility.LastSeen && member.LastSeenAt != nil {
		item.LastSeen = int64Ptr(member.LastSeenAt.UnixMilli())
	}
	if visibility.Status.ActiveAt(time.Now()) {
		// A declared status replaces the raw active dot: "heads-down" is more
		// informative than a green light, and the member asked for it to show.
		item.CustomStatus = visibility.Status.Text
		item.CustomStatusEmoji = visibility.Status.Emoji
		if visibility.Status.Until > 0 {
			item.CustomStatusUntil = int64Ptr(visibility.Status.Until)
		}
		item.Active = false
	}

	return item
}

// UpdateRole handles PATCH /v1/organizations/:id/members/:memberId.
// @Summary      Update member role
// @Description  Updates a member's role. Cannot change role to super_admin
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id        path  string  true  "organization ID"
// @Param        memberId  path  string  true  "member ID"
// @Param        body  body  openapi.UpdateMemberRoleRequest  true  "new role"
// @Success      200  {object}  openapi.OrganizationMember  "updated member"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid role / input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied / insufficient role"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/members/{memberId}/role [patch]
func (h *MemberHandler) UpdateRole(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgID := c.Param("id")
	memberID := c.Param("memberId")

	if orgID == "" || memberID == "" {
		h.presenter.BadRequest(c, "organization id and member id are required")
		return
	}

	// Check if user can manage members.
	if err := h.memberService.CheckCanManageMembers(c.Request.Context(), user.ID, orgID); err != nil {
		h.presenter.Forbidden(c, "access denied")
		return
	}

	var req struct {
		Role string `json:"role" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "Invalid request body")
		return
	}

	// Validate role.
	var newRole organization.OrganizationRole
	switch req.Role {
	case "admin":
		newRole = organization.RoleAdmin
	case "operator":
		newRole = organization.RoleOperator
	case "viewer":
		newRole = organization.RoleViewer
	case "super_admin":
		h.presenter.BadRequest(c, "cannot change role to super_admin")
		return
	default:
		h.presenter.BadRequest(c, "invalid role")
		return
	}

	member, err := h.memberService.UpdateMemberRole(c.Request.Context(), orgID, memberID, user.ID, newRole)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			h.presenter.NotFound(c, "member not found")
			return
		}
		if errors.Is(err, appOrganization.ErrCannotModifyHigherRole) {
			h.presenter.Forbidden(c, "cannot modify member with equal or higher role")
			return
		}
		h.presenter.InternalError(c, "failed to update member role")
		return
	}

	roleLabel := member.UserEmail
	if roleLabel == "" {
		roleLabel = member.ID
	}

	h.presenter.AdminAction(c, user.ID, "member_role_changed", "organization_member", roleLabel, map[string]string{
		"new_role": string(newRole),
	})

	h.presenter.OK(c, openapi.OrganizationMember{
		ID:             member.ID,
		OrganizationID: member.OrganizationID,
		UserID:         member.UserID,
		Role:           string(member.Role),
		Status:         string(member.Lifecycle),
		UserName:       member.UserName,
		UserHandle:     member.Handle,
		UserEmail:      member.UserEmail,
	})
}

// SetGuest handles PATCH /v1/organizations/:id/members/:memberId/guest.
// @Summary      Mark a member as a guest
// @Description  Marks a membership as a guest or a regular member. A guest loses the member directory, audit search and every device they do not own.
// @Tags         permissions
// @Accept       json
// @Produce      json
// @Param        id        path  string  true  "organization ID"
// @Param        memberId  path  string  true  "member ID"
// @Param        body      body  openapi.MemberGuestRequest  true  "guest flag"
// @Success      200  {object}  openapi.MessageResult  "updated"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      403  {object}  openapi.ErrorResponse  "insufficient role"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Router       /organizations/{id}/members/{memberId}/guest [patch]
func (h *MemberHandler) SetGuest(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}
	orgID := c.Param("id")
	memberID := c.Param("memberId")
	if orgID == "" || memberID == "" {
		h.presenter.BadRequest(c, "organization id and member id are required")
		return
	}

	var body openapi.MemberGuestRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		h.presenter.BadRequest(c, "invalid request body")
		return
	}

	err := h.memberService.SetGuest(c.Request.Context(), orgID, memberID, user.ID, body.Guest)
	if err != nil {
		switch {
		case errors.Is(err, organization.ErrMemberNotFound):
			h.presenter.NotFound(c, "member not found")
		case errors.Is(err, appOrganization.ErrCannotModifyHigherRole):
			h.presenter.Forbidden(c, "cannot change a member with equal or higher role")
		case errors.Is(err, organization.ErrForbidden):
			h.presenter.Forbidden(c, "access denied")
		default:
			if err.Error() == "cannot change your own guest status" {
				h.presenter.Forbidden(c, "cannot change your own guest status")
				return
			}
			h.presenter.InternalError(c, "failed to update the guest flag")
		}
		return
	}

	h.presenter.AdminAction(c, user.ID, "member_guest_changed", "organization_member", memberID, map[string]string{
		"guest": strconv.FormatBool(body.Guest),
	})

	h.presenter.OK(c, openapi.MessageResult{Message: "guest flag updated"})
}

// Remove handles DELETE /v1/organizations/:id/members/:memberId.
// @Summary      Remove organization member
// @Description  Removes a member from an organization. Cannot remove the last super_admin or yourself
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id        path  string  true  "organization ID"
// @Param        memberId  path  string  true  "member ID"
// @Success      200  {object}  openapi.MessageResult  "member removed"
// @Failure      400  {object}  openapi.ErrorResponse  "org id and member id required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "cannot remove last super_admin / self / higher role"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/members/{memberId} [delete]
func (h *MemberHandler) Remove(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgID := c.Param("id")
	memberID := c.Param("memberId")

	if orgID == "" || memberID == "" {
		h.presenter.BadRequest(c, "organization id and member id are required")
		return
	}

	reason := bindReason(c)

	target, findErr := h.memberService.FindMember(c.Request.Context(), orgID, memberID)
	targetLabel := memberID
	if findErr == nil && target.ID != "" {
		// The member ID, not the email: the audit list is readable by non-admin
		// members, and an email in the resource label would defeat email redaction.
		targetLabel = target.ID
	}

	err := h.memberService.RemoveMember(c.Request.Context(), orgID, memberID, user.ID, reason)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			h.presenter.NotFound(c, "member not found")
			return
		}
		if errors.Is(err, appOrganization.ErrCannotRemoveLastSuperAdmin) {
			h.presenter.Forbidden(c, "cannot remove the last super_admin")
			return
		}
		if errors.Is(err, appOrganization.ErrCannotModifyHigherRole) {
			h.presenter.Forbidden(c, "cannot remove member with equal or higher role")
			return
		}
		if err.Error() == "cannot remove yourself from organization" {
			h.presenter.Forbidden(c, "cannot remove yourself from organization")
			return
		}
		h.presenter.InternalError(c, "failed to remove member")
		return
	}

	h.presenter.AdminAction(c, user.ID, "member_removed", "organization_member", targetLabel, map[string]string{
		"reason": reason,
	})

	h.presenter.OK(c, openapi.MessageResult{
		Message: "member removed",
	})
}

// Leave handles POST /v1/organizations/:id/leave.
// @Summary      Leave an organisation
// @Description  Removes the caller's own membership. The membership is archived, not deleted, so an invitation can restore it and the organisation's records stay intact.
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "organization ID"
// @Success      200  {object}  openapi.MessageResult  "left the organisation"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "last super_admin cannot leave"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/leave [post]
func (h *MemberHandler) Leave(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgID := c.Param("id")
	if orgID == "" {
		h.presenter.BadRequest(c, "organization id is required")
		return
	}

	if err := h.memberService.LeaveOrganization(c.Request.Context(), user.ID, orgID); err != nil {
		switch {
		case errors.Is(err, appOrganization.ErrNotOrgMember):
			h.presenter.NotFound(c, "you are not a member of this organization")
		case errors.Is(err, appOrganization.ErrCannotRemoveLastSuperAdmin):
			h.presenter.Forbidden(c, "hand ownership to someone else before leaving")
		default:
			h.presenter.InternalError(c, "failed to leave organization")
		}

		return
	}

	h.presenter.AdminAction(c, user.ID, "member_left", "organization_member", user.ID, nil)

	h.presenter.OK(c, openapi.MessageResult{Message: "you left the organization"})
}

// TransferOwnership handles POST /v1/organizations/:id/members/:memberId/transfer.
// @Summary      Transfer ownership
// @Description  Transfers organization ownership to another member
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id         path  string  true  "organization ID"
// @Param        memberId   path  string  true  "member ID"
// @Success      200  {object}  openapi.MessageResult  "transfer ownership result"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/members/{memberId}/transfer [post]
func (h *MemberHandler) TransferOwnership(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgID := c.Param("id")
	memberID := c.Param("memberId")

	if orgID == "" || memberID == "" {
		h.presenter.BadRequest(c, "organization id and member id are required")
		return
	}

	err := h.memberService.TransferOwnership(c.Request.Context(), orgID, user.ID, memberID)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			h.presenter.NotFound(c, "member not found")
			return
		}
		if errors.Is(err, organization.ErrForbidden) {
			h.presenter.Forbidden(c, "only super_admin can transfer ownership")
			return
		}
		h.presenter.InternalError(c, "failed to transfer ownership")
		return
	}

	h.presenter.OK(c, openapi.MessageResult{
		Message: "ownership transferred successfully",
	})
}

// Suspend handles POST /v1/organizations/:id/members/:memberId/suspend.
// @Summary      Suspend member
// @Description  Suspends an organization member
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id         path  string  true  "organization ID"
// @Param        memberId   path  string  true  "member ID"
// @Success      200  {object}  openapi.MessageResult  "suspend member result"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Param        body  body  openapi.MemberActionRequest  false  "reason for the change"
// @Router       /organizations/{id}/members/{memberId}/suspend [post]
func (h *MemberHandler) Suspend(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgID := c.Param("id")
	memberID := c.Param("memberId")

	if orgID == "" || memberID == "" {
		h.presenter.BadRequest(c, "organization id and member id are required")
		return
	}

	reason := bindReason(c)

	target, findErr := h.memberService.FindMember(c.Request.Context(), orgID, memberID)
	targetLabel := memberID
	if findErr == nil && target.ID != "" {
		// The member ID, not the email: the audit list is readable by non-admin
		// members, and an email in the resource label would defeat email redaction.
		targetLabel = target.ID
	}

	err := h.memberService.SuspendMember(c.Request.Context(), orgID, memberID, user.ID, reason)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			h.presenter.NotFound(c, "member not found")
			return
		}
		if errors.Is(err, appOrganization.ErrCannotModifyHigherRole) {
			h.presenter.Forbidden(c, "cannot suspend member with equal or higher role")
			return
		}
		if err.Error() == "cannot suspend yourself" {
			h.presenter.Forbidden(c, "cannot suspend yourself")
			return
		}
		if err.Error() == "member is already suspended" {
			h.presenter.BadRequest(c, "member is already suspended")
			return
		}
		h.presenter.InternalError(c, "failed to suspend member")
		return
	}

	h.presenter.AdminAction(c, user.ID, "member_suspended", "organization_member", targetLabel, map[string]string{
		"reason": reason,
	})

	h.presenter.OK(c, openapi.MessageResult{
		Message: "member suspended",
	})
}

// Reinstate handles POST /v1/organizations/:id/members/:memberId/reinstate.
// @Summary      Reinstate member
// @Description  Reinstates a suspended organization member
// @Tags         members
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id         path  string  true  "organization ID"
// @Param        memberId   path  string  true  "member ID"
// @Success      200  {object}  openapi.MessageResult  "reinstate member result"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Failure      404  {object}  openapi.ErrorResponse  "member not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Param        body  body  openapi.MemberActionRequest  false  "reason for the change"
// @Router       /organizations/{id}/members/{memberId}/reinstate [post]
func (h *MemberHandler) Reinstate(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	orgID := c.Param("id")
	memberID := c.Param("memberId")

	if orgID == "" || memberID == "" {
		h.presenter.BadRequest(c, "organization id and member id are required")
		return
	}

	reason := bindReason(c)

	target, findErr := h.memberService.FindMember(c.Request.Context(), orgID, memberID)
	targetLabel := memberID
	if findErr == nil && target.ID != "" {
		// The member ID, not the email: the audit list is readable by non-admin
		// members, and an email in the resource label would defeat email redaction.
		targetLabel = target.ID
	}

	err := h.memberService.ReinstateMember(c.Request.Context(), orgID, memberID, user.ID, reason)
	if err != nil {
		if errors.Is(err, organization.ErrMemberNotFound) {
			h.presenter.NotFound(c, "member not found")
			return
		}
		if errors.Is(err, appOrganization.ErrCannotModifyHigherRole) {
			h.presenter.Forbidden(c, "cannot reinstate member with equal or higher role")
			return
		}
		if err.Error() == "cannot reinstate yourself" {
			h.presenter.Forbidden(c, "cannot reinstate yourself")
			return
		}
		if err.Error() == "member is not suspended" {
			h.presenter.BadRequest(c, "member is not suspended")
			return
		}
		h.presenter.InternalError(c, "failed to reinstate member")
		return
	}

	h.presenter.AdminAction(c, user.ID, "member_reinstated", "organization_member", targetLabel, map[string]string{
		"reason": reason,
	})

	h.presenter.OK(c, openapi.MessageResult{
		Message: "member reinstated",
	})
}

// parseMemberStatusFilter maps the ?status= query to a membership lifecycle.
// Absent or "all" means every state except removed, so an administrator sees
// suspended members and can reinstate them.
func parseMemberStatusFilter(raw string) (organization.MemberLifecycle, bool) {
	switch raw {
	case "", "all":
		return "", true
	case "active":
		return organization.MemberLifecycleActive, true
	case "suspended":
		return organization.MemberLifecycleSuspended, true
	default:
		return "", false
	}
}

// bindReason reads the optional "reason" from the request body. The body is optional
// so an older client that sends none still works; a reason that IS supplied is
// recorded verbatim in the audit trail and shown to the affected member, so it is
// trimmed and bounded rather than stored as typed.
func bindReason(c *gin.Context) string {
	var req struct {
		Reason string `json:"reason"`
	}

	// A missing or unparseable body is not an error here: the reason is additive.
	_ = c.ShouldBindJSON(&req)

	return truncateReason(strings.TrimSpace(req.Reason))
}

// truncateReason bounds the reason so one entry cannot dominate the audit table or a
// notification email.
func truncateReason(reason string) string {
	const maxReason = 500

	if len(reason) <= maxReason {
		return reason
	}

	return reason[:maxReason]
}
