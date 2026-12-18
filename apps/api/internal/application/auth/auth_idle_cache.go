package auth

import (
	"context"
	"sync"
	"time"
)

// idleTimeoutCacheTTL bounds how stale a cached idle-timeout/preferences value
// may be. The preferences cascade changes rarely, so a short TTL removes one
// database round trip from every authenticated request without meaningful risk.
// Set to <= 0 to disable caching (used by tests that must observe changes).
var idleTimeoutCacheTTL = 30 * time.Second

// cachingIdleTimeoutSource memoizes IdleTimeoutMinutes for a short TTL so the
// per-request session check does not re-read the preferences cascade from the
// database on every call.
type cachingIdleTimeoutSource struct {
	inner IdleTimeoutSource
	ttl   time.Duration
	now   func() time.Time

	mu      sync.Mutex
	entries map[string]idleCacheEntry
}

type idleCacheEntry struct {
	minutes int
	expires time.Time
}

func newCachingIdleTimeoutSource(inner IdleTimeoutSource, ttl time.Duration) *cachingIdleTimeoutSource {
	return &cachingIdleTimeoutSource{
		inner:   inner,
		ttl:     ttl,
		now:     time.Now,
		entries: make(map[string]idleCacheEntry),
	}
}

func (c *cachingIdleTimeoutSource) IdleTimeoutMinutes(ctx context.Context, userID, orgID string) (int, error) {
	if c.ttl <= 0 {
		return c.inner.IdleTimeoutMinutes(ctx, userID, orgID)
	}

	key := userID + "\x00" + orgID
	now := c.now()

	c.mu.Lock()
	if e, ok := c.entries[key]; ok && now.Before(e.expires) {
		c.mu.Unlock()
		return e.minutes, nil
	}
	c.mu.Unlock()

	minutes, err := c.inner.IdleTimeoutMinutes(ctx, userID, orgID)
	if err != nil {
		return 0, err
	}

	c.mu.Lock()
	// Opportunistic pruning keeps the map bounded without a background goroutine.
	if len(c.entries) >= 4096 {
		for k, e := range c.entries {
			if !now.Before(e.expires) {
				delete(c.entries, k)
			}
		}
	}
	c.entries[key] = idleCacheEntry{minutes: minutes, expires: now.Add(c.ttl)}
	c.mu.Unlock()

	return minutes, nil
}
