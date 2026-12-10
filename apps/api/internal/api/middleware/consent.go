package middleware

import (
	"net/http"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	applegal "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/legal"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"

	"github.com/gin-gonic/gin"
)

// consentExemptPaths may be reached before the current legal documents are
// accepted. They are exactly the routes needed to read the documents, accept
// them, and end the session.
var consentExemptPaths = map[string]struct{}{
	"/v1/auth/me":          {},
	"/v1/auth/me/consents": {},
	"/v1/auth/logout":      {},
	"/v1/auth/refresh":     {},
	"/v1/auth/csrf-token":  {},
}

var consentExemptPrefixes = []string{
	"/v1/auth/step-up/",
	"/v1/legal",
}

// machineAuthTypes are credentials that are not a person at a keyboard. A terms
// update must not silently stop device telemetry, automations or deploys, and
// there is no interactive session to show a consent screen to. Their compliance
// is handled when the credential is created.
var machineAuthTypes = map[string]struct{}{
	"tenant_api_key":    {},
	"service_account":   {},
	"deploy_credential": {},
}

func isMachineAuth(c *gin.Context) bool {
	_, machine := machineAuthTypes[c.GetString("auth_type")]

	return machine
}

// RequireConsent blocks the authenticated surface until the account has accepted
// the current legal documents. A missing or unreadable consent store fails
// closed: serving the console without knowing whether the person agreed would
// defeat the point of the gate.
func RequireConsent(service *applegal.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		if service == nil {
			c.Next()

			return
		}

		user := GetUserFromContext(c)
		if user == nil || isMachineAuth(c) {
			c.Next()

			return
		}

		path := c.Request.URL.Path
		if _, exempt := consentExemptPaths[path]; exempt {
			c.Next()

			return
		}
		for _, prefix := range consentExemptPrefixes {
			if strings.HasPrefix(path, prefix) {
				c.Next()

				return
			}
		}

		pending, err := service.Pending(c.Request.Context(), user.ID)
		if err != nil {
			responses.RespondStructuredAbortDetails(c, http.StatusServiceUnavailable,
				apperrors.CodeInternalServerError, "could not verify consent", nil)
			c.Abort()

			return
		}

		if len(pending) > 0 {
			documents := make([]gin.H, 0, len(pending))
			for _, doc := range pending {
				documents = append(documents, gin.H{
					"kind":    doc.Kind,
					"version": doc.Version,
					"title":   doc.Title,
				})
			}

			responses.RespondStructuredAbortDetails(c, http.StatusForbidden,
				apperrors.CodeAuthConsentRequired,
				"accept the current legal documents to continue",
				gin.H{"documents": documents})
			c.Abort()

			return
		}

		c.Next()
	}
}
