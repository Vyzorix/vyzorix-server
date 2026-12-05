package notification

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Provider identifies a paging provider a member can connect.
type Provider string

const (
	ProviderPagerDuty Provider = "pagerduty"
	ProviderOpsgenie  Provider = "opsgenie"
)

// Valid reports whether the provider is supported.
func (p Provider) Valid() bool {
	switch p {
	case ProviderPagerDuty, ProviderOpsgenie:
		return true
	}
	return false
}

// ErrProviderConnectionNotFound is returned when a member has not connected a
// provider for the organisation.
var ErrProviderConnectionNotFound = errors.New("provider connection not found")

// ErrProviderOAuthStateInvalid is returned when a provider OAuth callback carries
// a state that is unknown, already used, or expired.
var ErrProviderOAuthStateInvalid = errors.New("provider oauth state is invalid or expired")

// Authentication kinds for a provider connection.
const (
	// AuthKindKey is a credential pasted by the member: an Opsgenie API key.
	AuthKindKey = "key"
	// AuthKindOAuth is an OAuth account link. PagerDuty uses it so no routing key
	// is stored and incidents are created through the REST API.
	AuthKindOAuth = "oauth"
)

// ProviderConnection is one member's authenticated link to a paging provider,
// scoped to an organisation. Secret and the OAuth tokens are write-only and
// never returned by the API.
type ProviderConnection struct {
	CreatedAt        time.Time
	UpdatedAt        time.Time
	TokenExpiresAt   time.Time
	ID               string
	OrgID            string
	UserID           string
	Provider         Provider
	Label            string
	AuthKind         string
	Secret           string
	AccessToken      string
	RefreshToken     string
	AccountID        string
	AccountName      string
	AccountSubdomain string
	UserEmail        string
	ServiceID        string
	ServiceName      string
}

// UsesOAuth reports whether the connection was linked through OAuth.
func (c *ProviderConnection) UsesOAuth() bool {
	return c.AuthKind == AuthKindOAuth
}

// Ready reports whether the connection carries everything a delivery needs. An
// OAuth link is only ready once a service has been selected.
func (c *ProviderConnection) Ready() bool {
	if c.UsesOAuth() {
		return strings.TrimSpace(c.AccessToken) != "" && strings.TrimSpace(c.ServiceID) != ""
	}
	return strings.TrimSpace(c.Secret) != ""
}

// Validate checks the connection is well-formed.
func (c *ProviderConnection) Validate() error {
	if strings.TrimSpace(c.OrgID) == "" {
		return errors.New("org_id is required")
	}
	if strings.TrimSpace(c.UserID) == "" {
		return errors.New("user_id is required")
	}
	if !c.Provider.Valid() {
		return errors.New("invalid provider")
	}
	switch c.AuthKind {
	case AuthKindOAuth:
		if c.Provider != ProviderPagerDuty {
			return errors.New("only pagerduty supports oauth connections")
		}
		if strings.TrimSpace(c.AccessToken) == "" {
			return errors.New("oauth access token is required")
		}
	case "", AuthKindKey:
		if strings.TrimSpace(c.Secret) == "" {
			return errors.New("provider credential is required")
		}
	default:
		return errors.New("invalid authentication kind")
	}
	return nil
}

// PagerDutyService is one service in a linked PagerDuty account. Incidents are
// created against it.
type PagerDutyService struct {
	ID      string
	Name    string
	HTMLURL string
}

// PagerDutyIncidentStore remembers which PagerDuty incident an alert's dedup key
// created, so a resolve transition closes the same incident. The REST API has no
// dedup semantics of its own.
type PagerDutyIncidentStore interface {
	Remember(ctx context.Context, orgID, dedupKey, incidentID string) error
	Lookup(ctx context.Context, orgID, dedupKey string) (string, bool, error)
	Forget(ctx context.Context, orgID, dedupKey string) error
}

// ProviderOAuthState is a one-time PagerDuty authorization attempt. It is
// separate from the login oauth_states because the flow also carries a PKCE
// verifier and belongs to an organisation.
type ProviderOAuthState struct {
	ExpiresAt    time.Time
	CreatedAt    time.Time
	State        string
	OrgID        string
	UserID       string
	CodeVerifier string
	RedirectURL  string
}

// ProviderOAuthStateRepository persists one-time provider OAuth attempts.
type ProviderOAuthStateRepository interface {
	Create(ctx context.Context, state *ProviderOAuthState) error
	Consume(ctx context.Context, state string) (*ProviderOAuthState, error)
}

// ProviderConnectionRepository persists member provider links.
type ProviderConnectionRepository interface {
	Save(ctx context.Context, connection *ProviderConnection) error
	Get(ctx context.Context, orgID, userID string, provider Provider) (*ProviderConnection, error)
	ListByUser(ctx context.Context, orgID, userID string) ([]*ProviderConnection, error)
	ListByProvider(ctx context.Context, orgID string, provider Provider) ([]*ProviderConnection, error)
	Delete(ctx context.Context, orgID, userID string, provider Provider) (bool, error)
}
