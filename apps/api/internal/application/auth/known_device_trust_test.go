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

func TestIsTrustedDeviceHonoursTheTrustWindow(t *testing.T) {
	ctx := context.Background()
	store := NewDeviceStore()
	if err := store.RegisterDevice(ctx, "u1", "fp-1", "203.0.113.5", "UA"); err != nil {
		t.Fatalf("register: %v", err)
	}
	svc := &AuthService{deviceStore: store}

	if svc.IsTrustedDevice(ctx, "u1", "fp-1") {
		t.Fatal("a newly seen device is not trusted")
	}

	until := time.Now().Add(time.Hour)
	if err := store.SetDeviceTrust(ctx, "u1", "fp-1", true, &until); err != nil {
		t.Fatalf("trust: %v", err)
	}
	if !svc.IsTrustedDevice(ctx, "u1", "fp-1") {
		t.Fatal("a device inside its trust window must be trusted")
	}

	past := time.Now().Add(-time.Minute)
	if err := store.SetDeviceTrust(ctx, "u1", "fp-1", true, &past); err != nil {
		t.Fatalf("expire: %v", err)
	}
	if svc.IsTrustedDevice(ctx, "u1", "fp-1") {
		t.Fatal("an expired trust window must not count")
	}

	if svc.IsTrustedDevice(ctx, "u2", "fp-1") {
		t.Fatal("trust must be scoped to the user")
	}
}
