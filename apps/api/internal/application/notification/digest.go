package notification

import (
	"context"
	"fmt"
	"strings"
	"time"

	domainnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// DefaultDigestWindow is the accumulation window when a member has not chosen
// one.
const DefaultDigestWindow = 60 * time.Minute

// DigestQueue is the holding area for batched notifications. It is an interface
// so the service does not depend on SQL.
type DigestQueue interface {
	Enqueue(ctx context.Context, item domainnotification.DigestItem) error
	DueUsers(ctx context.Context, now time.Time) ([]domainnotification.DigestDue, error)
	ListForUser(ctx context.Context, userID string, before time.Time) ([]domainnotification.DigestItem, error)
	Delete(ctx context.Context, ids []string) error
}

// SetDigestQueue wires the digest store. Without it, digest mode is ignored and
// notifications are delivered immediately.
func (s *Service) SetDigestQueue(queue DigestQueue) {
	s.digest = queue
}

// shouldDigest reports whether this event belongs in a digest. Critical events
// and direct messages to the person are never batched: an outage or an access
// change must not wait for a window.
func (s *Service) shouldDigest(settings *user.NotificationSettings, data EventData) bool {
	if s.digest == nil || settings == nil || !settings.DigestEnabled {
		return false
	}
	if isDirectMessage(data.EventType) {
		return false
	}

	return eventSeverity(data) != organization.SeverityCritical
}

// enqueueDigest stores one event for the member's next digest.
func (s *Service) enqueueDigest(ctx context.Context, data EventData, settings *user.NotificationSettings) {
	if s.digest == nil {
		return
	}

	title := data.AlertType
	if title == "" {
		title = string(data.EventType)
	}
	body := data.ErrorMessage
	if body == "" {
		body = data.FailureReason
	}
	if body == "" {
		body = data.CurrentValue
	}

	if err := s.digest.Enqueue(ctx, domainnotification.DigestItem{
		ID:        generateID(),
		UserID:    data.UserID,
		OrgID:     data.OrganizationID,
		EventType: string(data.EventType),
		Title:     title,
		Body:      body,
		CreatedAt: data.Timestamp,
	}); err != nil {
		s.logger.Warn("failed to queue a digest item; delivering immediately",
			"userID", data.UserID, "eventType", data.EventType, "error", err)
		// Fail open: a queue failure must not drop the notification. The caller's
		// settings travel with it, because dispatch reads the enabled channels from
		// them and a nil set would send nothing.
		s.dispatch(ctx, data, settings, false, nil)
	}
}

// SendDigest sends one summary for a member and returns whether it was sent. A
// quiet window or disabled notifications leaves the items queued: the next run
// tries again, so nothing is lost by being quiet.
func (s *Service) SendDigest(ctx context.Context, userID string, items []domainnotification.DigestItem) (bool, error) {
	if len(items) == 0 {
		return false, nil
	}

	settings, err := s.userRepo.GetNotifications(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("failed to read notification settings: %w", err)
	}
	if !settings.Enabled {
		// Nothing is deliverable while notifications are off, so report the batch as
		// handled: the flusher then drops it instead of growing the queue forever.
		return true, nil
	}
	if settings.CriticalOnly || !s.channelEnabled(settings, "email") {
		// A digest is a non-critical email. A member on critical-only, or one who
		// turned the email channel off, is not waiting for it; drop the batch.
		return true, nil
	}

	// A quiet window applies to the digest send as it would to any other message.
	orgID := ""
	for _, item := range items {
		if item.OrgID != "" {
			orgID = item.OrgID
			break
		}
	}
	if active, _ := s.dndState(ctx, EventData{
		UserID: userID, OrganizationID: orgID, EventType: EventTypeDigest,
	}); active {
		return false, nil
	}

	op, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("failed to read operator: %w", err)
	}

	var body strings.Builder
	for _, item := range items {
		body.WriteString("• ")
		body.WriteString(item.Title)
		if item.Body != "" {
			body.WriteString(": ")
			body.WriteString(item.Body)
		}
		body.WriteString("\n")
	}

	data := EventData{
		Timestamp:      time.Now(),
		UserID:         userID,
		UserEmail:      op.Email,
		UserName:       op.Name,
		OrganizationID: orgID,
		EventType:      EventTypeDigest,
		AlertType:      fmt.Sprintf("%d updates while you were away", len(items)),
		ErrorMessage:   body.String(),
	}
	if err := s.sendEmail(ctx, data, settings); err != nil {
		return false, err
	}

	return true, nil
}

// FlushDigests sends every due digest and clears the items it sent. Members in a
// quiet window keep their items for the next run.
func (s *Service) FlushDigests(ctx context.Context, now time.Time) (int, error) {
	if s.digest == nil {
		return 0, nil
	}

	due, err := s.digest.DueUsers(ctx, now)
	if err != nil {
		return 0, err
	}

	sent := 0
	for _, member := range due {
		items, listErr := s.digest.ListForUser(ctx, member.UserID, now.Add(-member.Window))
		if listErr != nil {
			s.logger.Warn("failed to read a digest", "userID", member.UserID, "error", listErr)

			continue
		}
		if len(items) == 0 {
			continue
		}

		delivered, sendErr := s.SendDigest(ctx, member.UserID, items)
		if sendErr != nil {
			s.logger.Warn("failed to send a digest", "userID", member.UserID, "error", sendErr)

			continue
		}
		if !delivered {
			continue
		}

		ids := make([]string, len(items))
		for i, item := range items {
			ids[i] = item.ID
		}
		if delErr := s.digest.Delete(ctx, ids); delErr != nil {
			s.logger.Warn("failed to clear a sent digest", "userID", member.UserID, "error", delErr)
		}
		sent++
	}

	return sent, nil
}
