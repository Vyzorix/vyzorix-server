package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// eraseMyAccount handles POST /v1/me/privacy/account-erasure.
// @Summary      Erase my account
// @Description  Irreversibly erases the member's account: sessions and tokens are revoked, audit attribution is pseudonymised in every organisation, memberships are closed and the account row is deleted. Requires a fresh step-up and the confirmation word ERASE.
// @Tags         settings
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.AccountErasureRequest  true  "confirmation"
// @Success      200  {object}  openapi.SuccessResult  "erased"
// @Failure      400  {object}  openapi.ErrorResponse  "confirmation missing"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      503  {object}  openapi.ErrorResponse  "account erasure is not configured"
// @Router       /me/privacy/account-erasure [post]
func (s *Server) eraseMyAccount(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		responses.RespondStructured(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if s.UserRepo == nil || s.memberHandler == nil || s.DB == nil {
		responses.RespondStructured(c, http.StatusServiceUnavailable, "account erasure is not configured")
		return
	}

	var body openapi.AccountErasureRequest
	if err := c.ShouldBindJSON(&body); err != nil ||
		!strings.EqualFold(strings.TrimSpace(body.Confirm), "ERASE") {
		responses.RespondStructured(c, http.StatusBadRequest, "type ERASE to confirm the erasure")
		return
	}

	ctx := c.Request.Context()

	// 1. Pseudonymise audit attribution in every organisation the account belongs
	//    to. The events, times, actions and resources stay; the person goes.
	orgIDs := make([]string, 0, 4)
	if rows, err := s.DB.DB().QueryContext(ctx,
		`SELECT DISTINCT organization_id FROM organization_members WHERE user_id = ?`, user.ID); err == nil {
		for rows.Next() {
			var orgID string
			if scanErr := rows.Scan(&orgID); scanErr == nil && orgID != "" {
				orgIDs = append(orgIDs, orgID)
			}
		}
		_ = rows.Close()
	}
	if s.AuditLogger != nil {
		for _, orgID := range orgIDs {
			_ = s.AuditLogger.AnonymizeActor(ctx, orgID, user.ID, privacy.Pseudonym(orgID, user.ID))
		}
		s.AuditLogger.AdminAction(ctx, user.ID, "account_erased", "user", user.ID, c.ClientIP(), nil)
	}

	// 1a. Consent proof, when the organisation asked to keep it. The live consent
	//     rows cascade with the account, so the archive must be written first.
	if retainOrg := s.erasureRetainsConsents(ctx, orgIDs); retainOrg != "" {
		if err := s.archiveConsents(ctx, user.ID, retainOrg); err != nil {
			responses.RespondStructured(c, http.StatusInternalServerError, "failed to archive the consent records")
			return
		}
	}

	// 1b. Tell the organisation administrators. The audit event is the durable
	//     record; this is what makes someone notice a departure.
	s.notifyAccountErased(ctx, orgIDs, user)

	// 2. Revoke every session and refresh token, so nothing survives the erasure.
	if authService := s.getAuthService(); authService != nil {
		_ = authService.LogoutAll(ctx, user.ID)
		_ = authService.RevokeAllRefreshTokens(ctx, user.ID)
	}

	// 3. Close every membership, then scrub the member-facing stores.
	_ = s.memberHandler.EraseUser(ctx, user.ID)
	for _, statement := range []string{
		`DELETE FROM user_settings WHERE user_id = ?`,
		`DELETE FROM notification_digest_queue WHERE user_id = ?`,
		`DELETE FROM dsar_requests WHERE user_id = ?`,
		`DELETE FROM privacy_erasure_requests WHERE user_id = ?`,
		`DELETE FROM privacy_access_events WHERE subject_user_id = ?`,
		`UPDATE privacy_access_events SET actor_email = '' WHERE actor_user_id = ?`,
	} {
		if _, err := s.DB.DB().ExecContext(ctx, statement, user.ID); err != nil {
			responses.RespondStructured(c, http.StatusInternalServerError, "failed to erase the account")
			return
		}
	}

	// 4. Delete the account row. Sessions, consents, devices and API keys cascade.
	if err := s.UserRepo.Delete(ctx, user.ID); err != nil {
		responses.RespondStructured(c, http.StatusInternalServerError, "failed to erase the account")
		return
	}

	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(middleware.CookieName, "", -1, "/", "", false, true)
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// erasureRetainsConsents reports the organisation whose policy asks to keep
// consent records, or an empty string when none does. A policy read failure
// means "do not keep": the archive is an override, not the default.
func (s *Server) erasureRetainsConsents(ctx context.Context, orgIDs []string) string {
	if s.policyService == nil {
		return ""
	}
	for _, orgID := range orgIDs {
		resolved, err := s.policyService.Effective(ctx, orgID)
		if err != nil {
			continue
		}
		if retain, ok := orgapplication.PolicyBool(resolved, policy.KeyErasureRetainConsents); ok && retain {
			return orgID
		}
	}

	return ""
}

// archiveConsents copies the member's accepted documents into the archive that
// survives the account delete.
func (s *Server) archiveConsents(ctx context.Context, userID, orgID string) error {
	rows, err := s.DB.DB().QueryContext(ctx, `
SELECT kind, version, accepted_at, content_hash FROM user_consents WHERE user_id = ?`, userID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	type consent struct {
		kind, version, contentHash string
		acceptedAt                 int64
	}
	var consents []consent
	for rows.Next() {
		var item consent
		if err := rows.Scan(&item.kind, &item.version, &item.acceptedAt, &item.contentHash); err != nil {
			return err
		}
		consents = append(consents, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Close the read cursor before writing: SQLite holds a read lock while a
	// cursor is open, and the inserts below would wait on it.
	_ = rows.Close()

	now := time.Now().UnixMilli()
	for _, item := range consents {
		if _, err := s.DB.DB().ExecContext(ctx, `
INSERT INTO user_consent_archive (id, user_id, org_id, kind, version, accepted_at, content_hash, archived_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), userID, orgID, item.kind, item.version, item.acceptedAt, item.contentHash, now); err != nil {
			return err
		}
	}

	return nil
}

// notifyAccountErased tells every organisation's administrators that a member
// erased their account. It runs before the memberships are closed, because the
// administrator list is read from them.
func (s *Server) notifyAccountErased(ctx context.Context, orgIDs []string, subject *user.User) {
	if s.Notifications == nil || s.memberHandler == nil || subject == nil {
		return
	}
	body := fmt.Sprintf("%s erased their account. Their audit attribution is pseudonymised and their memberships are closed.", subject.Name)
	for _, orgID := range orgIDs {
		admins, err := s.memberHandler.AdminUserIDs(ctx, orgID)
		if err != nil {
			continue
		}
		for _, admin := range admins {
			if admin == subject.ID {
				continue
			}
			_ = s.Notifications.SendNotification(ctx, notification.EventData{
				Timestamp: time.Now(), UserID: admin, OrganizationID: orgID,
				EventType: notification.EventTypeAccountErased,
				AlertType: "Account erased", ErrorMessage: body,
			})
		}
	}
}
