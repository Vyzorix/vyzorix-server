package oidc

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
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type fakeProvider struct {
	server   *httptest.Server
	key      *rsa.PrivateKey
	userinfo map[string]any
	kid      string
	idToken  string
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	provider := &fakeProvider{
		key: key,
		kid: "key-1",
		userinfo: map[string]any{
			"sub":            "subject-1",
			"email":          "person@example.com",
			"email_verified": true,
			"name":           "Person",
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                provider.server.URL,
			"authorization_endpoint":                provider.server.URL + "/authorize",
			"token_endpoint":                        provider.server.URL + "/token",
			"userinfo_endpoint":                     provider.server.URL + "/userinfo",
			"jwks_uri":                              provider.server.URL + "/jwks",
			"token_endpoint_auth_methods_supported": []string{"client_secret_post"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		public := provider.key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA",
				"kid": provider.kid,
				"use": "sig",
				"alg": "RS256",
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
		if r.Form.Get("code") != "good-code" || r.Form.Get("code_verifier") != "verifier" {
			http.Error(w, "bad code", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access-token",
			"id_token":     provider.idToken,
			"token_type":   "Bearer",
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(provider.userinfo)
	})

	provider.server = httptest.NewServer(mux)
	t.Cleanup(provider.server.Close)

	return provider
}

func (p *fakeProvider) sign(t *testing.T, audience, nonce string, expires time.Time) string {
	t.Helper()

	claims := idTokenClaims{
		Email:         "person@example.com",
		EmailVerified: true,
		Name:          "Person",
		Nonce:         nonce,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    p.server.URL,
			Subject:   "subject-1",
			Audience:  jwt.ClaimStrings{audience},
			ExpiresAt: jwt.NewNumericDate(expires),
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = p.kid
	signed, err := token.SignedString(p.key)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	return signed
}

func TestDiscoverAndAuthURL(t *testing.T) {
	provider := newFakeProvider(t)
	client := NewClient(nil)
	ctx := context.Background()

	discovered, err := client.Discover(ctx, provider.server.URL)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if discovered.Issuer != provider.server.URL || discovered.TokenEndpoint == "" {
		t.Fatalf("unexpected provider: %+v", discovered)
	}

	authURL, err := client.AuthURL(discovered, "client-id", "https://console.example/auth/callback",
		[]string{"openid", "email", "profile"}, "state-1", "nonce-1", "verifier")
	if err != nil {
		t.Fatalf("AuthURL: %v", err)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth URL: %v", err)
	}
	query := parsed.Query()
	if query.Get("response_type") != "code" || query.Get("client_id") != "client-id" {
		t.Fatalf("unexpected auth query: %v", query)
	}
	if query.Get("scope") != "openid email profile" || query.Get("state") != "state-1" || query.Get("nonce") != "nonce-1" {
		t.Fatalf("unexpected auth query: %v", query)
	}
	if query.Get("code_challenge_method") != "S256" || query.Get("code_challenge") == "" {
		t.Fatalf("PKCE is missing: %v", query)
	}
}

func TestExchangeAndVerifyIDToken(t *testing.T) {
	provider := newFakeProvider(t)
	provider.idToken = provider.sign(t, "client-id", "nonce-1", time.Now().Add(time.Hour))
	client := NewClient(nil)
	ctx := context.Background()

	discovered, err := client.Discover(ctx, provider.server.URL)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	tokens, err := client.Exchange(ctx, discovered, "client-id", "client-secret",
		"https://console.example/auth/callback", "good-code", "verifier")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	claims, err := client.VerifyIDToken(ctx, discovered, "client-id", tokens.IDToken, "nonce-1")
	if err != nil {
		t.Fatalf("VerifyIDToken: %v", err)
	}
	if claims.Subject != "subject-1" || claims.Email != "person@example.com" || !claims.EmailVerified {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	info, err := client.UserInfo(ctx, discovered, tokens.AccessToken)
	if err != nil {
		t.Fatalf("UserInfo: %v", err)
	}
	if info.Email != "person@example.com" {
		t.Fatalf("unexpected userinfo: %+v", info)
	}
}

func TestVerifyRejectsWrongNonceAudienceAndExpiry(t *testing.T) {
	provider := newFakeProvider(t)
	client := NewClient(nil)
	ctx := context.Background()
	discovered, err := client.Discover(ctx, provider.server.URL)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	cases := []struct {
		expiry time.Time
		name   string
		token  string
		nonce  string
		aud    string
	}{
		{name: "nonce", token: "", nonce: "other", aud: "client-id", expiry: time.Now().Add(time.Hour)},
		{name: "audience", token: "", nonce: "nonce-1", aud: "other-client", expiry: time.Now().Add(time.Hour)},
		{name: "expired", token: "", nonce: "nonce-1", aud: "client-id", expiry: time.Now().Add(-time.Hour)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token := provider.sign(t, tc.aud, "nonce-1", tc.expiry)
			if _, err := client.VerifyIDToken(ctx, discovered, "client-id", token, tc.nonce); err == nil {
				t.Fatal("expected verification to fail")
			}
		})
	}
}

func TestDiscoveryRejectsIssuerMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 "https://other.example",
			"authorization_endpoint": "https://other.example/authorize",
			"token_endpoint":         "https://other.example/token",
			"jwks_uri":               "https://other.example/jwks",
		})
	}))
	t.Cleanup(server.Close)

	if _, err := NewClient(nil).Discover(context.Background(), server.URL); err == nil {
		t.Fatal("expected an issuer mismatch to fail")
	}
}

