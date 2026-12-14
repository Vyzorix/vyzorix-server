package middleware

import (
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/gin-gonic/gin"
)

// RequireOrgRole returns middleware that requires a minimum role level in the
// organization. It is a coarse floor-check — "at least this role" — used where
// the gate is about being a member at all (e.g. reading the user roster), not
// about a specific resource or action. For anything resource-scoped, use the
// scoped permission engine (internal/domain/permission) via Server.requireScope
// instead: that is the live gate on 185+ routes and the one that should grow.
func RequireOrgRole(minRole organization.OrganizationRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := GetUserFromContext(c)
		if user == nil {
			responses.RespondStructured(c, http.StatusUnauthorized,
				"authentication required",
			)
			c.Abort()
			return
		}

		membership := user.GetMembership(GetOrganizationID(c))
		if membership == nil || !membership.IsActive() || membership.Role.Level() < minRole.Level() {
			responses.RespondStructured(c, http.StatusForbidden,
				"insufficient organization role",
			)
			c.Abort()
			return
		}

		c.Next()
	}
}
