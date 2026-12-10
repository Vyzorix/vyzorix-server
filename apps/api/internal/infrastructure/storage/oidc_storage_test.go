package storage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/oidc"
)

func newOIDCTestRepo(t *testing.T) (*OIDCRepository, *SQLite) {
	t.Helper()

	s, err := Open(DefaultConfig(t.TempDir() + "/oidc_test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	return NewOIDCRepository(s.DB(), "test-session-secret"), s
}

func TestOIDCConfigSecretIsEncryptedAtRest(t *testing.T) {
	repo, s := newOIDCTestRepo(t)
	ctx := context.Background()

	if err := repo.SaveConfig(ctx, &oidc.Config{
		OrganizationID: "org-1",
		Issuer:         "https://idp.example",
		ClientID:       "client-1",
		ClientSecret:   "super-secret",
		Scopes:         []string{"openid", "email"},
		DefaultRole:    "viewer",
		Enabled:        true,
		ButtonLabel:    "Continue with SSO",
		UpdatedAt:      time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	var stored string
	if err := s.DB().QueryRowContext(ctx,
		`SELECT client_secret FROM organization_oidc_configs WHERE organization_id = 'org-1'`).Scan(&stored); err != nil {
		t.Fatalf("read raw secret: %v", err)
	}
	if stored == "super-secret" || stored == "" {
		t.Fatalf("the secret must be encrypted at rest, got %q", stored)
	}

	loaded, err := repo.GetConfig(ctx, "org-1")
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if loaded.ClientSecret != "super-secret" {
		t.Fatalf("secret = %q, want the decrypted value", loaded.ClientSecret)
	}
}

func TestOIDCConfigDelete(t *testing.T) {
	repo, _ := newOIDCTestRepo(t)
	ctx := context.Background()

	if err := repo.SaveConfig(ctx, &oidc.Config{OrganizationID: "org-1", Issuer: "https://idp.example"}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if err := repo.DeleteConfig(ctx, "org-1"); err != nil {
		t.Fatalf("DeleteConfig: %v", err)
	}
	if _, err := repo.GetConfig(ctx, "org-1"); !errors.Is(err, oidc.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestOIDCLoginStateIsOneTimeAndExpires(t *testing.T) {
	repo, _ := newOIDCTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	state := &oidc.LoginState{
		State:          "state-1",
		OrganizationID: "org-1",
		Nonce:          "nonce-1",
		CodeVerifier:   "verifier-1",
		RedirectURL:    "https://console.example/app/devices",
		ExpiresAt:      now.Add(time.Minute).UnixMilli(),
		CreatedAt:      now.UnixMilli(),
	}
	if err := repo.CreateLoginState(ctx, state); err != nil {
		t.Fatalf("CreateLoginState: %v", err)
	}

	consumed, err := repo.ConsumeLoginState(ctx, "state-1")
	if err != nil {
		t.Fatalf("ConsumeLoginState: %v", err)
	}
	if consumed.Nonce != "nonce-1" || consumed.CodeVerifier != "verifier-1" {
		t.Fatalf("unexpected state: %+v", consumed)
	}
	if _, err := repo.ConsumeLoginState(ctx, "state-1"); !errors.Is(err, oidc.ErrNotFound) {
		t.Fatalf("a state must be consumable once, got %v", err)
	}

	expired := &oidc.LoginState{
		State:          "state-2",
		OrganizationID: "org-1",
		Nonce:          "nonce-2",
		CodeVerifier:   "verifier-2",
		ExpiresAt:      now.Add(-time.Minute).UnixMilli(),
		CreatedAt:      now.Add(-2 * time.Minute).UnixMilli(),
	}
	if err := repo.CreateLoginState(ctx, expired); err != nil {
		t.Fatalf("CreateLoginState expired: %v", err)
	}
	if _, err := repo.ConsumeLoginState(ctx, "state-2"); !errors.Is(err, oidc.ErrNotFound) {
		t.Fatalf("expected an expired state to fail, got %v", err)
	}
}

func TestOIDCIdentityRoundTrip(t *testing.T) {
	repo, s := newOIDCTestRepo(t)
	ctx := context.Background()

	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO users (id, email, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"user-1", "person@example.com", "Person", time.Now().UnixMilli(), time.Now().UnixMilli()); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	if err := repo.SaveIdentity(ctx, "https://idp.example", "subject-1", "user-1", "person@example.com"); err != nil {
		t.Fatalf("SaveIdentity: %v", err)
	}
	userID, err := repo.FindIdentity(ctx, "https://idp.example", "subject-1")
	if err != nil {
		t.Fatalf("FindIdentity: %v", err)
	}
	if userID != "user-1" {
		t.Fatalf("userID = %q, want user-1", userID)
	}
	if _, err := repo.FindIdentity(ctx, "https://idp.example", "unknown"); !errors.Is(err, oidc.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
