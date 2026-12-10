package command

import (
	"net/http"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/assets"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	domaincommand "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// assetInstallRequest is the console's push: a release tag and the asset in it.
type assetInstallRequest struct {
	Tag       string `json:"tag" binding:"required"`
	Asset     string `json:"asset" binding:"required"`
	VerifySHA bool   `json:"verifySha"`
}

// HandleAssetInstall handles POST /v1/device/:imei/assets/install.
//
// The bytes never travel through the API: the handler resolves the release asset
// to its download URL and digest and dispatches the same ASSET_INSTALL command a
// caller could send by hand. The device downloads from the release, verifies the
// digest and reports the stages; this endpoint only decides *what* to install.
//
// @Summary      Push a release asset to a device
// @Description  Resolves a release asset and dispatches ASSET_INSTALL to the device
// @Tags         assets
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device id"
// @Param        body  body  object  true  "tag and asset"
// @Success      202  {object}  openapi.CommandDispatchResult  "dispatch result"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      404  {object}  openapi.ErrorResponse  "release, asset or device not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /device/{imei}/assets/install [post]
func (h *ExecuteHandler) HandleAssetInstall(c *gin.Context) {
	imei := c.Param("imei")

	var body assetInstallRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			"tag and asset are required",
		))

		return
	}

	if h.assets == nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeInternalServerError,
			"the asset catalog is not configured",
		))

		return
	}

	release, err := h.assets.Get(c.Request.Context(), body.Tag)
	if err != nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeInternalServerError,
			"failed to read releases",
		))

		return
	}
	if release == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "release not found"})

		return
	}

	asset := findAsset(release.Assets, body.Asset)
	if asset == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "asset not found"})

		return
	}
	if asset.SHA256 == "" {
		// The digest is what the device verifies. A release asset without one is a
		// broken release, and installing it would be installing unverified bytes.
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			"asset has no digest; refusing an unverifiable install",
		))

		return
	}

	// The GitHub digest is authoritative, but the publisher's own SHA256SUMS is a
	// second check: a disagreement means the release is broken, so it is refused
	// rather than installing bytes one of the two sources disagrees with.
	if verifyErr := h.assets.VerifyDigest(c.Request.Context(), release.Tag, asset.Name, asset.SHA256); verifyErr != nil {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			verifyErr.Error(),
		))

		return
	}

	req := commandRequest{
		Command: domaincommand.TypeAssetInstall,
		Args: map[string]interface{}{
			"kind":      asset.Kind,
			"name":      asset.Name,
			"url":       asset.DownloadURL,
			"sha256":    asset.SHA256,
			"sizeBytes": asset.Size,
			"arch":      asset.Arch,
			"version":   release.Tag,
			"target":    targetForKind(asset.Kind),
		},
		Nonce: uuid.NewString(),
	}

	if verr := h.validateCommandRequest(imei, req.Command, req.Nonce); verr != nil {
		_ = c.Error(verr)

		return
	}

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			"organization context required",
		))

		return
	}

	if deviceErr := h.verifyDeviceInOrganization(c.Request.Context(), imei, orgID); deviceErr != nil {
		_ = c.Error(domainerrors.NewServerError(domainerrors.CodeResourceNotFound, "device not found"))

		return
	}

	if !h.signingPolicyAllows(c.Request.Context(), imei) {
		_ = c.Error(domainerrors.NewServerError(
			domainerrors.CodeValidationFailed,
			"this device requires signed commands but has no registered signing key",
		))

		return
	}

	if !h.authorizeCommand(c, req, imei) {
		return
	}

	cmdResp, frame, err := h.sendCommandAndBuildFrame(c, imei, req)
	if err != nil {
		return
	}

	delivery := h.deliverCommand(c, imei, frame, cmdResp)

	user := middleware.GetUserFromContext(c)
	actorType, actorEmail := "user", ""
	if user != nil {
		actorEmail = user.Email
	}
	oldState := ""
	if delivery == "sent" {
		oldState = "pending"
	}

	h.audit.CommandExecuted(c.Request.Context(), audit.CommandExecutedEvent{
		UserID:     userIDFromContext(c),
		DeviceID:   imei,
		Command:    req.Command,
		DispatchID: cmdResp.DispatchID,
		IPAddress:  c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TraceID:    middleware.GetTraceID(c),
		RiskTier:   string(domaincommand.LookupRiskProfile(req.Command).Tier),
		Result:     audit.ResultSuccess,
		ActorType:  actorType,
		ActorEmail: actorEmail,
		OldValue:   oldState,
		NewValue:   delivery,
	})

	c.JSON(http.StatusAccepted, openapi.CommandDispatchResult{
		Status:       delivery,
		DeviceOnline: delivery == "sent",
		DispatchID:   cmdResp.DispatchID,
		CommandID:    cmdResp.CommandID,
		ServerTime:   time.Now().Unix(),
	})
}

func findAsset(assets []assets.Asset, name string) *assets.Asset {
	for i := range assets {
		if assets[i].Name == name {
			return &assets[i]
		}
	}

	return nil
}

// targetForKind is where the device places the asset: the APK goes to the package
// installer, everything else lands in the container.
func targetForKind(kind string) string {
	if kind == "apk" {
		return "app"
	}

	return "container"
}
