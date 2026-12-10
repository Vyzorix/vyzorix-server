package organization

import (
	"context"
	"errors"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/oidc"
)

type oidcConfigRepo struct {
	oidc.Repository
	configs map[string]*oidc.Config
}

func (r *oidcConfigRepo) GetConfig(_ context.Context, organizationID string) (*oidc.Config, error) {
	config, ok := r.configs[organizationID]
	if !ok {
		return nil, oidc.ErrNotFound
	}
	copy := *config

	return &copy, nil
}

func (r *oidcConfigRepo) SaveConfig(_ context.Context, config *oidc.Config) error {
	if r.configs == nil {
		r.configs = map[string]*oidc.Config{}
	}
	copy := *config
	r.configs[config.OrganizationID] = &copy

	return nil
}

func (r *oidcConfigRepo) DeleteConfig(_ context.Context, organizationID string) error {
	if _, ok := r.configs[organizationID]; !ok {
		return oidc.ErrNotFound
	}
	delete(r.configs, organizationID)

	return nil
}

func TestOIDCSaveNormalizesAndDefaults(t *testing.T) {
	repo := &oidcConfigRepo{}
	service := NewOIDCService(repo)

	saved, err := service.Save(context.Background(), "org-1", oidc.Config{
		Issuer:              "https://idp.example/",
		ClientID:            "client-1",
		ClientSecret:        "secret-1",
		DefaultRole:         " OPERATOR ",
		AllowedEmailDomains: []string{"@Example.com", "example.com"},
		Enabled:             true,
	}, "admin-1")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.Issuer != "https://idp.example" || saved.ClientID != "client-1" {
		t.Fatalf("unexpected config: %+v", saved)
	}
	if saved.DefaultRole != "operator" || len(saved.AllowedEmailDomains) != 1 || saved.AllowedEmailDomains[0] != "example.com" {
		t.Fatalf("unexpected normalization: %+v", saved)
	}
	if len(saved.Scopes) != 3 || saved.Scopes[0] != "openid" {
		t.Fatalf("expected default scopes, got %v", saved.Scopes)
	}
	if saved.ButtonLabel != "Continue with SSO" || saved.UpdatedBy != "admin-1" || saved.UpdatedAt == 0 {
		t.Fatalf("expected defaults and provenance, got %+v", saved)
	}
}

func TestOIDCSavePreservesSecretWhenBlank(t *testing.T) {
	repo := &oidcConfigRepo{}
	service := NewOIDCService(repo)

	if _, err := service.Save(context.Background(), "org-1", oidc.Config{
		Issuer: "https://idp.example", ClientID: "client-1", ClientSecret: "secret-1", Enabled: true,
	}, "admin-1"); err != nil {
		t.Fatalf("first save: %v", err)
	}

	updated, err := service.Save(context.Background(), "org-1", oidc.Config{
		Issuer: "https://idp.example", ClientID: "client-2", Enabled: true,
	}, "admin-1")
	if err != nil {
		t.Fatalf("second save: %v", err)
	}
	if updated.ClientSecret != "secret-1" || updated.ClientID != "client-2" {
		t.Fatalf("expected the secret to be preserved, got %+v", updated)
	}
}

func TestOIDCSaveRejectsInvalidConfigurations(t *testing.T) {
	service := NewOIDCService(&oidcConfigRepo{})

	cases := []struct {
		name   string
		config oidc.Config
	}{
		{name: "http issuer", config: oidc.Config{Issuer: "http://idp.example", ClientID: "c", ClientSecret: "s", Enabled: true}},
		{name: "missing client id", config: oidc.Config{Issuer: "https://idp.example", ClientSecret: "s", Enabled: true}},
		{name: "missing secret", config: oidc.Config{Issuer: "https://idp.example", ClientID: "c", Enabled: true}},
		{name: "bad role", config: oidc.Config{Issuer: "https://idp.example", ClientID: "c", ClientSecret: "s", Enabled: true, DefaultRole: "super_admin"}},
		{name: "bad domain", config: oidc.Config{Issuer: "https://idp.example", ClientID: "c", ClientSecret: "s", Enabled: true, AllowedEmailDomains: []string{"not a domain"}}},
		{name: "bad scope", config: oidc.Config{Issuer: "https://idp.example", ClientID: "c", ClientSecret: "s", Enabled: true, Scopes: []string{"openid email"}}},
		{name: "long label", config: oidc.Config{Issuer: "https://idp.example", ClientID: "c", ClientSecret: "s", Enabled: true, ButtonLabel: string(make([]byte, 61))}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := service.Save(context.Background(), "org-1", tc.config, "admin-1"); !errors.Is(err, ErrInvalidOIDCConfig) {
				t.Fatalf("expected ErrInvalidOIDCConfig, got %v", err)
			}
		})
	}
}

func TestOIDCSaveAllowsHTTPOnLoopback(t *testing.T) {
	service := NewOIDCService(&oidcConfigRepo{})

	if _, err := service.Save(context.Background(), "org-1", oidc.Config{
		Issuer: "http://localhost:8080", ClientID: "c", ClientSecret: "s", Enabled: true,
	}, "admin-1"); err != nil {
		t.Fatalf("loopback http must be allowed: %v", err)
	}
}

func TestEmailAllowed(t *testing.T) {
	config := &oidc.Config{AllowedEmailDomains: []string{"example.com"}}

	if !EmailAllowed(config, "person@example.com") || !EmailAllowed(config, "person@sub.example.com") {
		t.Fatal("expected the domain and its subdomains to be allowed")
	}
	if EmailAllowed(config, "person@other.example") {
		t.Fatal("expected another domain to be refused")
	}
	if !EmailAllowed(&oidc.Config{}, "person@anything.example") {
		t.Fatal("an empty allowlist must accept any verified address")
	}
}
