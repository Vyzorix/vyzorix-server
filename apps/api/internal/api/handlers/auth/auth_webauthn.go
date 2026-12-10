package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/webauthn"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.WebAuthnRegistrationBeginResult
	_ openapi.WebAuthnAssertionBeginResult
	_ openapi.WebAuthnLoginBeginResult
	_ openapi.WebAuthnCredential
	_ openapi.WebAuthnCredentialResult
	_ openapi.WebAuthnCredentialList
	_ openapi.WebAuthnStepUpBeginRequest
	_ openapi.WebAuthnStepUpFinishResult
	_ openapi.MessageResult
	_ openapi.ErrorResponse
)

// WebAuthnHandler serves passkey registration, passkey sign-in and the WebAuthn
// step-up path.
type WebAuthnHandler struct {
	authService *appauth.AuthService
	sessionMgr  *infraauth.SessionManager
	auditLogger *audit.Logger
	presenter   *response.Presenter
	config      config.Config
}

// NewWebAuthnHandler creates a WebAuthnHandler.
func NewWebAuthnHandler(authService *appauth.AuthService, sessionMgr *infraauth.SessionManager, cfg config.Config, auditLogger *audit.Logger, presenter *response.Presenter) *WebAuthnHandler {
	return &WebAuthnHandler{
		authService: authService,
		sessionMgr:  sessionMgr,
		config:      cfg,
		auditLogger: auditLogger,
		presenter:   presenter,
	}
}

// requestOrigin is the browser-facing origin. The proxy forwards the original
// Origin header; when it is absent (some native clients) fall back to the
// forwarded host and scheme.
func requestOrigin(c *gin.Context) string {
	if origin := strings.TrimSpace(c.GetHeader("Origin")); origin != "" {
		return origin
	}
	proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
	if proto == "" {
		proto = "http"
	}
	host := strings.TrimSpace(c.GetHeader("X-Forwarded-Host"))
	if host == "" {
		host = c.Request.Host
	}
	return proto + "://" + host
}

func credentialResult(c webauthn.Credential) openapi.WebAuthnCredentialResult {
	out := openapi.WebAuthnCredentialResult{
		ID:        c.ID,
		Label:     c.Label,
		CreatedAt: c.CreatedAt.UnixMilli(),
	}
	if c.LastUsedAt != nil {
		v := c.LastUsedAt.UnixMilli()
		out.LastUsedAt = &v
	}
	return out
}

func (h *WebAuthnHandler) writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appauth.ErrWebAuthnUnavailable):
		h.presenter.InternalError(c, "passkey support is not available")
	case errors.Is(err, appauth.ErrWebAuthnNoCredential):
		h.presenter.BadRequest(c, "no passkey is registered for this account")
	case errors.Is(err, appauth.ErrWebAuthnAccountDisabled):
		h.presenter.Forbidden(c, "this account is disabled")
	case errors.Is(err, application.ErrInvalidInput), errors.Is(err, application.ErrInvalidCredentials):
		h.presenter.BadRequest(c, "invalid or expired passkey challenge")
	case errors.Is(err, application.ErrForbidden):
		h.presenter.Forbidden(c, "this passkey challenge does not belong to this session")
	default:
		h.presenter.InternalError(c, "passkey operation failed")
	}
}

// LoginBegin handles POST /v1/auth/webauthn/login/begin.
// @Summary      Begin passkey sign-in
// @Description  Starts a discoverable-credential ceremony. The returned session id must be passed to the finish call.
// @Tags         webauthn
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.WebAuthnLoginBeginResult  "request options"
// @Failure      500  {object}  openapi.ErrorResponse  "passkey support is unavailable"
// @Router       /auth/webauthn/login/begin [post]
func (h *WebAuthnHandler) LoginBegin(c *gin.Context) {
	assertion, sessionID, err := h.authService.BeginWebAuthnLogin(c.Request.Context(), requestOrigin(c))
	if err != nil {
		h.writeError(c, err)

		return
	}

	h.presenter.OK(c, openapi.WebAuthnLoginBeginResult{
		SessionID: sessionID,
		PublicKey: assertion.Response,
	})
}

