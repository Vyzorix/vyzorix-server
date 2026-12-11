package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

func TestShardBreakerOpensAndHalfOpens(t *testing.T) {
	b := NewShardBreaker(2, 20*time.Millisecond)

	if !b.Allow() {
		t.Fatal("closed breaker must allow")
	}
	b.RecordFailure()
	if b.State() != BreakerClosed {
		t.Fatalf("state after one failure = %v, want closed", b.State())
	}
	b.RecordFailure()
	if b.State() != BreakerOpen {
		t.Fatalf("state after threshold failures = %v, want open", b.State())
	}
	if b.Allow() {
		t.Fatal("open breaker must reject before cooldown")
	}

	time.Sleep(25 * time.Millisecond)
	if !b.Allow() {
		t.Fatal("open breaker must allow a probe after cooldown")
	}
	if b.State() != BreakerHalfOpen {
		t.Fatalf("state after cooldown = %v, want half-open", b.State())
	}
	if b.Allow() {
		t.Fatal("half-open breaker must allow only one probe")
	}
	b.RecordSuccess()
	if b.State() != BreakerClosed {
		t.Fatalf("state after success = %v, want closed", b.State())
	}
}

func TestShardingDisabledRoutesEverythingToShardZero(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 3)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	if got := set.ShardForOrg("org-a"); got == 0 {
		t.Log("org-a hashed to shard 0; using org-b for the enabled assertion")
	}
	set.SetShardingEnabled(false)
	if got := set.ShardForOrg("org-b"); got != 0 {
		t.Fatalf("disabled sharding routed to %d, want 0", got)
	}
	if got := set.ShardForDevice("org-b", "device-1"); got != 0 {
		t.Fatalf("disabled sharding routed device to %d, want 0", got)
	}
	if set.IsHotOrg("org-b") {
		t.Fatal("hot-org fan-out must be off while sharding is disabled")
	}
}

func TestShardedReadDegradesWhenShardOpen(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(filepath.Join(dir, "vyzorix.db"))
	cfg.ForeignKeys = false
	set, err := OpenShards(cfg, 3)
	if err != nil {
		t.Fatalf("OpenShards: %v", err)
	}
	defer func() { _ = set.Close() }()

	repo := NewShardedTelemetryRepository(set)
	ctx := context.Background()
	org := ""
	device := "device-degrade"
	shard := set.ShardForDevice(org, device)

	frame := telemetry.TelemetryFrame{CPUPct: 10}
	if err := repo.Save(ctx, device, []byte(`{"cpuPercent":10}`), frame); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Force the shard's breaker open.
	for i := 0; i < 10; i++ {
		set.RecordShardResult(shard, context.DeadlineExceeded)
	}

	entries, err := repo.List(ctx, device, 10)
	if err != nil {
		t.Fatalf("List on an open shard must degrade, got error: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("degraded List returned %d entries, want 0", len(entries))
	}

	if err := repo.Save(ctx, device, []byte(`{}`), frame); err != ErrShardUnavailable {
		t.Fatalf("Save on an open shard = %v, want ErrShardUnavailable", err)
	}
}
