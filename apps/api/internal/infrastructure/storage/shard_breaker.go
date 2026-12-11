package storage

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// ErrShardUnavailable is returned when a shard's breaker is open and a caller
// that cannot degrade to an empty result asked for a write.
var ErrShardUnavailable = errors.New("storage: shard unavailable")

// BreakerState is the state of one shard's circuit breaker.
type BreakerState int

const (
	// BreakerClosed means the shard is healthy and calls flow through.
	BreakerClosed BreakerState = iota
	// BreakerOpen means the shard is failing; calls are short-circuited.
	BreakerOpen
	// BreakerHalfOpen means the cooldown elapsed; one probe is allowed through.
	BreakerHalfOpen
)

func (s BreakerState) String() string {
	switch s {
	case BreakerOpen:
		return "open"
	case BreakerHalfOpen:
		return "half-open"
	default:
		return "closed"
	}
}

// ShardBreaker is a per-shard circuit breaker. It opens after threshold
// consecutive failures, stays open for cooldown, then allows one probe at a
// time until a success closes it again. A slow or down shard therefore stops
// receiving calls instead of making every caller wait for a timeout.
type ShardBreaker struct {
	openedAt  time.Time
	now       func() time.Time
	threshold int
	cooldown  time.Duration
	state     BreakerState
	failures  int
	mu        sync.Mutex
	probing   bool
}

// NewShardBreaker builds a breaker. A non-positive threshold defaults to 5 and a
// non-positive cooldown to 30s, matching the configuration defaults.
func NewShardBreaker(threshold int, cooldown time.Duration) *ShardBreaker {
	if threshold <= 0 {
		threshold = 5
	}
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}

	return &ShardBreaker{threshold: threshold, cooldown: cooldown, now: time.Now}
}

// Allow reports whether a call may proceed. In the open state it flips to
// half-open once the cooldown has elapsed and lets exactly one probe through.
func (b *ShardBreaker) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case BreakerClosed:
		return true
	case BreakerOpen:
		if b.now().Sub(b.openedAt) < b.cooldown {
			return false
		}
		b.state = BreakerHalfOpen
		b.probing = true
		return true
	default: // half-open: one probe at a time
		if b.probing {
			return false
		}
		b.probing = true
		return true
	}
}

// RecordSuccess closes the breaker.
func (b *ShardBreaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.state = BreakerClosed
	b.failures = 0
	b.probing = false
}

// RecordFailure counts a failure and opens the breaker at the threshold.
func (b *ShardBreaker) RecordFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.probing = false
	b.failures++
	if b.state == BreakerHalfOpen || b.failures >= b.threshold {
		b.state = BreakerOpen
		b.openedAt = b.now()
		b.failures = 0
	}
}

// State returns the current breaker state.
func (b *ShardBreaker) State() BreakerState {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.state
}

// initBreakers creates one breaker per shard. It is idempotent so tests and
// callers that build a ShardSet by hand still get breakers.
func (s *ShardSet) initBreakers(threshold int, cooldown time.Duration) {
	if s == nil {
		return
	}

	s.breakerMu.Lock()
	defer s.breakerMu.Unlock()

	if len(s.breakers) == s.Count {
		return
	}

	s.breakers = make([]*ShardBreaker, s.Count)
	for i := range s.breakers {
		s.breakers[i] = NewShardBreaker(threshold, cooldown)
	}
}

// ConfigureBreakers sets the breaker threshold/cooldown and (re)builds them.
func (s *ShardSet) ConfigureBreakers(threshold int, cooldown time.Duration) {
	if s == nil {
		return
	}
	s.breakerMu.Lock()
	s.breakers = nil
	s.breakerMu.Unlock()
	s.initBreakers(threshold, cooldown)
}

func (s *ShardSet) breakerFor(i int) *ShardBreaker {
	s.initBreakers(0, 0)
	s.breakerMu.RLock()
	defer s.breakerMu.RUnlock()

	if i < 0 || i >= len(s.breakers) {
		return nil
	}
	return s.breakers[i]
}

// AllowShard reports whether calls to shard i may proceed.
func (s *ShardSet) AllowShard(i int) bool {
	if b := s.breakerFor(i); b != nil {
		return b.Allow()
	}
	return true
}

// RecordShardResult feeds one call result into shard i's breaker.
func (s *ShardSet) RecordShardResult(i int, err error) {
	b := s.breakerFor(i)
	if b == nil {
		return
	}
	if err != nil {
		b.RecordFailure()
		return
	}
	b.RecordSuccess()
}

// BreakerState reports shard i's breaker state.
func (s *ShardSet) BreakerState(i int) BreakerState {
	if b := s.breakerFor(i); b != nil {
		return b.State()
	}
	return BreakerClosed
}

// RunHealthChecks pings every shard on an interval and feeds the result into
// its breaker. A ping is the cheapest liveness probe; a failing shard is marked
// down for metrics and its breaker opens after the configured threshold.
func (s *ShardSet) RunHealthChecks(ctx context.Context, interval time.Duration, log *slog.Logger) {
	if s == nil {
		return
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.checkHealthOnce(ctx, log)
		}
	}
}

func (s *ShardSet) checkHealthOnce(ctx context.Context, log *slog.Logger) {
	for i, sh := range s.Shards {
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := sh.DB().PingContext(pingCtx)
		cancel()

		s.RecordShardResult(i, err)

		s.healthMu.Lock()
		if s.healthErr == nil {
			s.healthErr = map[int]error{}
		}
		s.healthErr[i] = err
		s.healthMu.Unlock()

		if err != nil && log != nil {
			log.Warn("database shard unhealthy", "shard", i, "state", s.BreakerState(i).String(), "err", err)
		}
	}
}

// Healthy reports the last health-check result for shard i. Before the first
// check every shard is treated as healthy.
func (s *ShardSet) Healthy(i int) bool {
	s.healthMu.RLock()
	defer s.healthMu.RUnlock()

	if s.healthErr == nil {
		return true
	}
	return s.healthErr[i] == nil
}

// BreakerStates returns the breaker state of every shard, for metrics.
func (s *ShardSet) BreakerStates() []BreakerState {
	out := make([]BreakerState, s.Count)
	for i := 0; i < s.Count; i++ {
		out[i] = s.BreakerState(i)
	}
	return out
}
