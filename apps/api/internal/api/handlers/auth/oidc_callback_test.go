package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	appsvc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	orgapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/oidc"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
	oidcclient "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/oidc"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

type callbackProvider struct {
	server   *httptest.Server
	key      *rsa.PrivateKey
	nonce    string
	verifier string
}

func newCallbackProvider(t *testing.T) *callbackProvider {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	provider := &callbackProvider{key: key}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		issuer := provider.server.URL
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 issuer,
			"authorization_endpoint": issuer + "/authorize",
			"token_endpoint":         issuer + "/token",
			"jwks_uri":               issuer + "/jwks",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		public := provider.key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA",
				"kid": "key-1",
				"n":   base64.RawURLEncoding.EncodeToString(public.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(public.E)).Bytes()),
			}},
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.Form.Get("code") != "good-code" || r.Form.Get("code_verifier") != provider.verifier {
			http.Error(w, "bad code", http.StatusBadRequest)
			return
		}
		claims := idTokenTestClaims{
			Email:         "person@example.com",
			EmailVerified: true,
			Name:          "Person",
			Nonce:         provider.nonce,
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer:    provider.server.URL,
				Subject:   "subject-1",
				Audience:  jwt.ClaimStrings{"client-1"},
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = "key-1"
		signed, signErr := token.SignedString(provider.key)
		if signErr != nil {
			http.Error(w, "sign", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access-token",
			"id_token":     signed,
			"token_type":   "Bearer",
		})
	})

	provider.server = httptest.NewServer(mux)
	t.Cleanup(provider.server.Close)

	return provider
}

type idTokenTestClaims struct {
	jwt.RegisteredClaims
	Email         string `json:"email"`
	Name          string `json:"name"`
	Nonce         string `json:"nonce"`
	EmailVerified bool   `json:"email_verified"`
}

