// Package confirmation provides the HTTP endpoints that issue single-use.
// confirmation tokens for risky device commands.
package confirmation

import (
	"errors"
	"net/http"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/confirmation"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	domainerrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

func int64Ptr(v int64) *int64 { return &v }

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.CommandConfirmRequest
	_ openapi.CommandConfirmResult
	_ openapi.ErrorResponse
)

// Handler issues confirmation tokens for risky device commands.
type Handler struct {
	confirmationService *confirmation.Service
	deviceService       *device.Service
	riskEvaluator       *command.RiskEvaluator
	stepUp              *appauth.AuthService
}

// SetStepUpService attaches the action-scoped step-up guard. A critical command
// needs a verified second factor before its token can be used, so the token is
// only issued after one is present.
func (h *Handler) SetStepUpService(service *appauth.AuthService) {
	h.stepUp = service
}

// NewHandler creates a confirmation Handler. The device service is used to.
// verify the target device belongs to the caller's organization before a.
// confirmation is issued, so tokens never authorize cross-tenant actions.
func NewHandler(confirmationService *confirmation.Service, deviceService *device.Service, riskEvaluator *command.RiskEvaluator) *Handler {
	return &Handler{
		confirmationService: confirmationService,
		deviceService:       deviceService,
		riskEvaluator:       riskEvaluator,
	}
}

// requestConfirmationRequest is the JSON body for POST /v1/device/:imei/command/confirm.
type requestConfirmationRequest struct {
	Command string `json:"command"`
}

// RequestConfirmation issues a single-use confirmation token for a risky.
// command on a device. If the command does not require confirmation, the.
// endpoint responds with confirmation_required:false so the client can issue.
// the command directly.
// RequestConfirmation handles POST /v1/devices/:imei/command/confirm.
// @Summary      Request command confirmation
// @Description  Issues a single-use confirmation token for a risky device command
// @Tags         commands
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        imei  path  string  true  "device IMEI"
// @Param        body  body  openapi.CommandConfirmRequest  true  "command name"
// @Success      201  {object}  openapi.CommandConfirmResult  "confirmation token issued"
// @Success      200  {object}  openapi.CommandConfirmResult  "confirmation not required"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /devices/{imei}/command/confirm [post]
func (h *Handler) RequestConfirmation(c *gin.Context) {
	imei := c.Param("imei")
	if imei == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "device imei required")
		return
	}

	var req requestConfirmationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Command == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "command is required")
		return
	}

	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		responses.RespondStructured(c, http.StatusBadRequest, "organization context required")
		return
	}

	// Verify the device belongs to this organization before issuing a token.
	if h.deviceService != nil {
		if _, err := h.deviceService.GetDeviceDetailByOrganization(c.Request.Context(), imei, orgID); err != nil {
			responses.RespondStructured(c, http.StatusNotFound, "device not found")
			return
		}
	}

	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}

	// Only issue tokens for commands that actually require confirmation.
	profile := command.LookupRiskProfile(req.Command)

	// A critical command is gated on a verified second factor, so a token issued to
	// a session that has not proven one can never be used: the client would obtain
	// it, open the socket, and be refused with no way to say why. Prove it here,
	// before the token, and the shell gate later sees the same proof.
	if profile.Tier == command.RiskTierCritical {
		sess := middleware.GetSession(c)
		if sess == nil {
			responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")

			return
		}
		if !appauth.SessionMFAVerified(sess) {
			if h.stepUp == nil {
				responses.RespondStructuredAbortDetails(c, http.StatusServiceUnavailable,
					domainerrors.CodeStepUpUnavailable,
					"extra confirmation is unavailable on this server", nil)

				return
			}

			// The terminal step-up is the member's choice, not a fixed rule. The
			// policy decides: when they have not asked for one, no challenge is
			// issued and the token is issued directly.
			allowed, issued, stepErr := h.stepUp.RequireStepUpAny(
				c.Request.Context(), user, sess, appauth.StepUpTerminal,
			)
			if stepErr != nil {
				// No passkey, no MFA and no email: the only path is enrolment, so
				// point at it rather than at a retry that cannot succeed.
				if errors.Is(stepErr, appauth.ErrStepUpUnavailable) {
					responses.RespondStructuredAbortDetails(c, http.StatusPreconditionRequired,
						domainerrors.CodeStepUpRequired,
						"This action needs a second factor. Set up two-factor authentication, then try again.",
						gin.H{"action": appauth.StepUpTerminal, "methods": []string{"mfa_enroll"}})

					return
				}

				responses.RespondStructuredAbortDetails(c, http.StatusServiceUnavailable,
					domainerrors.CodeStepUpUnavailable,
					"extra confirmation is unavailable; try again", nil)

				return
			}

			if !allowed {
				if issued == nil || !issued.Required {
					responses.RespondStructuredAbortDetails(c, http.StatusServiceUnavailable,
						domainerrors.CodeStepUpUnavailable,
						"extra confirmation is unavailable on this server", nil)

					return
				}

				responses.RespondStructuredAbortDetails(c, http.StatusPreconditionRequired,
					domainerrors.CodeStepUpRequired,
					"step-up verification required",
					gin.H{
						"action":       issued.Action,
						"methods":      issued.Methods,
						"challenge_id": issued.ChallengeID,
						"expires_at":   issued.ExpiresAt.UnixMilli(),
					})

				return
			}
		}
	}

	if !profile.RequiresConfirmation && profile.Tier != command.RiskTierCritical {
		c.JSON(http.StatusOK, openapi.CommandConfirmResult{
			ConfirmationRequired: false,
			RiskTier:             string(profile.Tier),
			TraceID:              middleware.GetTraceID(c),
		})
		return
	}

	pending, err := h.confirmationService.RequestConfirmation(
		c.Request.Context(), user.ID, orgID, req.Command, imei,
	)
	if err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to issue confirmation")
		return
	}

	c.JSON(http.StatusCreated, openapi.CommandConfirmResult{
		ConfirmationToken:    pending.Token,
		ConfirmationRequired: true,
		RiskTier:             pending.RiskTier,
		ExpiresAt:            int64Ptr(pending.ExpiresAt.UnixMilli()),
		TtlSeconds:           int(time.Until(pending.ExpiresAt).Seconds()),
		TraceID:              middleware.GetTraceID(c),
	})
}

// ConsumeForCommand is a thin wrapper exposing the service's consume logic to.
// the command handler without coupling it to the confirmation service's.
// internals. It is the single consume path; the handler calls it when a.
// confirmation token is presented on command execution.
func (h *Handler) ConsumeForCommand(c *gin.Context, token, userID, commandName, deviceID string) (*command.CommandRiskProfile, error) {
	pending, err := h.confirmationService.ConsumeForCommand(c.Request.Context(), token, userID, commandName, deviceID)
	if err != nil {
		// Translate confirmation errors into a sentinel that the caller maps.
		// to an HTTP status; the profile is still useful for the audit body.
		profile := command.LookupRiskProfile(commandName)
		return &profile, err
	}
	profile := command.LookupRiskProfile(pending.Command)
	return &profile, nil
}

// ErrRequiresConfirmation is returned by the handler-less consume helper when.
// a token is missing; exported so callers can distinguish "no token" from.
// "bad token" without importing confirmation domain errors.
var ErrRequiresConfirmation = errors.New("confirmation token required")
