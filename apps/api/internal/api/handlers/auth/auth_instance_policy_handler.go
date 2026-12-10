package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.InstanceAuthSettings
	_ openapi.SetInstanceAuthSettingsRequest
	_ openapi.InstanceAuthUsage
	_ openapi.AuthMethodsResult
)

// InstanceAuthHandler owns the deployment-wide authentication policy: who may
// register, which domains and providers are accepted, and whether passwords are
// still allowed. It also reports aggregate usage per sign-in method.
type InstanceAuthHandler struct {
	policy    *appauth.InstanceAuthPolicyService
	users     userdomain.Repository
	presenter *response.Presenter
	config    config.Config
}

// NewInstanceAuthHandler creates the handler.
func NewInstanceAuthHandler(policy *appauth.InstanceAuthPolicyService, users userdomain.Repository, presenter *response.Presenter, cfg config.Config) *InstanceAuthHandler {
	return &InstanceAuthHandler{policy: policy, users: users, presenter: presenter, config: cfg}
}

func settingsFromPolicy(policy appauth.InstanceAuthPolicy) openapi.InstanceAuthSettings {
	return openapi.InstanceAuthSettings{
		RegistrationMode:           policy.RegistrationModeValue(),
		AllowedRegistrationDomains: stringsOrEmpty(policy.AllowedRegistrationDomains),
		GoogleAllowedHd:            stringsOrEmpty(policy.GoogleAllowedHD),
		GithubAllowedOrgs:          stringsOrEmpty(policy.GitHubAllowedOrgs),
		PasswordSignIn:             policy.PasswordSignIn,
		UpdatedAt:                  policy.UpdatedAt,
	}
}

// stringsOrEmpty keeps a never-saved policy's nil slice from marshalling as
// JSON null; the console expects a list and would crash on null.
func stringsOrEmpty(values []string) []string {
	if values == nil {
		return []string{}
	}

	return values
}

func (h *InstanceAuthHandler) providers() (google, github bool) {
	google = h.config.GoogleOAuthClientID != "" && h.config.GoogleOAuthClientSecret != ""
	github = h.config.GitHubOAuthClientID != "" && h.config.GitHubOAuthClientSecret != ""

	return google, github
}

// Methods handles GET /v1/auth/methods. It is public: the login page needs to
// know which methods to draw before anyone has a session.
// @Summary      Available sign-in methods
// @Description  Public availability of password, passkey, Google and GitHub sign-in
// @Tags         authentication
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.AuthMethodsResult  "methods"
// @Router       /auth/methods [get]
func (h *InstanceAuthHandler) Methods(c *gin.Context) {
	password := true
	if policy, err := h.policy.Get(c.Request.Context()); err == nil {
		password = policy.PasswordSignIn
	}
	google, github := h.providers()

	c.JSON(http.StatusOK, openapi.AuthMethodsResult{
		Password: password,
		Passkey:  true,
		Google:   google,
		Github:   github,
	})
}

// Get handles GET /v1/instance/authentication.
// @Summary      Deployment authentication policy
// @Description  Returns the registration mode, domain/provider restrictions and whether password sign-in is allowed
// @Tags         authentication
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.InstanceAuthSettings  "policy"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /instance/authentication [get]
func (h *InstanceAuthHandler) Get(c *gin.Context) {
	policy, err := h.policy.Get(c.Request.Context())
	if err != nil {
		h.presenter.InternalError(c, "failed to read the authentication policy")

		return
	}

	h.presenter.OK(c, settingsFromPolicy(policy))
}

