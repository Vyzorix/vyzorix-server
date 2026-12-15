package storage

import (
	"context"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/anomaly"
)

func anomalyFinding(at time.Time) anomaly.Finding {
	return anomaly.Finding{
		Type: anomaly.TypeExportSpike, Severity: "warning", ActorUserID: "user-1",
		Count: 6, FirstAt: at, LastAt: at, Detail: "6 bulk export requests in the window",
	}
}

// TestAnomalyAcknowledgementSuppressesNoticesAndListing proves the "mark as
// expected" path: the row is still stored and refreshed, but it is hidden from
// the default list and never produces another notice until it is re-opened.
func TestAnomalyAcknowledgementSuppressesNoticesAndListing(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewAnomalyRepository(db)
	now := time.Now()

	findings := []anomaly.Finding{anomalyFinding(now)}
	fresh, err := repo.UpsertFindings(ctx, "org-a", findings, now)
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if len(fresh) != 1 || findings[0].ID == "" {
		t.Fatalf("first upsert = %d fresh, id %q; want 1 fresh with an ID", len(fresh), findings[0].ID)
	}

	// A continuing finding stays quiet inside the notice interval.
	findings = []anomaly.Finding{anomalyFinding(now)}
	if fresh, err = repo.UpsertFindings(ctx, "org-a", findings, now.Add(time.Hour)); err != nil || len(fresh) != 0 {
		t.Fatalf("upsert inside interval = (%d, %v), want no notice", len(fresh), err)
	}

	// Acknowledge it.
	acknowledged, err := repo.Acknowledge(ctx, "org-a", findings[0].ID, "admin-1", "known migration", now)
	if err != nil || !acknowledged {
		t.Fatalf("acknowledge = (%v, %v), want true", acknowledged, err)
	}

	// Acknowledged findings are hidden from the default list but visible on request.
	listed, err := repo.ListFindings(ctx, "org-a", false, 100)
	if err != nil {
		t.Fatalf("list default: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("default list returned %d acknowledged findings, want 0", len(listed))
	}
	listed, err = repo.ListFindings(ctx, "org-a", true, 100)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(listed) != 1 || !listed[0].Acknowledged() || listed[0].AcknowledgedBy != "admin-1" ||
		listed[0].AcknowledgedNote != "known migration" {
		t.Fatalf("acknowledged row = %+v, want the acknowledgement recorded", listed)
	}

	// Acknowledged stays quiet even after the notice interval.
	findings = []anomaly.Finding{anomalyFinding(now)}
	if fresh, err = repo.UpsertFindings(ctx, "org-a", findings, now.Add(25*time.Hour)); err != nil || len(fresh) != 0 {
		t.Fatalf("upsert after interval = (%d, %v), want no notice for an expected finding", len(fresh), err)
	}
	if !findings[0].Acknowledged() {
		t.Fatal("upsert must annotate the finding with its acknowledgement")
	}

	// Re-opening it makes it reportable again.
	unacknowledged, err := repo.Unacknowledge(ctx, "org-a", findings[0].ID)
	if err != nil || !unacknowledged {
		t.Fatalf("unacknowledge = (%v, %v), want true", unacknowledged, err)
	}
	findings = []anomaly.Finding{anomalyFinding(now)}
	if fresh, err = repo.UpsertFindings(ctx, "org-a", findings, now.Add(26*time.Hour)); err != nil || len(fresh) != 1 {
		t.Fatalf("upsert after re-open = (%d, %v), want one notice", len(fresh), err)
	}
}

// TestAnomalyAcknowledgementIsTenantScoped proves a finding ID from another
// organisation cannot be acknowledged or re-opened.
func TestAnomalyAcknowledgementIsTenantScoped(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	repo := NewAnomalyRepository(db)
	now := time.Now()

	findings := []anomaly.Finding{anomalyFinding(now)}
	if _, err := repo.UpsertFindings(ctx, "org-a", findings, now); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	if acknowledged, err := repo.Acknowledge(ctx, "org-b", findings[0].ID, "admin-1", "", now); err != nil || acknowledged {
		t.Fatalf("cross-tenant acknowledge = (%v, %v), want false", acknowledged, err)
	}
	if unacknowledged, err := repo.Unacknowledge(ctx, "org-b", findings[0].ID); err != nil || unacknowledged {
		t.Fatalf("cross-tenant unacknowledge = (%v, %v), want false", unacknowledged, err)
	}
}
