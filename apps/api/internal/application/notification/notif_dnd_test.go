package notification

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type fakePrivacySource struct {
	active   bool
	channels []string
	err      error
	calls    int
}

func (f *fakePrivacySource) DNDState(_ context.Context, _, _ string, _ time.Time) (bool, []string, error) {
	f.calls++

	return f.active, f.channels, f.err
}

func newDNDService(source PrivacySource) *Service {
	return &Service{
		privacy: source,
		logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// TestDNDCoversEveryChannelWhenNoneListed keeps the pre-existing behaviour: a
// window without a channel list covers every delivery channel.
func TestDNDCoversEveryChannelWhenNoneListed(t *testing.T) {
	for _, channel := range []string{"", "email", "push", "slack", "webhook"} {
		if !dndCovers(true, nil, channel) {
			t.Fatalf("an all-channel window must cover %q", channel)
		}
	}
}

// TestDNDCoversOnlyListedChannels is the per-channel rule.
func TestDNDCoversOnlyListedChannels(t *testing.T) {
	channels := []string{"push"}
	if dndCovers(true, channels, "email") {
		t.Fatal("a push-only window must not suppress email")
	}
	if !dndCovers(true, channels, "push") {
		t.Fatal("a push-only window must suppress push")
	}
	if dndCovers(true, channels, "") {
		t.Fatal("a push-only window does not cover every channel")
	}
	if dndCovers(false, channels, "push") {
		t.Fatal("an inactive window suppresses nothing")
	}
}

// TestDNDStateSuppressesAllChannelsForAMemberWindow proves the member window is
// read once and carried to dispatch.
func TestDNDStateSuppressesAllChannelsForAMemberWindow(t *testing.T) {
	source := &fakePrivacySource{active: true}
	service := newDNDService(source)

	active, channels := service.dndState(context.Background(), EventData{
		EventType:      EventTypeUpdateAvailable,
		UserID:         "user-1",
		OrganizationID: "org-1",
	})
	if !active || len(channels) != 0 {
		t.Fatalf("dndState = (%v, %v), want an all-channel window", active, channels)
	}
	if source.calls != 1 {
		t.Fatalf("privacy calls = %d, want 1", source.calls)
	}
}

// TestDNDStateCarriesTheMemberChannels is the per-channel case end to end.
func TestDNDStateCarriesTheMemberChannels(t *testing.T) {
	source := &fakePrivacySource{active: true, channels: []string{"push"}}
	service := newDNDService(source)

	active, channels := service.dndState(context.Background(), EventData{
		EventType:      EventTypeUpdateAvailable,
		UserID:         "user-1",
		OrganizationID: "org-1",
	})
	if !active || len(channels) != 1 || channels[0] != "push" {
		t.Fatalf("dndState = (%v, %v), want the push-only window", active, channels)
	}
}

func TestDNDStateNeverSuppressesCritical(t *testing.T) {
	source := &fakePrivacySource{active: true}
	service := newDNDService(source)

	active, _ := service.dndState(context.Background(), EventData{
		EventType:      EventTypeDeviceOffline,
		UserID:         "user-1",
		OrganizationID: "org-1",
	})
	if active {
		t.Fatal("a critical notification must bypass the quiet window")
	}
	if source.calls != 0 {
		t.Fatalf("privacy calls = %d, want 0 for a critical event", source.calls)
	}
}

// TestDNDStateDeliversOnReadError is the fail-open rule.
func TestDNDStateDeliversOnReadError(t *testing.T) {
	source := &fakePrivacySource{err: errors.New("database unavailable")}
	service := newDNDService(source)

	active, _ := service.dndState(context.Background(), EventData{
		EventType:      EventTypeUpdateAvailable,
		UserID:         "user-1",
		OrganizationID: "org-1",
	})
	if active {
		t.Fatal("a failed quiet-window read must deliver")
	}
}

func TestDNDStateWithoutAPrivacySourceDelivers(t *testing.T) {
	service := newDNDService(nil)

	active, _ := service.dndState(context.Background(), EventData{EventType: EventTypeUpdateAvailable})
	if active {
		t.Fatal("a server without a privacy source must deliver")
	}
}

// TestEventSeverityOverrideDrivesSuppression pins the per-organisation weight of
// the unmask notice: the same event bypasses a quiet window when it is critical
// and is held when the organisation sets it to warning.
func TestEventSeverityOverrideDrivesSuppression(t *testing.T) {
	source := &fakePrivacySource{active: true}
	service := newDNDService(source)

	critical := EventData{
		EventType:      EventTypePrivacyUnmask,
		UserID:         "user-1",
		OrganizationID: "org-1",
		Severity:       "critical",
	}
	if active, _ := service.dndState(context.Background(), critical); active {
		t.Fatal("a critical override must bypass the quiet window")
	}

	warning := critical
	warning.Severity = "warning"
	if active, _ := service.dndState(context.Background(), warning); !active {
		t.Fatal("a warning override must honour the quiet window")
	}

	// Without an override the table decides, which is critical for this event.
	if active, _ := service.dndState(context.Background(), EventData{
		EventType: EventTypePrivacyUnmask, UserID: "user-1", OrganizationID: "org-1",
	}); active {
		t.Fatal("the table entry for privacy_unmask is critical and must bypass the window")
	}
}
