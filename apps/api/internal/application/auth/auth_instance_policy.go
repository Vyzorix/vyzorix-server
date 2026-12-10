package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"
)

// instanceAuthPolicyKey is the row in the generic settings table that holds the
// deployment-wide authentication policy. The table already exists everywhere,
// so the policy needs no migration.
const instanceAuthPolicyKey = "auth.instance_policy"

// Registration modes.
const (
	RegistrationOpen       = "open"
	RegistrationInviteOnly = "invite_only"
	RegistrationClosed     = "closed"
)

var (
	ErrInvalidRegistrationMode = errors.New("registration mode must be open, invite_only or closed")
	ErrInvalidDomain           = errors.New("enter a hostname such as example.com")
	ErrInvalidGitHubOrg        = errors.New("enter a GitHub organisation login such as acme")
	// ErrPolicyChanged means another administrator saved the policy after this
	// caller loaded it. Rejecting the write keeps one stale tab from silently
	// reverting a change it never saw.
	ErrPolicyChanged = errors.New("the sign-in policy changed since it was loaded; reload and try again")
)

var hostnamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
var githubOrgPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,37}[a-z0-9])?$`)

// InstanceAuthPolicy is the deployment-wide authentication policy. Each field
// is enforced by the path that implements it; a value that were only displayed
// would be a lie to the administrator.
type InstanceAuthPolicy struct {
	RegistrationMode           string   `json:"registration_mode"`
	AllowedRegistrationDomains []string `json:"allowed_registration_domains"`
	GoogleAllowedHD            []string `json:"google_allowed_hd"`
	GitHubAllowedOrgs          []string `json:"github_allowed_orgs"`
	UpdatedAt                  int64    `json:"updated_at"`
	PasswordSignIn             bool     `json:"password_sign_in"`
}

// DefaultInstanceAuthPolicy is what a deployment that never opened the
// authentication settings behaves like: open registration, every method on,
// no domain or organisation restriction.
func DefaultInstanceAuthPolicy() InstanceAuthPolicy {
	return InstanceAuthPolicy{
		RegistrationMode: RegistrationOpen,
		PasswordSignIn:   true,
	}
}

// SettingStore is the narrow slice of the settings repository the policy needs.
type SettingStore interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

// InstanceAuthPolicyService reads and writes the deployment-wide policy.
type InstanceAuthPolicyService struct {
	store SettingStore
}

// NewInstanceAuthPolicyService creates the policy service. A nil store yields a
// service that always reports the defaults, which keeps handlers built without
// storage (tests, partial wiring) working.
func NewInstanceAuthPolicyService(store SettingStore) *InstanceAuthPolicyService {
	return &InstanceAuthPolicyService{store: store}
}

// Get returns the current policy, or the defaults when none has been saved.
func (s *InstanceAuthPolicyService) Get(ctx context.Context) (InstanceAuthPolicy, error) {
	if s == nil || s.store == nil {
		return DefaultInstanceAuthPolicy(), nil
	}

	raw, err := s.store.GetSetting(ctx, instanceAuthPolicyKey)
	if err != nil {
		return InstanceAuthPolicy{}, err
	}
	if raw == "" {
		return DefaultInstanceAuthPolicy(), nil
	}

	policy := DefaultInstanceAuthPolicy()
	if err := json.Unmarshal([]byte(raw), &policy); err != nil {
		// A corrupt row must not lock the deployment out. The defaults are the
		// behaviour of a deployment that never set a policy, so fall back to them.
		slog.Default().Warn("instance auth policy is not valid JSON; using defaults", "error", err)
		return DefaultInstanceAuthPolicy(), nil
	}
	if policy.RegistrationMode == "" {
		policy.RegistrationMode = RegistrationOpen
	}

	return policy, nil
}

// Set replaces the policy after validating every field.
//
// expectedUpdatedAt is the updated_at the caller loaded. A non-zero value that no
// longer matches the stored policy means another administrator saved in between,
// and the write is refused rather than silently reverting their change. Zero means
// "no expectation" (a client that never loaded the policy).
func (s *InstanceAuthPolicyService) Set(ctx context.Context, next InstanceAuthPolicy, expectedUpdatedAt int64) (InstanceAuthPolicy, error) {
	previous := DefaultInstanceAuthPolicy()
	if s != nil && s.store != nil {
		stored, err := s.Get(ctx)
		if err != nil {
			return InstanceAuthPolicy{}, err
		}
		previous = stored
	}
	if expectedUpdatedAt > 0 && previous.UpdatedAt != expectedUpdatedAt {
		return InstanceAuthPolicy{}, ErrPolicyChanged
	}

	mode := strings.ToLower(strings.TrimSpace(next.RegistrationMode))
	if mode == "" {
		mode = RegistrationOpen
	}

	switch mode {
	case RegistrationOpen, RegistrationInviteOnly, RegistrationClosed:
	default:
		return InstanceAuthPolicy{}, ErrInvalidRegistrationMode
	}

	domains, err := normalizeDomains(next.AllowedRegistrationDomains)
	if err != nil {
		return InstanceAuthPolicy{}, err
	}
	hd, err := normalizeDomains(next.GoogleAllowedHD)
	if err != nil {
		return InstanceAuthPolicy{}, err
	}
	orgs, err := normalizeGitHubOrgs(next.GitHubAllowedOrgs)
	if err != nil {
		return InstanceAuthPolicy{}, err
	}

	next.RegistrationMode = mode
	next.AllowedRegistrationDomains = domains
	next.GoogleAllowedHD = hd
	next.GitHubAllowedOrgs = orgs
	// updated_at is the optimistic-concurrency token, so it must change on every
	// save even when two saves land in the same millisecond.
	next.UpdatedAt = time.Now().UTC().UnixMilli()
	if next.UpdatedAt <= previous.UpdatedAt {
		next.UpdatedAt = previous.UpdatedAt + 1
	}

	if s == nil || s.store == nil {
		return next, nil
	}

	encoded, err := json.Marshal(next)
	if err != nil {
		return InstanceAuthPolicy{}, err
	}
	if err := s.store.SetSetting(ctx, instanceAuthPolicyKey, string(encoded)); err != nil {
		return InstanceAuthPolicy{}, err
	}

	return next, nil
}

// RegistrationModeValue is the mode with the empty value resolved to open.
func (p InstanceAuthPolicy) RegistrationModeValue() string {
	if p.RegistrationMode == "" {
		return RegistrationOpen
	}

	return p.RegistrationMode
}

// NewAccountsAllowed reports whether a brand-new account may be created without
// an invitation. Invite-only deployments allow registration only when the address
// holds a pending organisation invitation; callers that can check that use
// RegistrationAllowed instead.
func (p InstanceAuthPolicy) NewAccountsAllowed() bool {
	return p.RegistrationAllowed(false)
}

// RegistrationAllowed reports whether a brand-new account may be created. In
// invite-only mode the caller must prove a pending invitation exists for the
// address; open allows everyone and closed allows nobody.
func (p InstanceAuthPolicy) RegistrationAllowed(hasInvite bool) bool {
	switch p.RegistrationModeValue() {
	case RegistrationOpen:
		return true
	case RegistrationInviteOnly:
		return hasInvite
	default:
		return false
	}
}

// EmailDomainAllowed reports whether an email may create a new account. An
// empty allowlist allows every domain; a listed domain also covers its
// subdomains.
func (p InstanceAuthPolicy) EmailDomainAllowed(email string) bool {
	if len(p.AllowedRegistrationDomains) == 0 {
		return true
	}

	domain := emailDomain(email)
	for _, allowed := range p.AllowedRegistrationDomains {
		if domain == allowed || strings.HasSuffix(domain, "."+allowed) {
			return true
		}
	}

	return false
}

// GoogleHDAllowed reports whether a Google hosted domain may authenticate. An
// empty list allows any Google account; a non-empty list requires a Workspace
// account in one of the listed domains.
func (p InstanceAuthPolicy) GoogleHDAllowed(hd string) bool {
	if len(p.GoogleAllowedHD) == 0 {
		return true
	}

	hd = strings.ToLower(strings.TrimSpace(hd))
	for _, allowed := range p.GoogleAllowedHD {
		if hd == allowed {
			return true
		}
	}

	return false
}

// GitHubOrgAllowed reports whether the user's organisations include one of the
// allowed organisations. An empty list allows any GitHub account.
func (p InstanceAuthPolicy) GitHubOrgAllowed(orgs []string) bool {
	if len(p.GitHubAllowedOrgs) == 0 {
		return true
	}

	for _, org := range orgs {
		org = strings.ToLower(strings.TrimSpace(org))
		for _, allowed := range p.GitHubAllowedOrgs {
			if org == allowed {
				return true
			}
		}
	}

	return false
}

func emailDomain(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 0 || at == len(email)-1 {
		return ""
	}

	return strings.ToLower(strings.TrimSpace(email[at+1:]))
}

func normalizeDomains(values []string) ([]string, error) {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))

	for _, raw := range values {
		domain := strings.ToLower(strings.TrimSpace(raw))
		domain = strings.TrimPrefix(domain, "@")
		domain = strings.TrimSuffix(domain, ".")
		if domain == "" {
			continue
		}
		if !hostnamePattern.MatchString(domain) {
			return nil, fmt.Errorf("%w: %s", ErrInvalidDomain, raw)
		}
		if _, exists := seen[domain]; exists {
			continue
		}
		seen[domain] = struct{}{}
		out = append(out, domain)
	}

	return out, nil
}

func normalizeGitHubOrgs(values []string) ([]string, error) {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))

	for _, raw := range values {
		org := strings.ToLower(strings.TrimSpace(raw))
		if org == "" {
			continue
		}
		if !githubOrgPattern.MatchString(org) {
			return nil, fmt.Errorf("%w: %s", ErrInvalidGitHubOrg, raw)
		}
		if _, exists := seen[org]; exists {
			continue
		}
		seen[org] = struct{}{}
		out = append(out, org)
	}

	return out, nil
}
