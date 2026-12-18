package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/client"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/push"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	emailService "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/email"
	infranotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/notification"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security/ratelimit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"

	"github.com/gin-gonic/gin"
)

// Dependencies holds all auth handler dependencies.
type Dependencies struct {
	UserRepo            user.Repository
	OAuthStateRepo      OAuthStateProvider
	Lockout             *middleware.Lockout
	GoogleVerifier      *infraauth.GoogleTokenVerifier
	ClientService       *client.Service
	EmailService        *emailService.Service
	EmailVerifyRepo     *storage.EmailVerificationRepository
	SessionManager      *infraauth.SessionManager
	AuditLogger         *audit.Logger
	NotificationAudit   *infranotification.Repository
	PushRepo            push.Repository
	NotificationService *notification.Service
	IPIntelligence      *middleware.IPIntelligence
	Presenter           *response.Presenter
	SettingsRateLimiter *middleware.SettingsRateLimiterMiddleware
	AuthService         *auth.AuthService
	// OrgPreferenceSource resolves an organisation's preference defaults for the
	// cascade. Optional: when nil the cascade skips the org tier.
	OrgPreferenceSource auth.OrgPreferenceSource
	// LockoutPolicySource resolves an organisation's failed-login threshold.
	// Optional: when nil the deployment default applies.
	LockoutPolicySource LockoutPolicySource
	// Invitations proves a pending invitation for invite-only registration.
	// Optional: when nil invite-only behaves like closed.
	Invitations InvitationChecker
	Config      config.Config
}

// AllHandlers holds references to all auth handlers.
type AllHandlers struct {
	AuthService         *auth.AuthService
	Login               *LoginHandler
	Register            *RegisterHandler
	Logout              *LogoutHandler
	Me                  *MeHandler
	EmailVerify         *EmailVerifyHandler
	PasswordReset       *PasswordResetHandler
	Refresh             *RefreshHandler
	MFA                 *MFAHandler
	StepUp              *StepUpHandler
	OAuth               *OAuthHandler
	Settings            *SettingsHandler
	Admin               *AdminHandler
	ClientCreds         *ClientCredentialsHandler
	Lockout             *LockoutHandler
	Sessions            *SessionsHandler
	Devices             *DevicesHandler
	WebAuthn            *WebAuthnHandler
	SecurityActivity    *SecurityActivityHandler
	Organization        *OrganizationHandler
	Profile             *ProfileHandler
	NotificationHistory *NotificationHistoryHandler
	Push                *PushHandler
	MeAuthentication    *MeAuthenticationHandler
	InstanceAuth        *InstanceAuthHandler
}

