package storage

import (
	"context"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
)

// TestSessionImpersonationRoundTrip pins the columns the banner and the audit
// trail depend on: the acting administrator and the reason survive a write/read,
// and a normal session keeps both empty.
func TestSessionImpersonationRoundTrip(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewSessionRepository(db)
	now := time.Now()

	impersonating := &session.Session{
		ID:                  "sess-imp",
		UserID:              "subject-1",
		CreatedAt:           now,
		ExpiresAt:           now.Add(10 * time.Minute),
		SigningKey:          "key-1",
		ImpersonatedBy:      "actor-1",
		ImpersonationReason: "investigating ticket 42",
	}
	if err := repo.Create(ctx, impersonating); err != nil {
		t.Fatalf("create impersonation session: %v", err)
	}

	got, err := repo.FindByID(ctx, "sess-imp")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.ImpersonatedBy != "actor-1" || got.ImpersonationReason != "investigating ticket 42" {
		t.Fatalf("markers = %q/%q, want actor-1/ticket 42", got.ImpersonatedBy, got.ImpersonationReason)
	}
	if got.ExpiresAt.UnixMilli() != impersonating.ExpiresAt.UnixMilli() {
		t.Fatalf("expiry = %s, want %s", got.ExpiresAt, impersonating.ExpiresAt)
	}

	normal := &session.Session{
		ID: "sess-normal", UserID: "user-1", CreatedAt: now, ExpiresAt: now.Add(time.Hour), SigningKey: "key-2",
	}
	if err := repo.Create(ctx, normal); err != nil {
		t.Fatalf("create normal session: %v", err)
	}
	got, err = repo.FindByID(ctx, "sess-normal")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.ImpersonatedBy != "" || got.ImpersonationReason != "" {
		t.Fatalf("a normal session carries markers: %q/%q", got.ImpersonatedBy, got.ImpersonationReason)
	}
}
