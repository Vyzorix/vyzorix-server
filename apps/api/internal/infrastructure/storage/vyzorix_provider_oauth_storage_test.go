package storage

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	mig "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage/migrations"
)

// newProviderOAuthTestDB applies the real migration chain, so the OAuth columns
// and the two supporting tables are the ones a deployment gets.
func newProviderOAuthTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := mig.Run(db); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	return db
}

func TestProviderConnectionRepositoryRoundTripsOAuthLink(t *testing.T) {
	db := newProviderOAuthTestDB(t)
	repo := NewProviderConnectionRepository(db)
	ctx := context.Background()
	expires := time.UnixMilli(1_800_000_000_000)

	connection := &notification.ProviderConnection{
		ID: "pc-1", OrgID: "org-1", UserID: "u1", Provider: notification.ProviderPagerDuty,
		Label: "Alice (acme)", AuthKind: notification.AuthKindOAuth,
		AccessToken: "at-1", RefreshToken: "rt-1", TokenExpiresAt: expires,
		AccountID: "acme", AccountName: "acme", AccountSubdomain: "acme",
		UserEmail: "alice@acme.test", ServiceID: "P-SVC", ServiceName: "Platform",
		CreatedAt: time.UnixMilli(1_700_000_000_000), UpdatedAt: time.UnixMilli(1_700_000_000_000),
	}
	if err := repo.Save(ctx, connection); err != nil {
		t.Fatalf("Save: %v", err)
	}

	stored, err := repo.Get(ctx, "org-1", "u1", notification.ProviderPagerDuty)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !stored.UsesOAuth() || !stored.Ready() {
		t.Fatalf("stored = %+v", stored)
	}
	if stored.AccessToken != "at-1" || stored.RefreshToken != "rt-1" || !stored.TokenExpiresAt.Equal(expires) {
		t.Fatalf("tokens = %+v", stored)
	}
	if stored.AccountSubdomain != "acme" || stored.ServiceID != "P-SVC" || stored.ServiceName != "Platform" {
		t.Fatalf("account/service = %+v", stored)
	}

	// A key-based connection keeps auth_kind=key and is ready on the secret alone.
	keyConnection := &notification.ProviderConnection{
		ID: "pc-2", OrgID: "org-1", UserID: "u2", Provider: notification.ProviderOpsgenie,
		Label: "Bob", AuthKind: notification.AuthKindKey, Secret: "genie-key",
		CreatedAt: time.UnixMilli(1_700_000_000_000), UpdatedAt: time.UnixMilli(1_700_000_000_000),
	}
	if err := repo.Save(ctx, keyConnection); err != nil {
		t.Fatalf("Save key: %v", err)
	}
	stored, err = repo.Get(ctx, "org-1", "u2", notification.ProviderOpsgenie)
	if err != nil {
		t.Fatalf("Get key: %v", err)
	}
	if stored.UsesOAuth() || !stored.Ready() || stored.Secret != "genie-key" || !stored.TokenExpiresAt.IsZero() {
		t.Fatalf("key connection = %+v", stored)
	}
}

func TestProviderOAuthStateRepositoryConsumesOnce(t *testing.T) {
	db := newProviderOAuthTestDB(t)
	repo := NewProviderOAuthStateRepository(db)
	ctx := context.Background()
	now := time.Now()

	attempt := &notification.ProviderOAuthState{
		State: "state-1", OrgID: "org-1", UserID: "u1", CodeVerifier: "verifier-1",
		RedirectURL: "https://console.example/profile/notifications/pagerduty",
		CreatedAt:   now, ExpiresAt: now.Add(10 * time.Minute),
	}
	if err := repo.Create(ctx, attempt); err != nil {
		t.Fatalf("Create: %v", err)
	}
	consumed, err := repo.Consume(ctx, "state-1")
	if err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if consumed.CodeVerifier != "verifier-1" || consumed.OrgID != "org-1" || consumed.UserID != "u1" {
		t.Fatalf("consumed = %+v", consumed)
	}
	if _, err := repo.Consume(ctx, "state-1"); !errors.Is(err, notification.ErrProviderOAuthStateInvalid) {
		t.Fatalf("second Consume err = %v, want ErrProviderOAuthStateInvalid", err)
	}

	expired := &notification.ProviderOAuthState{
		State: "state-2", OrgID: "org-1", UserID: "u1", CodeVerifier: "verifier-2",
		CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(-time.Minute),
	}
	if err := repo.Create(ctx, expired); err != nil {
		t.Fatalf("Create expired: %v", err)
	}
	if _, err := repo.Consume(ctx, "state-2"); !errors.Is(err, notification.ErrProviderOAuthStateInvalid) {
		t.Fatalf("expired Consume err = %v", err)
	}
}

func TestPagerDutyIncidentRepositoryMapsDedupKeys(t *testing.T) {
	db := newProviderOAuthTestDB(t)
	repo := NewPagerDutyIncidentRepository(db)
	ctx := context.Background()

	if err := repo.Remember(ctx, "org-1", "rule-1:platform:u1", "PINC-1"); err != nil {
		t.Fatalf("Remember: %v", err)
	}
	incidentID, ok, err := repo.Lookup(ctx, "org-1", "rule-1:platform:u1")
	if err != nil || !ok || incidentID != "PINC-1" {
		t.Fatalf("Lookup = %q ok=%v err=%v", incidentID, ok, err)
	}
	if _, ok, err := repo.Lookup(ctx, "org-1", "unknown"); err != nil || ok {
		t.Fatalf("unknown Lookup ok=%v err=%v", ok, err)
	}

	if err := repo.Forget(ctx, "org-1", "rule-1:platform:u1"); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	if _, ok, err := repo.Lookup(ctx, "org-1", "rule-1:platform:u1"); err != nil || ok {
		t.Fatalf("after Forget ok=%v err=%v", ok, err)
	}
}
