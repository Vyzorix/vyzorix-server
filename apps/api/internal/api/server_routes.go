package api

import (
	"context"
	"net/http"
	"net/http/pprof"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/e2e"
	devicehandlers "github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers/diagnostics"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/approval"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"

	"github.com/gin-gonic/gin"
)

// skipIfMissingTrue opts a route group into OrganizationContext without
// requiring an organization, for routes that are valid with none (a caller who
// has not created or selected one yet).
var skipIfMissingTrue = true

// skipIfMissing is the pointer form the middleware constructor takes.
var skipIfMissing = &skipIfMissingTrue

// setupRoutes configures all API routes on the Gin engine.
func (s *Server) setupRoutes() {
	s.engine.HandleMethodNotAllowed = true
	s.setupGlobalMiddleware()
	s.setupStaticRoutes()
	s.setupPublicRoutes()
	s.setupAuthenticatedRoutes()
	// Note: setupDashboardRoutes is called within setupAuthenticatedRoutes.
	s.setupMethodHandlers()
}

// ssoRateLimiter returns the dedicated SSO budget. Callback/status traffic is
// provider-driven, so it is kept separate from the credential budget used by
// password, passkey and SSO start.
func (s *Server) ssoRateLimiter() *middleware.RateLimiter {
	if s.ssoLimiter == nil {
		s.ssoLimiter = middleware.NewRateLimiter(30, time.Minute)
	}

	return s.ssoLimiter
}

// idempotencyMiddleware returns the idempotency middleware if repository is configured.
// This middleware is applied globally to all /v1 tenant routes.
func (s *Server) idempotencyMiddleware() gin.HandlerFunc {
	if s.idempotencyRepo == nil {
		return func(c *gin.Context) { c.Next() }
	}

	config := middleware.IdempotencyConfig{
		Repository:   s.idempotencyRepo,
		HeaderName:   "X-Idempotency-Key",
		PathPrefixes: []string{"/v1/", "/api/v1/"},
		ExcludedPaths: []string{
			// Auth endpoints - should not be idempotent.
			"/v1/auth/login",
			"/v1/auth/register",
			"/v1/auth/csrf-token",
			"/v1/auth/refresh",
			"/v1/auth/logout",
			// Health/metrics endpoints.
			"/health",
			"/healthz",
			"/metrics",
		},
		TTL:     24 * time.Hour,
		Enabled: true,
	}
	return middleware.GinIdempotency(config)
}

// deviceIdempotencyMiddleware returns the idempotency middleware for device routes.
// These are separate from tenant routes and have their own auth mechanism (HMAC).
func (s *Server) deviceIdempotencyMiddleware() gin.HandlerFunc {
	if s.idempotencyRepo == nil {
		return func(c *gin.Context) { c.Next() }
	}

	config := middleware.IdempotencyConfig{
		Repository: s.idempotencyRepo,
		HeaderName: "X-Idempotency-Key",
		Paths: []string{
			"/v1/device/inbox",
		},
		PathPrefixes: []string{"/v1/device/", "/v1/command/"},
		ExcludedPaths: []string{
			"/v1/device/status",
			"/v1/device/count",
		},
		TTL:     24 * time.Hour,
		Enabled: true,
	}
	return middleware.GinIdempotency(config)
}

func (s *Server) setupGlobalMiddleware() {
	s.engine.Use(s.mwFactory.Tracing())
	s.engine.Use(middleware.AuditContext())
	s.engine.Use(s.mwFactory.Logger())
	s.engine.Use(s.mwFactory.CORS())
	s.engine.Use(s.mwFactory.SecurityHeaders())
	// The sealed channel's bodies are opened before anything reads them and sealed
	// after the handler is done. It runs before the body-size limit so that limit
	// applies to the plaintext the handler receives, not to the ciphertext the
	// transport carries (which is ~1.4x larger); the middleware bounds its own read.
	if s.e2eHandler != nil {
		s.engine.Use(s.e2eHandler.Middleware())
	}
	s.engine.Use(s.mwFactory.BodySizeLimit())
	// Request deadline. Runs after body-size limiting (so oversized bodies are
	// rejected before the buffered handler starts) and before the rest of the
	// chain. The timeout writer streams rather than buffers on hijack (WebSocket),
	// flush (SSE) and large responses, so no per-path streaming exceptions are
	// needed; /health, /healthz and /metrics bypass the deadline by default.
	s.engine.Use(middleware.GinTimeout(middleware.TimeoutConfig{
		DefaultTimeout: 30 * time.Second,
	}))
	s.engine.Use(s.mwFactory.DisableTrace())
	s.engine.Use(s.mwFactory.DisableConnect())
	s.engine.Use(s.mwFactory.ErrorHandler())

	// Apply API key authentication to all routes except /health and /healthz.
	// Public paths handled internally by TenantAPIKeyAuth.
}

func (s *Server) setupStaticRoutes() {
	s.engine.Static("/assets", filepath.Join(s.config.PublicDir, "assets"))
	// Uploaded profile avatars. Public (an <img> carries no auth header) and
	// served straight from disk; the random filename is the only thing standing
	// between a URL and the image, so the directory holds nothing sensitive.
	s.engine.GET("/avatars/:file", s.authHandlers.Profile.ServeAvatar)

	// /health - public, simple health check with JSON response.
	s.engine.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	// /healthz - server access token protected (INFRASTRUCTURE-protected).
	// Requires X-Vyzorix-Token header with valid TokenSecret.
	auth := middleware.Authenticator{
		ServerAPIToken:    s.config.ServerAPIToken,
		DevelopmentBypass: s.config.Env != "production",
	}
	s.engine.GET("/healthz", auth.Middleware(), s.healthHandler)

	if s.metricsHandler != nil && s.config.MetricsEnabled {
		// Scrape access control: loopback by default, plus an optional bearer
		// scrape token and/or a source CIDR allowlist for an external Prometheus.
		s.engine.GET("/metrics",
			middleware.MetricsAccess(middleware.MetricsAccessConfig{
				Token:         s.config.MetricsToken,
				AllowedCIDRs:  s.config.MetricsAllowedCIDRs,
				AllowLoopback: true,
			}),
			s.metricsHandler.Handle,
		)
	}
	s.engine.GET("/api/v1/version", s.versionHandler)
	s.engine.GET("/api/v1/changelog", s.changelogHandler)
	s.engine.GET("/api/v1/apk/*name", s.apkHandler)
	// HEAD too: the handler supports it, and a client uses it to learn an APK's
	// size before downloading tens of megabytes. Registering only GET left the
	// HEAD branch in serveAPK unreachable and answered HEAD with 400.
	s.engine.HEAD("/api/v1/apk/*name", s.apkHandler)
	s.engine.GET("/bin/*name", s.binHandler)
	s.engine.HEAD("/bin/*name", s.binHandler)
	s.engine.GET("/api/v1/check-update", s.updaterHandler.CheckUpdate)
	s.engine.POST("/api/v1/download-progress", s.updaterHandler.DownloadProgress)
	s.engine.GET("/api/v1/download-progress", s.updaterHandler.ListDownloadProgress)
	// The read half of the report endpoint, so a user can ask how far along a
	// device's update is rather than the server only logging it.
	s.engine.GET("/api/v1/download-progress/:deviceId", s.updaterHandler.GetDownloadProgress)
	// Also register at /v1/ without the /api prefix so requests forwarded.
	// by the proxy (which strips /api) resolve to the correct handler.
	s.engine.GET("/v1/version", s.versionHandler)
	s.engine.GET("/v1/changelog", s.changelogHandler)
	s.engine.GET("/v1/apk/*name", s.apkHandler)
	s.engine.HEAD("/v1/apk/*name", s.apkHandler)
	s.engine.GET("/v1/check-update", s.updaterHandler.CheckUpdate)
	s.engine.POST("/v1/download-progress", s.updaterHandler.DownloadProgress)
	s.engine.GET("/v1/download-progress", s.updaterHandler.ListDownloadProgress)
	s.engine.GET("/v1/download-progress/:deviceId", s.updaterHandler.GetDownloadProgress)

}

func (s *Server) setupPublicRoutes() {
	public := s.engine.Group("")
	public.Use(s.rateLimiter.Middleware())
	public.GET("/", s.dashboardHandler)
	s.setupAuthRoutes(public)
	s.setupDevicePublicRoutes(public)

	if s.legalHandler != nil {
		public.GET("/v1/legal", s.legalHandler.PublicList)
	}

	// The landing site's compliance notice has no session. The answer carries the
	// deployment's posture, never tenant data.
	public.GET("/v1/compliance/posture", s.compliancePosture)

	// The invitee must read the invitation before they have a session. Accept and
	// reject stay on the authenticated tenant group; only the read is public.
	if s.invitationHandler != nil {
		public.GET("/v1/invite/:token", s.invitationHandler.GetByToken)
	}

	// The sealed channel. Public by necessity: the console needs a channel before it
	// can seal a login request, and the key it pins comes back in the handshake
	// response. The group's rate limiter is the only brake needed, and nothing here
	// grants access to anything: authorization stays per request.
	if s.e2eHandler != nil && s.e2eHandler.Enabled() {
		public.POST(e2e.ChannelPath, s.e2eHandler.Handshake)
	}

	// A git provider has no session or API key, so the push receiver is public. Its
	// authentication is the HMAC signature the handler verifies.
	s.setupProvisioningWebhookRoute(public)

	// PagerDuty redirects the browser here, so the callback cannot depend on a
	// session cookie: the one-time state identifies the member and organisation.
	if s.ProviderHandler != nil {
		public.GET("/v1/notifications/providers/:provider/oauth/callback", s.ProviderHandler.PagerDutyCallback)
	}
}

func (s *Server) setupAuthRoutes(public *gin.RouterGroup) {
	authGroup := public.Group("/v1/auth")

	// Public CSRF token endpoint - must be before CSRF middleware.
	// This generates a CSRF token for public endpoints (login, register).
	if s.csrfProtector != nil {
		authGroup.GET("/csrf-token", func(c *gin.Context) {
			token, err := s.csrfProtector.GetTokenForPublicEndpoint(c)
			if err != nil {
				_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "Failed to generate CSRF token"))

				return
			}
			c.JSON(http.StatusOK, gin.H{
				"csrf_token": token,
			})
		})
	}

	if s.ipIntelligence != nil {
		authGroup.Use(s.ipIntelligence.Middleware())
	}
	authGroup.Use(s.mwFactory.PreventUserEnum())
	if s.lockout != nil && s.lockout.IsEnabled() {
		authGroup.Use(s.mwFactory.Lockout())
	}
	if s.csrfProtector != nil && s.csrfProtector.Config.Enabled {
		authGroup.Use(s.mwFactory.CSRF())
	}
	if s.turnstileVerifier != nil && s.turnstileVerifier.Config.Enabled {
		authGroup.Use(s.mwFactory.Turnstile())
	}
	s.authHandlers.RegisterRoutes(authGroup, s.cookieAuth, s.authLimiter.Middleware())
	if s.oidcHandler != nil {
		s.oidcHandler.RegisterPublicRoutes(authGroup, s.authLimiter.Middleware(), s.ssoRateLimiter().Middleware())
	}
}