// Set handles PUT /v1/instance/authentication.
//
// The body must carry the complete policy. A partial body is refused rather than
// treated as zero values: a missing password_sign_in would otherwise silently
// disable password sign-in and lock the deployment out.
// @Summary      Update the deployment authentication policy
// @Description  Replaces the registration mode, domain/provider restrictions and password sign-in setting
// @Tags         authentication
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.SetInstanceAuthSettingsRequest  true  "complete policy"
// @Success      200  {object}  openapi.InstanceAuthSettings  "updated policy"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid or incomplete body"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Failure      409  {object}  openapi.ErrorResponse  "policy changed, or the change would lock accounts out"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /instance/authentication [put]
func (h *InstanceAuthHandler) Set(c *gin.Context) {
	var req openapi.SetInstanceAuthSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request")

		return
	}
	if req.RegistrationMode == nil || req.AllowedRegistrationDomains == nil ||
		req.GithubAllowedOrgs == nil || req.GoogleAllowedHd == nil || req.PasswordSignIn == nil {
		h.presenter.BadRequest(c,
			"the complete policy is required: registration_mode, allowed_registration_domains, github_allowed_orgs, google_allowed_hd and password_sign_in")

		return
	}

	ctx := c.Request.Context()
	current, err := h.policy.Get(ctx)
	if err != nil {
		h.presenter.InternalError(c, "failed to read the authentication policy")

		return
	}

	if current.PasswordSignIn && !*req.PasswordSignIn {
		if message, blocked := h.passwordLockoutRisk(ctx, c); blocked {
			h.presenter.Conflict(c, message)

			return
		}
	}

	expected := int64(0)
	if req.ExpectedUpdatedAt != nil {
		expected = *req.ExpectedUpdatedAt
	}

	policy, err := h.policy.Set(ctx, appauth.InstanceAuthPolicy{
		RegistrationMode:           *req.RegistrationMode,
		AllowedRegistrationDomains: req.AllowedRegistrationDomains,
		GoogleAllowedHD:            req.GoogleAllowedHd,
		GitHubAllowedOrgs:          req.GithubAllowedOrgs,
		PasswordSignIn:             *req.PasswordSignIn,
	}, expected)
	switch {
	case errors.Is(err, appauth.ErrPolicyChanged):
		h.presenter.Conflict(c, err.Error())
	case errors.Is(err, appauth.ErrInvalidRegistrationMode),
		errors.Is(err, appauth.ErrInvalidDomain),
		errors.Is(err, appauth.ErrInvalidGitHubOrg):
		h.presenter.BadRequest(c, err.Error())
	case err != nil:
		h.presenter.InternalError(c, "failed to save the authentication policy")
	default:
		if user := middleware.GetUserFromContext(c); user != nil {
			h.presenter.AdminAction(c, user.ID, "instance_auth_policy_changed", "instance", "authentication", map[string]string{
				"registration_mode": policy.RegistrationModeValue(),
				"password_sign_in":  fmt.Sprintf("%t", policy.PasswordSignIn),
				"domains":           fmt.Sprintf("%d", len(policy.AllowedRegistrationDomains)),
				"google_domains":    fmt.Sprintf("%d", len(policy.GoogleAllowedHD)),
				"github_orgs":       fmt.Sprintf("%d", len(policy.GitHubAllowedOrgs)),
			})
		}
		h.presenter.OK(c, settingsFromPolicy(policy))
	}
}

// passwordLockoutRisk reports why turning passwords off would strand accounts.
//
// Two cases are refused outright: nobody can recover if the only configured
// method is a password, and the acting administrator must keep a way back in.
// The console still warns about password-only accounts when a provider is
// configured, because those accounts cannot link one after passwords are off.
func (h *InstanceAuthHandler) passwordLockoutRisk(ctx context.Context, c *gin.Context) (string, bool) {
	counts, err := h.users.AuthMethodCounts(ctx)
	if err != nil {
		return "could not check which accounts would lose their only sign-in method", true
	}

	google, github := h.providers()
	if counts.PasswordOnly > 0 && !google && !github {
		return fmt.Sprintf(
			"%d account(s) can sign in only with a password and no other provider is configured; enable Google or GitHub before turning passwords off",
			counts.PasswordOnly), true
	}

	if user := middleware.GetUserFromContext(c); user != nil {
		only, err := h.users.IsPasswordOnly(ctx, user.ID)
		if err != nil {
			return "could not check your own sign-in methods", true
		}
		if only {
			return "you would lock yourself out: add a passkey or link Google/GitHub before turning passwords off", true
		}
	}

	return "", false
}

// Usage handles GET /v1/instance/authentication/usage.
// @Summary      Sign-in method usage
// @Description  Aggregate account counts per sign-in method, password-only accounts, and provider availability
// @Tags         authentication
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.InstanceAuthUsage  "usage"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /instance/authentication/usage [get]
func (h *InstanceAuthHandler) Usage(c *gin.Context) {
	counts, err := h.users.AuthMethodCounts(c.Request.Context())
	if err != nil {
		h.presenter.InternalError(c, "failed to read sign-in usage")

		return
	}

	google, github := h.providers()

	c.JSON(http.StatusOK, openapi.InstanceAuthUsage{
		TotalAccounts:        counts.Total,
		MFAAccounts:          counts.MFA,
		PasswordOnlyAccounts: counts.PasswordOnly,
		Providers: []openapi.AuthProviderAvailability{
			{ID: "google", Label: "Google", Configured: google},
			{ID: "github", Label: "GitHub", Configured: github},
		},
		Methods: []openapi.AuthMethodUsage{
			{ID: "password", Label: "Password", Accounts: counts.Password},
			{ID: "github", Label: "GitHub", Accounts: counts.GitHub},
			{ID: "google", Label: "Google", Accounts: counts.Google},
			{ID: "passkey", Label: "Passkey", Accounts: counts.Passkeys},
		},
	})
}
