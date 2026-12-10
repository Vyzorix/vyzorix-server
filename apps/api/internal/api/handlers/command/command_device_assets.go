package command

import (
	"net/http"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/deviceasset"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/gin-gonic/gin"
)

// maxReportedAssets bounds one snapshot. A device has a handful of kinds; a body
// with hundreds is not a snapshot, and refusing it keeps the table bounded.
const maxReportedAssets = 64

// deviceAssetDTO is one installed asset on the wire, in both directions.
type deviceAssetDTO struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	SHA256      string `json:"sha256"`
	Arch        string `json:"arch"`
	State       string `json:"state"`
	InstalledAt int64  `json:"installedAt"`
}

// reportDeviceAssetsRequest is the device's full snapshot.
type reportDeviceAssetsRequest struct {
	Assets []deviceAssetDTO `json:"assets"`
}

// ReportDeviceAssets handles POST /v1/device/:imei/assets.
//
// The device is authenticated by its own keypair signature (requireHMAC has bound
// the request to :imei), and it reports its whole marker set. The write is a
// replace, so an asset the device no longer has disappears from the console rather
// than lingering as installed.
//
// @Summary      Report installed assets
// @Description  A device reports the release assets it has verified and installed
// @Tags         assets
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "device id"
// @Param        body  body  object  true  "installed asset snapshot"
// @Success      200  {object}  map[string]interface{}  "reported count"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid snapshot"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/assets [post]
func (h *ExecuteHandler) ReportDeviceAssets(c *gin.Context) {
	imei := c.Param("imei")
	if h.deviceAssets == nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeInternalServerError,
			"the installed-asset store is not configured",
		))

		return
	}

	var body reportDeviceAssetsRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			"invalid asset snapshot",
		))

		return
	}
	if len(body.Assets) > maxReportedAssets {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			"too many assets in one snapshot",
		))

		return
	}

	now := time.Now().UnixMilli()
	assets := make([]deviceasset.Asset, 0, len(body.Assets))
	for _, a := range body.Assets {
		kind := strings.TrimSpace(a.Kind)
		name := strings.TrimSpace(a.Name)
		if kind == "" || name == "" {
			_ = c.Error(domainerrors.NewServerError(
				domainerrors.CodeValidationFailed,
				"every asset needs a kind and a name",
			))

			return
		}
		state := strings.TrimSpace(a.State)
		if state == "" {
			state = "installed"
		}
		installedAt := a.InstalledAt
		if installedAt <= 0 {
			installedAt = now
		}
		assets = append(assets, deviceasset.Asset{
			Kind:        kind,
			Name:        name,
			Version:     strings.TrimSpace(a.Version),
			SHA256:      strings.TrimSpace(a.SHA256),
			Arch:        strings.TrimSpace(a.Arch),
			State:       state,
			InstalledAt: installedAt,
			ReportedAt:  now,
		})
	}

	if err := h.deviceAssets.Replace(c.Request.Context(), imei, assets); err != nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeInternalServerError,
			"failed to store the asset snapshot",
		))

		return
	}

	if h.log != nil {
		h.log.Info("asset snapshot reported", "device", imei, "assets", len(assets))
	}

	c.JSON(http.StatusOK, gin.H{"reported": len(assets)})
}

// ListAssetAdoption handles GET /v1/assets/adoption.
//
// It answers "how many devices in this estate are on this digest, and how many are
// behind it" for every kind the estate reports. The page joins it with the release
// list so a card can say "2 installed · 14 behind" without guessing.
//
// @Summary      Count devices per installed asset digest
// @Tags         assets
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  map[string]interface{}  "adoption counts"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /assets/adoption [get]
func (h *ExecuteHandler) ListAssetAdoption(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			"organization context required",
		))

		return
	}

	if h.deviceAssets == nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeInternalServerError,
			"the installed-asset store is not configured",
		))

		return
	}

	rows, err := h.deviceAssets.AdoptionByOrganization(c.Request.Context(), orgID)
	if err != nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeInternalServerError,
			"failed to read adoption counts",
		))

		return
	}

	out := make([]gin.H, 0, len(rows))
	for _, a := range rows {
		out = append(out, gin.H{
			"kind":      a.Kind,
			"sha256":    a.SHA256,
			"installed": a.Installed,
			"total":     a.Total,
			"behind":    a.Behind,
		})
	}

	c.JSON(http.StatusOK, gin.H{"adoption": out})
}

// ListDeviceAssets handles GET /v1/device/:imei/assets.
//
// The read side the assets page joins with the release list: per kind, what the
// device has and the digest it verified.
//
// @Summary      List a device's installed assets
// @Tags         assets
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device id"
// @Success      200  {object}  map[string]interface{}  "installed assets"
// @Failure      404  {object}  openapi.ErrorResponse  "device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/assets [get]
func (h *ExecuteHandler) ListDeviceAssets(c *gin.Context) {
	imei := c.Param("imei")

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			"organization context required",
		))

		return
	}

	if err := h.verifyDeviceInOrganization(c.Request.Context(), imei, orgID); err != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeResourceNotFound, "device not found"))

		return
	}

	if h.deviceAssets == nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeInternalServerError,
			"the installed-asset store is not configured",
		))

		return
	}

	assets, err := h.deviceAssets.ListByDevice(c.Request.Context(), imei)
	if err != nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeInternalServerError,
			"failed to read installed assets",
		))

		return
	}

	out := make([]deviceAssetDTO, 0, len(assets))
	for _, a := range assets {
		out = append(out, deviceAssetDTO{
			Kind:        a.Kind,
			Name:        a.Name,
			Version:     a.Version,
			SHA256:      a.SHA256,
			Arch:        a.Arch,
			State:       a.State,
			InstalledAt: a.InstalledAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"deviceId": imei,
		"assets":   out,
	})
}
