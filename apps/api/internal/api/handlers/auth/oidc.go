package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appsvc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	orgapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	oidcdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/oidc"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	oidcclient "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/oidc"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

const (
	oidcLoginStateTTL   = 10 * time.Minute
	oidcStateCookieName = "vyzorix_sso_state"
)

// OIDCHandler serves per-organisation OpenID Connect sign-in and the admin
// configuration surface.
type OIDCHandler struct {
	configs     oidcdomain.Repository
	orgs        organization.OrganizationRepository
	service     *orgapp.OIDCService
	client      *oidcclient.Client
	authService *appsvc.AuthService
	members     *orgapp.MemberService
	sessionMgr  *infraauth.SessionManager
	presenter   *response.Presenter
	cfg         config.Config
}

// NewOIDCHandler creates the handler.
func NewOIDCHandler(
	configs oidcdomain.Repository,
	service *orgapp.OIDCService,
	client *oidcclient.Client,
	authService *appsvc.AuthService,
	members *orgapp.MemberService,
	orgs organization.OrganizationRepository,
	sessionMgr *infraauth.SessionManager,
	cfg config.Config,
	presenter *response.Presenter,
) *OIDCHandler {
	return &OIDCHandler{
		configs:     configs,
		service:     service,
		client:      client,
		authService: authService,
		members:     members,
		orgs:        orgs,
		sessionMgr:  sessionMgr,
		cfg:         cfg,
		presenter:   presenter,
	}
}

// RegisterPublicRoutes adds the session-free SSO endpoints to the auth group.
//
// Starting a flow is a sign-in attempt, so it shares the existing credential
// rate limit. Status and callback traffic is provider-driven and separate, so it
// uses a dedicated SSO budget: a burst of callbacks must not exhaust the
// password/passkey allowance (or the other way round).
func (h *OIDCHandler) RegisterPublicRoutes(rg *gin.RouterGroup, authLimiter, ssoLimiter gin.HandlerFunc) {
	rg.GET("/sso/:orgId", ssoLimiter, h.Status)
	rg.GET("/sso/:orgId/start", authLimiter, h.Start)
	rg.GET("/oidc/callback", ssoLimiter, h.Callback)
}

// Status handles GET /v1/auth/sso/:orgId.
// @Summary      SSO availability
// @Description  Reports whether an organisation offers SSO and the button label, without exposing configuration secrets
// @Tags         authentication
// @Produce      json
// @Param        orgId  path  string  true  "organisation id"
// @Success      200  {object}  openapi.OIDCStatus  "availability"
// @Router       /auth/sso/{orgId} [get]
func (h *OIDCHandler) Status(c *gin.Context) {
	cfg, err := h.service.Get(c.Request.Context(), c.Param("orgId"))
	if errors.Is(err, oidcdomain.ErrNotFound) {
		c.JSON(http.StatusOK, openapi.OIDCStatus{Enabled: false})

		return
	}
	if err != nil {
		h.presenter.InternalError(c, "failed to read the SSO configuration")

		return
	}

	c.JSON(http.StatusOK, openapi.OIDCStatus{Enabled: cfg.Enabled, ButtonLabel: cfg.ButtonLabel})
}

