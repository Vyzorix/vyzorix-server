// Package instance exposes deployment-scoped diagnostics to instance admins.
package instance

import (
	"context"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var _ openapi.SystemInfoResult

// SystemInfoHandler reports the build, runtime and database facts of this
// deployment. It is instance-scoped: authority comes from the caller's
// InstanceRole, never from an organisation membership.
type SystemInfoHandler struct {
	startedAt time.Time
	db        *storage.SQLite
	version   string
}

func NewSystemInfoHandler(version string, db *storage.SQLite) *SystemInfoHandler {
	if version == "" {
		version = "dev"
	}

	return &SystemInfoHandler{version: version, db: db, startedAt: time.Now()}
}

// Get handles GET /v1/instance/system.
// @Summary      Get system information
// @Description  Returns the build, runtime, database and row-count details for this deployment (instance admin only)
// @Tags         instance
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.SystemInfoResult  "system information"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Router       /instance/system [get]
func (h *SystemInfoHandler) Get(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	name, _ := os.Hostname()
	info := openapi.SystemInfoResult{
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Version:       h.version,
		GoVersion:     runtime.Version(),
		Hostname:      name,
		UptimeSeconds: int64(time.Since(h.startedAt).Seconds()),
		Goroutines:    runtime.NumGoroutine(),
		GoNumCpu:      runtime.NumCPU(),
		Database:      "unknown",
	}

	if h.db != nil {
		info.Database = string(h.db.Backend())

		var schemaVersion int
		_ = h.db.DB().QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM schema_migrations`).Scan(&schemaVersion)
		info.SchemaVersion = schemaVersion

		var deviceCount, orgCount, userCount int
		_ = h.db.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM devices`).Scan(&deviceCount)
		_ = h.db.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM organizations WHERE is_active = 1`).Scan(&orgCount)
		_ = h.db.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&userCount)
		info.DeviceCount = deviceCount
		info.OrgCount = orgCount
		info.UserCount = userCount
	}

	c.JSON(http.StatusOK, info)
}
