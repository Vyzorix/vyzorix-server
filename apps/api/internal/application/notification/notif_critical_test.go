package notification

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

func TestCriticalOnlySuppressesNonCritical(t *testing.T) {
	settings := &user.NotificationSettings{CriticalOnly: true}
	if !suppressedByCriticalOnly(settings, EventData{EventType: EventTypeUpdateAvailable}) {
		t.Fatal("a non-critical event must be suppressed in critical-only mode")
	}
}

func TestCriticalOnlyDeliversCritical(t *testing.T) {
	settings := &user.NotificationSettings{CriticalOnly: true}
	if suppressedByCriticalOnly(settings, EventData{EventType: EventTypeDeviceOffline}) {
		t.Fatal("a critical event must be delivered in critical-only mode")
	}
}

func TestCriticalOnlyOffDeliversEverything(t *testing.T) {
	settings := &user.NotificationSettings{CriticalOnly: false}
	if suppressedByCriticalOnly(settings, EventData{EventType: EventTypeUpdateAvailable}) {
		t.Fatal("critical-only mode is off, so nothing is suppressed")
	}
}
