package storage

import (
	"context"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	mig "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage/migrations"
)

func pendingRequest(id, orgID, userID string, at time.Time) *privacy.ErasureRequest {
	return &privacy.ErasureRequest{
		ID: id, OrgID: orgID, UserID: userID, Status: privacy.ErasurePending, RequestedAt: at,
	}
}

// TestErasureRepositoryAllowsOnePendingPerMember is the database half of the
// single-open-request rule: a read-then-write in the service cannot be atomic, so
// the index is what actually stops a duplicate.
func TestErasureRepositoryAllowsOnePendingPerMember(t *testing.T) {
	db := openRetentionTestDB(t)
	repo := NewPrivacyRepository(db)
	ctx := context.Background()
	now := time.Now()

	if err := repo.CreateErasure(ctx, pendingRequest("e1", "org-1", "u1", now)); err != nil {
		t.Fatalf("first request: %v", err)
	}
	if err := repo.CreateErasure(ctx, pendingRequest("e2", "org-1", "u1", now.Add(time.Second))); err == nil {
		t.Fatal("a second pending request for the same member must be refused")
	}
	// Another organisation is a different scope, and so is another member.
	if err := repo.CreateErasure(ctx, pendingRequest("e3", "org-2", "u1", now)); err != nil {
		t.Fatalf("another tenant must be allowed: %v", err)
	}
	if err := repo.CreateErasure(ctx, pendingRequest("e4", "org-1", "u2", now)); err != nil {
		t.Fatalf("another member must be allowed: %v", err)
	}

	// Once the open request is resolved, a new one is allowed.
	resolved, err := repo.ResolveErasure(ctx, "e1", "org-1", "admin-1", "rejected", "not needed", now)
	if err != nil || !resolved {
		t.Fatalf("ResolveErasure = (%v, %v)", resolved, err)
	}
	if err := repo.CreateErasure(ctx, pendingRequest("e5", "org-1", "u1", now.Add(time.Minute))); err != nil {
		t.Fatalf("a request after resolution must be allowed: %v", err)
	}
}

// TestErasurePendingMigrationClosesDuplicates proves the migration can run on a
// database that already has duplicate pending rows: the oldest wins and the rest
// are recorded as rejected, so the unique index builds.
func TestErasurePendingMigrationClosesDuplicates(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	now := time.Now()

	if _, err := db.ExecContext(ctx, `DROP INDEX IF EXISTS idx_privacy_erasure_pending`); err != nil {
		t.Fatalf("drop index: %v", err)
	}
	insert := func(id string, at time.Time) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `
INSERT INTO privacy_erasure_requests (id, org_id, user_id, reason, status, resolution, requested_at, processed_by, processed_at)
VALUES (?,?,?,?,'pending','',?,'',NULL)`,
			id, "org-1", "u1", "dupe", at.UnixMilli()); err != nil {
			t.Fatalf("seed %s: %v", id, err)
		}
	}
	insert("dupe-1", now.Add(-2*time.Minute))
	insert("dupe-2", now.Add(-time.Minute))
	insert("dupe-3", now)

	step, ok := mig.ByID("privacy_erasure_single_pending")
	if !ok {
		t.Fatal("privacy_erasure_single_pending step is missing")
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := step.Apply(tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("migration: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var pending int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM privacy_erasure_requests WHERE status = 'pending'`).Scan(&pending); err != nil {
		t.Fatalf("count pending: %v", err)
	}
	if pending != 1 {
		t.Fatalf("%d pending requests survived, want 1", pending)
	}

	var winner, resolution string
	if err := db.QueryRowContext(ctx,
		`SELECT id, resolution FROM privacy_erasure_requests WHERE status = 'pending'`).Scan(&winner, &resolution); err != nil {
		t.Fatalf("read winner: %v", err)
	}
	if winner != "dupe-1" {
		t.Fatalf("winner = %q, want the oldest request dupe-1", winner)
	}

	var rejected int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM privacy_erasure_requests WHERE status = 'rejected' AND resolution = 'duplicate of an open request'`).Scan(&rejected); err != nil {
		t.Fatalf("count rejected: %v", err)
	}
	if rejected != 2 {
		t.Fatalf("%d duplicates were closed, want 2", rejected)
	}

	// The index exists again, so the rule holds from here on.
	repo := NewPrivacyRepository(db)
	if err := repo.CreateErasure(ctx, pendingRequest("after", "org-1", "u1", now.Add(time.Hour))); err == nil {
		t.Fatal("the unique index was not recreated")
	}
}
