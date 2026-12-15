package anomaly_test

import (
	"context"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/anomaly"
)

type fakeRepo struct {
	exportFindings  []anomaly.Finding
	accessFindings  []anomaly.Finding
	unmaskFindings  []anomaly.Finding
	loginPairs      []anomaly.LoginPair
	exportErr       error
	lastSince       time.Time
	lastExportLimit int
	orgIDs          []string
	adminIDs        []string
	notified        bool
}

func (r *fakeRepo) OrganizationIDs(context.Context) ([]string, error) { return r.orgIDs, nil }

func (r *fakeRepo) AdminUserIDs(context.Context, string) ([]string, error) { return r.adminIDs, nil }

func (r *fakeRepo) UpsertFindings(_ context.Context, _ string, findings []anomaly.Finding, _ time.Time) ([]anomaly.Finding, error) {
	if r.notified {
		return nil, nil
	}

	return findings, nil
}

func (r *fakeRepo) ExportSpikes(_ context.Context, _ string, since time.Time, threshold int) ([]anomaly.Finding, error) {
	r.lastSince = since
	r.lastExportLimit = threshold

	return r.exportFindings, r.exportErr
}

func (r *fakeRepo) AccessSpikes(context.Context, string, time.Time, int) ([]anomaly.Finding, error) {
	return r.accessFindings, nil
}

func (r *fakeRepo) RepeatedUnmasks(context.Context, string, time.Time, int) ([]anomaly.Finding, error) {
	return r.unmaskFindings, nil
}

func (r *fakeRepo) LoginPairs(context.Context, string, time.Time, time.Duration) ([]anomaly.LoginPair, error) {
	return r.loginPairs, nil
}

// TestScanCollectsEveryRule proves one broken rule does not hide the others.
func TestScanCollectsEveryRule(t *testing.T) {
	repo := &fakeRepo{
		exportFindings: []anomaly.Finding{{Type: anomaly.TypeExportSpike}},
		accessFindings: []anomaly.Finding{{Type: anomaly.TypeAccessSpike}},
		unmaskFindings: []anomaly.Finding{{Type: anomaly.TypeRepeatedUnmask}},
		loginPairs:     []anomaly.LoginPair{{UserID: "user-1", FromIP: "a", ToIP: "b"}},
		exportErr:      context.DeadlineExceeded,
	}
	service := anomaly.NewService(repo)

	findings, err := service.Scan(context.Background(), "org-1", 24*time.Hour)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(findings) != 3 {
		t.Fatalf("findings = %d, want 3 (the failing rule is skipped)", len(findings))
	}
	if repo.lastExportLimit != anomaly.DefaultThresholds().Exports {
		t.Fatalf("threshold = %d", repo.lastExportLimit)
	}
}

func TestScanClampsTheWindow(t *testing.T) {
	repo := &fakeRepo{}
	service := anomaly.NewService(repo)
	before := time.Now().Add(-24 * time.Hour).Add(-time.Minute)

	if _, err := service.Scan(context.Background(), "org-1", 0); err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if repo.lastSince.Before(before) {
		t.Fatalf("an invalid window must fall back to 24h, since = %v", repo.lastSince)
	}
}

type notifyRecorder struct {
	notices []string
}

func (n *notifyRecorder) NotifyAnomaly(_ context.Context, _ string, userID string, finding anomaly.Finding) {
	n.notices = append(n.notices, userID+":"+finding.Type)
}

// TestScanAndNotifyNotifiesAdminsOnce proves the scheduled entry point: a finding
// reaches every administrator, and a continuing finding does not repeat.
func TestScanAndNotifyNotifiesAdminsOnce(t *testing.T) {
	repo := &fakeRepo{
		exportFindings: []anomaly.Finding{{Type: anomaly.TypeExportSpike, Severity: "warning", Detail: "5 exports"}},
		orgIDs:         []string{"org-1"},
		adminIDs:       []string{"admin-1", "admin-2"},
	}
	notifier := &notifyRecorder{}
	service := anomaly.NewService(repo)
	service.SetNotifier(notifier)

	if _, err := service.ScanAndNotify(context.Background()); err != nil {
		t.Fatalf("ScanAndNotify: %v", err)
	}
	if len(notifier.notices) != 2 {
		t.Fatalf("notices = %v, want one per administrator", notifier.notices)
	}

	// The fake repository reports the same finding as already notified.
	repo.notified = true
	notifier.notices = nil
	if _, err := service.ScanAndNotify(context.Background()); err != nil {
		t.Fatalf("ScanAndNotify: %v", err)
	}
	if len(notifier.notices) != 0 {
		t.Fatalf("a continuing finding must not repeat: %v", notifier.notices)
	}
}

type fakeGeo struct{}

func (fakeGeo) Lookup(ip string) (anomaly.Location, bool) {
	switch ip {
	case "london":
		return anomaly.Location{Latitude: 51.5074, Longitude: -0.1278}, true
	case "newyork":
		return anomaly.Location{Latitude: 40.7128, Longitude: -74.0060}, true
	default:
		return anomaly.Location{}, false
	}
}

// TestScanFlagsImpossibleTravel proves the distance rule: London and New York ten
// minutes apart is faster than any aircraft.
func TestScanFlagsImpossibleTravel(t *testing.T) {
	now := time.Now()
	repo := &fakeRepo{loginPairs: []anomaly.LoginPair{{
		UserID: "user-1", FromIP: "london", ToIP: "newyork",
		FromAt: now.Add(-time.Hour), ToAt: now.Add(-time.Hour).Add(10 * time.Minute),
	}}}
	service := anomaly.NewService(repo)
	service.SetGeoResolver(fakeGeo{})

	findings, err := service.Scan(context.Background(), "org-1", 24*time.Hour)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(findings) != 1 || findings[0].Type != anomaly.TypeImpossibleTravel {
		t.Fatalf("findings = %+v", findings)
	}
	if findings[0].Severity != "critical" {
		t.Fatalf("severity = %q, want critical", findings[0].Severity)
	}
}

func (r *fakeRepo) Acknowledge(context.Context, string, string, string, string, time.Time) (bool, error) {
	return true, nil
}

func (r *fakeRepo) ListFindings(context.Context, string, bool, int) ([]anomaly.Finding, error) {
	return nil, nil
}

func (r *fakeRepo) Unacknowledge(context.Context, string, string) (bool, error) {
	return true, nil
}
