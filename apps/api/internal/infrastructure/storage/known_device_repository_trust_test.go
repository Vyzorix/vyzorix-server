package storage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/devicestore"
)

// TestKnownDeviceRepo_ListTrustForget covers the account-security surface:
// registration records the browser/OS, new devices are untrusted, trust can be
// granted and withdrawn, and forgetting hides the device until it signs in again.
func TestKnownDeviceRepo_ListTrustForget(t *testing.T) {
	r := newKnownDeviceRepo(t)
	ctx := context.Background()

	const (
		op = "op-1"
		fp = "fp-1"
		ip = "203.0.113.10"
		ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	)

	if err := r.RegisterDevice(ctx, op, fp, ip, ua); err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}

	devices, err := r.ListDevices(ctx, op)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(devices) != 1 {
		t.Fatalf("devices = %d, want 1", len(devices))
	}
	d := devices[0]
	if d.Trusted {
		t.Fatal("a new browser must start untrusted")
	}
	if d.Browser != "Chrome" || d.OS != "Windows" {
		t.Fatalf("browser/os = %q/%q, want Chrome/Windows", d.Browser, d.OS)
	}
	if d.LastIP != ip {
		t.Fatalf("last ip = %q, want %q", d.LastIP, ip)
	}

	until := time.Now().Add(24 * time.Hour)
	if err := r.SetDeviceTrust(ctx, op, fp, true, &until); err != nil {
		t.Fatalf("SetDeviceTrust(true): %v", err)
	}
	got, err := r.GetDevice(ctx, op, fp)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if !got.Trusted || got.TrustedUntil == nil {
		t.Fatalf("trusted=%v until=%v, want a trust window", got.Trusted, got.TrustedUntil)
	}

	if err := r.SetDeviceTrust(ctx, op, fp, false, nil); err != nil {
		t.Fatalf("SetDeviceTrust(false): %v", err)
	}
	got, err = r.GetDevice(ctx, op, fp)
	if err != nil {
		t.Fatalf("GetDevice after untrust: %v", err)
	}
	if got.Trusted || got.TrustedUntil != nil {
		t.Fatalf("trusted=%v until=%v, want trust cleared", got.Trusted, got.TrustedUntil)
	}

	if err := r.ForgetDevice(ctx, op, fp); err != nil {
		t.Fatalf("ForgetDevice: %v", err)
	}
	devices, err = r.ListDevices(ctx, op)
	if err != nil {
		t.Fatalf("ListDevices after forget: %v", err)
	}
	if len(devices) != 0 {
		t.Fatalf("devices after forget = %d, want 0", len(devices))
	}
	known, err := r.IsKnownDevice(ctx, op, fp)
	if err != nil {
		t.Fatalf("IsKnownDevice: %v", err)
	}
	if known {
		t.Fatal("a forgotten browser must not be known")
	}
	if _, err := r.GetDevice(ctx, op, fp); !errors.Is(err, devicestore.ErrNotFound) {
		t.Fatalf("GetDevice after forget = %v, want ErrNotFound", err)
	}

	// Signing in again recreates it as a new, untrusted device.
	if err := r.RegisterDevice(ctx, op, fp, ip, ua); err != nil {
		t.Fatalf("re-RegisterDevice: %v", err)
	}
	got, err = r.GetDevice(ctx, op, fp)
	if err != nil {
		t.Fatalf("GetDevice after re-register: %v", err)
	}
	if got.Trusted {
		t.Fatal("a re-registered browser must start untrusted again")
	}
}