// NewAllHandlers creates all auth handlers with proper dependencies.
func NewAllHandlers(deps *Dependencies) *AllHandlers {
	// Create settings rate limiter if not provided.
	settingsRateLimiter := deps.SettingsRateLimiter
	if settingsRateLimiter == nil {
		settingsRateLimiter = middleware.NewSettingsRateLimiterMiddleware(nil)
	}

	settingsService := auth.NewClientSettingsService(deps.UserRepo, deps.OrgPreferenceSource)
	if deps.AuthService != nil {
		deps.AuthService.SetTrustWindowSource(settingsService)
		deps.AuthService.SetAuditLogger(deps.AuditLogger)
	}

	// The deployment authentication policy is read by the sign-in paths
	// themselves, so a disabled method or restricted domain is refused by the
	// endpoint that would have used it, not only hidden in the console.
	authPolicy := auth.NewInstanceAuthPolicyService(deps.UserRepo)

	return &AllHandlers{
		AuthService:         deps.AuthService,
		Login:               NewLoginHandler(deps.AuthService, deps.Presenter, deps.EmailService).WithLockoutPolicy(deps.LockoutPolicySource).WithNotificationAudit(deps.NotificationAudit).WithAuditLogger(deps.AuditLogger).WithPreferences(settingsService).WithAuthPolicy(authPolicy),
		Register:            NewRegisterHandler(deps.AuthService, deps.EmailService, deps.EmailVerifyRepo, deps.Presenter, nil).WithAuthPolicy(authPolicy).WithInvitations(deps.Invitations),
		Logout:              NewLogoutHandler(deps.AuthService, deps.Presenter),
		Me:                  NewMeHandler(deps.AuthService, deps.UserRepo, deps.Presenter),
		EmailVerify:         NewEmailVerifyHandler(deps.AuthService, deps.EmailService, deps.Presenter),
		PasswordReset:       NewPasswordResetHandler(deps.AuthService, deps.EmailService, deps.Presenter),
		Refresh:             NewRefreshHandler(deps.AuthService, deps.Presenter),
		MFA:                 NewMFAHandler(deps.AuthService, deps.UserRepo, deps.Presenter),
		StepUp:              NewStepUpHandler(deps.AuthService, deps.AuditLogger, deps.Presenter),
		OAuth:               NewOAuthHandler(deps.AuthService, deps.SessionManager, deps.Config, deps.GoogleVerifier, deps.Presenter).WithOAuthStateRepo(deps.OAuthStateRepo).WithSettingsService(settingsService).WithAuthPolicy(authPolicy).WithInvitations(deps.Invitations),
		Settings:            NewSettingsHandler(deps.AuthService, deps.UserRepo, deps.OrgPreferenceSource, deps.Presenter, settingsRateLimiter),
		Admin:               NewAdminHandler(deps.AuthService, deps.Presenter).WithAuditLogger(deps.AuditLogger),
		ClientCreds:         NewClientCredentialsHandler(deps.AuthService, deps.ClientService, deps.Presenter),
		Lockout:             NewLockoutHandler(deps.AuthService, deps.Lockout, deps.Presenter),
		Sessions:            NewSessionsHandler(deps.AuthService, deps.SessionManager, deps.AuditLogger, deps.Presenter),
		Devices:             NewDevicesHandler(deps.AuthService, deps.AuditLogger, deps.Presenter),
		WebAuthn:            NewWebAuthnHandler(deps.AuthService, deps.SessionManager, deps.Config, deps.AuditLogger, deps.Presenter),
		SecurityActivity:    NewSecurityActivityHandler(deps.AuditLogger, deps.Presenter),
		Organization:        NewOrganizationHandler(deps.AuthService, deps.Presenter),
		Profile:             NewProfileHandler(deps.AuthService, deps.SessionManager, deps.UserRepo, deps.AuditLogger, deps.Presenter, deps.Config),
		NotificationHistory: NewNotificationHistoryHandler(deps.NotificationAudit, deps.UserRepo, deps.Presenter),
		Push:                NewPushHandler(deps.PushRepo, deps.NotificationService, deps.Config.VAPIDPublicKey, deps.Presenter),
		MeAuthentication:    NewMeAuthenticationHandler(deps.AuthService, deps.Config, deps.Presenter),
		InstanceAuth:        NewInstanceAuthHandler(authPolicy, deps.UserRepo, deps.Presenter, deps.Config),
	}
}

