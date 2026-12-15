package auth

import (
	"errors"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

func authOrgsToOpenAPI(in []auth.OrganizationInfo) []openapi.Organization {
	out := make([]openapi.Organization, len(in))
	for i, o := range in {
		out[i] = openapi.Organization{
			ID:        o.ID,
			Name:      o.Name,
			IsActive:  o.IsActive,
			Lifecycle: o.Lifecycle,
		}
	}
	return out
}

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.SelectOrganizationRequest
	_ openapi.SelectOrganizationResult
	_ openapi.OrganizationListResult
	_ openapi.LoginRequest
	_ openapi.LoginResult
	_ openapi.ErrorResponse
)

// OrganizationHandler handles organization selection requests.
type OrganizationHandler struct {
	authService *auth.AuthService
	presenter   *response.Presenter

	orgListMu    sync.Mutex
	orgListCache map[string]orgListEntry
}

type orgListEntry struct {
	orgs    []openapi.Organization
	expires time.Time
}

// orgListCacheTTL bounds how stale the org picker list may be. Membership changes
// are rare; a short TTL removes the per-request N+1 (one org lookup per
// membership) without a meaningful staleness window.
const orgListCacheTTL = 15 * time.Second

// NewOrganizationHandler creates a new OrganizationHandler.
func NewOrganizationHandler(authService *auth.AuthService, presenter *response.Presenter) *OrganizationHandler {
	return &OrganizationHandler{
		authService:  authService,
		presenter:    presenter,
		orgListCache: map[string]orgListEntry{},
	}
}

// SelectOrganization handles POST /v1/auth/organizations/select.
// This endpoint allows users with multiple organization memberships to switch between them.
// @Summary      Select organization
// @Description  Switches the user's active organization context
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.SelectOrganizationRequest  true  "organization selection"
// @Success      200  {object}  openapi.SelectOrganizationResult  "selection result"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      403  {object}  openapi.ErrorResponse  "access denied"
// @Router       /auth/organizations/select [post]
func (h *OrganizationHandler) SelectOrganization(c *gin.Context) {
	// Get user and session from context (set by cookieAuth middleware).
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	sessVal, exists := c.Get("session")
	if !exists {
		h.presenter.Unauthorized(c, "session invalid or expired")
		return
	}
	sess, ok := sessVal.(*session.Session)
	if !ok || sess == nil {
		h.presenter.Unauthorized(c, "session invalid or expired")
		return
	}

	// Parse request.
	var req dto.SelectOrganizationRequest
	if bindErr := c.ShouldBindJSON(&req); bindErr != nil {
		h.presenter.BadRequest(c, "organization_id is required")
		return
	}

	if req.OrganizationID == "" {
		h.presenter.BadRequest(c, "organization_id is required")
		return
	}

	// Select organization.
	result, err := h.authService.SelectOrganization(c.Request.Context(), user.ID, sess.ID, req.OrganizationID)
	if err != nil {
		if errors.Is(err, application.ErrForbidden) {
			h.presenter.Forbidden(c, "you are not a member of this organization")
			return
		}
		if errors.Is(err, application.ErrUnauthorized) {
			h.presenter.Unauthorized(c, "session invalid or expired")
			return
		}
		h.presenter.InternalError(c, "an error occurred selecting organization")
		return
	}

	h.presenter.OK(c, openapi.SelectOrganizationResult{
		OrganizationID:   result.OrganizationID,
		OrganizationName: result.OrganizationName,
		Role:             string(result.Role),
	})
}

// GetOrganizations handles GET /v1/auth/organizations.
// This endpoint returns all organizations the user is a member of.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.OrganizationListResult  "user's organizations"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/organizations [get]
func (h *OrganizationHandler) GetOrganizations(c *gin.Context) {
	// Get user from context (set by cookieAuth middleware).
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	now := time.Now()
	h.orgListMu.Lock()
	if e, ok := h.orgListCache[user.ID]; ok && now.Before(e.expires) {
		h.orgListMu.Unlock()
		h.presenter.OK(c, openapi.OrganizationListResult{Organizations: e.orgs})
		return
	}
	h.orgListMu.Unlock()

	orgs, err := h.authService.GetUserOrganizations(c.Request.Context(), user)
	if err != nil {
		h.presenter.InternalError(c, "an error occurred fetching organizations")
		return
	}
	out := authOrgsToOpenAPI(orgs)

	h.orgListMu.Lock()
	if len(h.orgListCache) >= 4096 {
		for k, e := range h.orgListCache {
			if now.After(e.expires) {
				delete(h.orgListCache, k)
			}
		}
	}
	h.orgListCache[user.ID] = orgListEntry{orgs: out, expires: now.Add(orgListCacheTTL)}
	h.orgListMu.Unlock()

	h.presenter.OK(c, openapi.OrganizationListResult{
		Organizations: out,
	})
}
