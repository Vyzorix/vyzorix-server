package storage

import (
	"context"
	"testing"
	"time"
)

// TestKnownDeviceRepo_BlockUnblockAndLegacyLabel covers the block lifecycle and
// the legacy-row enrichment: a row with no label/browser/OS is labelled from its
// stored User-Agent signal, and a blocked row survives list/purge until unblocked.
func TestKnownDeviceRepo_BlockUnblockAndLegacyLabel(t *testing.T) {
	r := newKnownDeviceRepo(t)
	ctx := context.Background()

	const (
		op = "op-1"
		fp = "fp-1"
		ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	)
	now := time.Now().UnixMilli()

	// Seed a pre-trust-columns row: no label/browser/os/user_agent/last_ip.
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO known_devices (user_id, fingerprint, first_seen_at, last_seen_at, is_trusted)
		 VALUES (?, ?, ?, ?, 1)`, op, fp, now, now); err != nil {
		t.Fatalf("seed legacy device: %v", err)
	}
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO known_device_signals (user_id, fingerprint, kind, value, seen_at)
		 VALUES (?, ?, 'ua', ?, ?)`, op, fp, ua, now); err != nil {
		t.Fatalf("seed ua signal: %v", err)
	}

	devices, err := r.ListDevices(ctx, op)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(devices) != 1 {
		t.Fatalf("devices = %d, want 1", len(devices))
	}
	if devices[0].Browser != "Chrome" || devices[0].OS != "Windows" || devices[0].Label != "Chrome on Windows" {
		t.Fatalf("legacy row = %+v, want Chrome on Windows", devices[0])
	}

	if err := r.BlockDevice(ctx, op, fp); err != nil {
		t.Fatalf("BlockDevice: %v", err)
	}
	blocked, err := r.IsBlockedDevice(ctx, op, fp)
	if err != nil {
		t.Fatalf("IsBlockedDevice: %v", err)
	}
	if !blocked {
		t.Fatal("device should be blocked")
	}

	devices, err = r.ListDevices(ctx, op)
	if err != nil {
		t.Fatalf("ListDevices after block: %v", err)
	}
	if len(devices) != 1 || !devices[0].Blocked {
		t.Fatalf("blocked device missing from list: %+v", devices)
	}

	// A new device registration must not purge the blocked row.
	if err := r.RegisterDevice(ctx, op, "fp-2", "203.0.113.10", "UA"); err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	devices, err = r.ListDevices(ctx, op)
	if err != nil {
		t.Fatalf("ListDevices with second device: %v", err)
	}
	if len(devices) != 2 {
		t.Fatalf("devices = %d, want blocked + active = 2", len(devices))
	}

	if err := r.UnblockDevice(ctx, op, fp); err != nil {
		t.Fatalf("UnblockDevice: %v", err)
	}
	blocked, err = r.IsBlockedDevice(ctx, op, fp)
	if err != nil {
		t.Fatalf("IsBlockedDevice after unblock: %v", err)
	}
	if blocked {
		t.Fatal("device should be unblocked")
	}
}