// Start handles GET /v1/auth/sso/:orgId/start.
// @Summary      Begin SSO sign-in
// @Description  Redirects to the organisation's OpenID Connect provider
// @Tags         authentication
// @Param        orgId  path  string  true  "organisation id"
// @Success      307  {string}  string  "redirect to the provider"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/sso/{orgId}/start [get]
func (h *OIDCHandler) Start(c *gin.Context) {
	ctx := c.Request.Context()
	cfg, err := h.service.Get(ctx, c.Param("orgId"))
	if errors.Is(err, oidcdomain.ErrNotFound) || (err == nil && !cfg.Enabled) {
		h.fail(c, "SSO is not enabled for this organisation")

		return
	}
	if err != nil {
		h.fail(c, "could not read the SSO configuration")

		return
	}

	if !h.organizationActive(ctx, cfg.OrganizationID) {
		h.fail(c, "this organisation is not active")

		return
	}

	provider, err := h.client.Discover(ctx, cfg.Issuer)
	if err != nil {
		h.fail(c, "the identity provider could not be reached")

		return
	}

	state, err := randomToken(32)
	if err != nil {
		h.fail(c, "could not start the SSO flow")

		return
	}
	nonce, err := randomToken(32)
	if err != nil {
		h.fail(c, "could not start the SSO flow")

		return
	}
	verifier, err := randomToken(48)
	if err != nil {
		h.fail(c, "could not start the SSO flow")

		return
	}

	now := time.Now().UTC()
	if stateErr := h.configs.CreateLoginState(ctx, &oidcdomain.LoginState{
		State:          state,
		OrganizationID: cfg.OrganizationID,
		Nonce:          nonce,
		CodeVerifier:   verifier,
		RedirectURL:    h.cfg.FrontendURL + "/app/devices",
		ExpiresAt:      now.Add(oidcLoginStateTTL).UnixMilli(),
		CreatedAt:      now.UnixMilli(),
	}); stateErr != nil {
		h.fail(c, "could not start the SSO flow")

		return
	}

	authURL, err := h.client.AuthURL(provider, cfg.ClientID, h.callbackURL(), cfg.Scopes, state, nonce, verifier)
	if err != nil {
		h.fail(c, "could not build the SSO request")

		return
	}

	h.setStateCookie(c, state)
	c.Redirect(http.StatusTemporaryRedirect, authURL)
}

