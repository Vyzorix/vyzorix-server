package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// TestMFAMethodPersistedAndReported guards the factor-method seam: the column
// defaults to totp, activation records it, and disabling clears it so status
// never claims a method for an account with no second factor.
func TestMFAMethodPersistedAndReported(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()

	for _, m := range migrations {
		applyTx(t, db, m)
	}

	ctx := context.Background()
	repo := NewUserRepository(db)

	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, email, name, password_hash, mfa_enabled, email_verified, instance_role, created_at, updated_at)
		 VALUES ('u1','a@b.test','A','x',0,1,'none',1,1)`); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	detail, err := repo.GetMFAStatusDetail(ctx, "u1")
	if err != nil {
		t.Fatalf("status before enrollment: %v", err)
	}
	if detail.Enabled {
		t.Fatal("new user reported as MFA-enabled")
	}
	if detail.Method != "totp" {
		t.Fatalf("default method = %q, want totp", detail.Method)
	}

	now := time.Now()
	if err := repo.ActivateMFA(ctx, "u1", "SECRET", "MAC", []string{"HASH"}, now, now); err != nil {
		t.Fatalf("ActivateMFA: %v", err)
	}
	detail, err = repo.GetMFAStatusDetail(ctx, "u1")
	if err != nil {
		t.Fatalf("status after enrollment: %v", err)
	}
	if !detail.Enabled || detail.Method != "totp" {
		t.Fatalf("enabled=%v method=%q, want enabled totp", detail.Enabled, detail.Method)
	}

	if err := repo.DisableMFA(ctx, "u1"); err != nil {
		t.Fatalf("DisableMFA: %v", err)
	}
	detail, err = repo.GetMFAStatusDetail(ctx, "u1")
	if err != nil {
		t.Fatalf("status after disable: %v", err)
	}
	if detail.Enabled || detail.Method != "" {
		t.Fatalf("enabled=%v method=%q, want disabled with no method", detail.Enabled, detail.Method)
	}
}
