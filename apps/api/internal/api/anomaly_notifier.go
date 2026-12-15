package api

import (
	"context"
	"fmt"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/anomaly"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/geo"
)

// anomalyPolicySource reads the organisation's anomaly thresholds from its policy.
type anomalyPolicySource struct {
	policies *orgapplication.PolicyService
}

func (a anomalyPolicySource) Thresholds(ctx context.Context, orgID string) (anomaly.Thresholds, error) {
	out := anomaly.DefaultThresholds()
	if a.policies == nil || orgID == "" {
		return out, nil
	}
	resolved, err := a.policies.Effective(ctx, orgID)
	if err != nil {
		return out, err
	}
	if value, ok := orgapplication.PolicyInt(resolved, policy.KeyAnomalyExportThreshold); ok && value > 0 {
		out.Exports = value
	}
	if value, ok := orgapplication.PolicyInt(resolved, policy.KeyAnomalyAccessThreshold); ok && value > 0 {
		out.AccessEvents = value
	}
	if value, ok := orgapplication.PolicyInt(resolved, policy.KeyAnomalyUnmaskThreshold); ok && value > 0 {
		out.Unmasks = value
	}
	if value, ok := orgapplication.PolicyInt(resolved, policy.KeyAnomalyLoginGapMinutes); ok && value > 0 {
		out.RapidLoginGap = time.Duration(value) * time.Minute
	}
	if value, ok := orgapplication.PolicyInt(resolved, policy.KeyAnomalyTravelKMH); ok && value > 0 {
		out.ImpossibleTravelKMH = float64(value)
	}
	if value, ok := orgapplication.PolicyInt(resolved, policy.KeyAnomalyWindowHours); ok && value > 0 {
		out.Window = time.Duration(value) * time.Hour
	}

	return out, nil
}

// anomalyNotifier delivers a scan finding to one administrator.
type anomalyNotifier struct {
	service *notification.Service
}

func anomalyLabel(findingType string) string {
	switch findingType {
	case anomaly.TypeExportSpike:
		return "Bulk export burst"
	case anomaly.TypeAccessSpike:
		return "Unusual member-data access"
	case anomaly.TypeRepeatedUnmask:
		return "Repeated unmask attempts"
	case anomaly.TypeImpossibleTravel:
		return "Impossible travel"
	default:
		return "Security anomaly"
	}
}

func (n anomalyNotifier) NotifyAnomaly(ctx context.Context, orgID, userID string, finding anomaly.Finding) {
	if n.service == nil || userID == "" {
		return
	}
	_ = n.service.SendNotification(ctx, notification.EventData{
		Timestamp:      time.Now(),
		UserID:         userID,
		OrganizationID: orgID,
		EventType:      notification.EventTypeAnomalyDetected,
		AlertType:      anomalyLabel(finding.Type),
		ErrorMessage:   fmt.Sprintf("%s: %s", anomalyLabel(finding.Type), finding.Detail),
		Severity:       finding.Severity,
	})
}

// anomalyGeoResolver adapts the geo package to the anomaly rule interface.
type anomalyGeoResolver struct {
	resolver geo.Resolver
}

func (a anomalyGeoResolver) Lookup(ip string) (anomaly.Location, bool) {
	location, ok := a.resolver.Lookup(ip)

	return anomaly.Location{Latitude: location.Latitude, Longitude: location.Longitude}, ok
}

// wireAnomalyNotifications attaches the policy source and the administrator notice
// to the anomaly service.
func (s *Server) wireAnomalyNotifications(policies *orgapplication.PolicyService, notifier *notification.Service) {
	if s.Anomalies == nil {
		return
	}
	s.Anomalies.SetPolicySource(anomalyPolicySource{policies: policies})
	if notifier != nil {
		s.Anomalies.SetNotifier(anomalyNotifier{service: notifier})
	}
	if resolver, err := geo.Open(s.config.GeoIPDBPath); err != nil {
		if s.log != nil {
			s.log.Warn("geo database could not be opened; impossible travel falls back to an address check", "error", err)
		}
	} else if resolver != nil {
		s.Anomalies.SetGeoResolver(anomalyGeoResolver{resolver: resolver})
	}
}