func (s *Server) setupDevicePublicRoutes(public *gin.RouterGroup) {
	// DEPRECATED: /v1/device/register removed. Use /v1/device/inbox for new registration flow.
	public.GET("/v1/device/:imei/status", s.deviceStatusHandler.Handle)

	// Apply idempotency middleware to device routes.
	devicePublicGroup := public.Group("/v1/device")
	devicePublicGroup.Use(s.deviceIdempotencyMiddleware())

	// Public inbox endpoint - device submits registration request.
	if s.inboxHandler != nil {
		devicePublicGroup.POST("/inbox", s.inboxHandler.CreateInboxRequest)
	}

	// Keypair enrollment. Public by necessity: a freshly installed device has no
	// credential yet, so there is nothing to authenticate with. Safety rests on
	// the pairing code's entropy, TTL, single-use rule and the public group's rate
	// limiting. and.
	if s.enrollHandler != nil {
		devicePublicGroup.POST("/enroll", s.enrollHandler.Enroll)
	}
}

func (s *Server) setupAuthenticatedRoutes() {
	public := s.engine.Group("")
	r := public.Group("/v1")

	// TENANT routes: Session OR API Key + Scope.
	// These are routes that users access with their session or API keys.
	tenantGroup := r.Group("")
	// Authenticated traffic is a browser's normal request stream, not a login attempt:
	// it gets its own bucket so a busy page load cannot exhaust the auth budget.
	tenantGroup.Use(s.tenantLimiter.Middleware())
	tenantGroup.Use(s.cookieAuth.Middleware())
	if s.revocationList != nil {
		tenantGroup.Use(middleware.AuthRevocationMiddleware(s.revocationList))
	}
	// Apply API key authentication middleware for TENANT paths.
	// This allows both session auth AND API key auth for tenant endpoints.
	if s.tenantAPIKeyAuth != nil {
		tenantGroup.Use(s.tenantAPIKeyAuth.Middleware())
		// Apply scope enforcement middleware - ensures API keys respect their scope.
		tenantGroup.Use(s.tenantAPIKeyAuth.ScopeEnforcement(middleware.MethodToScope))
		// Apply API key rate limiting after auth.
		if s.apiKeyRateLimiter != nil {
			tenantGroup.Use(middleware.APIKeyRateLimitMiddleware(s.apiKeyRateLimiter))
		}
	}

	// Apply idempotency middleware globally to all /v1 routes.
	// This provides automatic idempotency for all POST/PUT/PATCH requests.
	tenantGroup.Use(s.idempotencyMiddleware())

	// Stamp the authenticated actor onto the request context so services that audit
	// below the handler layer attribute the entry to a person rather than to nobody.
	tenantGroup.Use(middleware.AuditContext())
	// Resolve the organisation before the regional gate: the gate enforces the
	// organisation's residency and country policy, so it needs the org on the
	// context. Org-scoped groups apply the same middleware again; it is idempotent.
	tenantGroup.Use(middleware.NewOrganizationContext(skipIfMissing).Middleware())
	// Regional restrictions are enforced when the edge supplies the caller's country.
	tenantGroup.Use(s.complianceRegionGuard())
	tenantGroup.GET("/compliance/region", s.deploymentRegion)

	// Verify per-session HMAC request signatures on tenant routes.
	// This runs after cookie/API-key auth so the session is available.
	tenantGroup.Use(middleware.SessionSignatureMiddleware(s.sessionSignatureVerifier))

	// Legal consent gate. It runs after authentication so it can see the user,
	// and before every tenant route, so nothing but the consent endpoints is
	// reachable until the current documents are accepted.
	tenantGroup.Use(middleware.RequireConsent(s.legalService))

	s.setupDashboardRoutes(tenantGroup)
	s.setupDeviceInboxRoutes(tenantGroup)
	s.setupDevicesRoutes(tenantGroup)
	s.setupCommandManagementRoutes(tenantGroup)
	s.setupTelemetryRoutes(tenantGroup)
	s.setupConnectionsRoutes(tenantGroup)
	s.setupUpdatesRoutes(tenantGroup)
	s.setupDiagnosticsRoutes(tenantGroup)
	s.setupSearchRoutes(tenantGroup)
	s.setupAlertRoutes(tenantGroup)
	s.setupNotificationRoutes(tenantGroup)
	s.setupMarketingRoutes(tenantGroup)
	s.setupServiceAccountRoutes(tenantGroup)
	s.setupAnnotationRoutes(tenantGroup)
	s.setupChatRoutes(tenantGroup)
	s.setupConfigVersionRoutes(tenantGroup)

	// Channel subscription routes: live channels (stream/<org>/<scope>).
	s.setupChannelRoutes(tenantGroup)

	// Account reads and profile/settings writes accept a session or a personal
	// API key; the key's read/write ceiling is applied by the tenant scope guard.
	s.setupAccountRoutes(tenantGroup)

	// Key management stays session-only: a leaked key must not mint more keys.
	s.setupAPIKeysRoutes(tenantGroup)

	// Session management routes: Auth + Org required for org-scoped session management.
	s.setupSessionsRoutes(tenantGroup)

	// Client credentials routes: Auth + Org required for org-scoped API key management.
	s.setupClientCredentialsRoutes(tenantGroup)

	// Organization routes: Session required (users, invitations, members).
	s.setupOrganizationRoutes(tenantGroup)

	// Provisioning (GitOps) routes: org-scoped, guarded by provisioning.read /
	// provisioning.write. The group is registered only when the handler is
	// wired, so an unwired deployment simply has no provisioning surface.
	s.setupProvisioningRoutes(tenantGroup)

	// Global activity log: personal scope needs no organisation; organization scope
	// needs audit.read in the caller's org.
	s.setupLogsRoutes(tenantGroup)

	// Instance routes: Session required, deployment-scoped (InstanceRole).
	s.setupInstanceRoutes(tenantGroup)

	// ADMIN routes: SuperAdmin session required (NO API key auth).
	// These require valid session AND SuperAdmin role.
	s.setupAdminRoutes(tenantGroup)

	// DEVICE routes: HMAC authentication only (no session/API key).
	// These are device-initiated requests that use HMAC signatures.
	// Note: /command and /fcm-token require HMAC, but /count and /:imei are user endpoints.
	s.setupDeviceSignedRoutes(r)
	s.setupDeviceManagementRoutes(tenantGroup)
	s.setupAssetsRoutes(tenantGroup)

	s.setupDeployRoutes(tenantGroup)

	// The manifest schema is public, so it is registered on the /v1 group rather
	// than the authenticated tenant group.
	s.setupDeploySchemaRoute(r)
}

// setupDeployRoutes registers the deploy surface (
// ).
//
// The user endpoints live on the tenant group, so they take a session or an
// API key plus the org context. The device's own secret fetch is registered on
// the device-signed group in setupDeviceSignedRoutes, because it is the device,
// not a user, that asks for its ciphertext.
func (s *Server) setupDeployRoutes(tenantGroup *gin.RouterGroup) {
	if s.deployHandler == nil {
		return
	}

	// A deploy credential authenticates a CI client with no session. It is applied
	// to the user group only, and it sets the org from the credential so the
	// client cannot move it with a header.
	deployGroup := tenantGroup.Group("/deploy")
	deployGroup.Use(middleware.DeployCredentialAuth(s.resolveDeployCredential))
	// After the credential middleware, so the org a credential carries is the
	// server-resolved org a client header is checked against rather than a value
	// the client chose.
	deployGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	deployGroup.Use(s.deployPersonalDeviceGuard())

	deployGroup.POST("", s.deployHandler.Deploy)

	// Registered before /:imei: gin 1.9 allows a static sibling of a param route, and
	// the static wins for this path, so whoami is never read as a device id.
	deployGroup.GET("/whoami", s.deployHandler.Identity)
	deployGroup.GET("/:imei", s.deployHandler.Current)
	deployGroup.GET("/:imei/document", s.deployHandler.Document)

	deployGroup.POST("/:imei/credentials", s.deployHandler.MintCredential)
	deployGroup.GET("/:imei/credentials", s.deployHandler.ListCredentials)
	deployGroup.DELETE("/:imei/credentials/:id", s.deployHandler.RevokeCredential)

	secretApproval := s.sensitiveApprovalGuard(approval.ActionSecrets)
	// Static sibling of /:app: the picker asks this before it has an app in hand.
	deployGroup.GET("/:imei/secrets/approval", s.deploySecretApprovalStatus)
	deployGroup.POST("/:imei/secrets/:app", secretApproval, s.deployHandler.SetSecret)
	deployGroup.GET("/:imei/secrets/:app", s.sensitiveApprovalGuardWithConsume(approval.ActionSecrets, false), s.deployHandler.ListSecrets)
	deployGroup.DELETE("/:imei/secrets/:app/:key", secretApproval, s.deployHandler.UnsetSecret)
}

// setupDeploySchemaRoute registers the manifest schema, unauthenticated.
// It is "published": the CLI validates a manifest against it before it has any
// credential, and the schema is identical for every tenant, so requiring a session
// would only make the CLI carry one to fetch a public document.
func (s *Server) setupDeploySchemaRoute(public *gin.RouterGroup) {
	if s.deployHandler == nil {
		return
	}

	// Registered on the public /v1 group, beside the tenant group rather than
	// inside it, so no auth middleware runs.
	public.GET("/deploy/schema/:version", s.deployHandler.Schema)

	// The build-recipe schema is public for the same reason.
	public.GET("/deploy/build-schema/:version", s.deployHandler.BuildSchema)
}

// resolveDeployCredential resolves a presented deploy credential to the device
// and org it is scoped to. It is a thin adapter over the credential service so
// the middleware does not import the deploy package.
func (s *Server) resolveDeployCredential(ctx context.Context, secret string) (middleware.DeployCredentialIdentity, bool) {
	if s.deployCredentials == nil {
		return middleware.DeployCredentialIdentity{}, false
	}

	credential, err := s.deployCredentials.Authenticate(ctx, secret)
	if err != nil {
		return middleware.DeployCredentialIdentity{}, false
	}

	return middleware.DeployCredentialIdentity{
		DeviceID:  credential.DeviceID,
		OrgID:     credential.OrgID,
		CreatedBy: credential.CreatedBy,
	}, true
}

