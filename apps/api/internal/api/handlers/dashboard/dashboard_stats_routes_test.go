package dashboard

import (
	"testing"

	"github.com/gin-gonic/gin"
)

// TestStatsRoutePath pins the public path. The handler is handed the already
// prefixed /v1/dashboard group; adding another "/dashboard" nested it at
// /v1/dashboard/dashboard/stats, so the console's /v1/dashboard/stats read
// 404'd and every estate count rendered as zero.
func TestStatsRoutePath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/v1")
	dashboard := v1.Group("/dashboard")

	(&StatsHandler{}).RegisterRoutes(dashboard, nil)

	for _, route := range r.Routes() {
		if route.Method == "GET" && route.Path == "/v1/dashboard/stats" {
			return
		}
	}
	t.Fatalf("GET /v1/dashboard/stats is not registered; routes: %+v", r.Routes())
}
