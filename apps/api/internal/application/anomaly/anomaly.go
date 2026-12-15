// Package anomaly runs a small set of rules over the data the deployment already
// keeps: export bursts, unusual admin reads, repeated unmask attempts and rapid
// logins from different networks. It reports findings; it never blocks anything.
package anomaly

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
)

// Finding types. The set is exhaustive so a consumer can label every row.
const (
	TypeExportSpike    = "export_spike"
	TypeAccessSpike    = "access_spike"
	TypeRepeatedUnmask = "repeated_unmask"
	// TypeImpossibleTravel is two sign-ins that would need faster-than-air travel.
	TypeImpossibleTravel = "impossible_travel"
)

// Location is a resolved point for an IP address.
type Location struct {
	Latitude  float64
	Longitude float64
}

// GeoResolver turns an address into a point. A deployment without a geo database
// has no resolver, and the rule falls back to an address-change check.
type GeoResolver interface {
	Lookup(ip string) (Location, bool)
}

// LoginPair is two consecutive successful sign-ins for one account.
type LoginPair struct {
	FromAt time.Time
	ToAt   time.Time
	UserID string
	FromIP string
	ToIP   string
}

// Finding is one rule hit.
type Finding struct {
	FirstAt          time.Time
	LastAt           time.Time
	AcknowledgedAt   *time.Time
	ID               string
	Type             string
	Severity         string
	ActorUserID      string
	ResourceID       string
	Detail           string
	AcknowledgedBy   string
	AcknowledgedNote string
	Count            int
}

// Acknowledged reports whether an administrator has marked this finding as
// expected. An acknowledged finding stays in the store and is skipped by the
// notice path until it is un-acknowledged.
func (f Finding) Acknowledged() bool { return f.AcknowledgedAt != nil }

// Thresholds are per scan window. They are deliberately generous: the point is to
// surface a burst, not to flag normal work.
type Thresholds struct {
	Exports       int
	AccessEvents  int
	Unmasks       int
	RapidLoginGap time.Duration
	// Window is the scan window. Thresholds are counts per window, so the window is
	// part of the threshold: an organisation may scan a day or a week.
	Window time.Duration
	// ImpossibleTravelKMH is the speed above which two sign-ins cannot be the same
	// person. A commercial flight is under 1000 km/h.
	ImpossibleTravelKMH float64
}

// DefaultThresholds apply to a 24-hour window.
func DefaultThresholds() Thresholds {
	return Thresholds{
		Exports: 5, AccessEvents: 25, Unmasks: 3,
		RapidLoginGap: 10 * time.Minute, ImpossibleTravelKMH: 900, Window: 24 * time.Hour,
	}
}

// Repository answers the rule queries and stores what a scan found.
type Repository interface {
	ExportSpikes(ctx context.Context, orgID string, since time.Time, threshold int) ([]Finding, error)
	AccessSpikes(ctx context.Context, orgID string, since time.Time, threshold int) ([]Finding, error)
	RepeatedUnmasks(ctx context.Context, orgID string, since time.Time, threshold int) ([]Finding, error)
	LoginPairs(ctx context.Context, orgID string, since time.Time, gap time.Duration) ([]LoginPair, error)
	OrganizationIDs(ctx context.Context) ([]string, error)
	AdminUserIDs(ctx context.Context, orgID string) ([]string, error)
	// UpsertFindings stores the scan result and returns the findings that need a
	// notice: a new one, or one that has not been reported for a day. An
	// acknowledged finding is stored and refreshed but never needs a notice.
	UpsertFindings(ctx context.Context, orgID string, findings []Finding, now time.Time) ([]Finding, error)
	// ListFindings returns the persisted findings, newest first. An acknowledged
	// finding is omitted unless includeAcknowledged is set.
	ListFindings(ctx context.Context, orgID string, includeAcknowledged bool, limit int) ([]Finding, error)
	// Acknowledge marks one finding as expected. It reports false when the finding
	// is missing or belongs to another organisation.
	Acknowledge(ctx context.Context, orgID, id, userID, note string, at time.Time) (bool, error)
	// Unacknowledge clears the expected mark, so the finding is reported again.
	Unacknowledge(ctx context.Context, orgID, id string) (bool, error)
}

