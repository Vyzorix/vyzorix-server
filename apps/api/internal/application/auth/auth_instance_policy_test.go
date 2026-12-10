package auth

import (
	"context"
	"errors"
	"testing"
)

type policyStore struct {
	values map[string]string
}

func (s *policyStore) GetSetting(_ context.Context, key string) (string, error) {
	return s.values[key], nil
}

func (s *policyStore) SetSetting(_ context.Context, key, value string) error {
	s.values[key] = value
	return nil
}

func TestDefaultInstanceAuthPolicy(t *testing.T) {
	policy := DefaultInstanceAuthPolicy()

	if policy.RegistrationModeValue() != RegistrationOpen {
		t.Fatalf("expected open registration, got %q", policy.RegistrationModeValue())
	}
	if !policy.PasswordSignIn {
		t.Fatal("password sign-in should default to on")
	}
	if !policy.EmailDomainAllowed("anyone@example.com") {
		t.Fatal("an empty allowlist must allow every domain")
	}
	if !policy.GoogleHDAllowed("") {
		t.Fatal("an empty Google list must allow any account")
	}
	if !policy.GitHubOrgAllowed(nil) {
		t.Fatal("an empty GitHub list must allow any account")
	}
}

func TestSetRejectsUnknownRegistrationMode(t *testing.T) {
	service := NewInstanceAuthPolicyService(&policyStore{values: map[string]string{}})

	_, err := service.Set(context.Background(), InstanceAuthPolicy{RegistrationMode: "sometimes"}, 0)
	if !errors.Is(err, ErrInvalidRegistrationMode) {
		t.Fatalf("expected ErrInvalidRegistrationMode, got %v", err)
	}
}

func TestSetRejectsInvalidDomain(t *testing.T) {
	service := NewInstanceAuthPolicyService(&policyStore{values: map[string]string{}})

	_, err := service.Set(context.Background(), InstanceAuthPolicy{
		RegistrationMode:           RegistrationOpen,
		AllowedRegistrationDomains: []string{"https://example.com"},
	}, 0)
	if !errors.Is(err, ErrInvalidDomain) {
		t.Fatalf("expected ErrInvalidDomain, got %v", err)
	}
}

func TestSetNormalizesAndPersists(t *testing.T) {
	store := &policyStore{values: map[string]string{}}
	service := NewInstanceAuthPolicyService(store)

	saved, err := service.Set(context.Background(), InstanceAuthPolicy{
		RegistrationMode:           " OPEN ",
		AllowedRegistrationDomains: []string{"@Example.COM", "example.com", "sub.example.org"},
		GoogleAllowedHD:            []string{"Example.com"},
		GitHubAllowedOrgs:          []string{"Acme", "acme"},
		PasswordSignIn:             true,
	}, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if saved.RegistrationMode != RegistrationOpen {
		t.Fatalf("expected normalized mode open, got %q", saved.RegistrationMode)
	}
	if len(saved.AllowedRegistrationDomains) != 2 {
		t.Fatalf("expected duplicates removed, got %v", saved.AllowedRegistrationDomains)
	}
	if len(saved.GitHubAllowedOrgs) != 1 || saved.GitHubAllowedOrgs[0] != "acme" {
		t.Fatalf("expected lowercased org, got %v", saved.GitHubAllowedOrgs)
	}

	reloaded, err := service.Get(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reloaded.GoogleAllowedHD) != 1 || reloaded.GoogleAllowedHD[0] != "example.com" {
		t.Fatalf("expected persisted Google domain, got %v", reloaded.GoogleAllowedHD)
	}
}

func TestEmailDomainAllowedMatchesSubdomains(t *testing.T) {
	policy := InstanceAuthPolicy{AllowedRegistrationDomains: []string{"example.com"}}

	if !policy.EmailDomainAllowed("alice@example.com") {
		t.Fatal("the exact domain should be allowed")
	}
	if !policy.EmailDomainAllowed("alice@eng.example.com") {
		t.Fatal("a subdomain should be allowed")
	}
	if policy.EmailDomainAllowed("alice@notexample.com") {
		t.Fatal("a lookalike domain must not be allowed")
	}
	if policy.EmailDomainAllowed("alice@example.com.evil.test") {
		t.Fatal("a suffix that is not a subdomain must not be allowed")
	}
}

func TestGoogleHDAllowed(t *testing.T) {
	policy := InstanceAuthPolicy{GoogleAllowedHD: []string{"example.com"}}

	if !policy.GoogleHDAllowed("Example.com") {
		t.Fatal("the configured workspace should be allowed")
	}
	if policy.GoogleHDAllowed("") {
		t.Fatal("a consumer account has no hosted domain and must be refused")
	}
	if policy.GoogleHDAllowed("other.com") {
		t.Fatal("a different workspace must be refused")
	}
}

func TestGitHubOrgAllowed(t *testing.T) {
	policy := InstanceAuthPolicy{GitHubAllowedOrgs: []string{"acme"}}

	if !policy.GitHubOrgAllowed([]string{"other", "Acme"}) {
		t.Fatal("a matching organisation should be allowed")
	}
	if policy.GitHubOrgAllowed([]string{"other"}) {
		t.Fatal("a non-member must be refused")
	}
	if policy.GitHubOrgAllowed(nil) {
		t.Fatal("no organisations must be refused when a list is configured")
	}
}

func TestNewAccountsAllowedByMode(t *testing.T) {
	cases := map[string]bool{
		RegistrationOpen:       true,
		RegistrationInviteOnly: false,
		RegistrationClosed:     false,
		"":                     true,
	}

	for mode, expected := range cases {
		policy := InstanceAuthPolicy{RegistrationMode: mode}
		if policy.NewAccountsAllowed() != expected {
			t.Fatalf("mode %q: expected %v", mode, expected)
		}
	}
}

func TestRegistrationAllowedHonoursInviteOnly(t *testing.T) {
	cases := []struct {
		mode      string
		hasInvite bool
		want      bool
	}{
		{RegistrationOpen, false, true},
		{RegistrationOpen, true, true},
		{RegistrationInviteOnly, false, false},
		{RegistrationInviteOnly, true, true},
		{RegistrationClosed, false, false},
		{RegistrationClosed, true, false},
	}
	for _, c := range cases {
		policy := InstanceAuthPolicy{RegistrationMode: c.mode}
		if got := policy.RegistrationAllowed(c.hasInvite); got != c.want {
			t.Fatalf("mode %q invite=%v: got %v want %v", c.mode, c.hasInvite, got, c.want)
		}
	}
}

func TestSetRefusesAStaleUpdatedAt(t *testing.T) {
	store := &policyStore{values: map[string]string{}}
	service := NewInstanceAuthPolicyService(store)

	first, err := service.Set(context.Background(), InstanceAuthPolicy{RegistrationMode: RegistrationOpen}, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := service.Set(context.Background(), InstanceAuthPolicy{RegistrationMode: RegistrationClosed}, first.UpdatedAt); err != nil {
		t.Fatalf("a matching updated_at must save: %v", err)
	}

	if _, err := service.Set(context.Background(), InstanceAuthPolicy{RegistrationMode: RegistrationOpen}, first.UpdatedAt); !errors.Is(err, ErrPolicyChanged) {
		t.Fatalf("expected ErrPolicyChanged, got %v", err)
	}
}