// Callback handles GET /v1/auth/oidc/callback.
// @Summary      Finish SSO sign-in
// @Description  Verifies the provider response, provisions the account and sets the session cookie
// @Tags         authentication
// @Param        code   query  string  false  "authorization code"
// @Param        state  query  string  false  "state"
// @Success      307  {string}  string  "redirect to the app"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/oidc/callback [get]
//
//nolint:gocyclo,funlen // one branch per OIDC provider quirk; splitting it would scatter the flow.
func (h *OIDCHandler) Callback(c *gin.Context) {
	if h.authService == nil || h.members == nil || h.sessionMgr == nil {
		h.fail(c, "SSO is not configured on this server")

		return
	}

	ctx := c.Request.Context()

	if providerError := c.Query("error"); providerError != "" {
		description := c.Query("error_description")
		if description == "" {
			description = providerError
		}
		h.clearStateCookie(c)
		h.fail(c, description)

		return
	}

	code := c.Query("code")
	state := c.Query("state")
	if code == "" || state == "" {
		h.clearStateCookie(c)
		h.fail(c, "the identity provider did not return an authorization code")

		return
	}

	stateCookie, err := c.Cookie(oidcStateCookieName)
	if err != nil || stateCookie != state {
		h.clearStateCookie(c)
		h.fail(c, "the sign-in attempt did not originate in this browser; try again")

		return
	}
	h.clearStateCookie(c)

	loginState, err := h.configs.ConsumeLoginState(ctx, state)
	if err != nil {
		h.fail(c, "the sign-in attempt expired or was already used; try again")

		return
	}

	cfg, err := h.service.Get(ctx, loginState.OrganizationID)
	if err != nil || !cfg.Enabled {
		h.fail(c, "SSO is not enabled for this organisation")

		return
	}
	if !h.organizationActive(ctx, cfg.OrganizationID) {
		h.fail(c, "this organisation is not active")

		return
	}

	provider, err := h.client.Discover(ctx, cfg.Issuer)
	if err != nil {
		h.fail(c, "the identity provider could not be reached")

		return
	}

	tokens, err := h.client.Exchange(ctx, provider, cfg.ClientID, cfg.ClientSecret, h.callbackURL(), code, loginState.CodeVerifier)
	if err != nil {
		h.fail(c, "the identity provider refused the sign-in")

		return
	}

	claims, err := h.client.VerifyIDToken(ctx, provider, cfg.ClientID, tokens.IDToken, loginState.Nonce)
	if err != nil {
		h.fail(c, "the identity provider returned an identity that could not be verified")

		return
	}

	if claims.Email == "" && tokens.AccessToken != "" {
		info, infoErr := h.client.UserInfo(ctx, provider, tokens.AccessToken)
		if infoErr == nil {
			if info.Subject != "" && info.Subject != claims.Subject {
				h.fail(c, "the identity provider returned inconsistent identities")

				return
			}
			claims.Email = info.Email
			claims.EmailVerified = info.EmailVerified
			if claims.Name == "" {
				claims.Name = info.Name
			}
		}
	}
	if claims.Email == "" || !claims.EmailVerified {
		h.fail(c, "the identity provider did not return a verified email address")

		return
	}
	if !orgapp.EmailAllowed(cfg, claims.Email) {
		h.fail(c, "this email domain is not allowed to sign in to this organisation")

		return
	}

	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = claims.Email
	}

	result, err := h.authService.FindOrCreateOIDCUser(ctx, provider.Issuer, claims.Subject, claims.Email, name, cfg.AutoProvision)
	if errors.Is(err, appsvc.ErrOIDCAccountNotFound) {
		h.fail(c, "no account is linked to this identity; ask an organisation administrator to invite you")

		return
	}
	if err != nil {
		h.fail(c, "could not sign you in")

		return
	}

	if membershipErr := h.members.EnsureSSOMembership(ctx, cfg.OrganizationID, result.User.ID, organization.OrganizationRole(cfg.DefaultRole)); membershipErr != nil {
		switch {
		case errors.Is(membershipErr, orgapp.ErrMemberSuspended):
			h.fail(c, "your membership of this organisation is suspended")
		case errors.Is(membershipErr, organization.ErrMaxMembersReached):
			h.fail(c, "this organisation has reached its member limit")
		default:
			h.fail(c, "could not add you to this organisation")
		}

		return
	}

	fp := deviceKeyFromRequestOrEmpty(c, result.User.Email)
	trusted := h.cfg.MFATrustSSO || h.authService.IsTrustedDevice(ctx, result.User.ID, fp)
	if (result.User.MFARequired || result.User.HasMFA()) && !trusted {
		token, expiresAt, challengeErr := h.authService.IssueMFAChallenge(ctx, result.User.ID, fp)
		if challengeErr != nil {
			h.fail(c, "could not start two-factor verification")

			return
		}
		base := h.cfg.FrontendURL
		if base == "" {
			base = h.cfg.BaseURL
		}
		target := fmt.Sprintf("%s/login?mfa_challenge=%s&mfa_email=%s&mfa_name=%s&mfa_expires=%d&provider=oidc",
			strings.TrimRight(base, "/"),
			url.QueryEscape(token),
			url.QueryEscape(result.User.Email),
			url.QueryEscape(result.User.Name),
			expiresAt.UnixMilli(),
		)
		c.Redirect(http.StatusTemporaryRedirect, target)

		return
	}

	session, err := h.authService.CreateSession(ctx, result.User.ID, appsvc.SessionMeta{
		IPAddress:         c.ClientIP(),
		UserAgent:         c.GetHeader("User-Agent"),
		DeviceFingerprint: fp,
		Method:            "oidc",
	})
	if err != nil {
		h.fail(c, "could not create your session")

		return
	}
	if trusted && result.User.HasMFA() {
		_ = h.authService.MarkSessionMFAVerified(ctx, session.ID)
		h.authService.TrustDevice(ctx, result.User.ID, fp, c.ClientIP(), c.GetHeader("User-Agent"))
	}

	if _, selectErr := h.authService.SelectOrganization(ctx, result.User.ID, session.ID, cfg.OrganizationID); selectErr != nil {
		h.fail(c, "could not select this organisation")

		return
	}

	cookie, err := h.sessionMgr.CreateCookieForExpirySameSite(session.ID, session.ExpiresAt, http.SameSiteNoneMode)
	if err != nil {
		h.fail(c, "could not create your session")

		return
	}
	http.SetCookie(c.Writer, cookie)

	target := loginState.RedirectURL
	if target == "" {
		target = h.cfg.FrontendURL + "/app/devices"
	}
	c.Redirect(http.StatusTemporaryRedirect, target)
}

