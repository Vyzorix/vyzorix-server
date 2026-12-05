package auth

import (
	"context"
	"errors"
	"strconv"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	securitysession "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.SessionListResult
	_ openapi.SessionInfo
	_ openapi.CurrentSessionResult
	_ openapi.ConcurrentSessionsResult
	_ openapi.RevokeResult
	_ openapi.SuccessResult
	_ openapi.ErrorResponse
)

// SessionsHandler handles session management endpoints.
type SessionsHandler struct {
	authService    *appauth.AuthService
	sessionManager *infraauth.SessionManager
	auditLogger    *audit.Logger
	presenter      *response.Presenter
}

// NewSessionsHandler creates a new SessionsHandler.
func NewSessionsHandler(authService *appauth.AuthService, sessionManager *infraauth.SessionManager, auditLogger *audit.Logger, presenter *response.Presenter) *SessionsHandler {
	return &SessionsHandler{
		authService:    authService,
		sessionManager: sessionManager,
		auditLogger:    auditLogger,
		presenter:      presenter,
	}
}

// getUserID extracts user ID from the authenticated session.
// The cookieAuth middleware already validated the (encrypted) session cookie.
// and stored the user in context, so reuse it rather than re-reading the.
// raw cookie ciphertext (which is not the plaintext session ID).
func (h *SessionsHandler) getUserID(c *gin.Context) (string, error) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		return "", errors.New("unauthorized")
	}

	return user.ID, nil
}

// sessionInfoFor maps a domain session to the wire shape, including the idle
// policy the client uses to explain when it will sign out.
func sessionInfoFor(sess *securitysession.Session, currentSessionID string, idleMinutes int) openapi.SessionInfo {
	idleExpiresAt := int64(0)
	if idleMinutes > 0 {
		idleExpiresAt = sess.IdleExpiresAt(idleMinutes).UnixMilli()
	}

	mfaVerifiedAt := int64(0)
	if sess.MFAVerifiedAt != nil {
		mfaVerifiedAt = sess.MFAVerifiedAt.UnixMilli()
	}

	return openapi.SessionInfo{
		ID:                     sess.ID,
		IPAddress:              sess.IPAddress,
		UserAgent:              sess.UserAgent,
		CreatedAt:              sess.CreatedAt.UnixMilli(),
		ExpiresAt:              sess.ExpiresAt.UnixMilli(),
		IsCurrent:              sess.ID == currentSessionID,
		SelectedOrganizationID: sess.SelectedOrganizationID,
		LastActivityAt:         sess.EffectiveLastActivity().UnixMilli(),
		MFAVerifiedAt:          mfaVerifiedAt,
		IdleExpiresAt:          idleExpiresAt,
		IdleTimeoutMinutes:     idleMinutes,
	}
}

// idleTimeoutResolver returns a per-org cache so a session list does not resolve
// the same preferences row once per session.
func (h *SessionsHandler) idleTimeoutResolver(ctx context.Context, userID string) func(orgID string) int {
	cache := map[string]int{}

	return func(orgID string) int {
		if minutes, ok := cache[orgID]; ok {
			return minutes
		}

		minutes, err := h.authService.EffectiveIdleTimeoutMinutes(ctx, userID, orgID)
		if err != nil {
			minutes = 0
		}
		cache[orgID] = minutes

		return minutes
	}
}