// RegisterRoutes registers all auth routes under the given router group.
func (h *AllHandlers) RegisterRoutes(rg *gin.RouterGroup, cookieAuth *middleware.CookieAuth, credentialLimiter gin.HandlerFunc) {
	// Carry the edge's country onto the request context for the sign-in risk rules.
	rg.Use(middleware.CountryContext())

	// Public auth endpoints with NoCache and POST-only restriction.
	publicAuth := rg.Group("")
	publicAuth.Use(middleware.NoCache())
	// The brute-force budget covers credential endpoints only. Authenticated reads
	// under /v1/auth (me, sessions, mfa status, settings) are normal browser traffic
	// and must not consume — or be starved by — the login budget.
	if credentialLimiter != nil {
		publicAuth.Use(credentialLimiter)
	}
	{
		// Login with validation (browser clients - sets session cookie).
		publicAuth.POST("/login", middleware.POST(),
			middleware.ValidationMiddleware(&middleware.LoginSchema{}),
			h.Login.Handle,
		)

		// Login with tokens for API clients (non-browser - returns JWT + refresh token).
		publicAuth.POST("/login/tokens", middleware.POST(),
			middleware.ValidationMiddleware(&middleware.LoginSchema{}),
			h.Login.HandleWithTokens,
		)

		// Register with validation.
		publicAuth.POST("/register", middleware.POST(),
			middleware.ValidationMiddleware(&middleware.RegisterSchema{}),
			h.Register.Handle,
		)

		// Password reset with validation.
		publicAuth.POST("/forgot-password", middleware.POST(),
			middleware.ValidationMiddleware(&middleware.ForgotPasswordSchema{}),
			h.PasswordReset.ForgotPassword,
		)
		publicAuth.POST("/reset-password", middleware.POST(),
			middleware.ValidationMiddleware(&middleware.ResetPasswordSchema{}),
			h.PasswordReset.ResetPassword,
		)
		publicAuth.POST("/resend-password-reset", middleware.POST(),
			middleware.ValidationMiddleware(&middleware.ForgotPasswordSchema{}),
			h.PasswordReset.ResendPasswordReset,
		)

		// Email verification.
		publicAuth.POST("/verify-email", middleware.POST(), h.EmailVerify.VerifyEmail)
		publicAuth.GET("/verify-email", middleware.GET(), h.EmailVerify.VerifyEmailGet)
		publicAuth.POST("/resend-verification", middleware.POST(), h.EmailVerify.ResendVerification)
		publicAuth.GET("/resend-verification", middleware.GET(), h.EmailVerify.ResendVerificationGet)
		publicAuth.POST("/cancel-verification", middleware.POST(), h.EmailVerify.CancelVerification)
		publicAuth.GET("/poll-verification", middleware.GET(), h.EmailVerify.PollVerification)

		// Token refresh.
		publicAuth.POST("/refresh", h.Refresh.Handle)

		// Passkey-first sign-in. Both calls are public: the ceremony itself
		// identifies the account, and the brute-force budget covers them.
		publicAuth.POST("/webauthn/login/begin", middleware.POST(), h.WebAuthn.LoginBegin)
		publicAuth.POST("/webauthn/login/finish", middleware.POST(), h.WebAuthn.LoginFinish)
	}

	// OAuth endpoints (GET only).
	rg.GET("/google", h.OAuth.GoogleLogin)
	rg.GET("/google/callback", h.OAuth.GoogleCallback)
	rg.GET("/github", h.OAuth.GitHubLogin)
	rg.GET("/github/callback", h.OAuth.GitHubCallback)
	// Public sign-in method availability for the login page.
	if h.InstanceAuth != nil {
		rg.GET("/methods", h.InstanceAuth.Methods)
	}
	// Slack link-up callback. Public (no session cookie): Slack redirects the
	// browser here, and the user is identified by the OAuth state, not the cookie.
	rg.GET("/me/notifications/slack/callback", h.OAuth.SlackCallback)

	// Authenticated endpoints (require session cookie).
	authenticated := rg.Group("")
	authenticated.Use(cookieAuth.Middleware())
	authenticated.Use(middleware.NoCache())
	authenticated.Use(middleware.AuditContext())
	{
		// Only browser-session flows live here. The /me account surface is registered
		// once, in Server.setupAccountRoutes; duplicating it here panics at boot with
		// "handlers are already registered for path /v1/auth/me".
		authenticated.GET("/me/notifications/slack/connect", h.OAuth.SlackConnect)
		authenticated.GET("/me/notifications/slack/channels", h.OAuth.SlackChannels)
		// Link-up starts from an authenticated session; the callback links the
		// identity to the user named by the state instead of signing anyone in.
		authenticated.GET("/me/authentication/:provider/connect", h.OAuth.Connect)
		authenticated.POST("/logout", h.Logout.Handle)
		authenticated.GET("/lockout/status", h.Lockout.GetLockoutStatus)

		// Organization selection endpoints.
		authenticated.GET("/organizations", h.Organization.GetOrganizations)
		authenticated.POST("/organizations/select", h.Organization.SelectOrganization)

		stepUp := authenticated.Group("/step-up")

		// Break-glass banner. A session that is impersonating reports the actor,
		// the subject and the hard expiry; ending it revokes the session.
		impersonation := authenticated.Group("/impersonation")
		{
			impersonation.GET("", h.Admin.ImpersonationStatus)
			impersonation.DELETE("", h.Admin.EndImpersonation)
		}

		{
			stepUp.POST("/request", h.StepUp.Request)
			stepUp.POST("/verify", h.StepUp.Verify)
			stepUp.POST("/webauthn/begin", h.WebAuthn.StepUpBegin)
			stepUp.POST("/webauthn/finish", h.WebAuthn.StepUpFinish)
		}

		// Known browsers. Listing is read-only; forgetting or trusting a browser
		// changes what may sign in silently, so it asks for the same step-up proof
		// as revoking a session.
		deviceGuard := middleware.NewStepUpGuard(h.AuthService)
		devices := authenticated.Group("/devices")
		{
			devices.GET("", h.Devices.List)
			devices.DELETE("/:id", deviceGuard.Require("sessions"), h.Devices.Forget)
			devices.POST("/:id/trust", deviceGuard.Require("sessions"), h.Devices.Trust)
			devices.DELETE("/:id/trust", h.Devices.Untrust)
			devices.POST("/:id/block", deviceGuard.Require("sessions"), h.Devices.Block)
			devices.DELETE("/:id/block", deviceGuard.Require("sessions"), h.Devices.Unblock)
			devices.POST("/:id/report", h.Devices.Report)
		}

		// Passkey registration and management.
		webauthn := authenticated.Group("/webauthn")
		{
			webauthn.POST("/register/begin", h.WebAuthn.RegisterBegin)
			webauthn.POST("/register/finish", h.WebAuthn.RegisterFinish)
			webauthn.GET("/credentials", h.WebAuthn.List)
			webauthn.DELETE("/credentials/:id", h.WebAuthn.Delete)
		}

		// Recent security events for the account (personal scope only).
		authenticated.GET("/security/activity", h.SecurityActivity.List)
	}

	// SuperAdmin-only user management routes.
	//
	// These read members of the current organisation only: the caller must be a
	// super_admin of it, and the list is joined on that org's memberships. There is
	// deliberately no direct account creation and no identity editing — an account
	// joins an organisation through an invitation, and its email and password are
	// self-service. Disabling or deleting an account is deployment authority and
	// lives on the instance group (admin.users).
	adminUsers := rg.Group("/admin")
	adminUsers.Use(cookieAuth.Middleware())
	// Populate organization context (header/query/session) before.
	// RequireSuperAdmin checks IsSuperAdminIn(orgID). Without this the org.
	// context was empty and every /v1/auth/admin/users request returned.
	// 400 "Organization ID is required for admin access".
	adminUsers.Use(middleware.NewOrganizationContext(nil).Middleware())
	// Seeing who else is in your organisation is not administration — it is context.
	// Every member can read the roster (name, role, status); the fields that would
	// leak an account (MFA enrolment, email-verified, disabled) are stripped for
	// non-admins in orgUserForCaller. Mutations stay admin-and-above, and the session
	// routes stay super_admin because revoking sessions is forensic.
	adminUsers.Use(middleware.RequireOrgRole(organization.RoleViewer))
	adminUsers.Use(middleware.NoCache())
	{
		adminUsers.GET("/users/stats", h.Admin.UserStats)
		adminUsers.GET("/users", h.Admin.ListUsers)
		adminUsers.GET("/users/:id", h.Admin.GetUser)
		// Break-glass: an admin may act as a member for a bounded time, with a
		// reason and a fresh step-up. The role gate runs before the step-up: a member
		// who may not impersonate is refused outright, not asked to prove possession.
		adminUsers.POST("/users/:id/impersonate",
			middleware.RequireOrgRole(organization.RoleAdmin),
			middleware.NewStepUpGuard(h.AuthService).RequireForced("impersonate"),
			h.Admin.Impersonate)
		// Retained for forensic use on a compromised account; the console does not
		// surface a per-user session list (a user's own sessions live on the
		// profile security tab). Revoking a person's sessions reaches past member
		// administration, so these keep the owner gate.
		sessions := adminUsers.Group("/users/:id/sessions")
		sessions.Use(middleware.RequireSuperAdmin())
		{
			sessions.GET("", h.Admin.ListUserSessions)
			sessions.DELETE("", h.Admin.RevokeAllUserSessions)
			sessions.DELETE("/:sessionId", h.Admin.RevokeUserSession)
		}
	}

	// Admin lockout management moved to the instance group (/v1/instance),
	// guarded by admin.lockout on the deployment. Locking a user out of the
	// deployment is not contained by any single organisation, so an org role
	// must not be able to perform it; the org-local sibling is members.write.

	// MFA endpoints (require authentication).
	mfa := rg.Group("/mfa")
	mfa.Use(cookieAuth.Middleware())
	mfa.Use(middleware.NoCache())
	mfa.Use(middleware.AuditContext())
	{
		mfa.GET("/status", h.MFA.GetMFAStatus)
		mfa.POST("/enroll", h.MFA.EnrollMFA)
		mfa.POST("/verify-setup", h.MFA.VerifySetupMFA)
		stepUpGuard := middleware.NewStepUpGuard(h.AuthService)
		mfa.POST("/disable", stepUpGuard.Require("mfa-disable"), h.MFA.DisableMFA)
		mfa.POST("/verify-backup", h.MFA.VerifyBackupCode)
		mfa.POST("/regenerate-backup-codes", stepUpGuard.Require("mfa-disable"), h.MFA.RegenerateBackupCodes)
	}

	// The second factor of a login is verified BEFORE a session exists: the login
	// endpoint answers requires_mfa and creates no session until the code is
	// accepted. So this route cannot sit behind cookieAuth — it would demand the
	// very cookie the flow has not issued yet, and MFA login would be impossible for
	// every browser. The handler authenticates by verifying the code against the
	// user's own bound secret, and only then creates the session and cookie.
	mfaVerify := rg.Group("/mfa")
	mfaVerify.Use(middleware.NoCache())
	{
		mfaVerify.POST("/verify", h.Lockout.Middleware(), mfaRateLimitMiddleware(), h.MFA.VerifyMFA)
	}
}

func mfaRateLimitMiddleware() gin.HandlerFunc {
	return ratelimit.MFAVerifyLimiter.Middleware(ratelimit.Config{
		KeyFunc: func(c *gin.Context) string {
			bodyBytes, _ := io.ReadAll(c.Request.Body)
			c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

			var req struct {
				ChallengeToken string `json:"challenge_token"`
				UserID         string `json:"user_id"`
			}
			if err := json.Unmarshal(bodyBytes, &req); err == nil {
				// The challenge token is the only stable identity in the
				// pre-session MFA verify body; hash it so the limiter key is
				// not the raw bearer value.
				if req.ChallengeToken != "" {
					sum := sha256.Sum256([]byte(req.ChallengeToken))
					return "mfa_verify:" + hex.EncodeToString(sum[:])
				}
				if req.UserID != "" {
					return "mfa_verify:" + req.UserID
				}
			}
			// Fallback to IP if neither is available.
			return "mfa_verify:ip:" + c.ClientIP()
		},
	})
}
