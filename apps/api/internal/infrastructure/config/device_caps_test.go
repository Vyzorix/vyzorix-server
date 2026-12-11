package config

import "testing"

func TestDeviceOrgLimit(t *testing.T) {
	t.Setenv("MAX_DEVICES_PER_ORGANIZATION", "250")
	if got := deviceOrgLimit(); got != 250 {
		t.Fatalf("explicit MAX_DEVICES_PER_ORGANIZATION: got %d, want 250", got)
	}

	t.Setenv("MAX_DEVICES_PER_ORGANIZATION", "")
	t.Setenv("QUOTA_MAX_DEVICES", "50")
	if got := deviceOrgLimit(); got != 50 {
		t.Fatalf("legacy QUOTA_MAX_DEVICES alias: got %d, want 50", got)
	}

	t.Setenv("QUOTA_MAX_DEVICES", "")
	if got := deviceOrgLimit(); got != 500 {
		t.Fatalf("default: got %d, want 500", got)
	}
}
