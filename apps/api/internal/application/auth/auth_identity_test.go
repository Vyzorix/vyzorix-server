package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// identityRepo is a minimal user repository for the identity methods under
// test. It embeds the interface so any unexpected call panics.
type identityRepo struct {
	user.Repository
	byID      map[string]*user.User
	github    map[string]string
	google    map[string]string
	passwords map[string]string
}

func (r *identityRepo) FindByID(_ context.Context, id string) (*user.User, error) {
	if account, ok := r.byID[id]; ok {
		return account, nil
	}

	return nil, user.ErrNotFound
}

func (r *identityRepo) FindByGitHubID(_ context.Context, id string) (*user.User, error) {
	if accountID, ok := r.github[id]; ok {
		return r.byID[accountID], nil
	}

	return nil, user.ErrNotFound
}

func (r *identityRepo) FindByGoogleID(_ context.Context, id string) (*user.User, error) {
	if accountID, ok := r.google[id]; ok {
		return r.byID[accountID], nil
	}

	return nil, user.ErrNotFound
}

func (r *identityRepo) UpdateGitHubID(_ context.Context, id, githubID string) error {
	if previous := r.byID[id].GitHubID; previous != "" {
		delete(r.github, previous)
	}

	r.byID[id].GitHubID = githubID
	if githubID != "" {
		r.github[githubID] = id
	}

	return nil
}

func (r *identityRepo) UpdateGoogleID(_ context.Context, id, googleID string) error {
	if previous := r.byID[id].GoogleID; previous != "" {
		delete(r.google, previous)
	}

	r.byID[id].GoogleID = googleID
	if googleID != "" {
		r.google[googleID] = id
	}

	return nil
}

func (r *identityRepo) UpdatePassword(_ context.Context, id, hash string) error {
	r.byID[id].PasswordHash = hash
	r.passwords[id] = hash

	return nil
}

type identityHasher struct{}

func (identityHasher) Hash(password string) (string, error) { return "hash:" + password, nil }

func (identityHasher) Verify(password, hash string) error {
	if hash == "hash:"+password {
		return nil
	}

	return errors.New("password does not match")
}

func newIdentityService(repo *identityRepo) *AuthService {
	return NewAuthService(repo, nil, nil, nil, identityHasher{}, time.Hour)
}

// identitySessionRepo records the revocation a password change must trigger.
type identitySessionRepo struct {
	session.Repository
	revoked []string
}

func (r *identitySessionRepo) RevokeAllUserSessions(_ context.Context, userID string) error {
	r.revoked = append(r.revoked, userID)

	return nil
}

func newIdentityServiceWithSessions(repo *identityRepo) (*identitySessionRepo, *AuthService) {
	sessions := &identitySessionRepo{}

	return sessions, NewAuthService(repo, sessions, nil, nil, identityHasher{}, time.Hour)
}

func identityFixture() (*identityRepo, *AuthService) {
	repo := &identityRepo{
		byID: map[string]*user.User{
			"u1": {ID: "u1", Email: "alice@example.com"},
			"u2": {ID: "u2", Email: "bob@example.com", GitHubID: "gh_2"},
		},
		github:    map[string]string{"gh_2": "u2"},
		google:    map[string]string{},
		passwords: map[string]string{},
	}

	return repo, newIdentityService(repo)
}

func TestLinkProviderRequiresMatchingEmail(t *testing.T) {
	repo, service := identityFixture()

	err := service.LinkProvider(context.Background(), "u1", "github", "gh_1", "other@example.com")
	if !errors.Is(err, ErrProviderEmailMismatch) {
		t.Fatalf("expected ErrProviderEmailMismatch, got %v", err)
	}
	if repo.byID["u1"].GitHubID != "" {
		t.Fatal("a mismatched email must not link the identity")
	}
}

func TestLinkProviderRejectsIdentityOwnedByAnotherAccount(t *testing.T) {
	_, service := identityFixture()

	err := service.LinkProvider(context.Background(), "u1", "github", "gh_2", "alice@example.com")
	if !errors.Is(err, ErrProviderAlreadyLinked) {
		t.Fatalf("expected ErrProviderAlreadyLinked, got %v", err)
	}
}

