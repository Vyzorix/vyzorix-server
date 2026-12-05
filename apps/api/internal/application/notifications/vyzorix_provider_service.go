package notifications

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security/oauth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

// ProviderConnectionResolver resolves a member's provider credential at send
// time. The paging channels depend on this port so they never store secrets.
type ProviderConnectionResolver interface {
	Resolve(ctx context.Context, orgID, userID string, provider notificationdomain.Provider) (*notificationdomain.ProviderConnection, error)
}

// ProviderService manages per-member provider links and verifies credentials.
type ProviderService struct {
	repo             notificationdomain.ProviderConnectionRepository
	oauthStates      notificationdomain.ProviderOAuthStateRepository
	pagerduty        *oauth.PagerDutyClient
	logger           *slog.Logger
	client           *http.Client
	opsgenieEndpoint string
	now              func() time.Time
}

// NewProviderService creates a ProviderService.
func NewProviderService(repo notificationdomain.ProviderConnectionRepository, logger *slog.Logger) *ProviderService {
	if logger == nil {
		logger = slog.Default()
	}
	endpoint := os.Getenv("OPSGENIE_API_URL")
	if endpoint == "" {
		endpoint = "https://api.opsgenie.com"
	}
	return &ProviderService{
		repo: repo, logger: logger, client: &http.Client{Timeout: 10 * time.Second},
		opsgenieEndpoint: strings.TrimRight(endpoint, "/"), now: time.Now,
	}
}

// SetPagerDutyOAuth enables the PagerDuty account-link flow.
func (s *ProviderService) SetPagerDutyOAuth(states notificationdomain.ProviderOAuthStateRepository, client *oauth.PagerDutyClient) *ProviderService {
	s.oauthStates = states
	s.pagerduty = client
	return s
}

// SetClock overrides the time source in tests.
func (s *ProviderService) SetClock(now func() time.Time) *ProviderService {
	s.now = now
	return s
}

// PagerDutyOAuthConfigured reports whether the server can start a PagerDuty link.
func (s *ProviderService) PagerDutyOAuthConfigured() bool {
	return s.pagerduty != nil && s.pagerduty.Configured() && s.oauthStates != nil
}

// ListForUser returns the member's provider links.
func (s *ProviderService) ListForUser(ctx context.Context, orgID, userID string) ([]*notificationdomain.ProviderConnection, error) {
	return s.repo.ListByUser(ctx, orgID, userID)
}

// Connect verifies and stores a member's Opsgenie API key. PagerDuty has no key
// path: an account is linked through OAuth so no routing key is stored.
func (s *ProviderService) Connect(ctx context.Context, orgID, userID string, provider notificationdomain.Provider, secret, label string) (*notificationdomain.ProviderConnection, error) {
	if !provider.Valid() {
		return nil, errors.New("invalid provider")
	}
	if provider == notificationdomain.ProviderPagerDuty {
		return nil, errors.New("pagerduty is linked with an account; use the PagerDuty OAuth flow")
	}
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("provider credential is required")
	}

	now := s.now()
	connection := &notificationdomain.ProviderConnection{
		ID: uuid.New(), OrgID: orgID, UserID: userID, Provider: provider,
		Label: strings.TrimSpace(label), Secret: strings.TrimSpace(secret),
		AuthKind: notificationdomain.AuthKindKey, CreatedAt: now, UpdatedAt: now,
	}
	if existing, err := s.repo.Get(ctx, orgID, userID, provider); err == nil && existing != nil {
		connection.ID = existing.ID
		connection.CreatedAt = existing.CreatedAt
	}

	if provider == notificationdomain.ProviderOpsgenie {
		verified, err := s.verifyOpsgenie(ctx, secret)
		if err != nil {
			return nil, err
		}
		if connection.Label == "" {
			connection.Label = verified
		}
	}
	if err := connection.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Save(ctx, connection); err != nil {
		return nil, err
	}
	return connection, nil
}

// Disconnect removes a member's provider link.
func (s *ProviderService) Disconnect(ctx context.Context, orgID, userID string, provider notificationdomain.Provider) error {
	if !provider.Valid() {
		return errors.New("invalid provider")
	}
	_, err := s.repo.Delete(ctx, orgID, userID, provider)
	return err
}

