package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	appsvc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var _ openapi.ErrorResponse

// OAuth error codes for frontend handling.
const (
	ErrOAuthEmailRequired      = "email_required"
	ErrOAuthEmailNotVerified   = "email_not_verified"
	ErrOAuthLoginFailed        = "login_failed"
	ErrOAuthStateInvalid       = "state_invalid"
	ErrOAuthExchangeFailed     = "token_exchange_failed"
	ErrOAuthConfigMissing      = "oauth_not_configured"
	ErrOAuthDomainNotAllowed   = "domain_not_allowed"
	ErrOAuthOrgNotMember       = "org_not_member"
	ErrOAuthRegistrationClosed = "registration_closed"
	ErrOAuthBrowserBlocked     = "browser_blocked"
)

// OAuthErrorDetails holds structured error information for the frontend.
type OAuthErrorDetails struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Provider  string `json:"provider,omitempty"`
	HelpURL   string `json:"helpUrl,omitempty"`
	Retryable bool   `json:"retryable"`
}

// OAuthHandler handles OAuth endpoints.
type OAuthHandler struct {
	oauthStateRepo OAuthStateProvider
	invitations    InvitationChecker
	authService    *appsvc.AuthService
	settingsSvc    *appsvc.ClientSettingsService
	sessionMgr     *infraauth.SessionManager
	googleVer      *infraauth.GoogleTokenVerifier
	logger         *slog.Logger
	presenter      *response.Presenter
	authPolicy     *appsvc.InstanceAuthPolicyService
	config         config.Config
}

// WithAuthPolicy wires the deployment authentication policy enforced by the
// OAuth callbacks.
func (h *OAuthHandler) WithAuthPolicy(policy *appsvc.InstanceAuthPolicyService) *OAuthHandler {
	h.authPolicy = policy
	return h
}

// WithInvitations wires the pending-invitation lookup used by invite-only mode.
func (h *OAuthHandler) WithInvitations(checker InvitationChecker) *OAuthHandler {
	h.invitations = checker
	return h
}

// registrationAllowed reports whether a new account may be created for email.
// Invite-only needs a pending invitation, and a lookup failure fails closed.
func (h *OAuthHandler) registrationAllowed(ctx context.Context, policy appsvc.InstanceAuthPolicy, email string) bool {
	if policy.RegistrationModeValue() == appsvc.RegistrationInviteOnly {
		if h.invitations == nil {
			return false
		}
		ok, err := h.invitations.HasPendingInvitationForEmail(ctx, email)

		return err == nil && ok
	}

	return policy.NewAccountsAllowed()
}

// githubScopes asks for read:org only when an organisation allowlist is
// configured. Requesting it always would add an unnecessary consent prompt.
func (h *OAuthHandler) githubScopes(ctx context.Context) string {
	scopes := "read:user user:email"
	if len(h.authPolicySnapshot(ctx).GitHubAllowedOrgs) > 0 {
		scopes += " read:org"
	}

	return scopes
}

// authPolicySnapshot returns the policy, or the defaults when none is wired or
// it cannot be read. A policy read failure falls back to the defaults so a
// storage hiccup does not lock every provider out; the account lookup and the
// provider membership call fail closed instead.
func (h *OAuthHandler) authPolicySnapshot(ctx context.Context) appsvc.InstanceAuthPolicy {
	if h.authPolicy == nil {
		return appsvc.DefaultInstanceAuthPolicy()
	}

	policy, err := h.authPolicy.Get(ctx)
	if err != nil {
		return appsvc.DefaultInstanceAuthPolicy()
	}

	return policy
}

// WithSettingsService sets the settings service used by the Slack link-up,
// which owns notification-settings persistence.
func (h *OAuthHandler) WithSettingsService(svc *appsvc.ClientSettingsService) *OAuthHandler {
	h.settingsSvc = svc
	return h
}

// OAuthStateProvider interface for OAuth state operations.
// 8: This interface allows persisting OAuth state to prevent CSRF attacks.
type OAuthStateProvider interface {
	// Create stores a new OAuth state and returns the state ID.
	Create(ctx context.Context, state, redirectURL, provider string) (string, error)
	// CreateForUser stores a state owned by a user, for a link-up started from an
	// authenticated session (Slack connect).
	CreateForUser(ctx context.Context, state, redirectURL, provider, userID string) (string, error)
	// Validate retrieves and validates an OAuth state, returning the redirect URL and state.
	Validate(ctx context.Context, state string) (redirectURL string, stateID string, err error)
	// ValidateWithUser is Validate that also returns the owning user id (empty for
	// a login flow).
	ValidateWithUser(ctx context.Context, state string) (redirectURL string, stateID string, userID string, err error)
	// Delete removes an OAuth state after use.
	Delete(ctx context.Context, stateID string) error
}

