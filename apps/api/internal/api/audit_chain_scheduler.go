package api

import (
	"context"
	"fmt"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
)

// VerifyAllAuditChains runs the scheduled verification for every organisation
// that has an audit trail. It resumes from each organisation's checkpoint, so a
// run costs the entries written since the last one rather than the whole trail.
// Administrators are told only when a break is new: an unrepaired chain is not a
// reason to notify them every interval.
func (s *Server) VerifyAllAuditChains(ctx context.Context) (int, error) {
	if s.AuditLogger == nil {
		return 0, nil
	}

	orgIDs, err := s.AuditLogger.OrganizationIDs(ctx)
	if err != nil {
		return 0, err
	}

	checked := 0
	for _, orgID := range orgIDs {
		if ctx.Err() != nil {
			return checked, ctx.Err()
		}
		verification, err := s.AuditLogger.VerifyChainIncremental(ctx, orgID)
		if err != nil {
			return checked, err
		}
		checked += verification.Checked
		if verification.BrokenAt != "" && verification.NewBreak {
			s.notifyAuditChainBroken(ctx, orgID, verification.BrokenAt)
		}
	}

	return checked, nil
}

// notifyAuditChainBroken tells the organisation's administrators that the chain
// no longer verifies. The audit event is the durable record; this is what makes
// someone look.
func (s *Server) notifyAuditChainBroken(ctx context.Context, orgID, brokenAt string) {
	if s.Notifications == nil || s.memberHandler == nil {
		return
	}

	admins, err := s.memberHandler.AdminUserIDs(ctx, orgID)
	if err != nil {
		return
	}
	body := fmt.Sprintf("Audit chain verification failed at entry %s. The trail has been altered or damaged; verify it from the Audit tab.", brokenAt)
	for _, admin := range admins {
		_ = s.Notifications.SendNotification(ctx, notification.EventData{
			Timestamp:      time.Now(),
			UserID:         admin,
			OrganizationID: orgID,
			EventType:      notification.EventTypeAuditChainBroken,
			AlertType:      "Audit chain verification failed",
			ErrorMessage:   body,
		})
	}
}
