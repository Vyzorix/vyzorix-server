package hub_test

import (
	"testing"
	"time"

	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
)

func TestLocalGrantRevocationsRecordAndList(t *testing.T) {
	store := hub.NewLocalGrantRevocations(time.Hour)

	if store.IsRevoked("grant-1") {
		t.Fatal("a fresh store must not report a revocation")
	}

	store.Revoke("grant-1", "device-1", "user-1")
	store.Revoke("grant-2", "device-2", "user-2")

	if !store.IsRevoked("grant-1") {
		t.Fatal("a revoked grant must read as revoked")
	}

	if got := store.Len(); got != 2 {
		t.Fatalf("expected 2 entries, got %d", got)
	}

	forDevice := store.ForDevice("device-1")
	if len(forDevice) != 1 || forDevice[0].GrantID != "grant-1" {
		t.Fatalf("expected only device-1's revocation, got %+v", forDevice)
	}
	if forDevice[0].UserID != "user-1" || forDevice[0].RevokedAt == 0 {
		t.Fatalf("revocation is missing its actor or timestamp: %+v", forDevice[0])
	}
}

func TestLocalGrantRevocationsAreIdempotent(t *testing.T) {
	store := hub.NewLocalGrantRevocations(time.Hour)

	store.Revoke("grant-1", "device-1", "user-1")
	first := store.ForDevice("device-1")[0].RevokedAt

	time.Sleep(2 * time.Millisecond)
	store.Revoke("grant-1", "device-1", "user-1")

	second := store.ForDevice("device-1")[0].RevokedAt
	if first != second {
		t.Fatalf("a repeated revoke rewrote the timestamp: %d -> %d", first, second)
	}
	if got := store.Len(); got != 1 {
		t.Fatalf("expected one entry after a repeat, got %d", got)
	}
}

func TestLocalGrantRevocationsIgnoreAnEmptyGrant(t *testing.T) {
	store := hub.NewLocalGrantRevocations(time.Hour)

	store.Revoke("", "device-1", "user-1")

	if store.Len() != 0 {
		t.Fatal("an empty grant id must not be stored")
	}
	if store.IsRevoked("") {
		t.Fatal("an empty grant id must never read as revoked")
	}
	if store.ForDevice("") != nil {
		t.Fatal("an empty device id must not list revocations")
	}
}

func TestLocalGrantRevocationsExpire(t *testing.T) {
	store := hub.NewLocalGrantRevocations(time.Millisecond)
	store.Revoke("grant-old", "device-1", "user-1")

	// Retention is enforced when a later revocation prunes; waiting past the
	// retention and recording a new one is what a long-running server does.
	time.Sleep(5 * time.Millisecond)
	store.Revoke("grant-new", "device-1", "user-1")

	if store.IsRevoked("grant-old") {
		t.Fatal("a revocation past its retention must be forgotten")
	}
	if !store.IsRevoked("grant-new") {
		t.Fatal("the new revocation must survive the prune")
	}
}
