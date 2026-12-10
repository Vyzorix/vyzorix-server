package auth

import (
	"errors"
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.MeAuthenticationResult
	_ openapi.SetPasswordRequest
	_ openapi.MessageResult
)

// MeAuthenticationHandler owns the signed-in user's own sign-in methods:
// linked OAuth accounts and the account password.
type MeAuthenticationHandler struct {
	authService *appauth.AuthService
	presenter   *response.Presenter
	config      config.Config
}

// NewMeAuthenticationHandler creates the handler.
func NewMeAuthenticationHandler(authService *appauth.AuthService, cfg config.Config, presenter *response.Presenter) *MeAuthenticationHandler {
	return &MeAuthenticationHandler{authService: authService, config: cfg, presenter: presenter}
}

// Get handles GET /v1/auth/me/authentication.
// @Summary      My sign-in methods
// @Description  Lists the OAuth providers this account can link, whether each is linked, and whether the account has a password
// @Tags         authentication
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.MeAuthenticationResult  "sign-in methods"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/me/authentication [get]
func (h *MeAuthenticationHandler) Get(c *gin.Context) {
	account := middleware.GetUserFromContext(c)
	if account == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	identity, err := h.authService.LinkedIdentity(c.Request.Context(), account.ID)
	if err != nil {
		h.presenter.InternalError(c, "failed to read your sign-in methods")

		return
	}

	providers := []openapi.MeAuthProvider{
		{
			ID:         "github",
			Label:      "GitHub",
			Configured: h.config.GitHubOAuthClientID != "" && h.config.GitHubOAuthClientSecret != "",
			Connected:  identity.GitHub,
		},
		{
			ID:         "google",
			Label:      "Google",
			Configured: h.config.GoogleOAuthClientID != "" && h.config.GoogleOAuthClientSecret != "",
			Connected:  identity.Google,
		},
	}

	c.JSON(http.StatusOK, openapi.MeAuthenticationResult{
		Providers:   providers,
		HasPassword: identity.HasPassword,
	})
}

// Unlink handles DELETE /v1/auth/me/authentication/:provider.
// @Summary      Disconnect a sign-in provider
// @Description  Removes a linked GitHub or Google identity. Refused when it would leave the account with no way to sign in.
// @Tags         authentication
// @Accept       json
// @Produce      json
// @Param        provider  path  string  true  "github or google"
// @Success      200  {object}  openapi.MessageResult  "disconnected"
// @Failure      400  {object}  openapi.ErrorResponse  "unknown provider"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      422  {object}  openapi.ErrorResponse  "last sign-in method"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/me/authentication/{provider} [delete]
func (h *MeAuthenticationHandler) Unlink(c *gin.Context) {
	account := middleware.GetUserFromContext(c)
	if account == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	err := h.authService.UnlinkProvider(c.Request.Context(), account.ID, c.Param("provider"))
	switch {
	case errors.Is(err, appauth.ErrProviderUnknown):
		h.presenter.BadRequest(c, "unknown sign-in provider")
	case errors.Is(err, appauth.ErrLastSignInMethod):
		h.presenter.UnprocessableEntity(c, "Set a password or connect another provider before disconnecting this one.")
	case err != nil:
		h.presenter.InternalError(c, "failed to disconnect the provider")
	default:
		c.JSON(http.StatusOK, openapi.MessageResult{Message: "disconnected"})
	}
}

// SetPassword handles POST /v1/auth/me/password.
// @Summary      Set or change the account password
// @Description  Sets a first password on an OAuth-only account, or changes an existing one. A change requires the current password.
// @Tags         authentication
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.SetPasswordRequest  true  "password"
// @Success      200  {object}  openapi.MessageResult  "saved"
// @Failure      400  {object}  openapi.ErrorResponse  "password does not meet the policy"
// @Failure      401  {object}  openapi.ErrorResponse  "current password is incorrect"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/me/password [post]
func (h *MeAuthenticationHandler) SetPassword(c *gin.Context) {
	account := middleware.GetUserFromContext(c)
	if account == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	var req openapi.SetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request")

		return
	}

	err := h.authService.SetPassword(c.Request.Context(), account.ID, req.CurrentPassword, req.NewPassword)
	switch {
	case errors.Is(err, application.ErrInvalidCredentials):
		h.presenter.Unauthorized(c, "current password is incorrect")
	case errors.Is(err, application.ErrInvalidInput):
		h.presenter.BadRequest(c, err.Error())
	case err != nil:
		h.presenter.InternalError(c, "failed to save the password")
	default:
		c.JSON(http.StatusOK, openapi.MessageResult{Message: "password saved"})
	}
}