// ListSessions handles GET /v1/auth/sessions - List all active sessions for the user.
// @Summary      List sessions
// @Description  Returns all active sessions for the authenticated user
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.SessionListResult  "sessions"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/sessions [get]
func (h *SessionsHandler) ListSessions(c *gin.Context) {
	userID, err := h.getUserID(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	sessions, err := h.sessionManager.ListActiveSessions(c.Request.Context(), userID)
	if err != nil {
		h.presenter.InternalError(c, "Failed to list sessions")
		return
	}

	// Build response with session metadata (excluding sensitive data).
	sessionList := make([]openapi.SessionInfo, 0, len(sessions))
	currentSessionID := middleware.GetCurrentSessionID(c)
	idleMinutes := h.idleTimeoutResolver(c.Request.Context(), userID)

	for _, sess := range sessions {
		sessionList = append(sessionList, sessionInfoFor(sess, currentSessionID, idleMinutes(sess.SelectedOrganizationID)))
	}

	h.presenter.OK(c, openapi.SessionListResult{
		Sessions: sessionList,
		Total:    len(sessionList),
	})
}

// CheckConcurrent handles GET /v1/auth/sessions/concurrent - Check for concurrent logins.
// @Summary      Check concurrent sessions
// @Description  Returns whether the user has concurrent active logins
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.ConcurrentSessionsResult  "concurrent session info"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/sessions/concurrent [get]
func (h *SessionsHandler) CheckConcurrent(c *gin.Context) {
	userID, err := h.getUserID(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	sessions, err := h.sessionManager.ListActiveSessions(c.Request.Context(), userID)
	if err != nil {
		h.presenter.InternalError(c, "Failed to check concurrent sessions")
		return
	}

	// Check for different IPs or user agents.
	var concurrentLogins []openapi.SessionInfo
	currentSessionID := middleware.GetCurrentSessionID(c)
	idleMinutes := h.idleTimeoutResolver(c.Request.Context(), userID)

	for _, sess := range sessions {
		if sess.ID != currentSessionID {
			concurrentLogins = append(concurrentLogins, sessionInfoFor(sess, currentSessionID, idleMinutes(sess.SelectedOrganizationID)))
		}
	}

	h.presenter.OK(c, openapi.ConcurrentSessionsResult{
		HasConcurrent: len(concurrentLogins) > 0,
		Count:         len(concurrentLogins),
		Sessions:      concurrentLogins,
	})
}

// RevokeSession handles DELETE /v1/auth/sessions/:id - Revoke a specific session.
// @Summary      Revoke session
// @Description  Revokes a specific session by ID. Cannot revoke the current session
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Param        id  path  string  true  "session ID"
// @Success      200  {object}  openapi.SuccessResult  "session revoked"
// @Failure      400  {object}  openapi.ErrorResponse  "session id required / cannot revoke current"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      404  {object}  openapi.ErrorResponse  "session not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/sessions/{id} [delete]
func (h *SessionsHandler) RevokeSession(c *gin.Context) {
	userID, err := h.getUserID(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	sessionID := c.Param("id")
	if sessionID == "" {
		h.presenter.BadRequest(c, "Session ID is required")
		return
	}

	// Prevent revoking current session via this endpoint.
	currentSessionID := middleware.GetCurrentSessionID(c)
	if sessionID == currentSessionID {
		h.presenter.BadRequest(c, "Cannot revoke current session. Use logout instead.")
		return
	}

	// Verify session belongs to this user.
	sessions, err := h.sessionManager.ListActiveSessions(c.Request.Context(), userID)
	if err != nil {
		h.presenter.InternalError(c, "Failed to verify session")
		return
	}

	found := false
	for _, sess := range sessions {
		if sess.ID == sessionID {
			found = true
			break
		}
	}

	if !found {
		h.presenter.NotFound(c, "Session not found")
		return
	}

	// Revoke the session.
	if err := h.sessionManager.RevokeSession(c.Request.Context(), sessionID); err != nil {
		h.presenter.InternalError(c, "Failed to revoke session")
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionSessionRevoked, "session", sessionID,
			"Revoked a session", nil)
	}

	h.presenter.OK(c, openapi.SuccessResult{Success: true, Message: "Session revoked"})
}

// RevokeAllExceptCurrent handles DELETE /v1/auth/sessions - Revoke all sessions except current.
// @Summary      Revoke other sessions
// @Description  Revokes all sessions except the current one
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.RevokeResult  "sessions revoked"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/sessions [delete]
func (h *SessionsHandler) RevokeAllExceptCurrent(c *gin.Context) {
	userID, err := h.getUserID(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	currentSessionID := middleware.GetCurrentSessionID(c)

	// Get all sessions.
	sessions, err := h.sessionManager.ListActiveSessions(c.Request.Context(), userID)
	if err != nil {
		h.presenter.InternalError(c, "Failed to list sessions")
		return
	}

	// Revoke all except current.
	count := 0
	for _, sess := range sessions {
		if sess.ID != currentSessionID {
			if err := h.sessionManager.RevokeSession(c.Request.Context(), sess.ID); err == nil {
				count++
			}
		}
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionSessionRevoked, "session", "",
			"Revoked other sessions", map[string]string{"count": strconv.Itoa(count)})
	}

	h.presenter.OK(c, openapi.RevokeResult{
		Success:      true,
		RevokedCount: count,
		Message:      "All other sessions revoked",
	})
}

// RevokeAllDevices handles POST /v1/auth/sessions/revoke-all - Logout from all devices.
// @Summary      Revoke all sessions (all devices)
// @Description  Revokes all sessions including the current one and clears the session cookie
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.RevokeResult  "all sessions revoked"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/sessions/revoke-all [post]
func (h *SessionsHandler) RevokeAllDevices(c *gin.Context) {
	userID, err := h.getUserID(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	// Get all sessions.
	sessions, err := h.sessionManager.ListActiveSessions(c.Request.Context(), userID)
	if err != nil {
		h.presenter.InternalError(c, "Failed to list sessions")
		return
	}

	// Revoke all sessions (including current).
	count := 0
	for _, sess := range sessions {
		if err := h.sessionManager.RevokeSession(c.Request.Context(), sess.ID); err == nil {
			count++
		}
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionSessionRevoked, "session", "",
			"Revoked all sessions", map[string]string{"count": strconv.Itoa(count)})
	}

	// Clear the session cookie.
	c.SetCookie("vyz_session", "", -1, "/", "", false, true)

	h.presenter.OK(c, openapi.RevokeResult{
		Success:      true,
		RevokedCount: count,
		Message:      "All sessions revoked. Please login again.",
	})
}

// GetCurrentSession handles GET /v1/auth/session - the current session's policy state.
// @Summary      Get current session
// @Description  Returns the current session's absolute expiry, idle policy, last activity and MFA state
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.CurrentSessionResult  "current session"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/session [get]
func (h *SessionsHandler) GetCurrentSession(c *gin.Context) {
	userID, err := h.getUserID(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	sess := middleware.GetSession(c)
	if sess == nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	idleMinutes, err := h.authService.EffectiveIdleTimeoutMinutes(c.Request.Context(), userID, sess.SelectedOrganizationID)
	if err != nil {
		idleMinutes = 0
	}

	idleExpiresAt := int64(0)
	if idleMinutes > 0 {
		idleExpiresAt = sess.IdleExpiresAt(idleMinutes).UnixMilli()
	}

	mfaVerifiedAt := int64(0)
	if sess.MFAVerifiedAt != nil {
		mfaVerifiedAt = sess.MFAVerifiedAt.UnixMilli()
	}

	h.presenter.OK(c, openapi.CurrentSessionResult{
		ID:                     sess.ID,
		UserID:                 sess.UserID,
		IPAddress:              sess.IPAddress,
		UserAgent:              sess.UserAgent,
		SelectedOrganizationID: sess.SelectedOrganizationID,
		CreatedAt:              sess.CreatedAt.UnixMilli(),
		LastActivityAt:         sess.EffectiveLastActivity().UnixMilli(),
		ExpiresAt:              sess.ExpiresAt.UnixMilli(),
		IdleTimeoutMinutes:     idleMinutes,
		IdleExpiresAt:          idleExpiresAt,
		MFAVerifiedAt:          mfaVerifiedAt,
		IsCurrent:              true,
	})
}

// GetSession handles GET /v1/auth/sessions/:id - Get a specific session by ID.
// @Summary      Get session
// @Description  Returns a single session by ID
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Param        id  path  string  true  "session ID"
// @Success      200  {object}  openapi.SessionInfo  "session"
// @Failure      400  {object}  openapi.ErrorResponse  "session id required"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      404  {object}  openapi.ErrorResponse  "session not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/sessions/{id} [get]
func (h *SessionsHandler) GetSession(c *gin.Context) {
	userID, err := h.getUserID(c)
	if err != nil {
		h.presenter.Unauthorized(c, "")
		return
	}

	sessionID := c.Param("id")
	if sessionID == "" {
		h.presenter.BadRequest(c, "Session ID is required")
		return
	}

	// Get all sessions and find the one with matching ID.
	sessions, err := h.sessionManager.ListActiveSessions(c.Request.Context(), userID)
	if err != nil {
		h.presenter.InternalError(c, "Failed to list sessions")
		return
	}

	currentSessionID := middleware.GetCurrentSessionID(c)
	idleMinutes := h.idleTimeoutResolver(c.Request.Context(), userID)

	for _, sess := range sessions {
		if sess.ID == sessionID {
			h.presenter.OK(c, sessionInfoFor(sess, currentSessionID, idleMinutes(sess.SelectedOrganizationID)))
			return
		}
	}

	h.presenter.NotFound(c, "Session not found")
}