// deployPersonalDeviceGuard keeps a personal device out of a deploy credential
// its owner did not mint. A deploy credential is already scoped to one device by
// the path check; this is the remaining rule: the device's owner decides who can
// see it, and a credential minted by someone else is not that decision.
func (s *Server) deployPersonalDeviceGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, ok := middleware.DeployCredentialFromContext(c)
		if !ok || identity.DeviceID == "" || s.DeviceRepo == nil {
			c.Next()
			return
		}
		d, err := s.DeviceRepo.FindByID(c.Request.Context(), identity.DeviceID)
		if err != nil {
			// The handler owns the unknown-device answer.
			c.Next()
			return
		}
		if d.Personal && d.UserID != "" && d.UserID != identity.CreatedBy {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// deviceSurfaceGuards builds the terminal and app surface guards. A server without
// a device list handler has no device surface at all, so the guards become no-ops
// rather than a nil dereference at route setup.
func (s *Server) deviceSurfaceGuards() (terminal, apps gin.HandlerFunc) {
	if s.deviceListHandler == nil {
		noop := func(c *gin.Context) { c.Next() }

		return noop, noop
	}

	return s.deviceListHandler.SurfaceGuard(devicehandlers.SurfaceTerminal),
		s.deviceListHandler.SurfaceGuard(devicehandlers.SurfaceApps)
}

func (s *Server) setupDashboardRoutes(r ...*gin.RouterGroup) {
	var router *gin.RouterGroup
	if len(r) > 0 {
		router = r[0]
	} else {
		router = s.engine.Group("/v1")
	}

	// Dashboard routes require organization context for multi-tenant isolation.
	dashboard := router.Group("/dashboard")
	dashboard.Use(middleware.NewOrganizationContext(nil).Middleware())
	dashboard.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	// The member-controlled surfaces are independent of the personal-device flag:
	// a shared device can still hide its terminal or its apps.
	terminalSurface, appSurface := s.deviceSurfaceGuards()
	if s.deviceListHandler != nil {
		dashboard.Use(s.deviceListHandler.PrivacyGuard())
	}

	dashboard.GET("/devices", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.Handle)
	// Interactive terminal. Gated on shell.execute, which is granted separately
	// from command.execute: a shell is arbitrary, stateful code execution. The
	// rate limiter is the tightest in this file because opening a shell is the
	// most sensitive dashboard action, and the handler additionally enforces the
	// PTY_SESSION_OPEN critical tier (MFA + confirmation token).
	if s.userTerminalHandler != nil {
		dashboard.GET("/device/:imei/terminal/approval",
			s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
			terminalSurface,
			s.terminalApprovalStatus)
		dashboard.GET("/device/:imei/terminal",
			s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
			s.dashboardRateLimiter.TerminalOpenLimit(),
			terminalSurface,
			s.sensitiveApprovalGuard(approval.ActionTerminal),
			s.userTerminalHandler.Handle)
		// Session selection: list the caller's live shells so a tab that was
		// closed can be reattached, or a stale one reaped at the per-device cap.
		dashboard.POST("/device/:imei/terminal/local-grant",
			s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
			s.dashboardRateLimiter.TerminalOpenLimit(),
			terminalSurface,
			s.sensitiveApprovalGuard(approval.ActionTerminal),
			s.userTerminalHandler.MintLocalGrant)
		// Revocation is what keeps a lease from being a bypass: the device verifies
		// the lease offline, so the only way to end one early is to tell it to.
		dashboard.DELETE("/device/:imei/terminal/local-grant/:grantId",
			s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
			s.dashboardRateLimiter.TerminalOpenLimit(),
			terminalSurface,
			s.userTerminalHandler.RevokeLocalGrant)
		dashboard.GET("/device/:imei/terminal/sessions",
			s.requireScope(permission.ActionDevicesShellRead, permission.WildcardScope(permission.ScopeDevices)),
			terminalSurface,
			s.userTerminalHandler.ListSessions)
		dashboard.DELETE("/device/:imei/terminal/sessions/:sessionId",
			s.requireScope(permission.ActionDevicesShellDelete, permission.WildcardScope(permission.ScopeDevices)),
			terminalSurface,
			s.userTerminalHandler.CloseSession)
	}

	// Terminal session recordings. Gated on shell.execute too: a recording shows
	// everything that appeared on the terminal, so reading one is as sensitive as
	// opening the session.
	if s.recordingHandler != nil && s.recordingHandler.Enabled() {
		dashboard.GET("/device/:imei/recordings/:sessionId",
			s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
			s.dashboardRateLimiter.TerminalOpenLimit(),
			terminalSurface,
			s.recordingHandler.Handle)
		dashboard.GET("/device/:imei/recordings",
			s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
			terminalSurface,
			s.recordingHandler.ListForDevice)
	}
	// Container filesystem browser. Read is gated on the shell read scope; writes
	// and deletes reuse the shell write/delete scopes because a shell already
	// implies them over the same namespace.
	if s.fsHandler != nil {
		fsGroup := dashboard.Group("/device/:imei/fs")
		fsGroup.Use(terminalSurface)
		fsGroup.GET("", s.requireScope(permission.ActionDevicesShellRead, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.List)
		fsGroup.GET("/stat", s.requireScope(permission.ActionDevicesShellRead, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.Stat)
		fsGroup.GET("/read", s.requireScope(permission.ActionDevicesShellRead, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.Read)
		fsGroup.GET("/read-secret", s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.ReadSecret)
		fsGroup.PUT("/write", s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.Write)
		fsGroup.POST("/mkdir", s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.Mkdir)
		fsGroup.POST("/rename", s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.Rename)
		fsGroup.POST("/copy", s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.Copy)
		fsGroup.DELETE("", s.requireScope(permission.ActionDevicesShellDelete, permission.WildcardScope(permission.ScopeDevices)), s.fsHandler.Remove)
	}
	dashboard.GET("/devices/operator", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.ListByUser)
	if s.commandHistoryHandler != nil {
		s.commandHistoryHandler.RegisterRoutes(dashboard, s.dashboardRateLimiter, terminalSurface, s.requireScope(permission.ActionDevicesCommandsRead, permission.WildcardScope(permission.ScopeDevices)))
	}
	if s.deviceLogsHandler != nil {
		s.deviceLogsHandler.RegisterRoutes(dashboard, s.dashboardRateLimiter, appSurface)
	}
	dashboard.DELETE("/device/:imei/logs", s.requireScope(permission.ActionDevicesLogsDelete, permission.WildcardScope(permission.ScopeDevices)), appSurface, s.deviceLogsHandler.DeleteLogs)

	// Device events history endpoints.
	if s.deviceEventsHandler != nil {
		dashboard.GET("/device/:imei/events", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), appSurface, s.deviceEventsHandler.GetEvents)
		dashboard.GET("/events/recent", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceEventsHandler.GetRecentEvents)
		dashboard.GET("/events/types/:type", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceEventsHandler.GetEventsByType)
		dashboard.GET("/events/:id", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceEventsHandler.GetEventByID)
	}

	if s.deviceMetricsHandler != nil {
		dashboard.Use(s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)))
		s.deviceMetricsHandler.RegisterMetricsRoutes(dashboard, s.dashboardRateLimiter)
	}
	if s.deviceTelemetryHandler != nil {
		dashboard.Use(s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)))
		s.deviceTelemetryHandler.RegisterTelemetryRoutes(dashboard, s.dashboardRateLimiter)
	}
	if s.dashboardStatsHandler != nil {
		dashboard.Use(s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)))
		s.dashboardStatsHandler.RegisterRoutes(dashboard, s.memberHandler.MembershipChecker())
	}
}

func (s *Server) setupAdminRoutes(r *gin.RouterGroup) {
	// SuperAdmin-only client management routes (scoped under organization).
	adminClients := r.Group("/admin/clients")
	adminClients.Use(middleware.NewOrganizationContext(nil).Middleware())
	adminClients.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	adminClients.Use(middleware.RequireSuperAdmin())
	adminClients.GET("", s.adminClientsHandler.List)
	adminClients.GET("/:clientId", s.adminClientsHandler.Get)
	adminClients.PATCH("/:clientId", s.adminClientsHandler.Update)
	adminClients.DELETE("/:clientId", s.adminClientsHandler.Delete)
	adminClients.POST("/:clientId/rotate-key", s.adminClientsHandler.RotateKey)

	// Super admin API key management routes (scoped under organization).
	if s.superAdminAPIKeys != nil {
		adminAPIKeys := r.Group("/admin/api-keys")
		adminAPIKeys.Use(middleware.NewOrganizationContext(nil).Middleware())
		adminAPIKeys.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		adminAPIKeys.Use(middleware.RequireSuperAdmin())
		s.superAdminAPIKeys.RegisterRoutes(adminAPIKeys)
	}

	// Admin diagnostic + update routes (super_admin, no org scope needed).
	// Guarded individually: a deployment without a DB never builds these
	// handlers, and registering a nil handler panics on request.
	//
	// OrganizationContext is required even though these routes are not org-scoped:
	// RequireSuperAdmin reads the org from the context to decide whether the caller
	// is a super admin of it, so without this middleware the group always answered
	// 400 "Organization ID is required for admin access" and support-bundle /
	// updates-check / pprof were unreachable.
	adminDiag := r.Group("/admin")
	adminDiag.Use(s.cookieAuth.Middleware())
	adminDiag.Use(middleware.NewOrganizationContext(nil).Middleware())
	adminDiag.Use(middleware.RequireSuperAdmin())
	{
		if s.supportBundleHandler != nil {
			adminDiag.GET("/support-bundle", s.supportBundleHandler.GetBundle)
		}
		if s.updateCheckerHandler != nil {
			adminDiag.GET("/updates/check", s.updateCheckerHandler.Check)
		}
		s.registerPprofRoutes(adminDiag)
	}
}

// registerPprofRoutes exposes the net/http/pprof handlers for profiling a live
// instance (heap, goroutine, allocs, block, mutex, CPU, trace).
//
// Disabled unless ENABLE_PPROF=true. When enabled the routes sit behind the admin
// group's cookie auth + super-admin check and need the same X-Organization-ID
// context as the other /admin routes, so a profile is never reachable
// anonymously. Profiling is off by default deliberately: a heap or CPU profile is
// a read of process memory.
//
// Usage (with a super-admin session and the org header):
//
//	go tool pprof http://host/v1/admin/pprof/heap
//	go tool pprof http://host/v1/admin/pprof/profile?seconds=30
//	curl -H 'X-Organization-ID: <org>' .../v1/admin/pprof/goroutine?debug=1
func (s *Server) registerPprofRoutes(admin *gin.RouterGroup) {
	if !s.config.EnablePprof {
		return
	}

	pprofGroup := admin.Group("/pprof")
	pprofGroup.GET("/", gin.WrapF(pprof.Index))
	pprofGroup.GET("/cmdline", gin.WrapF(pprof.Cmdline))
	pprofGroup.GET("/profile", gin.WrapF(pprof.Profile))
	pprofGroup.GET("/symbol", gin.WrapF(pprof.Symbol))
	pprofGroup.POST("/symbol", gin.WrapF(pprof.Symbol))
	pprofGroup.GET("/trace", gin.WrapF(pprof.Trace))
	// Named profiles: allocs, block, goroutine, heap, mutex, threadcreate.
	pprofGroup.GET("/:profile", func(c *gin.Context) {
		pprof.Handler(c.Param("profile")).ServeHTTP(c.Writer, c.Request)
	})

	s.log.Warn("pprof profiling endpoints enabled", "path", "/v1/admin/pprof", "note", "super-admin only")
}