func TestLinkProviderLinksGitHub(t *testing.T) {
	repo, service := identityFixture()

	if err := service.LinkProvider(context.Background(), "u1", "github", "gh_1", "Alice@Example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.byID["u1"].GitHubID != "gh_1" {
		t.Fatalf("expected GitHubID gh_1, got %q", repo.byID["u1"].GitHubID)
	}
}

func TestLinkProviderIsIdempotent(t *testing.T) {
	repo, service := identityFixture()
	repo.byID["u1"].GitHubID = "gh_1"
	repo.github["gh_1"] = "u1"

	if err := service.LinkProvider(context.Background(), "u1", "github", "gh_1", "alice@example.com"); err != nil {
		t.Fatalf("re-linking the same identity should succeed: %v", err)
	}
}

func TestUnlinkProviderRefusesLastMethod(t *testing.T) {
	repo, service := identityFixture()
	repo.byID["u1"].GitHubID = "gh_1"
	repo.github["gh_1"] = "u1"

	err := service.UnlinkProvider(context.Background(), "u1", "github")
	if !errors.Is(err, ErrLastSignInMethod) {
		t.Fatalf("expected ErrLastSignInMethod, got %v", err)
	}
	if repo.byID["u1"].GitHubID != "gh_1" {
		t.Fatal("the last sign-in method must not be removed")
	}
}

func TestUnlinkProviderAllowsWhenPasswordExists(t *testing.T) {
	repo, service := identityFixture()
	repo.byID["u1"].GitHubID = "gh_1"
	repo.byID["u1"].PasswordHash = "hash:secret"
	repo.github["gh_1"] = "u1"

	if err := service.UnlinkProvider(context.Background(), "u1", "github"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.byID["u1"].GitHubID != "" {
		t.Fatal("the identity should be removed")
	}
}

func TestUnlinkProviderIsNoOpWhenNotConnected(t *testing.T) {
	repo, service := identityFixture()

	if err := service.UnlinkProvider(context.Background(), "u1", "google"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.byID["u1"].GoogleID != "" {
		t.Fatal("nothing should have been written")
	}
}

func TestSetPasswordFirstSetNeedsNoCurrentPassword(t *testing.T) {
	repo, _ := identityFixture()
	sessions, service := newIdentityServiceWithSessions(repo)

	if err := service.SetPassword(context.Background(), "u1", "", "Str0ng!Pass"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.passwords["u1"] != "hash:Str0ng!Pass" {
		t.Fatalf("expected the password to be stored, got %q", repo.passwords["u1"])
	}
	if len(sessions.revoked) != 0 {
		t.Fatal("setting a first password must not sign the user out")
	}
}

func TestSetPasswordChangeRequiresCurrentPassword(t *testing.T) {
	repo, _ := identityFixture()
	repo.byID["u1"].PasswordHash = "hash:Old!Pass1"
	sessions, service := newIdentityServiceWithSessions(repo)

	err := service.SetPassword(context.Background(), "u1", "wrong", "Str0ng!Pass")
	if !errors.Is(err, application.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
	if len(sessions.revoked) != 0 {
		t.Fatal("a failed change must not revoke sessions")
	}

	if err := service.SetPassword(context.Background(), "u1", "Old!Pass1", "Str0ng!Pass"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.passwords["u1"] != "hash:Str0ng!Pass" {
		t.Fatalf("expected the new password to be stored, got %q", repo.passwords["u1"])
	}
	if len(sessions.revoked) != 1 || sessions.revoked[0] != "u1" {
		t.Fatalf("a password change must revoke sessions, got %v", sessions.revoked)
	}
}

func TestSetPasswordRejectsWeakPassword(t *testing.T) {
	_, service := identityFixture()

	err := service.SetPassword(context.Background(), "u1", "", "short")
	if !errors.Is(err, application.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}
