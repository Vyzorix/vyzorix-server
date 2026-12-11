package config

import "testing"

func TestParseShardCount(t *testing.T) {
	t.Setenv("SHARD_COUNT", "")
	n, set, err := parseShardCount()
	if err != nil || set || n != 1 {
		t.Fatalf("unset: n=%d set=%v err=%v, want 1/false/nil", n, set, err)
	}

	t.Setenv("SHARD_COUNT", "10")
	n, set, err = parseShardCount()
	if err != nil || !set || n != 10 {
		t.Fatalf("10: n=%d set=%v err=%v, want 10/true/nil", n, set, err)
	}

	for _, bad := range []string{"0", "-1", "65", "abc"} {
		t.Setenv("SHARD_COUNT", bad)
		if _, _, err := parseShardCount(); err == nil {
			t.Errorf("SHARD_COUNT=%q must be rejected", bad)
		}
	}
}

func TestLoadShardBreakerAndTelemetryRetryConfig(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("DATABASE_BACKEND", "sqlite")
	t.Setenv("DATABASE_URL", ":memory:")
	t.Setenv("API_KEY_primary", "test-key")
	t.Setenv("JWT_SECRET", "test-jwt-secret-that-is-long-enough")
	t.Setenv("SESSION_SECRET", "test-session-secret-that-is-long-enough")
	t.Setenv("SERVER_API_TOKEN", "0123456789abcdef0123456789abcdef")
	t.Setenv("SHARD_COUNT", "3")
	t.Setenv("SHARD_BREAKER_THRESHOLD", "9")
	t.Setenv("SHARD_BREAKER_COOLDOWN_MS", "1234")
	t.Setenv("SHARD_HEALTH_INTERVAL_MS", "4321")
	t.Setenv("TELEMETRY_WRITE_RETRY_MAX", "7")
	t.Setenv("TELEMETRY_SHARDING_ENABLED", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ShardBreakerThreshold != 9 {
		t.Errorf("threshold = %d, want 9", cfg.ShardBreakerThreshold)
	}
	if cfg.ShardBreakerCooldown.Milliseconds() != 1234 {
		t.Errorf("cooldown = %v, want 1234ms", cfg.ShardBreakerCooldown)
	}
	if cfg.ShardHealthInterval.Milliseconds() != 4321 {
		t.Errorf("health interval = %v, want 4321ms", cfg.ShardHealthInterval)
	}
	if cfg.TelemetryWriteRetryMax != 7 {
		t.Errorf("retry max = %d, want 7", cfg.TelemetryWriteRetryMax)
	}
	if cfg.TelemetryShardingEnabled {
		t.Error("TELEMETRY_SHARDING_ENABLED=false did not disable sharding")
	}
}

func setBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("NODE_ENV", "development")
	t.Setenv("DATABASE_BACKEND", "sqlite")
	t.Setenv("DATABASE_URL", ":memory:")
	t.Setenv("API_KEY_primary", "test-key")
	t.Setenv("JWT_SECRET", "test-jwt-secret-that-is-long-enough")
	t.Setenv("SESSION_SECRET", "test-session-secret-that-is-long-enough")
	t.Setenv("SERVER_API_TOKEN", "0123456789abcdef0123456789abcdef")
}

func TestLoadAutoSizesConcurrencyFromVM(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("WS_MAX_CONNECTIONS", "")
	t.Setenv("AUTH_MAX_CONCURRENT", "")
	t.Setenv("PTY_MAX_SESSIONS", "")
	t.Setenv("SUBSCRIPTION_WORKERS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.WSMaxConnections <= 0 {
		t.Errorf("WSMaxConnections = %d, want VM-derived > 0", cfg.WSMaxConnections)
	}
	if cfg.AuthMaxConcurrent <= 0 {
		t.Errorf("AuthMaxConcurrent = %d, want VM-derived > 0", cfg.AuthMaxConcurrent)
	}
	if cfg.PTYMaxSessions <= 0 {
		t.Errorf("PTYMaxSessions = %d, want VM-derived > 0", cfg.PTYMaxSessions)
	}
	if cfg.SubscriptionWorkers <= 0 {
		t.Errorf("SubscriptionWorkers = %d, want VM-derived > 0", cfg.SubscriptionWorkers)
	}
	if cfg.WSReadBufferBytes != 4096 || cfg.WSWriteBufferBytes != 4096 {
		t.Errorf("WS buffers = %d/%d, want 4096/4096", cfg.WSReadBufferBytes, cfg.WSWriteBufferBytes)
	}
	if cfg.DBMaxOpenConnsPerShard != 50 || cfg.DBMaxIdleConnsPerShard != 25 {
		t.Errorf("per-shard pool = %d/%d, want 50/25", cfg.DBMaxOpenConnsPerShard, cfg.DBMaxIdleConnsPerShard)
	}
}

func TestLoadExplicitConcurrencyOverridesWin(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("WS_MAX_CONNECTIONS", "12345")
	t.Setenv("AUTH_MAX_CONCURRENT", "2")
	t.Setenv("PTY_MAX_SESSIONS", "34")
	t.Setenv("SUBSCRIPTION_WORKERS", "56")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.WSMaxConnections != 12345 || cfg.AuthMaxConcurrent != 2 || cfg.PTYMaxSessions != 34 || cfg.SubscriptionWorkers != 56 {
		t.Fatalf("overrides not applied: ws=%d auth=%d pty=%d subs=%d",
			cfg.WSMaxConnections, cfg.AuthMaxConcurrent, cfg.PTYMaxSessions, cfg.SubscriptionWorkers)
	}
}