// setupDeviceSignedRoutes registers the routes a *device* calls, authenticated by
// its own keypair signature.
//
// These are separate from the user routes below because the two have different
// credentials, and chaining both authenticators on one group broke both: a device
// has no API-client id/secret, so RequestSigningMiddleware refused every device
// request before requireHMAC ever ran; and a user's session has no device
// private key, so requireHMAC would refuse every user request. One
// authenticator per transport, chosen by who is calling.
func (s *Server) setupDeviceSignedRoutes(r *gin.RouterGroup) {
	deviceSigned := r.Group("/device")
	deviceSigned.Use(s.requireHMAC())
	deviceSigned.Use(s.deviceIdempotencyMiddleware())

	if s.deviceAssets != nil && s.commandHandler != nil {
		s.commandHandler.WithDeviceAssets(s.deviceAssets)
	}
	// The device reports what it has verified and installed. It is a full snapshot,
	// stored as a replace, so a removed asset stops showing as installed.
	deviceSigned.POST("/:imei/assets", s.commandHandler.ReportDeviceAssets)

	// The device refreshes its own push token.
	deviceSigned.PATCH("/:imei/fcm-token",
		middleware.ValidationMiddleware(&middleware.FCMTokenUpdateSchema{}),
		s.deviceUpdaterHandler.UpdateFCMToken,
	)

	// The device fetches its own config by version. The push at claim time is the
	// primary path; this is what a device uses when it was offline then, or when the
	// version it holds differs from the server's.
	if s.enrollHandler != nil {
		deviceSigned.GET("/:imei/config", s.enrollHandler.GetConfig)
	}

	// HTTP fallback for a device that finished a command while its WebSocket was
	// down; the primary path is the command_result frame on /:imei/stream.
	deviceSigned.POST("/:imei/command/:dispatchId/result", s.commandHandler.ReportResult)

	// The device stream. The upgrade authenticates from query parameters in the
	// upgrader, so requireHMAC skips it (see isWebSocketUpgrade).
	deviceSigned.GET("/:imei/stream", s.streamHandler.Handle)

	// Local mode is the browser talking to the device's loopback port, so the
	// server is not in that data path. These two calls are how it stays the
	// authority: the device asks which leases it must drop, and reports what
	// happened while it had no network.
	if s.localDeviceHandler != nil {
		deviceSigned.GET("/:imei/terminal/local-revocations", s.localDeviceHandler.ListRevocations)
		deviceSigned.POST("/:imei/terminal/local-audit", s.localDeviceHandler.ReportLocalAudit)
	}

	// The device fetches a secret's ciphertext. It is on this group because it is
	// the device, not a user, that asks; requireHMAC has already bound the
	// request to :imei, and the handler gates the key against the current config.
	if s.deployHandler != nil {
		deviceSigned.GET("/:imei/secrets/:app/:key", s.deployHandler.FetchSecret)
	}
}

// setupAssetsRoutes registers the release console's read endpoints.
//
// They are session/API-key authenticated with the assets:read scope. The release
// data is public, but the console is the only intended client and the scope keeps
// an API key from reading more than it was granted.
func (s *Server) setupAssetsRoutes(r *gin.RouterGroup) {
	if s.assetsHandler == nil {
		return
	}

	assetsGroup := r.Group("/assets")
	assetsGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	assetsGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	assetsGroup.Use(s.requireScope(permission.ActionAssetsRead, permission.WildcardScope(permission.ScopeAssets)))
	assetsGroup.GET("", s.assetsHandler.List)
	if s.commandHandler != nil {
		assetsGroup.GET("/adoption", s.commandHandler.ListAssetAdoption)
	}
	assetsGroup.GET("/:tag", s.assetsHandler.Get)
}

// setupDeviceManagementRoutes registers the routes an *user* calls, under the
// tenant group so they get session or API-key auth plus organization context.
func (s *Server) setupDeviceManagementRoutes(r *gin.RouterGroup) {
	deviceMgmt := r.Group("/device")
	// The asset-install endpoint resolves a release asset, so the command handler
	// needs the catalog. Wiring it here keeps the ordering obvious: the catalog is
	// built during init, and this runs before any request.
	if s.assetsService != nil && s.commandHandler != nil {
		s.commandHandler.WithAssets(s.assetsService)
	}
	if s.deviceAssets != nil && s.commandHandler != nil {
		s.commandHandler.WithDeviceAssets(s.deviceAssets)
	}
	// Organization context, so every handler can scope by org. Without it the
	// handlers' GetOrganizationID returned empty and the routes 400'd.
	deviceMgmt.Use(middleware.NewOrganizationContext(nil).Middleware())
	deviceMgmt.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	if s.deviceListHandler != nil {
		deviceMgmt.Use(s.deviceListHandler.PrivacyGuard())
	}
	// Apply idempotency middleware to all device routes.
	deviceMgmt.Use(s.deviceIdempotencyMiddleware())
	// Member-controlled surfaces, independent of the personal-device flag.
	terminalSurface, appSurface := s.deviceSurfaceGuards()
	//
	// These are user routes on the tenant group, which already authenticates with
	// a session or an API key and applies the session signature middleware. They must
	// NOT also carry the API-client request-signing middleware (X-Signature /
	// X-Client-ID): nothing in the console sends that signature, so requiring it made
	// every one of these routes unreachable from the dashboard. The device-signed
	// routes have their own group (setupDeviceSignedRoutes) and their own scheme.

	deviceMgmt.GET("/count", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.Count)
	deviceMgmt.GET("/:imei", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.GetDevice)
	deviceMgmt.POST("/:imei/command",
		s.requireScope(permission.ActionDevicesCommandsWrite, permission.WildcardScope(permission.ScopeDevices)),
		s.requireStrictHMAC(),
		middleware.ValidationMiddleware(&middleware.CommandExecuteSchema{}),
		s.commandHandler.Handle,
	)
	deviceMgmt.GET("/:imei/commands/pending", s.requireScope(permission.ActionDevicesCommandsRead, permission.WildcardScope(permission.ScopeDevices)), terminalSurface, s.commandHandler.GetPending)
	// On-demand container/logcat fetch for the Logs tab. Read-only and org-scoped.
	deviceMgmt.GET("/:imei/logs/fetch", s.requireScope(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices)), appSurface, s.commandHandler.FetchLogs)
	// Hosted apps: per-device only. Reads and the timeline are hosted_apps.read;
	// start/stop/restart/expose/unexpose are hosted_apps.write; env and env settings
	// are devices.write because they change what the app runs with. The whole
	// subtree is on the app privacy surface: the owner may hide their app
	// inventory, logs and activity from other members.
	appsGroup := deviceMgmt.Group("/:imei/apps")
	appsGroup.Use(appSurface)
	appsGroup.GET("", s.requireScope(permission.ActionHostedAppsRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.ListApps)
	appsGroup.POST("/refresh", s.requireScope(permission.ActionHostedAppsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.RefreshApps)
	appsGroup.GET("/:name", s.requireScope(permission.ActionHostedAppsRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.GetApp)
	appsGroup.GET("/:name/logs", s.requireScope(permission.ActionHostedAppsRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.FetchAppLogs)
	appsGroup.GET("/:name/events", s.requireScope(permission.ActionHostedAppsRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.ListAppEvents)
	appsGroup.GET("/:name/env", s.requireScope(permission.ActionHostedAppsRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.GetAppEnv)
	appsGroup.GET("/:name/settings", s.requireScope(permission.ActionHostedAppsRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.GetAppSettings)
	appsGroup.POST("/:name/start", s.requireScope(permission.ActionHostedAppsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.AppStart)
	appsGroup.POST("/:name/stop", s.requireScope(permission.ActionHostedAppsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.AppStop)
	appsGroup.POST("/:name/restart", s.requireScope(permission.ActionHostedAppsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.AppRestart)
	appsGroup.POST("/:name/expose", s.requireScope(permission.ActionHostedAppsWrite, permission.WildcardScope(permission.ScopeDevices)), middleware.NewStepUpGuard(s.getAuthService()).Require("app-expose"), s.commandHandler.AppExpose)
	appsGroup.POST("/:name/unexpose", s.requireScope(permission.ActionHostedAppsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.AppUnexpose)
	appsGroup.PUT("/:name/env", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.PutAppEnv)
	appsGroup.DELETE("/:name/env/:key", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.DeleteAppEnv)
	appsGroup.PATCH("/:name/settings", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.PatchAppSettings)
	// The assets page's push button: resolve (tag, asset) and dispatch ASSET_INSTALL.
	// Same scope and signing as any other command; the device verifies the digest.
	deviceMgmt.POST("/:imei/assets/install",
		s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)),
		s.requireStrictHMAC(),
		s.commandHandler.HandleAssetInstall,
	)
	// The read side: what this device reports as installed, for the assets page.
	deviceMgmt.GET("/:imei/assets",
		s.requireScope(permission.ActionAssetsRead, permission.WildcardScope(permission.ScopeAssets)),
		appSurface,
		s.commandHandler.ListDeviceAssets,
	)
	// Preset commands are push-only: status / wake / wake-updater are how an
	// operator reaches a device that is asleep or off-network, so they never take
	// the WebSocket shortcut. The frame is signed the same way as a socket command.
	deviceMgmt.POST("/:imei/preset",
		s.requireScope(permission.ActionDevicesCommandsWrite, permission.WildcardScope(permission.ScopeDevices)),
		s.requireStrictHMAC(),
		s.commandHandler.HandlePreset,
	)
	// Docker is a toggle, not a generic command: the device provisions the
	// on-demand assets and the read half reports the state until it is ready.
	deviceMgmt.PUT("/:imei/docker",
		s.requireScope(permission.ActionDevicesCommandsWrite, permission.WildcardScope(permission.ScopeDevices)),
		s.requireStrictHMAC(),
		s.commandHandler.HandleDocker,
	)
	deviceMgmt.GET("/:imei/docker", s.requireScope(permission.ActionDevicesCommandsRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.GetDocker)
	// The wireless-debugging shell tier: one code at first setup, then a toggle.
	deviceMgmt.PUT("/:imei/shell",
		s.requireScope(permission.ActionDevicesShellWrite, permission.WildcardScope(permission.ScopeDevices)),
		s.requireStrictHMAC(),
		s.commandHandler.HandleShell,
	)
	deviceMgmt.GET("/:imei/shell", s.requireScope(permission.ActionDevicesShellRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.GetShell)
	deviceMgmt.DELETE("/:imei", s.requireScope(permission.ActionDevicesDelete, permission.WildcardScope(permission.ScopeDevices)), s.deviceUpdaterHandler.Delete)
	deviceMgmt.GET("/:imei/connection-status", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.connectionStatusHandler.GetStatus)
	deviceMgmt.POST("/:imei/disconnect", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.connectionStatusHandler.DisconnectDevice)
}

func (s *Server) setupDeviceInboxRoutes(r *gin.RouterGroup) {
	// Claiming a device is an authenticated user action, so it is registered
	// independently of the inbox handler: it needs org context and the device-write
	// scope, not the inbox scopes. phase B.
	if s.enrollHandler != nil {
		claimGroup := r.Group("/device")
		claimGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
		claimGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		claimGroup.Use(s.cookieAuth.Middleware())

		claimGroup.POST(
			"/claim",
			s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)),
			s.enrollHandler.Claim,
		)
	}

	if s.inboxHandler != nil && s.deviceRegRateLimiter != nil {
		deviceInbox := r.Group("/device")

		// Authenticated inbox routes - require org context for multi-tenant isolation.
		authenticatedInbox := deviceInbox.Group("")
		authenticatedInbox.Use(middleware.NewOrganizationContext(nil).Middleware())
		authenticatedInbox.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		authenticatedInbox.Use(s.cookieAuth.Middleware())
		authenticatedInbox.Use(s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeInbox)))
		authenticatedInbox.GET("/inbox", s.deviceRegRateLimiter.InboxListLimit(), s.inboxHandler.GetInbox)
		authenticatedInbox.GET("/inbox/:imei", s.deviceRegRateLimiter.InboxGetLimit(), s.inboxHandler.GetInboxEntry)
		authenticatedInbox.PATCH("/inbox/:imei", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeInbox)), s.deviceRegRateLimiter.InboxGetLimit(), s.inboxHandler.UpdateInboxEntry)
		authenticatedInbox.POST("/inbox/:imei/ack", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeInbox)), s.deviceRegRateLimiter.InboxAckLimit(), s.inboxHandler.AckInbox)
		authenticatedInbox.POST("/inbox/:imei/resend", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeInbox)), s.deviceRegRateLimiter.InboxAckLimit(), s.inboxHandler.ResendApproval)

		// Note: POST /v1/device/inbox is already registered as public in setupDevicePublicRoutes.
		// No need to call RegisterPublicRoutes here as it would cause duplicate registration.
	}
}