// Members returns every member in the org whose provider link can deliver. It is
// used by the admin contact-point editor to choose recipients, so a link that is
// still missing a PagerDuty service is left out.
func (s *ProviderService) Members(ctx context.Context, orgID string, provider notificationdomain.Provider) ([]*notificationdomain.ProviderConnection, error) {
	if !provider.Valid() {
		return nil, errors.New("invalid provider")
	}
	connections, err := s.repo.ListByProvider(ctx, orgID, provider)
	if err != nil {
		return nil, err
	}
	ready := make([]*notificationdomain.ProviderConnection, 0, len(connections))
	for _, connection := range connections {
		if connection.Ready() {
			ready = append(ready, connection)
		}
	}
	return ready, nil
}

// Resolve implements ProviderConnectionResolver.
func (s *ProviderService) Resolve(ctx context.Context, orgID, userID string, provider notificationdomain.Provider) (*notificationdomain.ProviderConnection, error) {
	return s.repo.Get(ctx, orgID, userID, provider)
}

// StartPagerDutyOAuth creates a one-time state and returns the consent URL the
// browser should be sent to.
func (s *ProviderService) StartPagerDutyOAuth(ctx context.Context, orgID, userID, redirectURL string) (string, error) {
	if !s.PagerDutyOAuthConfigured() {
		return "", errors.New("pagerduty oauth is not configured")
	}
	verifier, challenge, err := oauth.GeneratePKCE()
	if err != nil {
		return "", err
	}
	state, err := randomState()
	if err != nil {
		return "", err
	}
	now := s.now()
	attempt := &notificationdomain.ProviderOAuthState{
		State: state, OrgID: orgID, UserID: userID, CodeVerifier: verifier,
		RedirectURL: redirectURL, CreatedAt: now, ExpiresAt: now.Add(10 * time.Minute),
	}
	if err := s.oauthStates.Create(ctx, attempt); err != nil {
		return "", err
	}
	return s.pagerduty.AuthorizeURL(state, challenge), nil
}

// CompletePagerDutyOAuth exchanges the callback code and stores the account link.
// It returns the console URL to send the browser back to, even on failure, so the
// user lands somewhere useful instead of on a JSON error.
func (s *ProviderService) CompletePagerDutyOAuth(ctx context.Context, state, code string) (*notificationdomain.ProviderConnection, string, error) {
	if !s.PagerDutyOAuthConfigured() {
		return nil, "", errors.New("pagerduty oauth is not configured")
	}
	attempt, err := s.oauthStates.Consume(ctx, state)
	if err != nil {
		return nil, "", err
	}
	redirectURL := attempt.RedirectURL

	token, err := s.pagerduty.ExchangeCode(ctx, code, attempt.CodeVerifier)
	if err != nil {
		return nil, redirectURL, err
	}
	user, err := s.pagerduty.Me(ctx, token.AccessToken)
	if err != nil {
		return nil, redirectURL, err
	}

	now := s.now()
	subdomain, region := oauth.PagerDutySubdomain(user.HTMLURL)
	if subdomain == "" {
		subdomain = "pagerduty"
	}
	connection := &notificationdomain.ProviderConnection{
		ID: uuid.New(), OrgID: attempt.OrgID, UserID: attempt.UserID,
		Provider: notificationdomain.ProviderPagerDuty, AuthKind: notificationdomain.AuthKindOAuth,
		AccessToken: token.AccessToken, RefreshToken: token.RefreshToken,
		TokenExpiresAt: token.ExpiresAt(now), AccountID: subdomain,
		AccountName: pagerDutyAccountName(subdomain, region), AccountSubdomain: subdomain,
		UserEmail: user.Email, Label: pagerDutyLabel(user, subdomain),
		CreatedAt: now, UpdatedAt: now,
	}
	if existing, err := s.repo.Get(ctx, attempt.OrgID, attempt.UserID, notificationdomain.ProviderPagerDuty); err == nil && existing != nil {
		connection.ID = existing.ID
		connection.CreatedAt = existing.CreatedAt
		// Keep the service choice when the same account reconnects; a different
		// account invalidates it.
		if existing.AccountID == subdomain {
			connection.ServiceID = existing.ServiceID
			connection.ServiceName = existing.ServiceName
		}
	}
	if err := connection.Validate(); err != nil {
		return nil, redirectURL, err
	}
	if err := s.repo.Save(ctx, connection); err != nil {
		return nil, redirectURL, err
	}
	return connection, redirectURL, nil
}

