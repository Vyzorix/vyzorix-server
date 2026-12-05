package auth

import (
	"errors"
	"net/http"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.StepUpRequest
	_ openapi.StepUpChallengeResult
	_ openapi.StepUpVerifyRequest
	_ openapi.StepUpVerifyResult
)

// StepUpHandler issues and verifies action-scoped step-up challenges.
type StepUpHandler struct {
	authService *appauth.AuthService
	auditLogger *audit.Logger
	presenter   *response.Presenter
}

// NewStepUpHandler creates a StepUpHandler.
func NewStepUpHandler(authService *appauth.AuthService, auditLogger *audit.Logger, presenter *response.Presenter) *StepUpHandler {
	return &StepUpHandler{authService: authService, auditLogger: auditLogger, presenter: presenter}
}

// Request handles POST /v1/auth/step-up/request.
// @Summary      Request a step-up challenge
// @Description  Issues a short-lived challenge for one sensitive action. A member with MFA may use TOTP or a backup code; a member without MFA receives an email code.
// @Tags         step-up
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.StepUpRequest  true  "action to confirm"
// @Success      200  {object}  openapi.StepUpChallengeResult  "challenge"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/step-up/request [post]
func (h *StepUpHandler) Request(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	sess := middleware.GetSession(c)
	if user == nil || sess == nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	var req openapi.StepUpRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Action == "" {
		h.presenter.BadRequest(c, "action is required")
		return
	}

	issued, err := h.authService.RequestStepUp(c.Request.Context(), user.ID, sess.ID, req.Action, req.Resource)
	if err != nil {
		if errors.Is(err, appauth.ErrStepUpUnavailable) {
			h.presenter.InternalError(c, "step-up is not available")
			return
		}
		h.presenter.InternalError(c, "could not issue a confirmation challenge")
		return
	}

	if h.auditLogger != nil {
		meta := map[string]string{"action": issued.Action}
		if req.Resource != "" {
			meta["resource"] = req.Resource
		}
		h.auditLogger.Record(c.Request.Context(), audit.ActionStepUpRequested, "step_up", issued.ChallengeID,
			"Requested extra confirmation for "+issued.Action, meta)
	}

	h.presenter.OK(c, openapi.StepUpChallengeResult{
		ChallengeID: issued.ChallengeID,
		Action:      issued.Action,
		Methods:     issued.Methods,
		ExpiresAt:   issued.ExpiresAt.UnixMilli(),
		Required:    issued.Required,
	})
}

// Verify handles POST /v1/auth/step-up/verify.
// @Summary      Verify a step-up challenge
// @Description  Consumes a challenge and records a short-lived, action-scoped proof on the session.
// @Tags         step-up
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.StepUpVerifyRequest  true  "challenge and code"
// @Success      200  {object}  openapi.StepUpVerifyResult  "verified"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid or expired code"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/step-up/verify [post]
func (h *StepUpHandler) Verify(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	sess := middleware.GetSession(c)
	if user == nil || sess == nil {
		h.presenter.Unauthorized(c, "not authenticated")
		return
	}

	var req openapi.StepUpVerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ChallengeID == "" || req.Code == "" {
		h.presenter.BadRequest(c, "challenge_id and code are required")
		return
	}

	result, err := h.authService.VerifyStepUp(c.Request.Context(), user.ID, sess.ID, req.ChallengeID, req.Code)
	if err != nil {
		if h.auditLogger != nil {
			h.auditLogger.LogEvent(c.Request.Context(), &audit.Entry{
				Action:       audit.ActionStepUpFailed,
				UserID:       user.ID,
				ResourceType: "step_up",
				ResourceID:   req.ChallengeID,
				Message:      "Failed extra confirmation",
				Result:       audit.ResultFailure,
			})
		}
		switch {
		case errors.Is(err, application.ErrInvalidCredentials), errors.Is(err, application.ErrInvalidInput):
			responses.RespondStructuredAbortDetails(c, http.StatusBadRequest,
				apperrors.CodeAuthMFAInvalid, "invalid or expired confirmation code", nil)
		case errors.Is(err, application.ErrForbidden):
			h.presenter.Forbidden(c, "this challenge does not belong to this session")
		default:
			h.presenter.InternalError(c, "could not verify the confirmation code")
		}
		return
	}

	if h.auditLogger != nil {
		h.auditLogger.Record(c.Request.Context(), audit.ActionStepUpSucceeded, "step_up", req.ChallengeID,
			"Completed extra confirmation for "+result.Action, map[string]string{"action": result.Action})
	}

	h.presenter.OK(c, openapi.StepUpVerifyResult{
		Success:   true,
		Action:    result.Action,
		ExpiresAt: result.ExpiresAt.UnixMilli(),
	})
}
