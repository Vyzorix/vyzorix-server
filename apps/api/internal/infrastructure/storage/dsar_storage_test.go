package storage

import (
	"context"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

// TestDSARDueAtRoundTrips proves the deadline computed from the organisation's
// SLA is stored and read back, so the queue can show what is overdue.
func TestDSARDueAtRoundTrips(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewDSARRepository(db)
	now := time.Now().Truncate(time.Millisecond)
	dueAt := now.Add(30 * 24 * time.Hour)

	request := &legal.DSARRequest{
		ID: "dsar-1", OrgID: "org-a", UserID: "user-1", Reason: "please",
		Status: legal.DSARPending, RequestedBy: "admin-1", RequestedAt: now, DueAt: &dueAt,
	}
	if err := repo.Create(ctx, request); err != nil {
		t.Fatalf("create: %v", err)
	}

	found, err := repo.Find(ctx, "dsar-1")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if found == nil || found.DueAt == nil || !found.DueAt.Equal(dueAt) {
		t.Fatalf("due_at = %v, want %v", found, dueAt)
	}

	listed, err := repo.ListByOrg(ctx, "org-a", legal.DSARPending, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(listed) != 1 || listed[0].DueAt == nil || !listed[0].DueAt.Equal(dueAt) {
		t.Fatalf("listed = %+v, want the deadline", listed)
	}
}
