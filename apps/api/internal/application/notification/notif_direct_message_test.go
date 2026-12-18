package notification

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// TestDirectMessagesAreEnabled pins that a message about the recipient's own
// access or data is not gated by the estate per-event toggles. Before this, an
// access-change or unmask notice reached the in-app inbox and no channel at all.
func TestDirectMessagesAreEnabled(t *testing.T) {
	service := &Service{}
	settings := &user.NotificationSettings{}
	for _, eventType := range []EventType{
		EventTypeMemberAccessChanged, EventTypePrivacyUnmask,
		EventTypeAnomalyDetected, EventTypeApprovalRequested,
		EventTypeApprovalResolved, EventTypeDSARResolved, EventTypeAccountErased,
		EventTypeAuditChainBroken,
	} {
		if !service.eventEnabled(settings, eventType) {
			t.Fatalf("%q must be delivered regardless of the estate toggles", eventType)
		}
		if !isDirectMessage(eventType) {
			t.Fatalf("%q must be treated as a direct message", eventType)
		}
	}
}

// TestUnmaskIsNotADeviceNotification keeps the unmask notice out of the device
// permission gate: it is addressed to the device's owner, who may not hold
// devices.notifications.read.
func TestUnmaskIsNotADeviceNotification(t *testing.T) {
	if isDeviceNotification(EventTypePrivacyUnmask) {
		t.Fatal("the unmask notice must not require the device notification permission")
	}
}
