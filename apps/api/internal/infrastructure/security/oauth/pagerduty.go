package oauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// PagerDutyConfig holds the PagerDuty app credentials and endpoints. The
// endpoints are configurable because PagerDuty EU accounts use a different
// identity and API host.
type PagerDutyConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	AuthorizeURL string
	TokenURL     string
	APIURL       string
	Scopes       []string
}

// PagerDutyToken is the token endpoint response.
type PagerDutyToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int    `json:"expires_in"`
}

// ExpiresAt turns the relative lifetime into an absolute deadline.
func (t *PagerDutyToken) ExpiresAt(now time.Time) time.Time {
	if t.ExpiresIn <= 0 {
		return time.Time{}
	}
	return now.Add(time.Duration(t.ExpiresIn) * time.Second)
}

// PagerDutyUser is the authorizing user returned by GET /users/me.
type PagerDutyUser struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	HTMLURL string `json:"html_url"`
}

// PagerDutyService is one service in the linked account.
type PagerDutyService struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	HTMLURL string `json:"html_url"`
}

// PagerDutyIncident is the incident a firing alert creates.
type PagerDutyIncident struct {
	Title     string
	Details   string
	ServiceID string
	Urgency   string
}

// PagerDutyClient calls PagerDuty's OAuth endpoints and REST API.
type PagerDutyClient struct {
	http   *http.Client
	config PagerDutyConfig
}

// NewPagerDutyClient creates a client. Empty endpoint values fall back to the
// public US hosts.
func NewPagerDutyClient(config PagerDutyConfig) *PagerDutyClient {
	if config.AuthorizeURL == "" {
		config.AuthorizeURL = "https://identity.pagerduty.com/oauth/authorize"
	}
	if config.TokenURL == "" {
		config.TokenURL = "https://identity.pagerduty.com/oauth/token"
	}
	if config.APIURL == "" {
		config.APIURL = "https://api.pagerduty.com"
	}
	config.APIURL = strings.TrimRight(config.APIURL, "/")
	if len(config.Scopes) == 0 {
		config.Scopes = []string{"incidents.write", "services.read", "users.read"}
	}
	return &PagerDutyClient{http: &http.Client{Timeout: 15 * time.Second}, config: config}
}

// Configured reports whether the app credentials are present.
func (c *PagerDutyClient) Configured() bool {
	return strings.TrimSpace(c.config.ClientID) != "" && strings.TrimSpace(c.config.ClientSecret) != ""
}

// GeneratePKCE returns a code verifier and its S256 challenge. Scoped OAuth
// requires PKCE on every authorization request.
func GeneratePKCE() (verifier, challenge string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

// AuthorizeURL builds the consent URL for a state and PKCE challenge.
func (c *PagerDutyClient) AuthorizeURL(state, challenge string) string {
	query := url.Values{
		"client_id":             {c.config.ClientID},
		"redirect_uri":          {c.config.RedirectURI},
		"response_type":         {"code"},
		"scope":                 {strings.Join(c.config.Scopes, " ")},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	return c.config.AuthorizeURL + "?" + query.Encode()
}

// ExchangeCode trades an authorization code for tokens.
func (c *PagerDutyClient) ExchangeCode(ctx context.Context, code, verifier string) (*PagerDutyToken, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {c.config.ClientID},
		"client_secret": {c.config.ClientSecret},
		"redirect_uri":  {c.config.RedirectURI},
		"code":          {code},
		"code_verifier": {verifier},
	}
	return c.postToken(ctx, form)
}

// RefreshToken renews an expired access token. PagerDuty rotates the refresh
// token on every use, so the caller must persist the new one.
func (c *PagerDutyClient) RefreshToken(ctx context.Context, refreshToken string) (*PagerDutyToken, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {c.config.ClientID},
		"client_secret": {c.config.ClientSecret},
		"refresh_token": {refreshToken},
	}
	return c.postToken(ctx, form)
}

func (c *PagerDutyClient) postToken(ctx context.Context, form url.Values) (*PagerDutyToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.config.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pagerduty token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pagerduty rejected the token request (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var token PagerDutyToken
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, fmt.Errorf("pagerduty token response: %w", err)
	}
	if token.AccessToken == "" {
		return nil, fmt.Errorf("pagerduty returned no access token")
	}
	return &token, nil
}