// NewOAuthHandler creates a new OAuthHandler.
func NewOAuthHandler(authService *appsvc.AuthService, sessionMgr *infraauth.SessionManager, cfg config.Config, googleVer *infraauth.GoogleTokenVerifier, presenter *response.Presenter) *OAuthHandler {
	return &OAuthHandler{
		authService: authService,
		sessionMgr:  sessionMgr,
		config:      cfg,
		googleVer:   googleVer,
		presenter:   presenter,
	}
}

// WithOAuthStateRepo sets the OAuth state repository for persistent state storage.
func (h *OAuthHandler) WithOAuthStateRepo(repo OAuthStateProvider) *OAuthHandler {
	h.oauthStateRepo = repo
	return h
}

// WithLogger sets the logger for the handler.
func (h *OAuthHandler) WithLogger(logger *slog.Logger) *OAuthHandler {
	h.logger = logger
	return h
}

// getOAuthRedirectURL builds a redirect URL with error parameters for OAuth errors.
func (h *OAuthHandler) getOAuthRedirectURL(redirectURL string, err OAuthErrorDetails) string {
	baseURL := redirectURL
	if baseURL == "" {
		baseURL = h.config.FrontendURL
		if baseURL == "" {
			baseURL = h.config.FrontendURL
		}
	}

	errURL := fmt.Sprintf("%s/auth/callback?oauth=error&code=%s&message=%s",
		baseURL,
		url.QueryEscape(err.Code),
		url.QueryEscape(err.Message),
	)

	if err.Provider != "" {
		errURL += "&provider=" + url.QueryEscape(err.Provider)
	}
	if !err.Retryable {
		errURL += "&retryable=false"
	}

	return errURL
}

// getDefaultRedirectURL returns the default redirect URL.
func (h *OAuthHandler) getDefaultRedirectURL(redirectURL string) string {
	baseURL := redirectURL
	if baseURL == "" {
		baseURL = h.config.FrontendURL
		if baseURL == "" {
			baseURL = h.config.FrontendURL
		}
	}
	return baseURL
}

// GoogleLogin handles GET /v1/auth/google.
// @Summary      Google OAuth login
// @Description  Initiates Google OAuth flow with a 307 redirect to Google
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        redirect_url  query string  false  "post-OAuth redirect URL"
// @Success      307  {string}  string  "redirect to Google consent screen"
// @Failure      501  {object}  openapi.ErrorResponse  "Google OAuth is not configured on this server"
// @Router       /auth/google [get]
func (h *OAuthHandler) GoogleLogin(c *gin.Context) {
	if h.config.GoogleOAuthClientID == "" || h.config.GoogleOAuthClientSecret == "" {
		h.presenter.NotImplemented(c, "Google OAuth is not configured on this server")
		return
	}

	// OAuth state repository is required for CSRF protection.
	if h.oauthStateRepo == nil {
		h.presenter.InternalError(c, "OAuth state repository is required for CSRF protection")
		return
	}

	frontendURL := h.config.FrontendURL
	if frontendURL == "" {
		frontendURL = h.config.FrontendURL
	}

	// Generate random state for CSRF protection.
	stateBytes := make([]byte, 16)
	if _, err := rand.Read(stateBytes); err != nil {
		h.presenter.InternalError(c, "failed to generate OAuth state")
		return
	}
	state := hex.EncodeToString(stateBytes)

	// Persist OAuth state to database for CSRF validation.
	if _, err := h.oauthStateRepo.Create(c.Request.Context(), state, frontendURL, "google"); err != nil {
		h.presenter.InternalError(c, "failed to create OAuth state")
		return
	}

	callbackURL := h.config.BaseURL + "/v1/auth/google/callback"
	googleURL := fmt.Sprintf(
		"https://accounts.google.com/o/oauth2/v2/auth?client_id=%s&redirect_uri=%s&response_type=code&scope=%s&access_type=offline&state=%s",
		url.QueryEscape(h.config.GoogleOAuthClientID),
		url.QueryEscape(callbackURL),
		url.QueryEscape("openid email profile"),
		url.QueryEscape(state),
	)
	c.Redirect(http.StatusTemporaryRedirect, googleURL)
}

