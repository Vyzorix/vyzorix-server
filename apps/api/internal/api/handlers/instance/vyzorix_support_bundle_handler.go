// Package instance exposes deployment-scoped diagnostics to instance admins.
package instance

import (
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers/admin"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var _ openapi.SupportBundleResult

// SupportBundleHandler exposes the same bundle as the super-admin route, under
// the instance scope. It is a thin wrapper so the spec carries the instance
// path; the payload and its guards stay in the admin handler.
type SupportBundleHandler struct {
	inner *admin.SupportBundleHandler
}

func NewSupportBundleHandler(db *storage.SQLite) *SupportBundleHandler {
	return &SupportBundleHandler{inner: admin.NewSupportBundleHandler(db)}
}

// Get handles GET /v1/instance/support-bundle.
// @Summary      Get support bundle
// @Description  Returns a diagnostic support bundle with runtime and DB stats (instance admin only)
// @Tags         instance
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.SupportBundleResult  "support bundle"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Router       /instance/support-bundle [get]
func (h *SupportBundleHandler) Get(c *gin.Context) {
	h.inner.GetBundle(c)
}

// GetBundle keeps the super-admin route (GET /v1/admin/support-bundle) working
// against the same wrapper, so one instance serves both scopes.
func (h *SupportBundleHandler) GetBundle(c *gin.Context) {
	h.inner.GetBundle(c)
}