// Me returns the user who authorized the app.
func (c *PagerDutyClient) Me(ctx context.Context, accessToken string) (*PagerDutyUser, error) {
	var decoded struct {
		User PagerDutyUser `json:"user"`
	}
	if err := c.get(ctx, "/users/me", accessToken, &decoded); err != nil {
		return nil, err
	}
	return &decoded.User, nil
}

// Services lists the services the linked user can route incidents to.
func (c *PagerDutyClient) Services(ctx context.Context, accessToken string) ([]PagerDutyService, error) {
	var out []PagerDutyService
	offset := 0
	for page := 0; page < 5; page++ {
		var decoded struct {
			More     bool               `json:"more"`
			Services []PagerDutyService `json:"services"`
		}
		path := fmt.Sprintf("/services?limit=100&offset=%d", offset)
		if err := c.get(ctx, path, accessToken, &decoded); err != nil {
			return nil, err
		}
		out = append(out, decoded.Services...)
		if !decoded.More || len(decoded.Services) == 0 {
			break
		}
		offset += len(decoded.Services)
	}
	return out, nil
}

// Service fetches one service, so a selection can be checked against the account.
func (c *PagerDutyClient) Service(ctx context.Context, accessToken, id string) (*PagerDutyService, error) {
	var decoded struct {
		Service PagerDutyService `json:"service"`
	}
	if err := c.get(ctx, "/services/"+url.PathEscape(id), accessToken, &decoded); err != nil {
		return nil, err
	}
	return &decoded.Service, nil
}

// CreateIncident opens an incident and returns its id.
func (c *PagerDutyClient) CreateIncident(ctx context.Context, accessToken, from string, incident PagerDutyIncident) (string, error) {
	urgency := incident.Urgency
	if urgency == "" {
		urgency = "high"
	}
	payload := map[string]interface{}{
		"incident": map[string]interface{}{
			"type":    "incident",
			"title":   incident.Title,
			"urgency": urgency,
			"service": map[string]string{"id": incident.ServiceID, "type": "service_reference"},
			"body":    map[string]string{"type": "incident_body", "details": incident.Details},
		},
	}
	var decoded struct {
		Incident struct {
			ID string `json:"id"`
		} `json:"incident"`
	}
	if err := c.do(ctx, http.MethodPost, "/incidents", accessToken, from, payload, &decoded); err != nil {
		return "", err
	}
	if decoded.Incident.ID == "" {
		return "", fmt.Errorf("pagerduty returned no incident id")
	}
	return decoded.Incident.ID, nil
}

// ResolveIncident closes an incident created by CreateIncident.
func (c *PagerDutyClient) ResolveIncident(ctx context.Context, accessToken, from, incidentID string) error {
	payload := map[string]interface{}{
		"incident": map[string]string{"type": "incident_reference", "status": "resolved"},
	}
	return c.do(ctx, http.MethodPut, "/incidents/"+url.PathEscape(incidentID), accessToken, from, payload, nil)
}

func (c *PagerDutyClient) get(ctx context.Context, path, accessToken string, out interface{}) error {
	return c.do(ctx, http.MethodGet, path, accessToken, "", nil, out)
}

func (c *PagerDutyClient) do(ctx context.Context, method, path, accessToken, from string, payload, out interface{}) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.config.APIURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.pagerduty+json;version=2")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// Incident writes are attributed to a user, so PagerDuty requires the email
	// of a valid account user on every write.
	if from != "" {
		req.Header.Set("From", from)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("pagerduty %s %s returned %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// PagerDutySubdomain derives the account subdomain and region from a PagerDuty
// web URL, e.g. https://acme.eu.pagerduty.com/users/P1 -> acme, EU.
func PagerDutySubdomain(rawURL string) (subdomain, region string) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return "", ""
	}
	host := strings.ToLower(parsed.Hostname())
	region = "US"
	if strings.Contains(host, ".eu.pagerduty.com") {
		region = "EU"
	}
	subdomain = strings.Split(host, ".")[0]
	if subdomain == "www" || subdomain == "app" {
		return "", region
	}
	return subdomain, region
}
