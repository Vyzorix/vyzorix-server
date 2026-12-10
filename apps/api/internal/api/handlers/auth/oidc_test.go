package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	orgapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	oidcclient "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/oidc"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

func newOIDCHandlerTest(t *testing.T) (*OIDCHandler, *storage.OIDCRepository) {
	t.Helper()

	s, err := storage.Open(storage.DefaultConfig(t.TempDir() + "/oidc_handler.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	repo := storage.NewOIDCRepository(s.DB(), "test-session-secret")
	handler := NewOIDCHandler(
		repo,
		orgapp.NewOIDCService(repo),
		oidcclient.NewClient(nil),
		nil,
		nil,
		nil,
		nil,
		config.Config{BaseURL: "http://localhost:3000", FrontendURL: "http://localhost:5173"},
		response.NewPresenter(nil, nil, nil),
	)

	return handler, repo
}

func oidcTestContext(t *testing.T, method, path string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		c.Request.Header.Set("Content-Type", "application/json")
	}
	c.Params = gin.Params{{Key: "id", Value: "org-1"}}
	c.Set(middleware.ContextKeyUser, &user.User{ID: "admin-1"})

	return c, recorder
}

func TestOIDCAdminGetDefaultsWhenUnconfigured(t *testing.T) {
	handler, _ := newOIDCHandlerTest(t)
	c, recorder := oidcTestContext(t, http.MethodGet, "/v1/organizations/org-1/sso", nil)

	handler.GetConfig(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	var result openapi.OrganizationOIDCConfig
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Configured || result.DefaultRole != "viewer" || result.ButtonLabel != "Continue with SSO" {
		t.Fatalf("unexpected defaults: %+v", result)
	}
}

func TestOIDCAdminSaveDoesNotEchoTheSecret(t *testing.T) {
	handler, repo := newOIDCHandlerTest(t)
	body := []byte(`{
"issuer":"https://idp.example",
"client_id":"client-1",
"client_secret":"super-secret",
"scopes":["openid","email"],
"default_role":"viewer",
"allowed_email_domains":["example.com"],
"auto_provision":true,
"enabled":true,
"button_label":"Continue with SSO"
}`)
	c, recorder := oidcTestContext(t, http.MethodPut, "/v1/organizations/org-1/sso", body)

	handler.SaveConfig(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "super-secret") {
		t.Fatal("the API response must not contain the client secret")
	}
	var result openapi.OrganizationOIDCConfig
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !result.Configured || !result.HasClientSecret || !result.Enabled {
		t.Fatalf("unexpected response: %+v", result)
	}

	stored, err := repo.GetConfig(c.Request.Context(), "org-1")
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if stored.ClientSecret != "super-secret" {
		t.Fatalf("stored secret = %q", stored.ClientSecret)
	}
}

func TestOIDCAdminSaveRejectsInvalidBody(t *testing.T) {
	handler, _ := newOIDCHandlerTest(t)
	c, recorder := oidcTestContext(t, http.MethodPut, "/v1/organizations/org-1/sso",
		[]byte(`{"issuer":"http://idp.example","client_id":"c","client_secret":"s","enabled":true}`))

	handler.SaveConfig(c)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestOIDCAdminDelete(t *testing.T) {
	handler, _ := newOIDCHandlerTest(t)
	saveBody := []byte(`{"issuer":"https://idp.example","client_id":"c","client_secret":"s","enabled":true}`)
	saveCtx, _ := oidcTestContext(t, http.MethodPut, "/v1/organizations/org-1/sso", saveBody)
	handler.SaveConfig(saveCtx)

	c, recorder := oidcTestContext(t, http.MethodDelete, "/v1/organizations/org-1/sso", nil)
	handler.DeleteConfig(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
}

func TestOIDCStatusAndDiscovery(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		issuer := "http://" + r.Host
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 issuer,
			"authorization_endpoint": issuer + "/authorize",
			"token_endpoint":         issuer + "/token",
			"jwks_uri":               issuer + "/jwks",
		})
	}))
	t.Cleanup(provider.Close)

	handler, _ := newOIDCHandlerTest(t)
	saveBody := []byte(`{"issuer":"` + provider.URL + `","client_id":"c","client_secret":"s","enabled":true,"button_label":"Acme SSO"}`)
	saveCtx, _ := oidcTestContext(t, http.MethodPut, "/v1/organizations/org-1/sso", saveBody)
	handler.SaveConfig(saveCtx)

	statusCtx, statusRecorder := oidcTestContext(t, http.MethodGet, "/v1/auth/sso/org-1", nil)
	statusCtx.Params = gin.Params{{Key: "orgId", Value: "org-1"}}
	handler.Status(statusCtx)
	if statusRecorder.Code != http.StatusOK || !strings.Contains(statusRecorder.Body.String(), "Acme SSO") {
		t.Fatalf("status = %d, body = %s", statusRecorder.Code, statusRecorder.Body.String())
	}

	testCtx, testRecorder := oidcTestContext(t, http.MethodPost, "/v1/organizations/org-1/sso/test", nil)
	handler.TestConfig(testCtx)
	if testRecorder.Code != http.StatusOK {
		t.Fatalf("discovery status = %d, body = %s", testRecorder.Code, testRecorder.Body.String())
	}
	var discovery openapi.OIDCDiscoveryResult
	if err := json.Unmarshal(testRecorder.Body.Bytes(), &discovery); err != nil {
		t.Fatalf("decode discovery: %v", err)
	}
	if discovery.AuthorizationEndpoint == "" || discovery.JWKSURI == "" {
		t.Fatalf("unexpected discovery: %+v", discovery)
	}
}
