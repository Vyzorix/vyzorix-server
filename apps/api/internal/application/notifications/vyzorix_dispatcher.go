package notifications

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/metrics"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/redaction"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

// Dispatcher routes notifications to contact points via their channel,
// records delivery attempts, and emits metrics.
type Dispatcher struct {
	repo       notificationdomain.Repository
	deliveries notificationdomain.DeliveryRepository
	channels   map[notificationdomain.ChannelType]notificationdomain.Channel
	logger     *slog.Logger
}

// NewDispatcher creates a Dispatcher.
func NewDispatcher(repo notificationdomain.Repository, deliveries notificationdomain.DeliveryRepository, channels map[notificationdomain.ChannelType]notificationdomain.Channel, logger *slog.Logger) *Dispatcher {
	if logger == nil {
		logger = slog.Default()
	}
	return &Dispatcher{repo: repo, deliveries: deliveries, channels: channels, logger: logger}
}

// Send dispatches a message to every enabled contact point of an org.
// Returns the number of successful sends; individual failures are logged
// but do not stop other contact points from receiving the message.
func (d *Dispatcher) Send(ctx context.Context, orgID string, msg *notificationdomain.Message) (int, error) {
	if err := msg.Validate(); err != nil {
		return 0, fmt.Errorf("notification message invalid: %w", err)
	}
	points, err := d.repo.ListEnabledByOrg(ctx, orgID)
	if err != nil {
		return 0, fmt.Errorf("list contact points: %w", err)
	}
	if len(points) == 0 {
		return 0, nil
	}

	succeeded := 0
	for _, cp := range points {
		if err := d.dispatchOne(ctx, cp, msg); err != nil {
			d.logger.Error("notification delivery failed",
				"contact_point_id", cp.ID, "channel", cp.Channel, "error", err)
			continue
		}
		succeeded++
	}
	return succeeded, nil
}

// AvailableChannels reports which channels can currently deliver. A channel
// that does not expose Availability is treated as available.
func (d *Dispatcher) AvailableChannels() map[notificationdomain.ChannelType]bool {
	out := make(map[notificationdomain.ChannelType]bool, len(d.channels))
	for channelType, channel := range d.channels {
		available := true
		if probe, ok := channel.(interface{ Available() bool }); ok {
			available = probe.Available()
		}
		out[channelType] = available
	}
	return out
}

// EmailAvailable reports whether the email channel can deliver.
func (d *Dispatcher) EmailAvailable() bool {
	if d == nil {
		return false
	}
	return d.AvailableChannels()[notificationdomain.ChannelTypeEmail]
}

// SendToPoint dispatches a message to a specific contact point (test button).
func (d *Dispatcher) SendToPoint(ctx context.Context, cp *notificationdomain.ContactPoint, msg *notificationdomain.Message) error {
	if err := msg.Validate(); err != nil {
		return fmt.Errorf("notification message invalid: %w", err)
	}
	return d.dispatchOne(ctx, cp, msg)
}

// SendToPointIDs dispatches a message to a specific set of contact points.
// Unknown, disabled, or cross-org contact points are skipped: a stale policy
// reference must not deliver to the wrong tenant or to a disabled destination.
func (d *Dispatcher) SendToPointIDs(ctx context.Context, orgID string, pointIDs []string, msg *notificationdomain.Message) (int, error) {
	if err := msg.Validate(); err != nil {
		return 0, fmt.Errorf("notification message invalid: %w", err)
	}
	succeeded := 0
	seen := make(map[string]struct{}, len(pointIDs))
	for _, id := range pointIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		cp, err := d.repo.GetByID(ctx, id)
		if err != nil {
			if errors.Is(err, notificationdomain.ErrNotFound) {
				continue
			}
			return succeeded, fmt.Errorf("load contact point %s: %w", id, err)
		}
		if cp.OrgID != orgID || !cp.Enabled {
			continue
		}
		if err := d.dispatchOne(ctx, cp, msg); err != nil {
			d.logger.Error("notification delivery failed",
				"contact_point_id", cp.ID, "channel", cp.Channel, "error", err)
			continue
		}
		succeeded++
	}
	return succeeded, nil
}

// SendToEmail delivers a message to a raw address. It is used by escalation
// steps that page the current on-call person without a stored contact point.
func (d *Dispatcher) SendToEmail(ctx context.Context, to string, msg *notificationdomain.Message) error {
	if d == nil {
		return errors.New("dispatcher is not configured")
	}
	if !d.EmailAvailable() {
		return errors.New("email channel is not configured")
	}
	if _, ok := d.channels[notificationdomain.ChannelTypeEmail]; !ok {
		return errors.New("email channel is not registered")
	}
	cp := &notificationdomain.ContactPoint{
		ID: "on-call-email", Channel: notificationdomain.ChannelTypeEmail,
		Config: map[string]string{"to": to}, Enabled: true,
	}
	return d.dispatchOne(ctx, cp, msg)
}

// sanitizeMessage returns a copy of the message with its free-text fields redacted.
//
// HTML is scrubbed as text: a credential pasted into a body is usually inside a tag or
// an attribute, and the text patterns match either way. Data is redacted by key, so a
// value filed under "token" is masked regardless of its shape.
func sanitizeMessage(msg *notificationdomain.Message) *notificationdomain.Message {
	if msg == nil {
		return nil
	}

	r := redaction.DefaultRedactor

	out := *msg
	out.Subject = r.Redact(msg.Subject)
	out.Body = r.Redact(msg.Body)
	out.HTML = r.Redact(msg.HTML)
	out.Data = r.RedactMapKey(msg.Data)

	return &out
}

// dispatchOne delivers one message through one contact point.
//
// The message is redacted first: it leaves the process, so a credential that reached a
// subject or body — an alert whose text quotes a failing connection string, a test
// message echoing a user-supplied URL — would be handed to a third party. Sanitizing
// here covers Send and SendToPoint alike, since both route through this function.
func (d *Dispatcher) dispatchOne(ctx context.Context, cp *notificationdomain.ContactPoint, msg *notificationdomain.Message) error {
	channel, ok := d.channels[cp.Channel]
	if !ok {
		return fmt.Errorf("no channel registered for %q", cp.Channel)
	}

	// An optional provider that is not configured is not a delivery failure.
	// Skipping it silently is what keeps a fleet-sized estate from logging one
	// error per event for a channel the deployment never enabled.
	if probe, ok := channel.(interface{ Available() bool }); ok && !probe.Available() {
		return nil
	}

	msg = sanitizeMessage(msg)
	err := channel.Send(ctx, cp, msg)
	status := "sent"
	errStr := ""
	if err != nil {
		status = "failed"
		errStr = err.Error()
		metrics.Get().RecordNotificationDelivery(string(cp.Channel), "failed")
	} else {
		metrics.Get().RecordNotificationDelivery(string(cp.Channel), "sent")
	}

	delivery := &notificationdomain.Delivery{
		ID:             uuid.New(),
		ContactPointID: cp.ID,
		Channel:        cp.Channel,
		Status:         status,
		Error:          errStr,
		Message:        msg,
		CreatedAt:      time.Now(),
	}
	if d.deliveries != nil {
		if appendErr := d.deliveries.Append(ctx, delivery); appendErr != nil {
			d.logger.Error("delivery record append failed", "error", appendErr)
		}
	}
	return err
}