// GoogleCallback handles GET /v1/auth/google/callback.
//
//nolint:funlen,gocyclo // the callback walks the full OAuth exchange, MFA branch and error paths in order.
func (h *OAuthHandler) GoogleCallback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")

	if code == "" {
		h.presenter.BadRequest(c, "missing authorization code from Google")
		return
	}

	if state == "" {
		h.presenter.BadRequest(c, "missing state parameter")
		return
	}

	// 8: Validate state from database if repository is configured.
	var redirectURL string
	if h.oauthStateRepo == nil {
		h.presenter.InternalError(c, "OAuth state repository not configured")
		return
	}

	var err error

	var linkUserID string

	redirectURL, state, linkUserID, err = h.oauthStateRepo.ValidateWithUser(c.Request.Context(), state)
	if err != nil {
		errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
			Code:      ErrOAuthStateInvalid,
			Message:   "OAuth state expired or invalid. Please try signing in again.",
			Provider:  "google",
			Retryable: true,
		})
		c.Redirect(http.StatusTemporaryRedirect, errURL)
		return
	}
	// Delete the state after successful validation (one-time use).
	_ = h.oauthStateRepo.Delete(c.Request.Context(), state)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	// Exchange code for tokens.
	tokenURL := "https://oauth2.googleapis.com/token"
	tokenReq := map[string]string{
		"code":          code,
		"client_id":     h.config.GoogleOAuthClientID,
		"client_secret": h.config.GoogleOAuthClientSecret,
		"redirect_uri":  h.config.BaseURL + "/v1/auth/google/callback",
		"grant_type":    "authorization_code",
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		IDToken      string `json:"id_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}

	if postErr := postJSON(ctx, tokenURL, tokenReq, &tokenResp); postErr != nil {
		errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
			Code:      ErrOAuthExchangeFailed,
			Message:   "Failed to exchange code with Google. Please try again.",
			Provider:  "google",
			Retryable: true,
		})
		c.Redirect(http.StatusTemporaryRedirect, errURL)
		return
	}

	// Verify ID token.
	googleClaims, err := h.googleVer.Verify(tokenResp.IDToken)
	if err != nil {
		errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
			Code:      ErrOAuthExchangeFailed,
			Message:   "Failed to verify your Google identity. Please try again.",
			Provider:  "google",
			Retryable: true,
		})
		c.Redirect(http.StatusTemporaryRedirect, errURL)
		return
	}

	// Check for email requirement - Google requires verified email.
	if googleClaims.Email == "" {
		errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
			Code:      ErrOAuthEmailRequired,
			Message:   "Your Google account must have a verified email address to sign up. Please add an email to your Google Account and verify it, then try again.",
			Provider:  "google",
			HelpURL:   "https://support.google.com/accounts/answer/97060",
			Retryable: false,
		})
		c.Redirect(http.StatusTemporaryRedirect, errURL)
		return
	}

	if !googleClaims.EmailVerified {
		errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
			Code:      ErrOAuthEmailNotVerified,
			Message:   "Your Google email must be verified to sign up. Please verify your email in Google Account settings, then try again.",
			Provider:  "google",
			HelpURL:   "https://support.google.com/accounts/answer/97060",
			Retryable: false,
		})
		c.Redirect(http.StatusTemporaryRedirect, errURL)
		return
	}

	// Deployment policy: workspace domain restriction applies to signing in and
	// to linking, because both attach the identity to an account.
	policy := h.authPolicySnapshot(ctx)
	if !policy.GoogleHDAllowed(googleClaims.HD) {
		h.redirectWithProviderError(c, redirectURL, "google", ErrOAuthDomainNotAllowed, "Your Google account is not in an allowed workspace domain.")
		return
	}

	if linkUserID != "" {
		if linkErr := h.authService.LinkProvider(ctx, linkUserID, "google", googleClaims.Sub, googleClaims.Email); linkErr != nil {
			h.redirectToLinkResult(c, redirectURL, "google", linkErrorCode(linkErr))
			return
		}
		h.redirectToLinkResult(c, redirectURL, "google", "")
		return
	}

	existing, findErr := h.authService.FindOAuthUser(ctx, "google", googleClaims.Sub, googleClaims.Email)
	if findErr != nil {
		h.redirectWithProviderError(c, redirectURL, "google", ErrOAuthLoginFailed, "Could not check your account. Please try again.")
		return
	}
	if existing == nil {
		if !h.registrationAllowed(ctx, policy, googleClaims.Email) {
			h.redirectWithProviderError(c, redirectURL, "google", ErrOAuthRegistrationClosed, "Registration is closed, or an invitation is required for this deployment.")
			return
		}
		if !policy.EmailDomainAllowed(googleClaims.Email) {
			h.redirectWithProviderError(c, redirectURL, "google", ErrOAuthDomainNotAllowed, "This email domain is not allowed to register on this deployment.")
			return
		}
	}

	// Find or create user via application service.
	result, err := h.authService.FindOrCreateGoogleUser(ctx, googleClaims.Sub, googleClaims.Email, googleClaims.Name)
	if err != nil {
		errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
			Code:      ErrOAuthLoginFailed,
			Message:   "Failed to create or access your account. Please try again or contact support.",
			Provider:  "google",
			Retryable: true,
		})
		c.Redirect(http.StatusTemporaryRedirect, errURL)
		return
	}

	fp := deviceKeyFromRequestOrEmpty(c, result.User.Email)
	trusted := h.config.MFATrustSSO || h.authService.IsTrustedDevice(ctx, result.User.ID, fp)
	if (result.User.MFARequired || result.User.HasMFA()) && !trusted {
		if h.redirectToMFA(c, ctx, redirectURL, "google", result.User.ID, result.User.Email, result.User.Name) {
			return
		}
	}

	// Create session (validates user was found/created).
	session, err := h.authService.CreateSession(ctx, result.User.ID, appsvc.SessionMeta{IPAddress: c.ClientIP(), UserAgent: c.GetHeader("User-Agent"), DeviceFingerprint: fp, Method: "google"})
	if err != nil {
		if errors.Is(err, application.ErrDeviceBlocked) {
			errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
				Code:      ErrOAuthBrowserBlocked,
				Message:   "This browser is blocked for this account. Unblock it from a browser you are already signed in on, or ask an administrator.",
				Provider:  "google",
				Retryable: false,
			})
			c.Redirect(http.StatusTemporaryRedirect, errURL)
			return
		}
		errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
			Code:      ErrOAuthLoginFailed,
			Message:   "Failed to create session. Please try again.",
			Provider:  "google",
			Retryable: true,
		})
		c.Redirect(http.StatusTemporaryRedirect, errURL)
		return
	}
	if trusted && result.User.HasMFA() {
		_ = h.authService.MarkSessionMFAVerified(ctx, session.ID)
		h.authService.TrustDevice(ctx, result.User.ID, fp, c.ClientIP(), c.GetHeader("User-Agent"))
	}

	// Set session cookie with session ID.
	cookie, err := h.sessionMgr.CreateCookieForExpiry(session.ID, session.ExpiresAt)
	if err != nil {
		errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
			Code:      ErrOAuthLoginFailed,
			Message:   "Failed to create session. Please try again.",
			Provider:  "google",
			Retryable: true,
		})
		c.Redirect(http.StatusTemporaryRedirect, errURL)
		return
	}

	http.SetCookie(c.Writer, cookie)
	setSigningKeyCookie(c, session.SigningKey, session.ExpiresAt)

	// Redirect to frontend with success.
	baseURL := h.getDefaultRedirectURL(redirectURL)
	successURL := fmt.Sprintf("%s/auth/callback?oauth=success&new=%t", baseURL, result.IsNew)
	c.Redirect(http.StatusTemporaryRedirect, successURL)
}

// GitHubLogin handles GET /v1/auth/github.
// @Summary      GitHub OAuth login
// @Description  Initiates GitHub OAuth flow with a 307 redirect to GitHub
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        redirect_url  query string  false  "post-OAuth redirect URL"
// @Success      307  {string}  string  "redirect to GitHub consent screen"
// @Failure      501  {object}  openapi.ErrorResponse  "GitHub OAuth is not configured on this server"
// @Router       /auth/github [get]
func (h *OAuthHandler) GitHubLogin(c *gin.Context) {
	if h.config.GitHubOAuthClientID == "" || h.config.GitHubOAuthClientSecret == "" {
		h.presenter.NotImplemented(c, "GitHub OAuth is not configured on this server")
		return
	}

	// OAuth state repository is required for CSRF protection.
	if h.oauthStateRepo == nil {
		h.presenter.InternalError(c, "OAuth state repository is required for CSRF protection")
		return
	}

	frontendURL := h.config.FrontendURL
	if frontendURL == "" {
		frontendURL = h.config.FrontendURL
	}

	callbackURL := h.config.BaseURL + "/v1/auth/github/callback"

	state := c.Query("state")
	if state == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		state = hex.EncodeToString(b)
	}

	// Persist OAuth state to database for CSRF validation.
	if _, err := h.oauthStateRepo.Create(c.Request.Context(), state, frontendURL, "github"); err != nil {
		h.presenter.InternalError(c, "failed to create OAuth state")
		return
	}

	githubURL := fmt.Sprintf(
		"https://github.com/login/oauth/authorize?client_id=%s&redirect_uri=%s&scope=%s&state=%s",
		url.QueryEscape(h.config.GitHubOAuthClientID),
		url.QueryEscape(callbackURL),
		url.QueryEscape(h.githubScopes(c.Request.Context())),
		url.QueryEscape(state),
	)
	c.Redirect(http.StatusTemporaryRedirect, githubURL)
}

// GitHubCallback handles GET /v1/auth/github/callback.
//
//nolint:gocyclo // the callback walks the full OAuth exchange, MFA branch and error paths in order.
func (h *OAuthHandler) GitHubCallback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")

	if code == "" {
		h.presenter.BadRequest(c, "missing authorization code from GitHub")
		return
	}

	if state == "" {
		h.presenter.BadRequest(c, "missing state parameter")
		return
	}

	redirectURL, linkUserID, err := h.validateOAuthState(c, state)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	tokenResp, err := h.exchangeGitHubCode(ctx, c, code, redirectURL)
	if err != nil {
		return
	}

	ghUser, err := h.fetchGitHubUser(ctx, c, tokenResp.AccessToken, redirectURL)
	if err != nil {
		return
	}

	emails, _ := infraauth.FetchGitHubEmails(ctx, tokenResp.AccessToken)
	email := h.extractGitHubEmail(ghUser, emails)
	if email == "" {
		h.redirectWithOAuthError(c, redirectURL, ErrOAuthEmailRequired, "Your GitHub account must have a public or verified email address to sign up.")
		return
	}

	if !h.hasVerifiedEmail(email, emails) {
		h.redirectWithOAuthError(c, redirectURL, ErrOAuthEmailNotVerified, "Your GitHub email must be verified to sign up.")
		return
	}

	// Deployment policy: organisation membership applies to signing in and to
	// linking, because both attach the identity to an account.
	githubID := fmt.Sprintf("gh_%d", ghUser.ID)
	policy := h.authPolicySnapshot(ctx)

	if len(policy.GitHubAllowedOrgs) > 0 {
		orgs, orgErr := infraauth.FetchGitHubOrgs(ctx, tokenResp.AccessToken)
		if orgErr != nil {
			h.redirectWithProviderError(c, redirectURL, "github", ErrOAuthOrgNotMember, "Could not read your GitHub organisations. Reconnect GitHub and allow organisation access.")
			return
		}
		if !policy.GitHubOrgAllowed(orgs) {
			h.redirectWithProviderError(c, redirectURL, "github", ErrOAuthOrgNotMember, "Your GitHub account is not a member of an allowed organisation.")
			return
		}
	}

	if linkUserID != "" {
		if linkErr := h.authService.LinkProvider(ctx, linkUserID, "github", githubID, email); linkErr != nil {
			h.redirectToLinkResult(c, redirectURL, "github", linkErrorCode(linkErr))
			return
		}
		h.redirectToLinkResult(c, redirectURL, "github", "")
		return
	}

	existing, findErr := h.authService.FindOAuthUser(ctx, "github", githubID, email)
	if findErr != nil {
		h.redirectWithProviderError(c, redirectURL, "github", ErrOAuthLoginFailed, "Could not check your account. Please try again.")
		return
	}
	if existing == nil {
		if !h.registrationAllowed(ctx, policy, email) {
			h.redirectWithProviderError(c, redirectURL, "github", ErrOAuthRegistrationClosed, "Registration is closed, or an invitation is required for this deployment.")
			return
		}
		if !policy.EmailDomainAllowed(email) {
			h.redirectWithProviderError(c, redirectURL, "github", ErrOAuthDomainNotAllowed, "This email domain is not allowed to register on this deployment.")
			return
		}
	}

	result, err := h.findOrCreateUser(ctx, ghUser, email)
	if err != nil {
		h.redirectWithOAuthError(c, redirectURL, ErrOAuthLoginFailed, "Failed to create or access your account.")
		return
	}

	fp := deviceKeyFromRequestOrEmpty(c, result.User.Email)
	trusted := h.config.MFATrustSSO || h.authService.IsTrustedDevice(ctx, result.User.ID, fp)
	if (result.User.MFARequired || result.User.HasMFA()) && !trusted {
		if h.redirectToMFA(c, ctx, redirectURL, "github", result.User.ID, result.User.Email, result.User.Name) {
			return
		}
	}

	session, err := h.authService.CreateSession(ctx, result.User.ID, appsvc.SessionMeta{IPAddress: c.ClientIP(), UserAgent: c.GetHeader("User-Agent"), DeviceFingerprint: fp, Method: "github"})
	if err != nil {
		if errors.Is(err, application.ErrDeviceBlocked) {
			h.redirectWithOAuthError(c, redirectURL, ErrOAuthBrowserBlocked, "This browser is blocked for this account. Unblock it from a browser you are already signed in on, or ask an administrator.")
			return
		}
		h.redirectWithOAuthError(c, redirectURL, ErrOAuthLoginFailed, "Failed to create session.")
		return
	}
	if trusted && result.User.HasMFA() {
		_ = h.authService.MarkSessionMFAVerified(ctx, session.ID)
		h.authService.TrustDevice(ctx, result.User.ID, fp, c.ClientIP(), c.GetHeader("User-Agent"))
	}

	h.setSessionCookie(c, session.ID, session.SigningKey, session.ExpiresAt, redirectURL)
	h.redirectToSuccess(c, redirectURL, result.IsNew)
}

// Connect starts the OAuth link flow for a signed-in account.
// @Summary      Connect a sign-in provider
// @Description  Starts an OAuth link-up owned by the signed-in account. The provider's verified email must match the account email.
// @Tags         authentication
// @Produce      json
// @Param        provider  path  string  true  "github or google"
// @Success      307  {string}  string  "redirect to the provider"
// @Failure      400  {object}  openapi.ErrorResponse  "unknown provider"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /auth/me/authentication/{provider}/connect [get]
func (h *OAuthHandler) Connect(c *gin.Context) {
	account := middleware.GetUserFromContext(c)
	if account == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	if h.oauthStateRepo == nil {
		h.presenter.InternalError(c, "OAuth state repository is required for CSRF protection")

		return
	}

	provider := strings.ToLower(strings.TrimSpace(c.Param("provider")))
	frontendURL := h.config.FrontendURL

	stateBytes := make([]byte, 16)
	if _, err := rand.Read(stateBytes); err != nil {
		h.presenter.InternalError(c, "failed to generate OAuth state")

		return
	}
	state := hex.EncodeToString(stateBytes)

	var authURL string

	switch provider {
	case "google":
		if h.config.GoogleOAuthClientID == "" || h.config.GoogleOAuthClientSecret == "" {
			h.redirectToLinkResult(c, frontendURL, provider, "not_configured")
			return
		}

		callbackURL := h.config.BaseURL + "/v1/auth/google/callback"
		authURL = fmt.Sprintf(
			"https://accounts.google.com/o/oauth2/v2/auth?client_id=%s&redirect_uri=%s&response_type=code&scope=%s&access_type=offline&state=%s",
			url.QueryEscape(h.config.GoogleOAuthClientID),
			url.QueryEscape(callbackURL),
			url.QueryEscape("openid email profile"),
			url.QueryEscape(state),
		)

	case "github":
		if h.config.GitHubOAuthClientID == "" || h.config.GitHubOAuthClientSecret == "" {
			h.redirectToLinkResult(c, frontendURL, provider, "not_configured")
			return
		}

		callbackURL := h.config.BaseURL + "/v1/auth/github/callback"
		authURL = fmt.Sprintf(
			"https://github.com/login/oauth/authorize?client_id=%s&redirect_uri=%s&scope=%s&state=%s",
			url.QueryEscape(h.config.GitHubOAuthClientID),
			url.QueryEscape(callbackURL),
			url.QueryEscape(h.githubScopes(c.Request.Context())),
			url.QueryEscape(state),
		)

	default:
		h.presenter.BadRequest(c, "unknown sign-in provider")

		return
	}

	if _, err := h.oauthStateRepo.CreateForUser(c.Request.Context(), state, frontendURL, provider, account.ID); err != nil {
		h.presenter.InternalError(c, "failed to create OAuth state")

		return
	}

	c.Redirect(http.StatusTemporaryRedirect, authURL)
}

// redirectToLinkResult returns the browser to the authentication page with the
// outcome of a link-up, so the page can report it without inventing a route.
func (h *OAuthHandler) redirectToLinkResult(c *gin.Context, redirectURL, provider, errCode string) {
	target := h.getDefaultRedirectURL(redirectURL) + "/app/authentication"
	if errCode == "" {
		target += "?linked=" + url.QueryEscape(provider)
	} else {
		target += "?link_error=" + url.QueryEscape(errCode) + "&provider=" + url.QueryEscape(provider)
	}

	c.Redirect(http.StatusTemporaryRedirect, target)
}

func linkErrorCode(err error) string {
	switch {
	case errors.Is(err, appsvc.ErrProviderEmailMismatch):
		return "email_mismatch"
	case errors.Is(err, appsvc.ErrProviderAlreadyLinked):
		return "already_linked"
	default:
		return "link_failed"
	}
}

// validateOAuthState validates the OAuth state and returns the redirect URL and,
// for a link-up started from an authenticated session, the owning user id.
func (h *OAuthHandler) validateOAuthState(c *gin.Context, state string) (string, string, error) {
	if h.oauthStateRepo == nil {
		h.presenter.InternalError(c, "OAuth state repository not configured")
		return "", "", errors.New("oauth state repo not configured")
	}

	redirectURL, state, userID, err := h.oauthStateRepo.ValidateWithUser(c.Request.Context(), state)
	if err != nil {
		h.redirectWithOAuthError(c, redirectURL, ErrOAuthStateInvalid, "OAuth state expired or invalid.")
		return "", "", err
	}
	_ = h.oauthStateRepo.Delete(c.Request.Context(), state)
	return redirectURL, userID, nil
}

// exchangeGitHubCode exchanges the GitHub code for an access token.
func (h *OAuthHandler) exchangeGitHubCode(ctx context.Context, c *gin.Context, code, redirectURL string) (*infraauth.GitHubTokenResponse, error) {
	callbackURL := h.config.BaseURL + "/v1/auth/github/callback"
	tokenResp, err := infraauth.ExchangeGitHubCode(ctx, code, infraauth.GitHubOAuthConfig{
		ClientID:     h.config.GitHubOAuthClientID,
		ClientSecret: h.config.GitHubOAuthClientSecret,
		RedirectURI:  callbackURL,
	})
	if err != nil {
		h.redirectWithOAuthError(c, redirectURL, ErrOAuthExchangeFailed, "Failed to exchange code with GitHub.")
		return nil, err
	}
	return tokenResp, nil
}

// fetchGitHubUser fetches the GitHub user profile.
func (h *OAuthHandler) fetchGitHubUser(ctx context.Context, c *gin.Context, accessToken, redirectURL string) (*infraauth.GitHubUserInfo, error) {
	ghUser, err := infraauth.FetchGitHubUserProfile(ctx, accessToken)
	if err != nil {
		h.redirectWithOAuthError(c, redirectURL, ErrOAuthLoginFailed, "Failed to retrieve GitHub user profile.")
		return nil, err
	}
	return ghUser, nil
}

// extractGitHubEmail extracts the email from GitHub user or emails list.
func (h *OAuthHandler) extractGitHubEmail(ghUser *infraauth.GitHubUserInfo, emails []infraauth.GitHubEmailInfo) string {
	if ghUser.Email != "" {
		return ghUser.Email
	}
	return infraauth.GetPrimaryEmail(emails)
}

// hasVerifiedEmail checks if the email is verified.
func (h *OAuthHandler) hasVerifiedEmail(email string, emails []infraauth.GitHubEmailInfo) bool {
	for _, e := range emails {
		if e.Email == email && e.Verified {
			return true
		}
	}
	return false
}

// findOrCreateUser finds or creates the user.
func (h *OAuthHandler) findOrCreateUser(ctx context.Context, ghUser *infraauth.GitHubUserInfo, email string) (*appsvc.OAuthResult, error) {
	githubID := fmt.Sprintf("gh_%d", ghUser.ID)
	name := ghUser.Name
	if name == "" {
		name = ghUser.Login
	}
	return h.authService.FindOrCreateGitHubUser(ctx, githubID, email, name)
}

// redirectWithProviderError redirects to the frontend with a provider-specific
// OAuth error code.
func (h *OAuthHandler) redirectWithProviderError(c *gin.Context, redirectURL, provider, code, message string) {
	errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
		Code:      code,
		Message:   message,
		Provider:  provider,
		Retryable: false,
	})
	c.Redirect(http.StatusTemporaryRedirect, errURL)
}

// redirectWithOAuthError redirects to the error URL.
func (h *OAuthHandler) redirectWithOAuthError(c *gin.Context, redirectURL, code, message string) {
	errURL := h.getOAuthRedirectURL(redirectURL, OAuthErrorDetails{
		Code:      code,
		Message:   message,
		Provider:  "github",
		HelpURL:   "https://github.com/settings/emails",
		Retryable: code == ErrOAuthLoginFailed || code == ErrOAuthExchangeFailed || code == ErrOAuthStateInvalid,
	})
	c.Redirect(http.StatusTemporaryRedirect, errURL)
}

// redirectToMFA starts the second factor instead of creating a session. The
// provider identity is already verified at this point, but an MFA-enabled user
// must still prove the second factor before the console gets a session.
func (h *OAuthHandler) redirectToMFA(c *gin.Context, ctx context.Context, redirectURL, provider, userID, email, name string) bool {
	if userID == "" {
		return false
	}

	token, expiresAt, err := h.authService.IssueMFAChallenge(ctx, userID, deviceKeyFromRequestOrEmpty(c, email))
	if err != nil {
		h.redirectWithProviderError(c, redirectURL, provider, ErrOAuthLoginFailed, "Could not start two-factor verification.")
		return true
	}

	baseURL := h.getDefaultRedirectURL(redirectURL)
	target := fmt.Sprintf("%s/login?mfa_challenge=%s&mfa_email=%s&mfa_name=%s&mfa_expires=%d&provider=%s",
		baseURL,
		url.QueryEscape(token),
		url.QueryEscape(email),
		url.QueryEscape(name),
		expiresAt.UnixMilli(),
		url.QueryEscape(provider),
	)
	c.Redirect(http.StatusTemporaryRedirect, target)

	return true
}

// setSessionCookie sets the session cookie. It expires with the session, so a
// "never expire" session is not cut short by the deployment-wide default.
const signingCookieName = "vyz_sign"

// setSigningKeyCookie hands the session's HMAC key to the console BFF, which
// strips it before the browser sees the response. The browser never holds the
// key, so a stolen session cookie still cannot sign a request.
func setSigningKeyCookie(c *gin.Context, signingKey string, expiresAt time.Time) {
	if signingKey == "" {
		return
	}
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge <= 0 {
		maxAge = 0
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     signingCookieName,
		Value:    signingKey,
		Path:     "/v1",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *OAuthHandler) setSessionCookie(c *gin.Context, sessionID, signingKey string, expiresAt time.Time, redirectURL string) {
	cookie, err := h.sessionMgr.CreateCookieForExpiry(sessionID, expiresAt)
	if err != nil {
		h.redirectWithOAuthError(c, redirectURL, ErrOAuthLoginFailed, "Failed to create session.")
		return
	}
	http.SetCookie(c.Writer, cookie)
	setSigningKeyCookie(c, signingKey, expiresAt)
}

// redirectToSuccess redirects to the success URL.
func (h *OAuthHandler) redirectToSuccess(c *gin.Context, redirectURL string, isNew bool) {
	baseURL := h.getDefaultRedirectURL(redirectURL)
	successURL := fmt.Sprintf("%s/auth/callback?oauth=success&new=%t&provider=github", baseURL, isNew)
	c.Redirect(http.StatusTemporaryRedirect, successURL)
}

// postJSON performs an HTTP POST with a JSON body and parses the JSON response.
func postJSON(ctx context.Context, url string, body map[string]string, resp interface{}) error {
	reqBody, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to marshal body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(reqBody)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}

	httpResp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}

	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", httpResp.StatusCode)
	}

	if err := json.NewDecoder(httpResp.Body).Decode(resp); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	return nil
}
