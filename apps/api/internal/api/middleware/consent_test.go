package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	applegal "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/legal"
	legaldomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

type consentTestRepo struct {
	legaldomain.Repository
	current []legaldomain.Document
	err     error
}

func (r *consentTestRepo) Current(context.Context, time.Time) ([]legaldomain.Document, error) {
	return r.current, r.err
}

func (r *consentTestRepo) AcceptedVersions(context.Context, string) (map[string]string, error) {
	return map[string]string{}, nil
}

func consentTestService() *applegal.Service {
	return applegal.NewService(&consentTestRepo{current: []legaldomain.Document{{
		Kind:        legaldomain.KindTerms,
		Version:     "1",
		Title:       "Terms",
		BodyMD:      "Body",
		EffectiveAt: 1,
	}}})
}

func runConsent(t *testing.T, service *applegal.Service, authType string, withUser bool) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/devices", nil)
	if withUser {
		c.Set(ContextKeyUser, &user.User{ID: "u1"})
	}
	if authType != "" {
		c.Set("auth_type", authType)
	}

	RequireConsent(service)(c)

	return recorder
}

func TestRequireConsentBlocksAHumanSession(t *testing.T) {
	recorder := runConsent(t, consentTestService(), "", true)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "AUTH_CONSENT_REQUIRED") {
		t.Fatalf("body = %s, want AUTH_CONSENT_REQUIRED", recorder.Body.String())
	}
}

func TestRequireConsentExemptsMachineCredentials(t *testing.T) {
	for _, authType := range []string{"tenant_api_key", "service_account", "deploy_credential"} {
		t.Run(authType, func(t *testing.T) {
			recorder := runConsent(t, consentTestService(), authType, true)

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", recorder.Code)
			}
		})
	}
}

func TestRequireConsentIgnoresRequestsWithoutAUser(t *testing.T) {
	recorder := runConsent(t, consentTestService(), "", false)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
}

func TestRequireConsentFailsClosedWhenTheStoreFails(t *testing.T) {
	service := applegal.NewService(&consentTestRepo{err: errors.New("storage down")})

	recorder := runConsent(t, service, "", true)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
}

func TestRequireConsentWithoutAServicePasses(t *testing.T) {
	recorder := runConsent(t, nil, "", true)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
}