// PolicySource supplies the organisation's thresholds. It is optional: a
// deployment without it uses the defaults.
type PolicySource interface {
	Thresholds(ctx context.Context, orgID string) (Thresholds, error)
}

// Notifier delivers an anomaly notice to one administrator.
type Notifier interface {
	NotifyAnomaly(ctx context.Context, orgID, userID string, finding Finding)
}

// Service runs every rule for one organisation.
type Service struct {
	repo       Repository
	policies   PolicySource
	notifier   Notifier
	geo        GeoResolver
	thresholds Thresholds
	now        func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, thresholds: DefaultThresholds(), now: time.Now}
}

// SetPolicySource wires the per-organisation thresholds.
func (s *Service) SetPolicySource(source PolicySource) { s.policies = source }

// SetNotifier wires the administrator notice.
func (s *Service) SetNotifier(notifier Notifier) { s.notifier = notifier }

// SetGeoResolver wires the offline IP-to-location database. Without it the travel
// rule falls back to an address-change check.
func (s *Service) SetGeoResolver(resolver GeoResolver) { s.geo = resolver }

// thresholdsFor returns the organisation's thresholds, or the defaults when the
// policy cannot be read. A scan is advisory, so a policy failure must not stop it.
func (s *Service) thresholdsFor(ctx context.Context, orgID string) Thresholds {
	if s.policies == nil {
		return s.thresholds
	}
	resolved, err := s.policies.Thresholds(ctx, orgID)
	if err != nil {
		return s.thresholds
	}

	return resolved
}

