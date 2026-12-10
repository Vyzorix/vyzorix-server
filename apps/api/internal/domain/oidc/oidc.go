// Package oidc owns per-organisation OpenID Connect configuration, the
// short-lived login state and the mapping from an external identity to an
// account. It is deliberately separate from the deployment-wide Google/GitHub
// providers: an organisation configures its own IdP and decides who may use it.
package oidc

import (
	"context"
	"errors"
)

// ErrNotFound means the organisation has no OIDC configuration, login state or
// identity mapping.
var ErrNotFound = errors.New("oidc record not found")

// Config is one organisation's OpenID Connect configuration. ClientSecret is
// decrypted in memory and never returned by the API.
type Config struct {
	OrganizationID      string
	Issuer              string
	ClientID            string
	ClientSecret        string
	DefaultRole         string
	ButtonLabel         string
	UpdatedBy           string
	Scopes              []string
	AllowedEmailDomains []string
	UpdatedAt           int64
	AutoProvision       bool
	Enabled             bool
}

// LoginState is the server-side half of an authorization request. It is
// consumed once, so a replayed callback cannot mint a second session.
type LoginState struct {
	State          string
	OrganizationID string
	Nonce          string
	CodeVerifier   string
	RedirectURL    string
	ExpiresAt      int64
	CreatedAt      int64
}

// Repository persists OIDC configuration, login state and identity mappings.
type Repository interface {
	GetConfig(ctx context.Context, organizationID string) (*Config, error)
	SaveConfig(ctx context.Context, config *Config) error
	DeleteConfig(ctx context.Context, organizationID string) error

	CreateLoginState(ctx context.Context, state *LoginState) error
	ConsumeLoginState(ctx context.Context, state string) (*LoginState, error)

	FindIdentity(ctx context.Context, issuer, subject string) (userID string, err error)
	SaveIdentity(ctx context.Context, issuer, subject, userID, email string) error
}