// GetConfig handles GET /v1/organizations/:id/sso.
// @Summary      Organisation SSO configuration
// @Description  Returns the organisation's OpenID Connect configuration without the client secret
// @Tags         organizations
// @Produce      json
// @Param        id  path  string  true  "organization id"
// @Success      200  {object}  openapi.OrganizationOIDCConfig  "configuration"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "settings.read required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/sso [get]
func (h *OIDCHandler) GetConfig(c *gin.Context) {
	cfg, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if errors.Is(err, oidcdomain.ErrNotFound) {
		c.JSON(http.StatusOK, h.configDTO(nil))

		return
	}
	if err != nil {
		h.presenter.InternalError(c, "failed to read the SSO configuration")

		return
	}

	c.JSON(http.StatusOK, h.configDTO(cfg))
}

// SaveConfig handles PUT /v1/organizations/:id/sso.
// @Summary      Save organisation SSO configuration
// @Description  Writes the OpenID Connect configuration; an empty client secret keeps the stored one
// @Tags         organizations
// @Accept       json
// @Produce      json
// @Param        id    path  string                                  true  "organization id"
// @Param        body  body  openapi.SetOrganizationOIDCConfigRequest  true  "configuration"
// @Success      200  {object}  openapi.OrganizationOIDCConfig  "configuration"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid configuration"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "settings.write required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /organizations/{id}/sso [put]
func (h *OIDCHandler) SaveConfig(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	var req openapi.SetOrganizationOIDCConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request")

		return
	}

	cfg, err := h.service.Save(c.Request.Context(), c.Param("id"), oidcdomain.Config{
		Issuer:              req.Issuer,
		ClientID:            req.ClientID,
		ClientSecret:        req.ClientSecret,
		Scopes:              req.Scopes,
		DefaultRole:         req.DefaultRole,
		AllowedEmailDomains: req.AllowedEmailDomains,
		AutoProvision:       req.AutoProvision,
		Enabled:             req.Enabled,
		ButtonLabel:         req.ButtonLabel,
	}, user.ID)
	switch {
	case errors.Is(err, orgapp.ErrInvalidOIDCConfig):
		h.presenter.BadRequest(c, err.Error())
	case err != nil:
		h.presenter.InternalError(c, "failed to save the SSO configuration")
	default:
		h.presenter.AdminAction(c, user.ID, "org_sso_config_changed", "organization", cfg.OrganizationID, map[string]string{
			"enabled": strconv.FormatBool(cfg.Enabled),
			"issuer":  cfg.Issuer,
		})
		c.JSON(http.StatusOK, h.configDTO(cfg))
	}
}

// DeleteConfig handles DELETE /v1/organizations/:id/sso.
// @Summary      Remove organisation SSO
// @Description  Deletes the organisation's OpenID Connect configuration
// @Tags         organizations
// @Produce      json
// @Param        id  path  string  true  "organization id"
// @Success      200  {object}  openapi.MessageResult  "deleted"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "settings.write required"
// @Failure      404  {object}  openapi.ErrorResponse  "not configured"
// @Router       /organizations/{id}/sso [delete]
func (h *OIDCHandler) DeleteConfig(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	err := h.service.Delete(c.Request.Context(), c.Param("id"))
	switch {
	case errors.Is(err, oidcdomain.ErrNotFound):
		h.presenter.NotFound(c, "SSO is not configured for this organisation")
	case err != nil:
		h.presenter.InternalError(c, "failed to delete the SSO configuration")
	default:
		h.presenter.AdminAction(c, user.ID, "org_sso_config_deleted", "organization", c.Param("id"), nil)
		c.JSON(http.StatusOK, openapi.MessageResult{Message: "deleted"})
	}
}