// LoginFinish handles POST /v1/auth/webauthn/login/finish?session_id=...
// @Summary      Finish passkey sign-in
// @Description  Verifies the assertion, creates the browser session and sets the session cookie
// @Tags         webauthn
// @Accept       json
// @Produce      json
// @Param        session_id  query  string  true  "ceremony session id from the begin call"
// @Success      200  {object}  openapi.MessageResult  "signed in"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid or expired challenge"
// @Failure      403  {object}  openapi.ErrorResponse  "account disabled"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/webauthn/login/finish [post]
func (h *WebAuthnHandler) LoginFinish(c *gin.Context) {
	sessionID := strings.TrimSpace(c.Query("session_id"))
	if sessionID == "" {
		h.presenter.BadRequest(c, "session_id is required")

		return
	}

	user, err := h.authService.FinishWebAuthnLogin(c.Request.Context(), sessionID, c.Request)
	if err != nil {
		h.writeError(c, err)

		return
	}

	if h.sessionMgr == nil {
		h.presenter.InternalError(c, "session management is not available")

		return
	}

	session, err := h.authService.CreateSession(c.Request.Context(), user.ID, appauth.SessionMeta{
		IPAddress:         c.ClientIP(),
		UserAgent:         c.GetHeader("User-Agent"),
		DeviceFingerprint: deviceKeyFromRequestOrEmpty(c, user.Email),
		Method:            "passkey",
	})
	if err != nil {
		h.presenter.InternalError(c, "failed to create a session")

		return
	}

	cookie, err := h.sessionMgr.CreateCookieWithExpiry(session.ID, h.config.SessionMaxAge)
	if err != nil {
		h.presenter.InternalError(c, "failed to create a session")

		return
	}
	http.SetCookie(c.Writer, cookie)

	h.presenter.OK(c, openapi.MessageResult{Message: "signed in"})
}

// RegisterBegin handles POST /v1/auth/webauthn/register/begin.
// @Summary      Begin passkey registration
// @Description  Starts a platform-authenticator registration ceremony. The returned session id must be passed to the finish call.
// @Tags         webauthn
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.WebAuthnRegistrationBeginResult  "creation options"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/webauthn/register/begin [post]
func (h *WebAuthnHandler) RegisterBegin(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	creation, sessionID, err := h.authService.BeginWebAuthnRegistration(c.Request.Context(), user.ID, requestOrigin(c))
	if err != nil {
		h.writeError(c, err)
		return
	}

	h.presenter.OK(c, openapi.WebAuthnRegistrationBeginResult{
		SessionID: sessionID,
		PublicKey: creation.Response,
	})
}

// RegisterFinish handles POST /v1/auth/webauthn/register/finish.
// @Summary      Finish passkey registration
// @Description  Verifies the attestation and stores the passkey.
// @Tags         webauthn
// @Accept       json
// @Produce      json
// @Param        session_id  query  string  true   "registration ceremony id"
// @Param        label       query  string  false  "passkey label"
// @Param        body        body   openapi.WebAuthnCredential  true  "attestation response"
// @Success      200  {object}  openapi.WebAuthnCredentialResult  "stored passkey"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid or expired challenge"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/webauthn/register/finish [post]
func (h *WebAuthnHandler) RegisterFinish(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	sessionID := c.Query("session_id")
	label := strings.TrimSpace(c.DefaultQuery("label", "This device"))
	record, err := h.authService.FinishWebAuthnRegistration(c.Request.Context(), user.ID, sessionID, label, c.Request)
	if err != nil {
		h.writeError(c, err)
		return
	}

	h.presenter.OK(c, credentialResult(*record))
}

