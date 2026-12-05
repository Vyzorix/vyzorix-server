package auth

import (
	"context"
	"testing"
	"time"
)

// TestShouldNotifyLogin_TrustedBrowserSuppressesNewIP covers the trust model: a
// trusted browser stays quiet even from a new IP until its window lapses.
func TestShouldNotifyLogin_TrustedBrowserSuppressesNewIP(t *testing.T) {
	svc := &AuthService{deviceStore: NewDeviceStore()}
	ctx := context.Background()

	const (
		op = "op-1"
		fp = "fp-1"
	)

	if !svc.ShouldNotifyLogin(ctx, op, "203.0.113.10", "UA-1", fp) {
		t.Fatal("a new browser should notify")
	}

	if err := svc.deviceStore.SetDeviceTrust(ctx, op, fp, true, nil); err != nil {
		t.Fatalf("SetDeviceTrust: %v", err)
	}
	if svc.ShouldNotifyLogin(ctx, op, "198.51.100.7", "UA-2", fp) {
		t.Fatal("a trusted browser should not notify on a new IP")
	}

	past := time.Now().Add(-time.Minute)
	if err := svc.deviceStore.SetDeviceTrust(ctx, op, fp, true, &past); err != nil {
		t.Fatalf("SetDeviceTrust(expired): %v", err)
	}
	if !svc.ShouldNotifyLogin(ctx, op, "198.51.100.8", "UA-3", fp) {
		t.Fatal("an expired trust window should notify again")
	}
}