// TestConfig handles POST /v1/organizations/:id/sso/test.
// @Summary      Test organisation SSO discovery
// @Description  Reads the configured issuer's discovery document and returns its endpoints
// @Tags         organizations
// @Produce      json
// @Param        id  path  string  true  "organization id"
// @Success      200  {object}  openapi.OIDCDiscoveryResult  "discovered endpoints"
// @Failure      400  {object}  openapi.ErrorResponse  "not configured or discovery failed"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "settings.write required"
// @Router       /organizations/{id}/sso/test [post]
func (h *OIDCHandler) TestConfig(c *gin.Context) {
	cfg, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if errors.Is(err, oidcdomain.ErrNotFound) {
		h.presenter.BadRequest(c, "SSO is not configured for this organisation")

		return
	}
	if err != nil {
		h.presenter.InternalError(c, "failed to read the SSO configuration")

		return
	}

	provider, err := h.client.Discover(c.Request.Context(), cfg.Issuer)
	if err != nil {
		h.presenter.BadRequest(c, "the issuer did not return a usable OpenID configuration")

		return
	}

	c.JSON(http.StatusOK, openapi.OIDCDiscoveryResult{
		Issuer:                provider.Issuer,
		AuthorizationEndpoint: provider.AuthorizationEndpoint,
		TokenEndpoint:         provider.TokenEndpoint,
		JWKSURI:               provider.JWKSURI,
		UserinfoEndpoint:      provider.UserinfoEndpoint,
	})
}

func (h *OIDCHandler) callbackURL() string {
	return h.cfg.BaseURL + "/v1/auth/oidc/callback"
}

func (h *OIDCHandler) organizationActive(ctx context.Context, organizationID string) bool {
	if h.orgs == nil {
		return true
	}
	org, err := h.orgs.FindByID(ctx, organizationID)

	return err == nil && org.IsActive()
}

func (h *OIDCHandler) setStateCookie(c *gin.Context, state string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     oidcStateCookieName,
		Value:    state,
		Path:     "/",
		MaxAge:   int(oidcLoginStateTTL.Seconds()),
		HttpOnly: true,
		Secure:   strings.HasPrefix(h.cfg.BaseURL, "https://"),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *OIDCHandler) clearStateCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     oidcStateCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   strings.HasPrefix(h.cfg.BaseURL, "https://"),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *OIDCHandler) fail(c *gin.Context, message string) {
	target := h.cfg.FrontendURL + "/login?sso_error=" + url.QueryEscape(message)
	c.Redirect(http.StatusTemporaryRedirect, target)
}

func (h *OIDCHandler) configDTO(cfg *oidcdomain.Config) openapi.OrganizationOIDCConfig {
	dto := oidcConfigDTO(cfg)
	dto.CallbackURL = h.callbackURL()

	return dto
}

func oidcConfigDTO(cfg *oidcdomain.Config) openapi.OrganizationOIDCConfig {
	if cfg == nil {
		return openapi.OrganizationOIDCConfig{
			Configured:    false,
			Scopes:        []string{"openid", "email", "profile"},
			DefaultRole:   "viewer",
			AutoProvision: true,
			ButtonLabel:   "Continue with SSO",
		}
	}

	scopes := cfg.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	domains := cfg.AllowedEmailDomains
	if domains == nil {
		domains = []string{}
	}

	return openapi.OrganizationOIDCConfig{
		Configured:          true,
		Issuer:              cfg.Issuer,
		ClientID:            cfg.ClientID,
		Scopes:              scopes,
		DefaultRole:         cfg.DefaultRole,
		AllowedEmailDomains: domains,
		AutoProvision:       cfg.AutoProvision,
		Enabled:             cfg.Enabled,
		ButtonLabel:         cfg.ButtonLabel,
		HasClientSecret:     cfg.ClientSecret != "",
		UpdatedAt:           cfg.UpdatedAt,
	}
}

func randomToken(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buffer), nil
}
