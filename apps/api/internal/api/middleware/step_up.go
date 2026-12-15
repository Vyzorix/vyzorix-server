package middleware

import (
	"errors"
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"

	"github.com/gin-gonic/gin"
)

// StepUpGuard enforces the action-scoped step-up policy after authentication
// and authorization, before the handler runs.
type StepUpGuard struct {
	authService *auth.AuthService
}

// NewStepUpGuard creates a StepUpGuard.
func NewStepUpGuard(authService *auth.AuthService) *StepUpGuard {
	return &StepUpGuard{authService: authService}
}

// Require protects a route with one action.
func (g *StepUpGuard) Require(action string) gin.HandlerFunc {
	return g.RequireAny(action)
}

// RequireAny protects a route when any of the named actions is enabled. It is
// used where a route belongs to both a named set and the destructive group.
func (g *StepUpGuard) RequireAny(actions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := GetUserFromContext(c)
		sess := GetSession(c)

		if user == nil {
			responses.RespondStructured(c, http.StatusUnauthorized, "not authenticated")
			c.Abort()
			return
		}

		// An API key has no session to prove with. It may only pass when it is
		// explicitly exempt and its owner still has MFA enabled.
		if keyID, exists := c.Get("api_key_id"); exists {
			id, _ := keyID.(string)
			required, requiredErr := g.authService.StepUpRequiredFor(
				c.Request.Context(), user.ID, GetOrganizationID(c), actions...)
			if requiredErr != nil {
				responses.RespondStructuredAbortDetails(c, http.StatusForbidden,
					apperrors.CodeAuthzInsufficientPermissions,
					"could not verify the confirmation policy", nil)
				c.Abort()
				return
			}
			if !required {
				c.Next()
				return
			}

			allowed, err := g.authService.APIKeyStepUpAllowed(c.Request.Context(), id)
			if err != nil || !allowed {
				responses.RespondStructuredAbortDetails(c, http.StatusForbidden,
					apperrors.CodeStepUpAPIKeyForbidden,
					"this API key cannot perform a step-up-protected action", nil)
				c.Abort()
				return
			}
			c.Next()
			return
		}

		if sess == nil {
			responses.RespondStructured(c, http.StatusUnauthorized, "session required for step-up")
			c.Abort()
			return
		}

		allowed, issued, err := g.authService.RequireStepUpAny(c.Request.Context(), user, sess, actions...)
		g.handleResult(c, allowed, issued, err)
	}
}

// RequireForced protects a route with one action the server itself requires,
// regardless of the member's step-up preferences.
func (g *StepUpGuard) RequireForced(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !g.Check(c, action) {
			return
		}
		c.Next()
	}
}

// Check runs the forced proof for one request and reports whether it may
// proceed, without continuing the chain. A middleware that has its own work to do
// after the proof uses this, because RequireForced already calls Next.
func (g *StepUpGuard) Check(c *gin.Context, action string) bool {
	user := GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "not authenticated")
		c.Abort()

		return false
	}

	if _, exists := c.Get("api_key_id"); exists {
		responses.RespondStructuredAbortDetails(c, http.StatusForbidden,
			apperrors.CodeStepUpAPIKeyForbidden,
			"this API key cannot perform a step-up-protected action", nil)
		c.Abort()

		return false
	}

	sess := GetSession(c)
	if sess == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "session required for step-up")
		c.Abort()

		return false
	}

	allowed, issued, err := g.authService.RequireForcedStepUp(c.Request.Context(), user, sess, action)
	g.handleResult(c, allowed, issued, err)

	return allowed && !c.IsAborted()
}

func (g *StepUpGuard) handleResult(c *gin.Context, allowed bool, issued *auth.StepUpChallengeIssued, err error) {
	if err != nil {
		// A policy that cannot be read fails closed. A missing factor is a
		// different failure: the action is understood, but the account has no
		// way to prove possession (no passkey, no MFA, and no email delivery).
		if errors.Is(err, auth.ErrStepUpUnavailable) {
			responses.RespondStructuredAbortDetails(c, http.StatusServiceUnavailable,
				apperrors.CodeStepUpUnavailable,
				"extra confirmation is unavailable; add a passkey or enable email delivery",
				nil)
			c.Abort()
			return
		}

		responses.RespondStructuredAbortDetails(c, http.StatusForbidden,
			apperrors.CodeAuthzInsufficientPermissions,
			"could not verify the confirmation policy", nil)
		c.Abort()
		return
	}

	if !allowed {
		details := gin.H{}
		if issued != nil {
			details = gin.H{
				"action":       issued.Action,
				"methods":      issued.Methods,
				"challenge_id": issued.ChallengeID,
				"expires_at":   issued.ExpiresAt.UnixMilli(),
			}
		}
		responses.RespondStructuredAbortDetails(c, http.StatusPreconditionRequired,
			apperrors.CodeStepUpRequired,
			"step-up verification required",
			details)
		c.Abort()
		return
	}

	c.Next()
}
