// Package oidc is the minimal OpenID Connect client the deployment needs for
// per-organisation SSO. It discovers the provider, builds the authorization
// request with PKCE, exchanges the code, and verifies the ID token against the
// provider's published keys. It deliberately does not implement a general OAuth
// client: the only flow it supports is authorization code with PKCE.
package oidc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	discoveryTTL = 5 * time.Minute
	keysTTL      = 5 * time.Minute
	maxBodyBytes = 1 << 20
)

var (
	ErrDiscoveryFailed = errors.New("could not read the OpenID provider configuration")
	ErrTokenExchange   = errors.New("could not exchange the authorization code")
	ErrInvalidIDToken  = errors.New("the identity token is not valid")
)

// Provider is the subset of the discovery document this client uses.
type Provider struct {
	Issuer                   string   `json:"issuer"`
	AuthorizationEndpoint    string   `json:"authorization_endpoint"`
	TokenEndpoint            string   `json:"token_endpoint"`
	UserinfoEndpoint         string   `json:"userinfo_endpoint"`
	JWKSURI                  string   `json:"jwks_uri"`
	TokenEndpointAuthMethods []string `json:"token_endpoint_auth_methods_supported"`
}

// Claims are the identity claims the console needs.
type Claims struct {
	Subject       string
	Email         string
	Name          string
	EmailVerified bool
}

// TokenSet is the token response.
type TokenSet struct {
	AccessToken string
	IDToken     string
}

type cachedProvider struct {
	at       time.Time
	provider Provider
}

type cachedKeys struct {
	keys map[string]any
	at   time.Time
}

// Client discovers providers and verifies tokens. It is safe for concurrent use.
type Client struct {
	http      *http.Client
	providers map[string]cachedProvider
	keys      map[string]cachedKeys
	now       func() time.Time
	mu        sync.Mutex
}

// NewClient creates a client. A nil http.Client uses a 10 second timeout.
func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	return &Client{
		http:      httpClient,
		providers: map[string]cachedProvider{},
		keys:      map[string]cachedKeys{},
		now:       time.Now,
	}
}

// Discover reads the provider's discovery document, caching it briefly.
func (c *Client) Discover(ctx context.Context, issuer string) (Provider, error) {
	issuer = strings.TrimRight(strings.TrimSpace(issuer), "/")
	if issuer == "" {
		return Provider{}, ErrDiscoveryFailed
	}

	c.mu.Lock()
	cached, ok := c.providers[issuer]
	c.mu.Unlock()
	if ok && c.now().Sub(cached.at) < discoveryTTL {
		return cached.provider, nil
	}

	var provider Provider
	if err := c.getJSON(ctx, issuer+"/.well-known/openid-configuration", &provider); err != nil {
		return Provider{}, fmt.Errorf("%w: %v", ErrDiscoveryFailed, err)
	}
	if provider.Issuer == "" || provider.AuthorizationEndpoint == "" ||
		provider.TokenEndpoint == "" || provider.JWKSURI == "" {
		return Provider{}, fmt.Errorf("%w: the document is missing required endpoints", ErrDiscoveryFailed)
	}
	// The issuer in the document must match the configured one, or a
	// misconfigured URL could send tokens from one provider to another.
	if strings.TrimRight(provider.Issuer, "/") != issuer {
		return Provider{}, fmt.Errorf("%w: issuer mismatch", ErrDiscoveryFailed)
	}

	c.mu.Lock()
	c.providers[issuer] = cachedProvider{provider: provider, at: c.now()}
	c.mu.Unlock()

	return provider, nil
}

// AuthURL builds the authorization request. PKCE is always S256.
func (c *Client) AuthURL(provider Provider, clientID, redirectURI string, scopes []string, state, nonce, verifier string) (string, error) {
	endpoint, err := url.Parse(provider.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDiscoveryFailed, err)
	}
	sum := sha256.Sum256([]byte(verifier))

	query := endpoint.Query()
	query.Set("response_type", "code")
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("scope", strings.Join(scopes, " "))
	query.Set("state", state)
	query.Set("nonce", nonce)
	query.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
	query.Set("code_challenge_method", "S256")
	endpoint.RawQuery = query.Encode()

	return endpoint.String(), nil
}

