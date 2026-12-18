package notification

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	domainnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

type fakeDigestQueue struct{}

func (fakeDigestQueue) Enqueue(context.Context, domainnotification.DigestItem) error { return nil }
func (fakeDigestQueue) DueUsers(context.Context, time.Time) ([]domainnotification.DigestDue, error) {
	return nil, nil
}
func (fakeDigestQueue) ListForUser(context.Context, string, time.Time) ([]domainnotification.DigestItem, error) {
	return nil, nil
}
func (fakeDigestQueue) Delete(context.Context, []string) error { return nil }

func newDigestService(queue DigestQueue) *Service {
	return &Service{
		digest: queue,
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// TestShouldDigest pins what may be batched: estate chatter only. A critical
// event or a message addressed to the person is never delayed.
func TestShouldDigest(t *testing.T) {
	service := newDigestService(fakeDigestQueue{})
	enabled := &user.NotificationSettings{DigestEnabled: true}

	cases := []struct {
		name     string
		settings *user.NotificationSettings
		event    EventType
		service  *Service
		want     bool
	}{
		{"estate update is batched", enabled, EventTypeUpdateAvailable, service, true},
		{"critical is never batched", enabled, EventTypeDeviceOffline, service, false},
		{"a direct message is never batched", enabled, EventTypePrivacyUnmask, service, false},
		{"digest off delivers immediately", &user.NotificationSettings{}, EventTypeUpdateAvailable, service, false},
		{"no queue delivers immediately", enabled, EventTypeUpdateAvailable, &Service{}, false},
	}

	for _, tc := range cases {
		if got := tc.service.shouldDigest(tc.settings, EventData{EventType: tc.event}); got != tc.want {
			t.Errorf("%s: shouldDigest = %v, want %v", tc.name, got, tc.want)
		}
	}
}

type failingDigestQueue struct{ fakeDigestQueue }

func (failingDigestQueue) Enqueue(context.Context, domainnotification.DigestItem) error {
	return errors.New("queue unavailable")
}

// TestDigestQueueFailureFallsBackWithSettings is the regression test for a nil
// settings set on the fail-open path: dispatch reads the enabled channels from
// it, so a nil value panicked instead of delivering.
func TestDigestQueueFailureFallsBackWithSettings(t *testing.T) {
	service := newDigestService(failingDigestQueue{})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("enqueueDigest panicked on a queue failure: %v", r)
		}
	}()

	service.enqueueDigest(context.Background(), EventData{
		UserID:    "user-1",
		EventType: EventTypeUpdateAvailable,
		AlertType: "Update available",
	}, &user.NotificationSettings{Enabled: true, Channels: []string{"email"}})
}