// Scan runs the rules over the last window and returns every finding. A rule that
// cannot run is skipped: an anomaly scan is advisory, so one broken query must
// not hide the others.
func (s *Service) Scan(ctx context.Context, orgID string, window time.Duration) ([]Finding, error) {
	if s.repo == nil {
		return nil, nil
	}
	thresholds := s.thresholdsFor(ctx, orgID)
	if window <= 0 || window > 30*24*time.Hour {
		window = thresholds.Window
	}
	if window <= 0 {
		window = 24 * time.Hour
	}
	since := s.now().Add(-window)

	var out []Finding
	if findings, err := s.repo.ExportSpikes(ctx, orgID, since, thresholds.Exports); err == nil {
		out = append(out, findings...)
	}
	if findings, err := s.repo.AccessSpikes(ctx, orgID, since, thresholds.AccessEvents); err == nil {
		out = append(out, findings...)
	}
	if findings, err := s.repo.RepeatedUnmasks(ctx, orgID, since, thresholds.Unmasks); err == nil {
		out = append(out, findings...)
	}
	if pairs, err := s.repo.LoginPairs(ctx, orgID, since, thresholds.RapidLoginGap); err == nil {
		out = append(out, s.travelFindings(pairs, thresholds)...)
	}
	if len(out) > 0 {
		if _, err := s.repo.UpsertFindings(ctx, orgID, out, s.now()); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// ScanAndNotify runs every organisation's scan and tells its administrators about
// findings they have not been told about. It is the scheduled entry point.
func (s *Service) ScanAndNotify(ctx context.Context) (int, error) {
	if s.repo == nil {
		return 0, nil
	}
	orgIDs, err := s.repo.OrganizationIDs(ctx)
	if err != nil {
		return 0, err
	}
	now := s.now()
	notified := 0

	for _, orgID := range orgIDs {
		if ctx.Err() != nil {
			return notified, ctx.Err()
		}
		thresholds := s.thresholdsFor(ctx, orgID)
		window := thresholds.Window
		if window <= 0 {
			window = 24 * time.Hour
		}
		since := now.Add(-window)
		var findings []Finding
		if got, err := s.repo.ExportSpikes(ctx, orgID, since, thresholds.Exports); err == nil {
			findings = append(findings, got...)
		}
		if got, err := s.repo.AccessSpikes(ctx, orgID, since, thresholds.AccessEvents); err == nil {
			findings = append(findings, got...)
		}
		if got, err := s.repo.RepeatedUnmasks(ctx, orgID, since, thresholds.Unmasks); err == nil {
			findings = append(findings, got...)
		}
		if pairs, err := s.repo.LoginPairs(ctx, orgID, since, thresholds.RapidLoginGap); err == nil {
			findings = append(findings, s.travelFindings(pairs, thresholds)...)
		}
		if len(findings) == 0 {
			continue
		}

		fresh, err := s.repo.UpsertFindings(ctx, orgID, findings, now)
		if err != nil || len(fresh) == 0 || s.notifier == nil {
			continue
		}
		admins, err := s.repo.AdminUserIDs(ctx, orgID)
		if err != nil {
			continue
		}
		for _, finding := range fresh {
			for _, admin := range admins {
				s.notifier.NotifyAnomaly(ctx, orgID, admin, finding)
				notified++
			}
		}
	}

	return notified, nil
}

// Findings returns the persisted findings for the console, so an administrator
// can review or un-acknowledge one after the activity has stopped.
func (s *Service) Findings(ctx context.Context, orgID string, includeAcknowledged bool, limit int) ([]Finding, error) {
	if s.repo == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}

	return s.repo.ListFindings(ctx, orgID, includeAcknowledged, limit)
}

// Acknowledge marks one finding as expected. The scan keeps refreshing it; the
// notice path skips it until it is un-acknowledged.
func (s *Service) Acknowledge(ctx context.Context, orgID, id, userID, note string) (bool, error) {
	if s.repo == nil {
		return false, nil
	}
	note = strings.TrimSpace(note)
	if len(note) > 500 {
		note = note[:500]
	}

	return s.repo.Acknowledge(ctx, orgID, id, userID, note, s.now())
}

// Unacknowledge clears the expected mark on one finding.
func (s *Service) Unacknowledge(ctx context.Context, orgID, id string) (bool, error) {
	if s.repo == nil {
		return false, nil
	}

	return s.repo.Unacknowledge(ctx, orgID, id)
}

// travelFindings turns sign-in pairs into findings. With a geo database the rule
// is a speed: a distance that cannot be covered in the time between the two
// sign-ins. Without one it falls back to "two addresses inside the gap".
func (s *Service) travelFindings(pairs []LoginPair, thresholds Thresholds) []Finding {
	out := make([]Finding, 0, len(pairs))
	for _, pair := range pairs {
		elapsed := pair.ToAt.Sub(pair.FromAt)
		if s.geo != nil {
			from, fromOK := s.geo.Lookup(pair.FromIP)
			to, toOK := s.geo.Lookup(pair.ToIP)
			if fromOK && toOK && elapsed > 0 {
				km := haversineKM(from, to)
				speed := km / elapsed.Hours()
				if speed > thresholds.ImpossibleTravelKMH {
					out = append(out, Finding{
						Type: TypeImpossibleTravel, Severity: "critical", ActorUserID: pair.UserID, Count: 1,
						FirstAt: pair.FromAt, LastAt: pair.ToAt,
						Detail: fmt.Sprintf("%.0f km in %s (%.0f km/h)", km, elapsed.Round(time.Minute), speed),
					})
				}
				continue
			}
		}
		out = append(out, Finding{
			Type: TypeImpossibleTravel, Severity: "warning", ActorUserID: pair.UserID, Count: 1,
			FirstAt: pair.FromAt, LastAt: pair.ToAt,
			Detail: fmt.Sprintf("sign-ins from %s and %s within %s", pair.FromIP, pair.ToIP, thresholds.RapidLoginGap),
		})
	}

	return out
}

// haversineKM is the great-circle distance between two points.
func haversineKM(from, to Location) float64 {
	const earthRadiusKM = 6371.0
	lat1 := from.Latitude * math.Pi / 180
	lat2 := to.Latitude * math.Pi / 180
	dLat := (to.Latitude - from.Latitude) * math.Pi / 180
	dLon := (to.Longitude - from.Longitude) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)

	return 2 * earthRadiusKM * math.Asin(math.Sqrt(a))
}