// Exchange redeems the authorization code for tokens.
func (c *Client) Exchange(ctx context.Context, provider Provider, clientID, clientSecret, redirectURI, code, verifier string) (TokenSet, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, provider.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return TokenSet{}, fmt.Errorf("%w: %v", ErrTokenExchange, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if usesBasicAuth(provider) {
		req.SetBasicAuth(clientID, clientSecret)
	} else {
		form.Set("client_id", clientID)
		form.Set("client_secret", clientSecret)
		req.Body = io.NopCloser(strings.NewReader(form.Encode()))
		req.ContentLength = int64(len(form.Encode()))
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return TokenSet{}, fmt.Errorf("%w: %v", ErrTokenExchange, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return TokenSet{}, fmt.Errorf("%w: %v", ErrTokenExchange, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TokenSet{}, fmt.Errorf("%w: the provider answered %d", ErrTokenExchange, resp.StatusCode)
	}

	var token struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &token); err != nil {
		return TokenSet{}, fmt.Errorf("%w: %v", ErrTokenExchange, err)
	}
	if token.IDToken == "" {
		return TokenSet{}, fmt.Errorf("%w: the response has no id_token", ErrTokenExchange)
	}

	return TokenSet{AccessToken: token.AccessToken, IDToken: token.IDToken}, nil
}

// VerifyIDToken checks the signature, issuer, audience, expiry and nonce.
func (c *Client) VerifyIDToken(ctx context.Context, provider Provider, clientID, rawToken, nonce string) (Claims, error) {
	parsed, err := jwt.ParseWithClaims(rawToken, &idTokenClaims{}, func(token *jwt.Token) (any, error) {
		kid, _ := token.Header["kid"].(string)
		key, keyErr := c.key(ctx, provider.JWKSURI, kid, true)
		if keyErr != nil {
			return nil, keyErr
		}

		return key, nil
	},
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512", "ES256", "ES384", "ES512"}),
		jwt.WithIssuer(strings.TrimRight(provider.Issuer, "/")),
		jwt.WithAudience(clientID),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(60*time.Second),
	)
	if err != nil || !parsed.Valid {
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidIDToken, err)
	}

	claims, ok := parsed.Claims.(*idTokenClaims)
	if !ok || claims.Subject == "" {
		return Claims{}, fmt.Errorf("%w: the token has no subject", ErrInvalidIDToken)
	}
	if claims.Nonce != nonce {
		return Claims{}, fmt.Errorf("%w: nonce mismatch", ErrInvalidIDToken)
	}

	return Claims{
		Subject:       claims.Subject,
		Email:         strings.ToLower(strings.TrimSpace(claims.Email)),
		EmailVerified: claims.EmailVerified,
		Name:          strings.TrimSpace(claims.Name),
	}, nil
}

// UserInfo reads the userinfo endpoint. It is used only when the ID token does
// not carry an email address.
func (c *Client) UserInfo(ctx context.Context, provider Provider, accessToken string) (Claims, error) {
	if provider.UserinfoEndpoint == "" || accessToken == "" {
		return Claims{}, errors.New("userinfo is not available")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, provider.UserinfoEndpoint, nil)
	if err != nil {
		return Claims{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return Claims{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return Claims{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Claims{}, fmt.Errorf("userinfo answered %d", resp.StatusCode)
	}

	var info struct {
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		Name          string `json:"name"`
		PreferredName string `json:"preferred_username"`
		EmailVerified bool   `json:"email_verified"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return Claims{}, err
	}

	name := strings.TrimSpace(info.Name)
	if name == "" {
		name = strings.TrimSpace(info.PreferredName)
	}

	return Claims{
		Subject:       info.Subject,
		Email:         strings.ToLower(strings.TrimSpace(info.Email)),
		EmailVerified: info.EmailVerified,
		Name:          name,
	}, nil
}

type idTokenClaims struct {
	jwt.RegisteredClaims
	Email         string `json:"email"`
	Name          string `json:"name"`
	Nonce         string `json:"nonce"`
	EmailVerified bool   `json:"email_verified"`
}

func usesBasicAuth(provider Provider) bool {
	for _, method := range provider.TokenEndpointAuthMethods {
		if method == "client_secret_basic" {
			return true
		}
	}

	return false
}

func (c *Client) key(ctx context.Context, jwksURI, kid string, retry bool) (any, error) {
	keys, err := c.jwks(ctx, jwksURI)
	if err != nil {
		return nil, err
	}
	if key, ok := keys[kid]; ok {
		return key, nil
	}
	if kid == "" && len(keys) == 1 {
		for _, key := range keys {
			return key, nil
		}
	}
	// A rotated key is the one case worth a second fetch: the cache was warm but
	// the provider has moved on.
	if retry {
		c.invalidateKeys(jwksURI)

		return c.key(ctx, jwksURI, kid, false)
	}

	return nil, fmt.Errorf("%w: no key for kid %q", ErrInvalidIDToken, kid)
}

func (c *Client) jwks(ctx context.Context, jwksURI string) (map[string]any, error) {
	c.mu.Lock()
	cached, ok := c.keys[jwksURI]
	c.mu.Unlock()
	if ok && c.now().Sub(cached.at) < keysTTL {
		return cached.keys, nil
	}

	var document struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := c.getJSON(ctx, jwksURI, &document); err != nil {
		return nil, err
	}

	keys := make(map[string]any, len(document.Keys))
	for _, raw := range document.Keys {
		var header struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Y   string `json:"y"`
		}
		if err := json.Unmarshal(raw, &header); err != nil {
			continue
		}
		key, err := publicKey(header.Kty, header.Crv, header.N, header.E, header.X, header.Y)
		if err != nil {
			continue
		}
		keys[header.Kid] = key
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: the provider published no usable keys", ErrInvalidIDToken)
	}

	c.mu.Lock()
	c.keys[jwksURI] = cachedKeys{keys: keys, at: c.now()}
	c.mu.Unlock()

	return keys, nil
}

func (c *Client) invalidateKeys(jwksURI string) {
	c.mu.Lock()
	delete(c.keys, jwksURI)
	c.mu.Unlock()
}

func (c *Client) getJSON(ctx context.Context, endpoint string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return err
	}

	return json.Unmarshal(body, target)
}

func publicKey(kty, crv, n, e, x, y string) (any, error) {
	switch kty {
	case "RSA":
		modulus, err := base64.RawURLEncoding.DecodeString(n)
		if err != nil {
			return nil, err
		}
		exponent, err := base64.RawURLEncoding.DecodeString(e)
		if err != nil {
			return nil, err
		}
		return &rsa.PublicKey{
			N: new(big.Int).SetBytes(modulus),
			E: int(new(big.Int).SetBytes(exponent).Int64()),
		}, nil
	case "EC":
		var curve elliptic.Curve
		switch crv {
		case "P-256":
			curve = elliptic.P256()
		case "P-384":
			curve = elliptic.P384()
		case "P-521":
			curve = elliptic.P521()
		default:
			return nil, fmt.Errorf("unsupported curve %q", crv)
		}
		xBytes, err := base64.RawURLEncoding.DecodeString(x)
		if err != nil {
			return nil, err
		}
		yBytes, err := base64.RawURLEncoding.DecodeString(y)
		if err != nil {
			return nil, err
		}
		return &ecdsa.PublicKey{Curve: curve, X: new(big.Int).SetBytes(xBytes), Y: new(big.Int).SetBytes(yBytes)}, nil //nolint:staticcheck // building a JWK key from its raw coordinates; the deprecated field is the only constructor for this shape.
	default:
		return nil, fmt.Errorf("unsupported key type %q", kty)
	}
}
