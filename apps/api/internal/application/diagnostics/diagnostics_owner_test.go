package diagnostics

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
)

// Diagnostics exposes private device data, so only the device owner may read it.
func TestOwnsDevice(t *testing.T) {
	dev := &device.Device{UserID: "owner-1", OrganizationID: "org-1"}

	cases := []struct {
		name   string
		orgID  string
		userID string
		want   bool
	}{
		{"owner in the org", "org-1", "owner-1", true},
		{"non-owner", "org-1", "member-2", false},
		{"owner but another org", "org-2", "owner-1", false},
		{"no user", "org-1", "", false},
		{"device with no owner", "org-1", "member-2", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := dev
			if tc.name == "device with no owner" {
				candidate = &device.Device{OrganizationID: "org-1"}
			}
			if got := ownsDevice(candidate, tc.orgID, tc.userID); got != tc.want {
				t.Fatalf("ownsDevice = %v, want %v", got, tc.want)
			}
		})
	}
}