// List handles GET /v1/auth/webauthn/credentials.
// @Summary      List passkeys
// @Description  Returns the account's registered passkeys.
// @Tags         webauthn
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.WebAuthnCredentialList  "registered passkeys"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/webauthn/credentials [get]
func (h *WebAuthnHandler) List(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	records, err := h.authService.ListWebAuthnCredentials(c.Request.Context(), user.ID)
	if err != nil {
		h.writeError(c, err)
		return
	}

	out := make([]openapi.WebAuthnCredentialResult, 0, len(records))
	for _, record := range records {
		out = append(out, credentialResult(record))
	}
	h.presenter.OK(c, openapi.WebAuthnCredentialList{Credentials: out})
}

// Delete handles DELETE /v1/auth/webauthn/credentials/:id.
// @Summary      Remove a passkey
// @Description  Removes one registered passkey from the account.
// @Tags         webauthn
// @Accept       json
// @Produce      json
// @Param        id  path  string  true  "passkey id"
// @Success      204  "no content"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/webauthn/credentials/{id} [delete]
func (h *WebAuthnHandler) Delete(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	if err := h.authService.DeleteWebAuthnCredential(c.Request.Context(), user.ID, c.Param("id")); err != nil {
		h.writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// StepUpBegin handles POST /v1/auth/step-up/webauthn/begin.
// @Summary      Begin a WebAuthn step-up
// @Description  Issues the assertion options for an existing step-up challenge.
// @Tags         webauthn
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.WebAuthnStepUpBeginRequest  true  "step-up challenge"
// @Success      200  {object}  openapi.WebAuthnAssertionBeginResult  "assertion options"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid or expired challenge"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "challenge belongs to another session"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/step-up/webauthn/begin [post]
func (h *WebAuthnHandler) StepUpBegin(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	sess := middleware.GetSession(c)
	if user == nil || sess == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	var req openapi.WebAuthnStepUpBeginRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ChallengeID == "" {
		h.presenter.BadRequest(c, "challenge_id is required")
		return
	}

	assertion, err := h.authService.BeginWebAuthnStepUp(c.Request.Context(), user.ID, sess.ID, req.ChallengeID, requestOrigin(c))
	if err != nil {
		h.writeError(c, err)
		return
	}

	h.presenter.OK(c, openapi.WebAuthnAssertionBeginResult{PublicKey: assertion.Response})
}

// StepUpFinish handles POST /v1/auth/step-up/webauthn/finish?challenge_id=...
// @Summary      Finish a WebAuthn step-up
// @Description  Verifies the assertion and records the action-scoped step-up proof.
// @Tags         webauthn
// @Accept       json
// @Produce      json
// @Param        challenge_id  query  string  true  "step-up challenge id"
// @Param        body          body   openapi.WebAuthnCredential  true  "assertion response"
// @Success      200  {object}  openapi.WebAuthnStepUpFinishResult  "verified"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid or expired assertion"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "challenge belongs to another session"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/step-up/webauthn/finish [post]
func (h *WebAuthnHandler) StepUpFinish(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	sess := middleware.GetSession(c)
	if user == nil || sess == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	challengeID := c.Query("challenge_id")
	result, err := h.authService.FinishWebAuthnStepUp(c.Request.Context(), user.ID, sess.ID, challengeID, c.Request)
	if err != nil {
		if h.auditLogger != nil {
			h.auditLogger.LogEvent(c.Request.Context(), &audit.Entry{
				Action:       audit.ActionStepUpFailed,
				UserID:       user.ID,
				ResourceType: "step_up",
				ResourceID:   challengeID,
				Message:      "Failed extra confirmation",
				Result:       audit.ResultFailure,
			})
		}
		h.writeError(c, err)
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionStepUpSucceeded, "step_up", challengeID,
			"Completed extra confirmation for "+result.Action, map[string]string{"action": result.Action})
	}

	h.presenter.OK(c, openapi.WebAuthnStepUpFinishResult{
		Success:   true,
		Action:    result.Action,
		ExpiresAt: result.ExpiresAt.UnixMilli(),
	})
}