func (s *Server) setupDevicesRoutes(r *gin.RouterGroup) {
	if s.devicesHandler != nil && s.deviceRegRateLimiter != nil {
		devices := r.Group("/devices")
		// All device routes require organization context for multi-tenant isolation.
		devices.Use(middleware.NewOrganizationContext(nil).Middleware())
		devices.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		if s.deviceListHandler != nil {
			devices.Use(s.deviceListHandler.PrivacyGuard())
		}
		// Apply rate limiting per spec.
		devices.GET("", s.deviceRegRateLimiter.DevicesListLimit(), s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.devicesHandler.GetDevices)
		if s.deviceOverviewHandler != nil {
			devices.GET("/:imei/overview", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceOverviewHandler.GetOverview)
		}
		if s.commandHandler != nil {
			devices.POST("/commands", s.deviceRegRateLimiter.DevicesListLimit(), s.requireScope(permission.ActionDevicesCommandsWrite, permission.WildcardScope(permission.ScopeDevices)), s.requireStrictHMAC(), s.commandHandler.BulkHandle)
		}
		devices.GET("/:imei", s.deviceRegRateLimiter.DevicesGetLimit(), s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.devicesHandler.GetDeviceDetail)
		devices.DELETE("/:imei", s.deviceRegRateLimiter.DevicesDeleteLimit(), s.requireScope(permission.ActionDevicesDelete, permission.WildcardScope(permission.ScopeDevices)), s.devicesHandler.DeregisterDevice)

		// Device settings routes.
		if s.deviceSettingsHandler != nil {
			devices.GET("/:imei/settings", s.requireScope(permission.ActionDevicesSettingsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceSettingsHandler.GetSettings)
			devices.PATCH("/:imei/settings", s.requireScope(permission.ActionDevicesSettingsWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceSettingsHandler.UpdateSettings)
			devices.GET("/:imei/settings/thresholds", s.requireScope(permission.ActionDevicesSettingsRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceSettingsHandler.GetThresholds)
			devices.PATCH("/:imei/settings/thresholds", s.requireScope(permission.ActionDevicesSettingsWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceSettingsHandler.UpdateThresholds)
		}

		// Device tag routes.
		{
			devices.GET("/:imei/tags", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.GetTags)
			devices.PUT("/:imei/tags", s.requireScope(permission.ActionDevicesSettingsWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.SetTags)
			devices.POST("/:imei/tags/:tag", s.requireScope(permission.ActionDevicesSettingsWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.AddTag)
			devices.DELETE("/:imei/tags/:tag", s.requireScope(permission.ActionDevicesSettingsWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.RemoveTag)
		}

		// Per-device sharing. The owner (or an admin) decides who else may see a
		// personal device; the group privacy guard already restricts the route.
		devices.GET("/:imei/acl", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.ListACL)
		devices.POST("/:imei/acl", s.requireScope(permission.ActionDevicesSettingsWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.GrantACL)
		devices.DELETE("/:imei/acl/:userId", s.requireScope(permission.ActionDevicesSettingsWrite, permission.WildcardScope(permission.ScopeDevices)), s.deviceListHandler.RevokeACL)
	}

	// Confirmation endpoint: a user requests a single-use token to.
	// authorize a risky command before issuing it. Registered independently of.
	// the device-listing rate limiter (which may be unset on the wire path) so it.
	// is available on both server construction paths. Org-scoped + member-checked.
	// like the other tenant routes.
	// Deregistered devices live under a separate prefix so the static path does
	// not collide with the /devices/:imei wildcard.
	if s.devicesHandler != nil {
		deregistered := r.Group("/deregistered-devices")
		deregistered.Use(middleware.NewOrganizationContext(nil).Middleware())
		deregistered.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		deregistered.GET("", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.devicesHandler.ListDeregistered)
		deregistered.POST("/:imei/restore", s.requireScope(permission.ActionDevicesWrite, permission.WildcardScope(permission.ScopeDevices)), s.devicesHandler.RestoreDevice)
	}

	if s.confirmationHandler != nil {
		confirm := r.Group("/devices")
		confirm.Use(middleware.NewOrganizationContext(nil).Middleware())
		confirm.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		confirm.POST("/:imei/command/confirm", s.confirmationHandler.RequestConfirmation)
	}
}

func (s *Server) setupCommandManagementRoutes(r *gin.RouterGroup) {
	commandMgmt := r.Group("/command")
	// All command routes require organization context for multi-tenant isolation.
	commandMgmt.Use(middleware.NewOrganizationContext(nil).Middleware())
	commandMgmt.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	commandMgmt.Use(middleware.RequestSigningMiddleware(s.signatureVerifier))
	commandMgmt.Use(middleware.MandatoryEncryptionMiddleware(s.encryptKeyFn))
	commandMgmt.GET("/:dispatchId/status", s.requireScope(permission.ActionDevicesCommandsRead, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.GetStatus)
	// Note: Idempotency is handled globally by tenantGroup middleware.
	commandMgmt.POST("/:dispatchId/retry", s.requireScope(permission.ActionDevicesCommandsWrite, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.Retry)
	commandMgmt.DELETE("/:dispatchId", s.requireScope(permission.ActionDevicesCommandsDelete, permission.WildcardScope(permission.ScopeDevices)), s.commandHandler.Cancel)
}

func (s *Server) setupTelemetryRoutes(r *gin.RouterGroup) {
	telemetry := r.Group("/telemetry")
	telemetry.Use(middleware.NewOrganizationContext(nil).Middleware())
	telemetry.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	if s.deviceListHandler != nil {
		telemetry.Use(s.deviceListHandler.PrivacyGuard())
	}
	telemetry.GET("/history", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.Query)
	telemetry.GET("/history/export", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.ExportJSON)
	telemetry.GET("/latest/:deviceId", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.GetLatest)
	telemetry.GET("/stats/:deviceId", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.GetStats)
	telemetry.GET("/estate", s.requireScope(permission.ActionDevicesTelemetryRead, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.GetEstate)
	telemetry.DELETE("/device/:deviceId", s.requireScope(permission.ActionDevicesTelemetryDelete, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.DeleteDevice)
	telemetry.DELETE("/cleanup", s.requireScope(permission.ActionDevicesTelemetryDelete, permission.WildcardScope(permission.ScopeTelemetry)), s.telemetryHistoryHandler.CleanupOld)
}

func (s *Server) setupConnectionsRoutes(r *gin.RouterGroup) {
	connections := r.Group("/connections")
	connections.Use(middleware.NewOrganizationContext(nil).Middleware())
	connections.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	connections.GET("", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.connectionStatusHandler.GetAllStatus)
	connections.GET("/metrics", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.connectionStatusHandler.GetMetrics)
}

func (s *Server) setupUpdatesRoutes(r *gin.RouterGroup) {
	if s.updatesHandler != nil {
		updatesGroup := r.Group("/updates")
		// All updates routes require organization context for multi-tenant isolation.
		updatesGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
		updatesGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		s.updatesHandler.RegisterRoutes(updatesGroup, s.cookieAuth)
	}
}

func (s *Server) setupDiagnosticsRoutes(r *gin.RouterGroup) {
	if s.diagnosticsInspectHandler != nil || s.diagnosticsTimelineHandler != nil {
		diagnosticsGroup := r.Group("/device")
		diagnosticsGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
		diagnosticsGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		diagnosticsGroup.Use(s.requireScope(permission.ActionDevicesDiagnosticsRead, permission.WildcardScope(permission.ScopeDiagnostics)))
		diagnostics.RegisterRoutes(diagnosticsGroup, s.diagnosticsInspectHandler, s.diagnosticsTimelineHandler)
	}
}

func (s *Server) setupSearchRoutes(r *gin.RouterGroup) {
	searchGroup := r.Group("/search")
	searchGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	searchGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		searchGroup.GET("", func(c *gin.Context) {
			orgID := middleware.GetOrganizationID(c)
			q := c.Query("q")
			resultType := c.Query("type")
			limit := 20
			if raw := c.Query("limit"); raw != "" {
				if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 100 {
					limit = parsed
				}
			}
			if s.searchService != nil {
				results, err := s.searchService.Search(c.Request.Context(), q, orgID, resultType, limit, c.Query("tag"), c.Query("sort"), s.searchableTypes(c, orgID))
				if err != nil {
					c.JSON(500, gin.H{"error": "search failed"})
					return
				}
				c.JSON(200, gin.H{"results": results, "query": q})
			} else {
				c.JSON(200, gin.H{"results": []any{}, "query": q})
			}
		})
	}
}

// searchableTypes returns the result types the caller may see. Search itself is
// available to every active member; each resource is included only when the
// caller holds its read action at the resource's own scope.
func (s *Server) searchableTypes(c *gin.Context, orgID string) map[string]bool {
	allowed := map[string]bool{}
	m := middleware.GetMembership(c)
	if m == nil {
		return allowed
	}

	var grants []*permission.ResourcePermission
	if s.grantRepo != nil {
		if user := middleware.GetUserFromContext(c); user != nil {
			grants, _ = s.grantRepo.ListEffective(c.Request.Context(), user.ID, orgID)
		}
	}
	eval := permission.NewEvaluator(string(m.Role), grants)

	allowed["device"] = eval.Grants(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices))
	allowed["member"] = eval.Grants(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg))
	allowed["command"] = eval.Grants(permission.ActionDevicesCommandsRead, permission.WildcardScope(permission.ScopeDevices))
	allowed["event"] = eval.Grants(permission.ActionDevicesLogsRead, permission.WildcardScope(permission.ScopeDevices))
	allowed["update"] = eval.Grants(permission.ActionUpdatesRead, permission.WildcardScope(permission.ScopeUpdates))

	return allowed
}

// setupConfigVersionRoutes registers config version history and restore routes.
func (s *Server) setupConfigVersionRoutes(r *gin.RouterGroup) {
	if s.configVersionHandler == nil {
		return
	}
	versionGroup := r.Group("/config-versions")
	versionGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	versionGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		versionGroup.GET("/:resource",
			s.requireScope(permission.ActionProvisioningRead, permission.WildcardScope(permission.ScopeOrg)),
			s.configVersionHandler.List)
		versionGroup.GET("/:resource/:version",
			s.requireScope(permission.ActionProvisioningRead, permission.WildcardScope(permission.ScopeOrg)),
			s.configVersionHandler.Get)
		versionGroup.POST("/:resource/:version/restore",
			s.requireScope(permission.ActionProvisioningWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.configVersionHandler.Restore)
	}
}

// setupAnnotationRoutes registers annotation management routes.
func (s *Server) setupAnnotationRoutes(r *gin.RouterGroup) {
	if s.AnnotationHandler == nil {
		return
	}
	annotationGroup := r.Group("/annotations")
	annotationGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	annotationGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		annotationGroup.GET("",
			s.requireScope(permission.ActionAnnotationsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.List)
		annotationGroup.POST("",
			s.requireScope(permission.ActionAnnotationsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.Create)
		annotationGroup.GET("/:id",
			s.requireScope(permission.ActionAnnotationsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.Get)
		annotationGroup.PATCH("/:id",
			s.requireScope(permission.ActionAnnotationsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.Update)
		annotationGroup.DELETE("/:id",
			s.requireScope(permission.ActionAnnotationsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.AnnotationHandler.Delete)
	}
}

// setupServiceAccountRoutes registers service account management routes.
func (s *Server) setupServiceAccountRoutes(r *gin.RouterGroup) {
	if s.ServiceAccountHandler == nil {
		return
	}
	saGroup := r.Group("/service-accounts")
	saGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	saGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		// Registered before "/:id" so "roles" is not captured as an account id.
		// The scope guard is required here too: it is what stashes the caller's
		// evaluator, and the catalog is filtered to what that caller may grant.
		saGroup.GET("/roles",
			s.requireScope(permission.ActionServiceAccountsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.ListFixedRoles)
		saGroup.GET("",
			s.requireScope(permission.ActionServiceAccountsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.List)
		saGroup.POST("",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.Create)
		saGroup.PATCH("/:id",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.Update)
		saGroup.DELETE("/:id",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.Delete)
		// Token metadata (key prefix, expiry, last use) is management data, not
		// account data: reading the account must not expose the fingerprints of
		// its credentials, so listing tokens needs the write grant.
		saGroup.GET("/:id/tokens",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.ListTokens)
		saGroup.POST("/:id/tokens",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.CreateToken)
		saGroup.DELETE("/:id/tokens/:token_id",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.RevokeToken)
		saGroup.PATCH("/:id/tokens/:token_id",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.UpdateTokenRoles)
		saGroup.POST("/:id/tokens/:token_id/rotate",
			s.requireScope(permission.ActionServiceAccountsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.ServiceAccountHandler.RotateToken)
	}
}

// setupMarketingRoutes registers the org-scoped Facebook Page connection and
// post queue. Reading needs settings.read and changing needs settings.write:
// a Page connection is an organisation integration, like a contact point.
func (s *Server) setupMarketingRoutes(r *gin.RouterGroup) {
	if s.SocialHandler == nil {
		return
	}
	marketing := r.Group("/marketing")
	marketing.Use(middleware.NewOrganizationContext(nil).Middleware())
	marketing.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		facebook := marketing.Group("/facebook")
		facebook.GET("",
			s.requireScope(permission.ActionMarketingRead, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.GetConnection)
		facebook.PUT("",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.SaveConnection)
		facebook.DELETE("",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.Disconnect)
		facebook.POST("/test",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.TestConnection)
		facebook.POST("/media",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.UploadMedia)
		facebook.GET("/overview",
			s.requireScope(permission.ActionMarketingRead, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.GetOverview)
		facebook.GET("/feed",
			s.requireScope(permission.ActionMarketingRead, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.GetFeed)
		facebook.GET("/stories",
			s.requireScope(permission.ActionMarketingRead, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.GetStories)
		facebook.POST("/stories",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.CreateStory)
		facebook.PATCH("/feed/:postId",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.UpdateExternalPost)
		facebook.DELETE("/feed/:postId",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.DeleteExternalPost)
		facebook.GET("/feed/:postId/comments",
			s.requireScope(permission.ActionMarketingRead, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.GetComments)
		facebook.POST("/feed/:postId/comments",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.CreateComment)
		facebook.POST("/feed/:postId/reactions",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.React)
		facebook.DELETE("/feed/:postId/reactions",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.Unreact)
		facebook.POST("/feed/:postId/share",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.Share)
		facebook.DELETE("/comments/:commentId",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.DeleteComment)
		facebook.POST("/comments/:commentId/like",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.LikeComment)
		facebook.GET("/posts",
			s.requireScope(permission.ActionMarketingRead, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.ListPosts)
		facebook.POST("/posts",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.CreatePost)
		facebook.PATCH("/posts/:id",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.UpdatePost)
		facebook.DELETE("/posts/:id",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.DeletePost)
		facebook.POST("/posts/:id/post-now",
			s.requireScope(permission.ActionMarketingWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.SocialHandler.PostNow)
	}
}

// setupNotificationRoutes registers contact point and routing policy routes.
func (s *Server) setupNotificationRoutes(r *gin.RouterGroup) {
	if s.ContactPointHandler == nil && s.PolicyHandler == nil && s.OnCallHandler == nil && s.ProviderHandler == nil {
		return
	}
	notificationGroup := r.Group("/notifications")
	notificationGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	notificationGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		if s.ContactPointHandler != nil {
			notificationGroup.GET("/contact-points",
				s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.ContactPointHandler.List)
			notificationGroup.POST("/contact-points",
				s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.ContactPointHandler.Create)
			notificationGroup.GET("/contact-points/:id",
				s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.ContactPointHandler.Get)
			notificationGroup.PATCH("/contact-points/:id",
				s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.ContactPointHandler.Update)
			notificationGroup.DELETE("/contact-points/:id",
				s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.ContactPointHandler.Delete)
			notificationGroup.POST("/contact-points/:id/test",
				s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.ContactPointHandler.Test)
			notificationGroup.GET("/contact-points/:id/deliveries",
				s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.ContactPointHandler.Deliveries)
		}

		// Routing policies are organisation settings, like contact points: they
		// decide who gets paged, so reading them needs settings.read and changing
		// them needs settings.write.
		if s.ProviderHandler != nil {
			notificationGroup.GET("/providers", s.ProviderHandler.ListMine)
			notificationGroup.POST("/providers/:provider", s.ProviderHandler.Connect)
			notificationGroup.DELETE("/providers/:provider", s.ProviderHandler.Disconnect)
			notificationGroup.GET("/providers/:provider/members",
				s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.ProviderHandler.Members)

			// PagerDuty account linking. The callback is public (registered in
			// setupPublicRoutes); these three run in the member's session.
			notificationGroup.GET("/providers/:provider/oauth/authorize", s.ProviderHandler.PagerDutyAuthorize)
			notificationGroup.GET("/providers/:provider/services", s.ProviderHandler.PagerDutyServices)
			notificationGroup.POST("/providers/:provider/service", s.ProviderHandler.SelectPagerDutyService)
		}

		if s.PolicyHandler != nil {
			notificationGroup.GET("/policies",
				s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.PolicyHandler.List)
			notificationGroup.POST("/policies",
				s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.PolicyHandler.Create)
			notificationGroup.GET("/policies/:id",
				s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.PolicyHandler.Get)
			notificationGroup.PATCH("/policies/:id",
				s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.PolicyHandler.Update)
			notificationGroup.DELETE("/policies/:id",
				s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.PolicyHandler.Delete)
		}
	}

	if s.OnCallHandler != nil {
		oncall := r.Group("/oncall")
		oncall.Use(middleware.NewOrganizationContext(nil).Middleware())
		oncall.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
		{
			oncall.GET("/schedules",
				s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.ListSchedules)
			oncall.POST("/schedules",
				s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.CreateSchedule)
			oncall.GET("/schedules/:id",
				s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.GetSchedule)
			oncall.PATCH("/schedules/:id",
				s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.UpdateSchedule)
			oncall.DELETE("/schedules/:id",
				s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.DeleteSchedule)
			oncall.GET("/escalation-policies",
				s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.ListEscalationPolicies)
			oncall.POST("/escalation-policies",
				s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.CreateEscalationPolicy)
			oncall.GET("/escalation-policies/:id",
				s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.GetEscalationPolicy)
			oncall.PATCH("/escalation-policies/:id",
				s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.UpdateEscalationPolicy)
			oncall.DELETE("/escalation-policies/:id",
				s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
				s.OnCallHandler.DeleteEscalationPolicy)
		}
	}
}

// setupAlertRoutes registers org-scoped alert rule management routes.
func (s *Server) setupAlertRoutes(r *gin.RouterGroup) {
	if s.alertHandler == nil {
		return
	}
	alertsGroup := r.Group("/alerts")
	alertsGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	alertsGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		alertsGroup.GET("/rules",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.List)
		alertsGroup.POST("/rules",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Create)
		alertsGroup.GET("/rules/:id",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Get)
		alertsGroup.PATCH("/rules/:id",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Update)
		alertsGroup.DELETE("/rules/:id",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Delete)
		alertsGroup.POST("/rules/:id/evaluate",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Evaluate)
		alertsGroup.GET("/history",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.History)
		alertsGroup.GET("/history/export",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.HistoryExport)
		alertsGroup.GET("/rules/:id/history",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.History)
		alertsGroup.GET("/instances",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Instances)
		alertsGroup.POST("/preview",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Preview)
		alertsGroup.GET("/summary",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Summary)
		alertsGroup.POST("/instances/:id/silence",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.SilenceInstance)
		alertsGroup.POST("/instances/:id/acknowledge",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Acknowledge)
		alertsGroup.POST("/instances/:id/assign",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Assign)
		alertsGroup.DELETE("/instances/:id/assign",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.Unassign)
		alertsGroup.POST("/rules/:id/silence",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.SilenceRule)
		alertsGroup.GET("/silences",
			s.requireScope(permission.ActionAlertsRead, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.ListSilences)
		alertsGroup.DELETE("/silences/:id",
			s.requireScope(permission.ActionAlertsWrite, permission.WildcardScope(permission.ScopeOrg)),
			s.alertHandler.DeleteSilence)
	}
}

func (s *Server) setupAccountRoutes(r *gin.RouterGroup) {
	if s.authHandlers == nil || s.authHandlers.Me == nil {
		return
	}

	account := r.Group("/auth")
	account.Use(middleware.NoCache())
	account.Use(s.mwFactory.CSRF())
	{
		account.GET("/me", s.authHandlers.Me.Handle)
		if s.legalHandler != nil {
			// Reading and accepting the current documents must work before the
			// consent gate lets anything else through.
			account.GET("/me/consents", s.legalHandler.MyPending)
			account.POST("/me/consents", s.legalHandler.Accept)
		}
		if s.authHandlers.MeAuthentication != nil {
			// The account's own sign-in methods. Unlinking and password changes are
			// guarded by step-up, the same proof a session revocation asks for.
			account.GET("/me/authentication", s.authHandlers.MeAuthentication.Get)
			account.DELETE("/me/authentication/:provider",
				middleware.NewStepUpGuard(s.getAuthService()).Require("sessions"),
				s.authHandlers.MeAuthentication.Unlink)
			account.POST("/me/password",
				middleware.NewStepUpGuard(s.getAuthService()).Require("password-change"),
				s.authHandlers.MeAuthentication.SetPassword)
		}
		account.PATCH("/me", s.authHandlers.Settings.UpdateName)
		account.GET("/me/profile-summary", s.authHandlers.Profile.Summary)
		account.POST("/me/avatar", s.authHandlers.Profile.UploadAvatar)
		account.GET("/me/settings", s.authHandlers.Settings.GetSettings)
		account.PATCH("/me/settings", s.authHandlers.Settings.UpdateSettings)
		account.GET("/me/thresholds", s.authHandlers.Settings.GetThresholds)
		account.PATCH("/me/thresholds", s.authHandlers.Settings.UpdateThresholds)
		account.GET("/me/notifications", s.authHandlers.Settings.GetNotifications)
		account.PATCH("/me/notifications", s.authHandlers.Settings.UpdateNotifications)
		account.POST("/me/notifications/webhook/test", s.authHandlers.Settings.TestWebhook)
		account.POST("/me/notifications/webhook/rotate",
			middleware.NewStepUpGuard(s.getAuthService()).Require("secret-rotate"),
			s.authHandlers.Settings.RotateWebhookSecret)
		account.GET("/me/notifications/history", s.authHandlers.NotificationHistory.List)
		account.GET("/me/notifications/devices", s.authHandlers.NotificationHistory.ListDeviceEvents)
		account.POST("/me/notifications/history/read", s.authHandlers.NotificationHistory.MarkRead)
		account.GET("/me/notifications/push/public-key", s.authHandlers.Push.PublicKey)
		account.POST("/me/notifications/push/subscribe", s.authHandlers.Push.Subscribe)
		account.POST("/me/notifications/push/test", s.authHandlers.Push.Test)
		account.POST("/me/notifications/push/unsubscribe", s.authHandlers.Push.Unsubscribe)
		if s.ContactPointHandler != nil {
			// Availability is instance-wide, so it is served from the account
			// surface: profile pages and the org alert console share one answer.
			account.GET("/me/notifications/channels", s.ContactPointHandler.Channels)
		}
	}
}

func (s *Server) setupAPIKeysRoutes(r *gin.RouterGroup) {
	if s.apiKeysHandler != nil {
		authGroup := r.Group("/auth")
		authGroup.Use(middleware.NoCache())
		authGroup.Use(s.mwFactory.CSRF())
		guard := middleware.NewStepUpGuard(s.getAuthService())
		keys := authGroup.Group("/api-keys")
		{
			keys.POST("", guard.Require("api-keys"), s.apiKeysHandler.CreateKey)
			keys.GET("", s.apiKeysHandler.ListKeys)
			keys.GET("/:keyId", s.apiKeysHandler.GetKey)
			keys.PATCH("/:keyId", guard.Require("api-keys"), s.apiKeysHandler.UpdateKey)
			keys.DELETE("/:keyId", guard.RequireAny("api-keys", "destructive"), s.apiKeysHandler.RevokeKey)
			keys.DELETE("/:keyId/permanent", guard.RequireAny("api-keys", "destructive"), s.apiKeysHandler.DeleteKey)
			keys.POST("/:keyId/rotate", guard.Require("api-keys"), s.apiKeysHandler.RotateKey)
		}
	}
}

// setupSessionsRoutes configures session management routes under /v1/auth/sessions.
// These routes require authentication (session cookie) but NOT organization context.
func (s *Server) setupSessionsRoutes(r *gin.RouterGroup) {
	// The current session is singular: it is the policy state the client needs
	// before it can warn about idle expiry.
	r.GET("/auth/session", s.authHandlers.Sessions.GetCurrentSession)

	sessionsGroup := r.Group("/auth/sessions")
	// Note: Auth middleware is applied at the tenantGroup level, not here.
	// Sessions are per-user, not per-organization.
	sessionsGroup.Use(middleware.NoCache())
	guard := middleware.NewStepUpGuard(s.getAuthService())
	{
		sessionsGroup.GET("", s.authHandlers.Sessions.ListSessions)
		sessionsGroup.GET("/concurrent", s.authHandlers.Sessions.CheckConcurrent)
		sessionsGroup.DELETE("/:id", guard.Require("sessions"), s.authHandlers.Sessions.RevokeSession)
		sessionsGroup.DELETE("", guard.Require("sessions"), s.authHandlers.Sessions.RevokeAllExceptCurrent)
		sessionsGroup.POST("/revoke-all", guard.Require("sessions"), s.authHandlers.Sessions.RevokeAllDevices)
		sessionsGroup.GET("/:id", s.authHandlers.Sessions.GetSession)
	}
}

// setupClientCredentialsRoutes configures client credentials (API key) routes under /v1/auth/client-credentials.
// These routes require both authentication AND organization context for org-scoped API key management.
func (s *Server) setupClientCredentialsRoutes(r *gin.RouterGroup) {
	clientCredsGroup := r.Group("/auth/client-credentials")
	clientCredsGroup.Use(middleware.NewOrganizationContext(nil).Middleware())
	clientCredsGroup.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	clientCredsGroup.Use(s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)))
	clientCredsGroup.Use(middleware.NoCache())
	{
		clientCredsGroup.POST("", s.authHandlers.ClientCreds.Create)
		clientCredsGroup.GET("", s.authHandlers.ClientCreds.List)
		clientCredsGroup.GET("/:clientId", s.authHandlers.ClientCreds.Get)
		clientCredsGroup.DELETE("/:clientId", s.authHandlers.ClientCreds.Delete)
		clientCredsGroup.PATCH("/:clientId", s.authHandlers.ClientCreds.Update)
		clientCredsGroup.POST("/:clientId/rotate-secret", s.authHandlers.ClientCreds.RotateSecret)
	}
}

func (s *Server) setupOrganizationRoutes(r *gin.RouterGroup) {
	if s.organizationHandler == nil {
		return
	}

	// Organization routes.
	//
	// POST "" and GET "" are instance-scoped: a caller with no membership must
	// still be able to create their first organisation and list what they belong
	// to. Gating them on an org role was the bootstrap hole — creating the first
	// org required settings.write on org:*, which is impossible before a
	// membership exists. The remaining routes are org-scoped.
	orgs := r.Group("/organizations")
	orgs.Use(s.cookieAuth.Middleware())
	{
		orgs.POST("", s.requireInstanceScope(permission.ActionOrgCreate), s.organizationHandler.Create)
		orgs.GET("", s.requireInstanceScope(permission.ActionOrgList), s.organizationHandler.List)
	}

	orgScoped := orgs.Group("")
	orgScoped.Use(middleware.NewOrganizationContext(nil).Middleware())
	orgScoped.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		orgScoped.GET("/:id", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Get)
		orgScoped.PATCH("/:id", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Update)
		orgScoped.DELETE("/:id", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), middleware.NewStepUpGuard(s.getAuthService()).RequireAny("org-delete", "destructive"), s.organizationHandler.Delete)
		// Pause and resume. Both are settings.write to reach the handler; the handler
		// enforces super_admin, which is the authority that matches deleting the
		// organisation. They are also the only org-scoped writes a paused
		// organisation still accepts (see the pause gate in the membership middleware).
		orgScoped.POST("/:id/pause", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Pause)
		orgScoped.POST("/:id/resume", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationHandler.Resume)

		// Per-organisation SSO. Reading the configuration is settings.read;
		// changing it or testing discovery is settings.write. The client secret
		// is write-only: it is never returned by the API.
		if s.oidcHandler != nil {
			orgScoped.GET("/:id/sso", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.oidcHandler.GetConfig)
			orgScoped.PUT("/:id/sso", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.oidcHandler.SaveConfig)
			orgScoped.DELETE("/:id/sso", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.oidcHandler.DeleteConfig)
			orgScoped.POST("/:id/sso/test", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.ssoRateLimiter().Middleware(), s.oidcHandler.TestConfig)
		}

		// Member routes: member management (suspend/reinstate/remove/role) requires members:write.
		orgScoped.GET("/:id/members", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.memberHandler.List)
		memberGuard := middleware.NewStepUpGuard(s.getAuthService())
		// No scope gate: the handler allows the subject always, and other members
		// only when the organisation directory policy allows it. Requiring
		// members.read here would lock a viewer out of their own record.
		orgScoped.GET("/:id/members/:memberId", s.memberHandler.Get)
		orgScoped.DELETE("/:id/members/:memberId", s.requireScope(permission.ActionMembersDelete, permission.WildcardScope(permission.ScopeOrg)), memberGuard.RequireAny("member-role-change", "destructive"), s.memberHandler.Remove)
		orgScoped.PATCH("/:id/members/:memberId", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), memberGuard.Require("member-role-change"), s.memberHandler.UpdateRole)
		orgScoped.POST("/:id/members/:memberId/transfer", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), memberGuard.Require("member-role-change"), s.memberHandler.TransferOwnership)
		orgScoped.POST("/:id/members/:memberId/suspend", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), memberGuard.Require("member-role-change"), s.memberHandler.Suspend)
		orgScoped.POST("/:id/members/:memberId/reinstate", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), memberGuard.Require("member-role-change"), s.memberHandler.Reinstate)

		// Time-boxed permissions: a higher-role member lends one action on one scope to
		// a lower-role member until a deadline. Reading them is members.read; granting
		// and revoking are members.write, and the service additionally requires a
		// strictly higher role and that the actor already holds the action.
		if s.elevationHandler != nil {
			orgScoped.GET("/:id/elevations", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.elevationHandler.List)
			orgScoped.GET("/:id/grantable", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.elevationHandler.Grantable)
			orgScoped.POST("/:id/elevations", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.elevationHandler.Grant)
			orgScoped.DELETE("/:id/elevations/:elevationId", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.elevationHandler.Revoke)
		}

		// Invitation routes under organizations.
		orgScoped.GET("/:id/invitations", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.invitationHandler.ListByOrganization)

		orgScoped.GET("/:id/permissions/catalog", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.permissionCatalogHandler)
		orgScoped.GET("/:id/audit", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.accessAuditHandler)
		orgScoped.GET("/:id/audit/export", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.accessAuditExportHandler)
		orgScoped.GET("/:id/audit/verify", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.accessAuditVerifyHandler)
		orgScoped.GET("/:id/audit/export/requests", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.listAuditExportRequestsHandler)
		orgScoped.POST("/:id/audit/export/requests", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.createAuditExportRequestHandler)
		orgScoped.POST("/:id/audit/export/requests/:requestId/approve", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.approveAuditExportRequestHandler)
		orgScoped.PATCH("/:id/members/:memberId/guest", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.memberHandler.SetGuest)
		orgScoped.GET("/:id/members/handles", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.listMemberHandles)
		orgScoped.POST("/:id/members/:memberId/contact", s.requireScope(permission.ActionMembersRead, permission.WildcardScope(permission.ScopeOrg)), s.contactMember)
		orgScoped.GET("/:id/compliance/consents", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.listConsents)
		orgScoped.GET("/:id/compliance/dsar/:userId", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.dsarBundle)
		orgScoped.GET("/:id/compliance/dsar", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.listDsarRequests)
		orgScoped.POST("/:id/compliance/dsar", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.createDsarRequest)
		orgScoped.POST("/:id/compliance/dsar/:requestId/fulfil", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.fulfilDsarRequest)
		orgScoped.POST("/:id/compliance/dsar/:requestId/reject", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.rejectDsarRequest)
		orgScoped.GET("/:id/anomalies", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.scanAnomalies)
		orgScoped.GET("/:id/anomalies/findings", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.listAnomalyFindings)
		orgScoped.POST("/:id/anomalies/:findingId/acknowledge", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.acknowledgeAnomaly)
		orgScoped.DELETE("/:id/anomalies/:findingId/acknowledge", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.unacknowledgeAnomaly)
		orgScoped.POST("/:id/approvals", s.requireScope(permission.ActionDevicesRead, permission.WildcardScope(permission.ScopeDevices)), s.createApproval)
		orgScoped.GET("/:id/approvals", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.listApprovals)
		orgScoped.POST("/:id/approvals/:approvalId/approve", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.approveApproval)
		orgScoped.POST("/:id/approvals/:approvalId/reject", s.requireScope(permission.ActionAuditRead, permission.WildcardScope(permission.ScopeOrg)), s.rejectApproval)
		orgScoped.GET("/:id/privacy/erasure-requests", s.listOrgErasureRequests)
		orgScoped.POST("/:id/privacy/erasure-requests/:requestId/resolve", s.resolveOrgErasureRequest)

		// Organization settings routes.
		if s.organizationSettingsHandler != nil {
			orgScoped.GET("/:id/settings", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.GetSettings)
			// The inheritable preference defaults, readable by any member (settings.read is
			// granted to viewer and up) so a non-admin can inherit them. The full settings
			// above stay admin-only. The write reaches every member, so it is settings.write.
			orgScoped.GET("/:id/preferences", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.GetPreferences)
			orgScoped.PATCH("/:id/preferences", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.UpdatePreferences)
			// Organisation policy: binding settings no member can inherit or override.
			// Read is settings.read so a member can see the rules that apply to them;
			// write is settings.write because it reaches every member.
			if s.organizationPolicyHandler != nil {
				orgScoped.GET("/:id/policy", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationPolicyHandler.GetPolicy)
				orgScoped.PATCH("/:id/policy", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationPolicyHandler.UpdatePolicy)
			}
			orgScoped.PATCH("/:id/settings", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.UpdateSettings)
			orgScoped.GET("/:id/settings/thresholds", s.requireScope(permission.ActionSettingsRead, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.GetThresholds)
			orgScoped.PATCH("/:id/settings/thresholds", s.requireScope(permission.ActionSettingsWrite, permission.WildcardScope(permission.ScopeOrg)), s.organizationSettingsHandler.UpdateThresholds)
		}

		// Device transfer route (super_admin source + target membership enforced in handler).
		if s.transferHandler != nil {
			orgScoped.POST("/:id/devices/:imei/transfer", s.requireScope(permission.ActionDevicesAssignmentWrite, permission.WildcardScope(permission.ScopeDevices)), s.transferHandler.Transfer)
		}
	}

	// Invitation routes (public + authenticated).
	//
	// Creating an invitation adds a member to an organisation, so it is an
	// org-scoped write: the org is resolved from the credential and the caller
	// must hold members.write, exactly like the sibling member routes. Without
	// this guard the only check was the service role test, invisible to the
	// route audit.
	invitations := r.Group("/invitations")
	invitations.Use(s.cookieAuth.Middleware())
	invitations.Use(middleware.NewOrganizationContext(nil).Middleware())
	invitations.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		// Note: Idempotency is handled globally by tenantGroup middleware.
		invitations.POST("", s.requireScope(permission.ActionMembersWrite, permission.WildcardScope(permission.ScopeOrg)), s.invitationHandler.Create)
		invitations.GET("", s.invitationHandler.ListByInviter)
		invitations.DELETE("/:id", s.invitationHandler.Delete)
	}

	// Invitation acceptance routes. Reading the invitation by token is public and
	// registered in setupPublicRoutes; accepting and rejecting require the session,
	// so they stay on this authenticated group.
	invite := r.Group("/invite")
	{
		// Note: Idempotency is handled globally by tenantGroup middleware.
		invite.POST("/:token/accept", s.invitationHandler.Accept)
		invite.POST("/:token/reject", s.invitationHandler.Reject)
	}

	// My invitations (pending for current user).
	me := r.Group("/me")
	me.Use(s.cookieAuth.Middleware())
	{
		me.GET("/invitations", s.invitationHandler.ListPendingForEmail)
		// Effective capabilities across the three grant stores. Org context is
		// resolved for this route only, and is optional: a caller with no
		// membership still gets personal and instance, which is what the
		// first-org bootstrap needs.
		me.GET("/capabilities",
			middleware.NewOrganizationContext(skipIfMissing).Middleware(),
			s.capabilitiesHandler)
		me.GET("/thresholds", s.authHandlers.Settings.GetThresholds)
		me.PATCH("/thresholds", s.authHandlers.Settings.UpdateThresholds)
		me.GET("/notifications", s.authHandlers.Settings.GetNotifications)
		me.PATCH("/notifications", s.authHandlers.Settings.UpdateNotifications)
		me.POST("/notifications/webhook/test", s.authHandlers.Settings.TestWebhook)
		me.POST("/notifications/webhook/rotate",
			middleware.NewStepUpGuard(s.getAuthService()).Require("secret-rotate"),
			s.authHandlers.Settings.RotateWebhookSecret)
	}

	// Member privacy settings. The organisation policy bounds what a member may
	// change, so the org is resolved; a caller with no organisation still gets
	// their own settings against the default policy.
	mePrivacy := r.Group("/me/privacy")
	mePrivacy.Use(s.cookieAuth.Middleware())
	mePrivacy.Use(middleware.NewOrganizationContext(skipIfMissing).Middleware())
	mePrivacy.Use(middleware.NoCache())
	{
		mePrivacy.GET("", s.getMyPrivacy)
		mePrivacy.GET("/access", s.getMyPrivacyAccess)
		mePrivacy.POST("/export", s.exportMyData)
		mePrivacy.GET("/erasure", s.listMyErasure)
		mePrivacy.POST("/erasure", s.requestMyErasure)
		mePrivacy.PATCH("", s.privacyStepUpGuard(), s.updateMyPrivacy)
		mePrivacy.GET("/dsar", s.listMyDsar)
		mePrivacy.POST("/dsar", s.requestMyDsar)
		mePrivacy.POST("/account-erasure", s.forcedPrivacyStepUp(), s.eraseMyAccount)
		if s.deviceListHandler != nil {
			// Marking a device personal is a visibility change: it hides the whole
			// device from other members, so it needs the same fresh proof as a
			// visibility setting.
			personalStepUp := s.forcedPrivacyStepUp()
			mePrivacy.POST("/devices/:imei", personalStepUp, s.deviceListHandler.SetPersonal)
			mePrivacy.DELETE("/devices/:imei", personalStepUp, s.deviceListHandler.ClearPersonal)
		}
	}

	// User settings routes (under /v1/me/settings for simpler UX).
	meSettings := r.Group("/me/settings")
	meSettings.Use(s.cookieAuth.Middleware())
	meSettings.Use(middleware.NoCache())
	{
		meSettings.GET("", s.authHandlers.Settings.GetSettings)
		meSettings.PATCH("", s.authHandlers.Settings.UpdateSettings)
	}

	mePrefs := r.Group("/me/preferences")
	mePrefs.Use(s.cookieAuth.Middleware())
	// Resolve the organisation so the theme cascade (user > org > default) can
	// read the org tier. skipIfMissing: a user with no organisation selected has
	// no org tier, which is valid for this endpoint.
	skipOrgIfMissing := true
	mePrefs.Use(middleware.NewOrganizationContext(&skipOrgIfMissing).Middleware())
	mePrefs.Use(middleware.NoCache())
	{
		mePrefs.GET("", s.authHandlers.Settings.GetPreferences)
		mePrefs.PATCH("", s.authHandlers.Settings.UpdatePreferences)
	}
}

func (s *Server) setupMethodHandlers() {
	s.engine.NoMethod(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/v1/") || strings.HasPrefix(c.Request.URL.Path, "/api/") {
			_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "the requested method is not allowed for this endpoint"))

			return
		}
		s.dashboardHandler(c)
	})
	s.engine.NoRoute(func(c *gin.Context) {
		s.dashboardHandler(c)
	})
}