func TestOIDCCallbackProvisionsAndSignsIn(t *testing.T) {
	provider := newCallbackProvider(t)

	s, err := storage.Open(storage.DefaultConfig(t.TempDir() + "/oidc_callback.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	repo := storage.NewOIDCRepository(s.DB(), "test-session-secret")
	userRepo := storage.NewUserRepository(s.DB())
	sessionRepo := storage.NewSessionRepository(s.DB())
	memberRepo := storage.NewMemberStorage(s.DB())
	orgRepo := storage.NewOrganizationStorage(s.DB())

	authSvc := appsvc.NewAuthService(userRepo, sessionRepo, nil, nil, nil, time.Hour)
	authSvc.SetMemberRepository(memberRepo)
	authSvc.SetOrganizationRepository(orgRepo)
	authSvc.SetOIDCRepository(repo)
	members := orgapp.NewMemberService(memberRepo, orgRepo, authSvc, nil)
	service := orgapp.NewOIDCService(repo)
	sessionMgr := infraauth.NewSessionManager("test-session-secret")
	handler := NewOIDCHandler(repo, service, oidcclient.NewClient(nil), authSvc, members, orgRepo, sessionMgr,
		config.Config{BaseURL: "http://localhost:3000", FrontendURL: "http://localhost:5173"},
		response.NewPresenter(nil, nil, nil))

	ctx := context.Background()
	now := time.Now()
	if err := userRepo.Create(ctx, &user.User{
		ID: "admin-1", Email: "admin@example.com", Name: "Admin", EmailVerified: true,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := orgRepo.Create(ctx, organization.NewOrganization("org-1", "Acme", "admin-1")); err != nil {
		t.Fatalf("create org: %v", err)
	}
	if _, err := service.Save(ctx, "org-1", oidc.Config{
		Issuer: provider.server.URL, ClientID: "client-1", ClientSecret: "secret-1",
		Scopes: []string{"openid", "email", "profile"}, DefaultRole: "viewer",
		AutoProvision: true, Enabled: true, ButtonLabel: "Continue with SSO",
	}, "admin-1"); err != nil {
		t.Fatalf("save config: %v", err)
	}

	gin.SetMode(gin.TestMode)
	startRecorder := httptest.NewRecorder()
	startCtx, _ := gin.CreateTestContext(startRecorder)
	startCtx.Request = httptest.NewRequest(http.MethodGet, "/v1/auth/sso/org-1/start", nil)
	startCtx.Params = gin.Params{{Key: "orgId", Value: "org-1"}}
	handler.Start(startCtx)
	if startRecorder.Code != http.StatusTemporaryRedirect {
		t.Fatalf("start status = %d, body = %s", startRecorder.Code, startRecorder.Body.String())
	}
	location, err := url.Parse(startRecorder.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	state := location.Query().Get("state")
	if state == "" {
		t.Fatal("expected a state in the authorization URL")
	}

	if err := s.DB().QueryRowContext(ctx,
		`SELECT nonce, code_verifier FROM oidc_login_states WHERE state = ?`, state).Scan(&provider.nonce, &provider.verifier); err != nil {
		t.Fatalf("read login state: %v", err)
	}

	// A callback without the browser-bound state cookie must be refused.
	noCookieRecorder := httptest.NewRecorder()
	noCookieCtx, _ := gin.CreateTestContext(noCookieRecorder)
	noCookieCtx.Request = httptest.NewRequest(http.MethodGet,
		"/v1/auth/oidc/callback?code=good-code&state="+url.QueryEscape(state), nil)
	handler.Callback(noCookieCtx)
	if noCookieRecorder.Code != http.StatusTemporaryRedirect || !strings.Contains(noCookieRecorder.Header().Get("Location"), "sso_error=") {
		t.Fatalf("callback without a state cookie must be refused, got %d %q", noCookieRecorder.Code, noCookieRecorder.Header().Get("Location"))
	}

	startCookies := startRecorder.Result().Cookies()
	if len(startCookies) == 0 {
		t.Fatal("expected the start response to set a state cookie")
	}

	callbackRecorder := httptest.NewRecorder()
	callbackCtx, _ := gin.CreateTestContext(callbackRecorder)
	callbackCtx.Request = httptest.NewRequest(http.MethodGet,
		"/v1/auth/oidc/callback?code=good-code&state="+url.QueryEscape(state), nil)
	for _, startCookie := range startCookies {
		callbackCtx.Request.AddCookie(startCookie)
	}
	handler.Callback(callbackCtx)

	if callbackRecorder.Code != http.StatusTemporaryRedirect {
		t.Fatalf("callback status = %d, body = %s", callbackRecorder.Code, callbackRecorder.Body.String())
	}
	if got := callbackRecorder.Header().Get("Location"); got != "http://localhost:5173/app/devices" {
		t.Fatalf("callback location = %q", got)
	}
	if len(callbackRecorder.Result().Cookies()) == 0 {
		t.Fatal("expected a session cookie")
	}

	created, err := userRepo.FindByEmail(ctx, "person@example.com")
	if err != nil {
		t.Fatalf("FindByEmail: %v", err)
	}
	if !created.EmailVerified || created.PasswordHash != "" {
		t.Fatalf("unexpected user: %+v", created)
	}
	reloaded, err := userRepo.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if reloaded.LastOrganizationID != "org-1" {
		t.Fatalf("last organization = %q, want org-1", reloaded.LastOrganizationID)
	}

	member, err := memberRepo.FindByUserAndOrg(ctx, created.ID, "org-1")
	if err != nil {
		t.Fatalf("membership: %v", err)
	}
	if !member.IsActive() || member.Role != organization.RoleViewer {
		t.Fatalf("unexpected membership: %+v", member)
	}

	userID, err := repo.FindIdentity(ctx, provider.server.URL, "subject-1")
	if err != nil || userID != created.ID {
		t.Fatalf("identity = %q, err = %v", userID, err)
	}
}