// PagerDutyServices lists the services the member can route incidents to.
func (s *ProviderService) PagerDutyServices(ctx context.Context, orgID, userID string) ([]notificationdomain.PagerDutyService, error) {
	_, token, err := s.pagerDutyConnection(ctx, orgID, userID)
	if err != nil {
		return nil, err
	}
	services, err := s.pagerduty.Services(ctx, token)
	if err != nil {
		return nil, err
	}
	out := make([]notificationdomain.PagerDutyService, 0, len(services))
	for _, service := range services {
		out = append(out, notificationdomain.PagerDutyService{ID: service.ID, Name: service.Name, HTMLURL: service.HTMLURL})
	}
	return out, nil
}

// SelectPagerDutyService records the service incidents for this member go to.
func (s *ProviderService) SelectPagerDutyService(ctx context.Context, orgID, userID, serviceID string) (*notificationdomain.ProviderConnection, error) {
	if strings.TrimSpace(serviceID) == "" {
		return nil, errors.New("service id is required")
	}
	connection, token, err := s.pagerDutyConnection(ctx, orgID, userID)
	if err != nil {
		return nil, err
	}
	service, err := s.pagerduty.Service(ctx, token, serviceID)
	if err != nil {
		return nil, err
	}
	connection.ServiceID = service.ID
	connection.ServiceName = service.Name
	connection.UpdatedAt = s.now()
	if err := s.repo.Save(ctx, connection); err != nil {
		return nil, err
	}
	return connection, nil
}

// AccessToken returns a usable PagerDuty access token, refreshing and persisting
// a rotated token when it is close to expiry.
func (s *ProviderService) AccessToken(ctx context.Context, connection *notificationdomain.ProviderConnection) (string, error) {
	if connection == nil || !connection.UsesOAuth() {
		return "", errors.New("provider connection is not an oauth link")
	}
	if s.pagerduty == nil {
		return "", errors.New("pagerduty oauth is not configured")
	}
	if connection.TokenExpiresAt.IsZero() || s.now().Add(time.Minute).Before(connection.TokenExpiresAt) {
		return connection.AccessToken, nil
	}
	if strings.TrimSpace(connection.RefreshToken) == "" {
		return connection.AccessToken, nil
	}
	token, err := s.pagerduty.RefreshToken(ctx, connection.RefreshToken)
	if err != nil {
		return "", err
	}
	connection.AccessToken = token.AccessToken
	if token.RefreshToken != "" {
		connection.RefreshToken = token.RefreshToken
	}
	connection.TokenExpiresAt = token.ExpiresAt(s.now())
	connection.UpdatedAt = s.now()
	if err := s.repo.Save(ctx, connection); err != nil {
		return "", err
	}
	return connection.AccessToken, nil
}

func (s *ProviderService) pagerDutyConnection(ctx context.Context, orgID, userID string) (*notificationdomain.ProviderConnection, string, error) {
	if s.pagerduty == nil {
		return nil, "", errors.New("pagerduty oauth is not configured")
	}
	connection, err := s.repo.Get(ctx, orgID, userID, notificationdomain.ProviderPagerDuty)
	if err != nil {
		return nil, "", err
	}
	if !connection.UsesOAuth() {
		return nil, "", errors.New("pagerduty is linked with an integration key; reconnect with an account")
	}
	token, err := s.AccessToken(ctx, connection)
	if err != nil {
		return nil, "", err
	}
	return connection, token, nil
}

func randomState() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func pagerDutyLabel(user *oauth.PagerDutyUser, subdomain string) string {
	name := strings.TrimSpace(user.Name)
	if name == "" {
		name = strings.TrimSpace(user.Email)
	}
	if name == "" {
		name = "PagerDuty"
	}
	if subdomain == "" || subdomain == "pagerduty" {
		return name
	}
	return name + " (" + subdomain + ")"
}

func pagerDutyAccountName(subdomain, region string) string {
	if region == "" || region == "US" {
		return subdomain
	}
	return subdomain + " (" + region + ")"
}

func (s *ProviderService) verifyOpsgenie(ctx context.Context, secret string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.opsgenieEndpoint+"/v2/whoami", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "GenieKey "+secret)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("opsgenie verification failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("opsgenie rejected the key: %s", strings.TrimSpace(string(body)))
	}
	var decoded struct {
		Data struct {
			Username  string `json:"username"`
			UserEmail string `json:"userEmail"`
			Email     string `json:"email"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return "", fmt.Errorf("opsgenie verification response: %w", err)
	}
	switch {
	case decoded.Data.Username != "":
		return decoded.Data.Username, nil
	case decoded.Data.UserEmail != "":
		return decoded.Data.UserEmail, nil
	case decoded.Data.Email != "":
		return decoded.Data.Email, nil
	default:
		return "Opsgenie", nil
	}
}
