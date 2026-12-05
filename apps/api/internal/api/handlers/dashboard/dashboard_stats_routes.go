package dashboard

import (
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the stats route on the caller's group. The group is
// already /v1/dashboard, so adding another "/dashboard" here nested the route at
// /v1/dashboard/dashboard/stats and the console's /v1/dashboard/stats read
// returned 404 (and therefore zeroed every estate count).
func (h *StatsHandler) RegisterRoutes(r *gin.RouterGroup, membershipChecker middleware.OrganizationMembershipChecker) {
	// Dashboard routes require organization context for multi-tenant isolation.
	statsGroup := r.Group("")
	statsGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	statsGroup.Use(middleware.NewOrganizationMembership(membershipChecker).Middleware())
	statsGroup.GET("/stats", h.GetStats)
}