func TestExchangeRejectsProviderError(t *testing.T) {
	provider := newFakeProvider(t)
	client := NewClient(nil)
	ctx := context.Background()
	discovered, err := client.Discover(ctx, provider.server.URL)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	_, err = client.Exchange(ctx, discovered, "client-id", "secret", "https://console.example/cb", "bad-code", "verifier")
	if err == nil {
		t.Fatal("expected the token endpoint to reject the code")
	}
}

func TestVerifyRefreshesJWKSForANewKey(t *testing.T) {
	provider := newFakeProvider(t)
	client := NewClient(nil)
	ctx := context.Background()
	discovered, err := client.Discover(ctx, provider.server.URL)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	first := provider.sign(t, "client-id", "nonce-1", time.Now().Add(time.Hour))
	if _, err := client.VerifyIDToken(ctx, discovered, "client-id", first, "nonce-1"); err != nil {
		t.Fatalf("first verify: %v", err)
	}

	newKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rotated key: %v", err)
	}
	provider.key = newKey
	provider.kid = "key-2"

	second := provider.sign(t, "client-id", "nonce-2", time.Now().Add(time.Hour))
	if _, err := client.VerifyIDToken(ctx, discovered, "client-id", second, "nonce-2"); err != nil {
		t.Fatalf("verify after key rotation: %v", err)
	}
}

func TestPublicKeyRejectsUnsupportedTypes(t *testing.T) {
	if _, err := publicKey("oct", "", "", "", "", ""); err == nil {
		t.Fatal("expected an unsupported key type to fail")
	}
	if _, err := publicKey("EC", "P-999", "", "", "", ""); err == nil {
		t.Fatal("expected an unsupported curve to fail")
	}
}

func TestUserInfoRequiresEndpointAndToken(t *testing.T) {
	client := NewClient(nil)
	if _, err := client.UserInfo(context.Background(), Provider{}, ""); err == nil {
		t.Fatal("expected userinfo without an endpoint to fail")
	}
}

func TestDiscoverRequiresEndpoints(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": "https://x"})
	}))
	t.Cleanup(server.Close)

	if _, err := NewClient(nil).Discover(context.Background(), server.URL); err == nil {
		t.Fatal("expected incomplete discovery to fail")
	}
}

func TestAuthURLRejectsABadEndpoint(t *testing.T) {
	client := NewClient(nil)
	_, err := client.AuthURL(Provider{AuthorizationEndpoint: "://bad"}, "id", "https://cb", []string{"openid"}, "s", "n", "v")
	if err == nil {
		t.Fatal("expected a malformed authorization endpoint to fail")
	}
}

func TestExchangeUsesBasicAuthWhenAdvertised(t *testing.T) {
	var gotUser, gotPass string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPass, _ = r.BasicAuth()
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "a", "id_token": "b"})
	}))
	t.Cleanup(server.Close)

	provider := Provider{TokenEndpoint: server.URL, TokenEndpointAuthMethods: []string{"client_secret_basic"}}
	if _, err := NewClient(nil).Exchange(context.Background(), provider, "id", "secret", "https://cb", "code", "verifier"); err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if gotUser != "id" || gotPass != "secret" {
		t.Fatalf("basic auth = %q/%q", gotUser, gotPass)
	}
}

func TestExchangeRejectsMissingIDToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "a"})
	}))
	t.Cleanup(server.Close)

	provider := Provider{TokenEndpoint: server.URL}
	if _, err := NewClient(nil).Exchange(context.Background(), provider, "id", "secret", "https://cb", "code", "verifier"); err == nil {
		t.Fatal("expected a missing id_token to fail")
	}
}

func TestDiscoveryUsesCache(t *testing.T) {
	calls := 0
	var issuer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 issuer,
			"authorization_endpoint": issuer + "/authorize",
			"token_endpoint":         issuer + "/token",
			"jwks_uri":               issuer + "/jwks",
		})
	}))
	t.Cleanup(server.Close)
	issuer = server.URL

	client := NewClient(nil)
	for i := 0; i < 2; i++ {
		if _, err := client.Discover(context.Background(), server.URL); err != nil {
			t.Fatalf("Discover: %v", err)
		}
	}
	if calls != 1 {
		t.Fatalf("discovery calls = %d, want 1", calls)
	}
}
