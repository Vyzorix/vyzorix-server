package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/oidc"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

type oidcUserRepo struct {
	user.Repository
	byID    map[string]*user.User
	byEmail map[string]*user.User
	created []*user.User
}

func (r *oidcUserRepo) FindByID(_ context.Context, id string) (*user.User, error) {
	if existing, ok := r.byID[id]; ok {
		return existing, nil
	}

	return nil, user.ErrNotFound
}

func (r *oidcUserRepo) FindByEmail(_ context.Context, email string) (*user.User, error) {
	if existing, ok := r.byEmail[email]; ok {
		return existing, nil
	}

	return nil, user.ErrNotFound
}

func (r *oidcUserRepo) Create(_ context.Context, created *user.User) error {
	if r.byID == nil {
		r.byID = map[string]*user.User{}
	}
	if r.byEmail == nil {
		r.byEmail = map[string]*user.User{}
	}
	r.byID[created.ID] = created
	r.byEmail[created.Email] = created
	r.created = append(r.created, created)

	return nil
}

type oidcIdentityRepo struct {
	oidc.Repository
	identities map[string]string
}

func (r *oidcIdentityRepo) FindIdentity(_ context.Context, issuer, subject string) (string, error) {
	if userID, ok := r.identities[issuer+"|"+subject]; ok {
		return userID, nil
	}

	return "", oidc.ErrNotFound
}

func (r *oidcIdentityRepo) SaveIdentity(_ context.Context, issuer, subject, userID, _ string) error {
	if r.identities == nil {
		r.identities = map[string]string{}
	}
	r.identities[issuer+"|"+subject] = userID

	return nil
}

func newOIDCAuthService(t *testing.T) (*AuthService, *oidcUserRepo, *oidcIdentityRepo) {
	t.Helper()

	users := &oidcUserRepo{}
	identities := &oidcIdentityRepo{}
	service := NewAuthService(users, nil, nil, nil, nil, time.Hour)
	service.SetOIDCRepository(identities)

	return service, users, identities
}

func TestFindOrCreateOIDCUserRefusesWhenProvisioningIsOff(t *testing.T) {
	service, users, _ := newOIDCAuthService(t)

	_, err := service.FindOrCreateOIDCUser(context.Background(), "https://idp.example", "subject-1", "person@example.com", "Person", false)
	if !errors.Is(err, ErrOIDCAccountNotFound) {
		t.Fatalf("expected ErrOIDCAccountNotFound, got %v", err)
	}
	if len(users.created) != 0 {
		t.Fatal("no account must be created when provisioning is off")
	}
}

func TestFindOrCreateOIDCUserCreatesAndLinks(t *testing.T) {
	service, users, identities := newOIDCAuthService(t)

	result, err := service.FindOrCreateOIDCUser(context.Background(), "https://idp.example", "subject-1", "person@example.com", "Person", true)
	if err != nil {
		t.Fatalf("FindOrCreateOIDCUser: %v", err)
	}
	if !result.IsNew || result.User.Email != "person@example.com" || !result.User.EmailVerified {
		t.Fatalf("unexpected result: %+v", result)
	}
	if identities.identities["https://idp.example|subject-1"] != result.User.ID {
		t.Fatal("expected the identity to be linked")
	}

	again, err := service.FindOrCreateOIDCUser(context.Background(), "https://idp.example", "subject-1", "person@example.com", "Person", false)
	if err != nil {
		t.Fatalf("second FindOrCreateOIDCUser: %v", err)
	}
	if again.IsNew || again.User.ID != result.User.ID {
		t.Fatalf("expected the existing account, got %+v", again)
	}
	if len(users.created) != 1 {
		t.Fatalf("created = %d, want 1", len(users.created))
	}
}

func TestFindOrCreateOIDCUserLinksAnExistingEmail(t *testing.T) {
	service, users, identities := newOIDCAuthService(t)
	existing := &user.User{ID: "user-1", Email: "person@example.com", Name: "Person"}
	users.byEmail = map[string]*user.User{existing.Email: existing}
	users.byID = map[string]*user.User{existing.ID: existing}

	result, err := service.FindOrCreateOIDCUser(context.Background(), "https://idp.example", "subject-1", "person@example.com", "Person", false)
	if err != nil {
		t.Fatalf("FindOrCreateOIDCUser: %v", err)
	}
	if result.IsNew || result.User.ID != "user-1" {
		t.Fatalf("expected the existing account, got %+v", result)
	}
	if identities.identities["https://idp.example|subject-1"] != "user-1" {
		t.Fatal("expected the identity to be linked to the existing account")
	}
	if len(users.created) != 0 {
		t.Fatal("an existing email must not create a second account")
	}
}
