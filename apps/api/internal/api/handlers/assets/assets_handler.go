package assets

import (
	"log/slog"
	"net/http"
	"time"

	assetsapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/assets"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/gin-gonic/gin"
)

// Handler serves the release list the assets page reads.
type Handler struct {
	service *assetsapp.Service
	log     *slog.Logger
}

// NewHandler builds the read handler.
func NewHandler(service *assetsapp.Service, log *slog.Logger) *Handler {
	return &Handler{service: service, log: log}
}

// List handles GET /v1/assets.
//
// @Summary      List releases and their assets
// @Description  Reads the release repo live and classifies each asset by kind and architecture
// @Tags         assets
// @Produce      json
// @Success      200  {object}  map[string]interface{}  "releases, newest first"
// @Failure      502  {object}  map[string]interface{}  "releases repo unreachable"
// @Router       /v1/assets [get]
func (h *Handler) List(c *gin.Context) {
	releases, err := h.service.List(c.Request.Context())
	if err != nil {
		if h.log != nil {
			h.log.Warn("assets: could not read the releases repo", "error", err)
		}
		_ = c.Error(apperrors.NewServerError(
			apperrors.CodeInternalServerError,
			"Failed to read releases",
		))

		return
	}

	c.JSON(http.StatusOK, gin.H{
		"releases":   releases,
		"fetched_at": h.service.FetchedAt().UTC().Format(time.RFC3339),
	})
}

// Get handles GET /v1/assets/:tag.
//
// @Summary      One release with its assets
// @Tags         assets
// @Produce      json
// @Param        tag  path  string  true  "release tag"
// @Success      200  {object}  map[string]interface{}  "release"
// @Failure      404  {object}  map[string]interface{}  "not found"
// @Failure      502  {object}  map[string]interface{}  "releases repo unreachable"
// @Router       /v1/assets/{tag} [get]
func (h *Handler) Get(c *gin.Context) {
	release, err := h.service.Get(c.Request.Context(), c.Param("tag"))
	if err != nil {
		if h.log != nil {
			h.log.Warn("assets: could not read the releases repo", "error", err)
		}
		_ = c.Error(apperrors.NewServerError(
			apperrors.CodeInternalServerError,
			"Failed to read releases",
		))

		return
	}
	if release == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "release not found"})

		return
	}

	c.JSON(http.StatusOK, release)
}
