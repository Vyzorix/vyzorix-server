// Package middleware provides HTTP middleware.
package middleware

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"

	"github.com/gin-gonic/gin"
)

const (
	// CookieName is the name of the session cookie.
	CookieName = "vyz_session"
	// ContextKeyUser is the key for the user in gin context.
	ContextKeyUser = "user"
	// ContextKeyPermissionEvaluator carries the caller's resolved permission
	// evaluator, set by the scope guard so a handler can answer "what may this
	// caller hand out?" without rebuilding it (and without disagreeing with the
	// guard about the answer).
	ContextKeyPermissionEvaluator = "permission_evaluator"
)

// CookieAuth is middleware that validates the HttpOnly session cookie and sets the user in context.
type CookieAuth struct {
	sessionManager *infraauth.SessionManager
	authService    *auth.AuthService
}

// NewCookieAuth creates a new CookieAuth middleware.
func NewCookieAuth(sessionManager *infraauth.SessionManager, authService *auth.AuthService) *CookieAuth {
	return &CookieAuth{
		sessionManager: sessionManager,
		authService:    authService,
	}
}

// Middleware returns the gin handler function.
func (c *CookieAuth) Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// Read the session cookie.
		cookieValue, err := ctx.Cookie(CookieName)
		if err != nil {
			// No session cookie. On a tenant path, defer to the API-key
			// authenticator (registered after this one). Everywhere else the
			// session is the only accepted credential, so a key cannot reach
			// session-only surfaces such as admin or key management.
			if HasAPIKeyCredential(ctx) && IsTenantPath(ctx.Request.URL.Path) {
				ctx.Next()
				return
			}
			// A deploy credential authenticates one device for CI, with no session. It
			// is only accepted on the deploy surface, so the deferral is scoped to that
			// path rather than to the header: an unknown header value must not suppress
			// the session check on every other tenant route.
			if IsDeployPath(ctx.Request.URL.Path) && ctx.GetHeader(HeaderDeployCredential) != "" {
				ctx.Next()
				return
			}
			responses.RespondStructured(ctx, http.StatusUnauthorized, "session cookie required")
			ctx.Abort()

			return
		}

		// Decrypt the session ID from the cookie.
		sessionID, err := c.sessionManager.DecryptSessionID(cookieValue)
		if err != nil {
			responses.RespondStructured(ctx, http.StatusUnauthorized, "invalid session")
			ctx.Abort()

			return
		}

		// Validate session (checks expiration and revocation). A transient DB
		// stall must not sign the caller out: the check gets one bounded retry
		// and DB failures surface as retryable 503/504, not 401.
		sess, op, err := c.validateSession(ctx.Request.Context(), sessionID)
		if err != nil || op == nil {
			switch {
			case errors.Is(err, application.ErrSessionIdleExpired):
				responses.RespondStructuredAbortDetails(ctx, http.StatusUnauthorized,
					apperrors.CodeAuthSessionIdleExpired,
					"session expired after inactivity", nil)
			case errors.Is(err, application.ErrTokenExpired):
				responses.RespondStructuredAbortDetails(ctx, http.StatusUnauthorized,
					apperrors.CodeAuthSessionExpired,
					"session expired", nil)
			case errors.Is(err, application.ErrUnauthorized),
				errors.Is(err, application.ErrUserDisabled),
				err == nil:
				responses.RespondStructured(ctx, http.StatusUnauthorized, "session invalid or revoked")
			case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
				ctx.Header("Retry-After", "1")
				responses.RespondStructuredAbortDetails(ctx, http.StatusGatewayTimeout,
					apperrors.CodeInternalTimeout,
					"session check timed out; retry", nil)
			default:
				ctx.Header("Retry-After", "1")
				responses.RespondStructuredAbortDetails(ctx, http.StatusServiceUnavailable,
					apperrors.CodeInternalDatabaseError,
					"session check temporarily unavailable; retry", nil)
			}
			ctx.Abort()

			return
		}

		// Backfill IP/user-agent for a session created before they were captured,
		// so the profile page shows them without a fresh login. Best-effort, on its
		// own short deadline; see BackfillSessionMeta.
		backfillCtx, backfillCancel := context.WithTimeout(ctx.Request.Context(), 2*time.Second)
		c.authService.BackfillSessionMeta(backfillCtx, sess, ctx.ClientIP(), ctx.GetHeader("User-Agent"))
		backfillCancel()

		// Set user and session in context for downstream handlers.
		ctx.Set(ContextKeyUser, op)
		ctx.Set("user_id", op.ID)
		ctx.Set("session", sess)
		ctx.Next()
	}
}

const (
	// sessionValidateAttemptTimeout bounds a single ValidateSession call. Two
	// attempts plus the backoff stay well inside the 30s request budget while
	// still giving a slow-but-alive Turso a second chance.
	sessionValidateAttemptTimeout = 4 * time.Second
	sessionValidateAttempts       = 2
	sessionValidateBackoff        = 150 * time.Millisecond
)

// validateSession runs ValidateSession with a bounded retry so a transient DB
// stall does not fail the request. Terminal auth outcomes are never retried.
func (c *CookieAuth) validateSession(ctx context.Context, sessionID string) (*session.Session, *user.User, error) {
	var lastErr error
	for attempt := 0; attempt < sessionValidateAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, nil, lastErr
			case <-time.After(sessionValidateBackoff):
			}
		}
		attemptCtx, cancel := context.WithTimeout(ctx, sessionValidateAttemptTimeout)
		sess, op, err := c.authService.ValidateSession(attemptCtx, sessionID)
		cancel()
		if err == nil && op != nil {
			return sess, op, nil
		}
		lastErr = err
		if !isRetryableSessionError(err) {
			return nil, nil, err
		}
	}
	return nil, nil, lastErr
}

// isRetryableSessionError reports whether a validation failure is a transient
// transport/DB error worth one retry, versus a terminal auth outcome.
func isRetryableSessionError(err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, application.ErrUnauthorized),
		errors.Is(err, application.ErrSessionIdleExpired),
		errors.Is(err, application.ErrTokenExpired),
		errors.Is(err, application.ErrUserDisabled):
		return false
	}
	return true
}

// GetUserFromContext retrieves the user from the gin context.
func GetUserFromContext(c *gin.Context) *user.User {
	val, exists := c.Get(ContextKeyUser)
	if exists {
		if user, ok := val.(*user.User); ok {
			return user
		}
	}

	// Fall back to user_id (set by the tenant API key middleware for.
	// API-key-authenticated requests that never load the full user).
	if opID, ok := c.Get("user_id"); ok {
		if id, ok := opID.(string); ok && id != "" {
			return &user.User{ID: id}
		}
	}

	return nil
}

// ContextKeySession is the key under which Middleware stores the validated.
// *session.Session (already decrypted from the vyz_session cookie).
const ContextKeySession = "session"

// GetSession retrieves the validated session the Middleware placed in context.
// Downstream handlers must use this (and GetCurrentSessionID) instead of.
// re-reading the raw vyz_session cookie: the cookie value is AES-GCM encrypted.
// and is NOT the plaintext session ID that the database stores under session.ID.
func GetSession(c *gin.Context) *session.Session {
	val, exists := c.Get(ContextKeySession)
	if !exists {
		return nil
	}

	sess, ok := val.(*session.Session)
	if !ok {
		return nil
	}

	return sess
}

// GetCurrentSessionID returns the decrypted ID of the session in context, or.
// "" when no authenticated session is present.
func GetCurrentSessionID(c *gin.Context) string {
	if sess := GetSession(c); sess != nil {
		return sess.ID
	}

	return ""
}
