package organization

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/oidc"
)

var (
	ErrInvalidOIDCConfig = errors.New("invalid OIDC configuration")
	oidcDomainPattern    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
)

var oidcDefaultScopes = []string{"openid", "email", "profile"}

// OIDCService owns the per-organisation OIDC configuration rules.
type OIDCService struct {
	repo oidc.Repository
}

// NewOIDCService creates the service.
func NewOIDCService(repo oidc.Repository) *OIDCService {
	return &OIDCService{repo: repo}
}

// Get returns the organisation's configuration, or oidc.ErrNotFound.
func (s *OIDCService) Get(ctx context.Context, organizationID string) (*oidc.Config, error) {
	return s.repo.GetConfig(ctx, organizationID)
}

// Save validates and stores the configuration. An empty client secret on an
// update keeps the existing one, because the API never returns it to the form.
func (s *OIDCService) Save(ctx context.Context, organizationID string, input oidc.Config, actorID string) (*oidc.Config, error) {
	existing, err := s.repo.GetConfig(ctx, organizationID)
	if err != nil && !errors.Is(err, oidc.ErrNotFound) {
		return nil, err
	}
	if errors.Is(err, oidc.ErrNotFound) {
		existing = nil
	}

	next, err := normalizeOIDCConfig(organizationID, input, existing)
	if err != nil {
		return nil, err
	}
	next.UpdatedBy = actorID
	next.UpdatedAt = time.Now().UTC().UnixMilli()

	if err := s.repo.SaveConfig(ctx, next); err != nil {
		return nil, err
	}

	return next, nil
}

// Delete removes the configuration.
func (s *OIDCService) Delete(ctx context.Context, organizationID string) error {
	return s.repo.DeleteConfig(ctx, organizationID)
}

//nolint:gocyclo // normalises every optional OIDC field; the branches are the field list.
func normalizeOIDCConfig(organizationID string, input oidc.Config, existing *oidc.Config) (*oidc.Config, error) {
	issuer := strings.TrimRight(strings.TrimSpace(input.Issuer), "/")
	clientID := strings.TrimSpace(input.ClientID)
	secret := strings.TrimSpace(input.ClientSecret)
	if secret == "" && existing != nil {
		secret = existing.ClientSecret
	}

	enabled := input.Enabled
	if enabled || issuer != "" {
		if issuer == "" {
			return nil, fmt.Errorf("%w: an issuer URL is required", ErrInvalidOIDCConfig)
		}
		parsed, err := url.Parse(issuer)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return nil, fmt.Errorf("%w: the issuer must be an http or https URL", ErrInvalidOIDCConfig)
		}
		if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
			return nil, fmt.Errorf("%w: the issuer must use https", ErrInvalidOIDCConfig)
		}
	}
	if enabled {
		if clientID == "" {
			return nil, fmt.Errorf("%w: a client ID is required", ErrInvalidOIDCConfig)
		}
		if secret == "" {
			return nil, fmt.Errorf("%w: a client secret is required", ErrInvalidOIDCConfig)
		}
	}

	scopes, err := normalizeOIDCScopes(input.Scopes)
	if err != nil {
		return nil, err
	}

	role := strings.TrimSpace(strings.ToLower(input.DefaultRole))
	if role == "" {
		role = "viewer"
	}
	switch role {
	case "viewer", "operator", "admin":
	default:
		return nil, fmt.Errorf("%w: the default role must be viewer, operator or admin", ErrInvalidOIDCConfig)
	}

	domains, err := normalizeOIDCDomains(input.AllowedEmailDomains)
	if err != nil {
		return nil, err
	}

	label := strings.TrimSpace(input.ButtonLabel)
	if label == "" {
		label = "Continue with SSO"
	}
	if len(label) > 60 {
		return nil, fmt.Errorf("%w: the button label must be 60 characters or fewer", ErrInvalidOIDCConfig)
	}

	return &oidc.Config{
		OrganizationID:      organizationID,
		Issuer:              issuer,
		ClientID:            clientID,
		ClientSecret:        secret,
		Scopes:              scopes,
		DefaultRole:         role,
		AllowedEmailDomains: domains,
		AutoProvision:       input.AutoProvision,
		Enabled:             enabled,
		ButtonLabel:         label,
	}, nil
}

func normalizeOIDCScopes(values []string) ([]string, error) {
	if len(values) == 0 {
		return append([]string(nil), oidcDefaultScopes...), nil
	}

	seen := map[string]struct{}{}
	scopes := make([]string, 0, len(values))
	for _, raw := range values {
		scope := strings.TrimSpace(raw)
		if scope == "" {
			continue
		}
		if strings.ContainsAny(scope, " \t\r\n") {
			return nil, fmt.Errorf("%w: scopes must be space-free tokens", ErrInvalidOIDCConfig)
		}
		if _, ok := seen[scope]; ok {
			continue
		}
		seen[scope] = struct{}{}
		scopes = append(scopes, scope)
	}
	if _, ok := seen["openid"]; !ok {
		scopes = append([]string{"openid"}, scopes...)
	}

	return scopes, nil
}

func normalizeOIDCDomains(values []string) ([]string, error) {
	seen := map[string]struct{}{}
	domains := make([]string, 0, len(values))
	for _, raw := range values {
		domain := strings.ToLower(strings.TrimSpace(raw))
		domain = strings.TrimPrefix(domain, "@")
		domain = strings.TrimSuffix(domain, ".")
		if domain == "" {
			continue
		}
		if !oidcDomainPattern.MatchString(domain) {
			return nil, fmt.Errorf("%w: %q is not a hostname", ErrInvalidOIDCConfig, raw)
		}
		if _, ok := seen[domain]; ok {
			continue
		}
		seen[domain] = struct{}{}
		domains = append(domains, domain)
	}

	return domains, nil
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

// EmailAllowed reports whether the organisation accepts this address. An empty
// list accepts every address the IdP has verified.
func EmailAllowed(config *oidc.Config, email string) bool {
	if config == nil || len(config.AllowedEmailDomains) == 0 {
		return true
	}
	at := strings.LastIndex(email, "@")
	if at < 0 || at == len(email)-1 {
		return false
	}
	domain := strings.ToLower(strings.TrimSpace(email[at+1:]))
	for _, allowed := range config.AllowedEmailDomains {
		if domain == allowed || strings.HasSuffix(domain, "."+allowed) {
			return true
		}
	}

	return false
}
