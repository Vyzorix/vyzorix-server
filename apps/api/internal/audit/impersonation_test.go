package audit

import (
	"context"
	"testing"
	"time"
)

// TestImpersonatedBySurvivesTheRoundTrip proves the break-glass attribution is
// stored and read back: the actor stays the subject, the administrator is beside
// it, and a normal entry keeps the column empty.
func TestImpersonatedBySurvivesTheRoundTrip(t *testing.T) {
	db := auditTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()

	entries := []*Entry{
		{
			ID: "entry-imp", OrgID: "org-a", UserID: "subject-1",
			Action: ActionMemberRoleChanged, Result: ResultSuccess, CreatedAt: time.Now(),
			ImpersonatedBy: "admin-1",
		},
		{
			ID: "entry-normal", OrgID: "org-a", UserID: "user-1",
			Action: ActionMemberRoleChanged, Result: ResultSuccess, CreatedAt: time.Now(),
		},
	}
	for _, entry := range entries {
		if err := repo.Log(ctx, entry); err != nil {
			t.Fatalf("log %s: %v", entry.ID, err)
		}
	}

	got, err := repo.List(ctx, Query{OrgID: "org-a", Limit: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	byID := map[string]Entry{}
	for _, entry := range got {
		byID[entry.ID] = entry
	}
	if byID["entry-imp"].ImpersonatedBy != "admin-1" {
		t.Fatalf("impersonated_by = %q, want admin-1", byID["entry-imp"].ImpersonatedBy)
	}
	if byID["entry-imp"].UserID != "subject-1" {
		t.Fatalf("the actor must stay the subject, got %q", byID["entry-imp"].UserID)
	}
	if byID["entry-normal"].ImpersonatedBy != "" {
		t.Fatalf("a normal entry carries an impersonator: %q", byID["entry-normal"].ImpersonatedBy)
	}
}

// TestImpersonatorContext pins the carrier the middleware uses.
func TestImpersonatorContext(t *testing.T) {
	if got := ImpersonatorFromContext(context.Background()); got != "" {
		t.Fatalf("empty context = %q, want empty", got)
	}

	ctx := WithImpersonator(context.Background(), "admin-1")
	if got := ImpersonatorFromContext(ctx); got != "admin-1" {
		t.Fatalf("ImpersonatorFromContext = %q, want admin-1", got)
	}
}
