package hub

import (
	"sync"
	"time"
)

// LocalGrantRevocation is one revoked local-mode lease.
//
// It carries the device it belongs to because a device is told about revocations
// in bulk when it reconnects, and a lease minted for another device must never be
// mentioned in that list.
type LocalGrantRevocation struct {
	GrantID   string `json:"grantId"`
	DeviceID  string `json:"deviceId"`
	UserID    string `json:"userId"`
	RevokedAt int64  `json:"revokedAt"`
}

// LocalGrantRevocations remembers revoked local-mode grants.
//
// The lease is verified on the device, so the server cannot delete it; it can only
// tell the device to stop honouring it. A revocation is therefore both pushed to a
// connected device and kept here, because a device that was offline when the
// revocation happened must still learn about it when it reconnects (R-L-5).
//
// Entries are kept for longer than the longest lease a grant may have (24 h) plus
// a margin. Past that point the grant has expired on its own, so forgetting the
// entry cannot resurrect it.
type LocalGrantRevocations struct {
	entries map[string]LocalGrantRevocation
	now     func() time.Time
	retain  time.Duration
	mu      sync.RWMutex
}

// DefaultLocalGrantRevocationRetention is how long a revocation is remembered:
// the 24 h lease cap plus a day of margin for a device that reconnects late.
const DefaultLocalGrantRevocationRetention = 48 * time.Hour

// NewLocalGrantRevocations creates a store. A non-positive retain falls back to
// DefaultLocalGrantRevocationRetention.
func NewLocalGrantRevocations(retain time.Duration) *LocalGrantRevocations {
	if retain <= 0 {
		retain = DefaultLocalGrantRevocationRetention
	}

	return &LocalGrantRevocations{
		entries: make(map[string]LocalGrantRevocation),
		retain:  retain,
		now:     time.Now,
	}
}

// Revoke records a grant as revoked. Revoking the same grant twice is idempotent
// and keeps the first timestamp, so a retry does not rewrite history.
func (s *LocalGrantRevocations) Revoke(grantID, deviceID, userID string) {
	if grantID == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.entries[grantID]; exists {
		return
	}

	now := s.now()
	s.pruneLocked(now)
	s.entries[grantID] = LocalGrantRevocation{
		GrantID:   grantID,
		DeviceID:  deviceID,
		UserID:    userID,
		RevokedAt: now.UnixMilli(),
	}
}

// IsRevoked reports whether a grant has been revoked and is still remembered.
func (s *LocalGrantRevocations) IsRevoked(grantID string) bool {
	if grantID == "" {
		return false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	_, ok := s.entries[grantID]

	return ok
}

// ForDevice lists the live revocations for one device, oldest first. It is what a
// reconnecting device asks for: a lease revoked while it was offline.
func (s *LocalGrantRevocations) ForDevice(deviceID string) []LocalGrantRevocation {
	if deviceID == "" {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	revocations := make([]LocalGrantRevocation, 0, len(s.entries))
	for _, entry := range s.entries {
		if entry.DeviceID == deviceID {
			revocations = append(revocations, entry)
		}
	}

	// Stable order so a device's own log and a test are deterministic.
	for i := 1; i < len(revocations); i++ {
		for j := i; j > 0 && revocations[j].RevokedAt < revocations[j-1].RevokedAt; j-- {
			revocations[j], revocations[j-1] = revocations[j-1], revocations[j]
		}
	}

	return revocations
}

// Len is the number of remembered revocations, for diagnostics.
func (s *LocalGrantRevocations) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.entries)
}

// pruneLocked drops entries older than the retention. The caller holds the write
// lock.
func (s *LocalGrantRevocations) pruneLocked(now time.Time) {
	cutoff := now.Add(-s.retain).UnixMilli()
	for grantID, entry := range s.entries {
		if entry.RevokedAt < cutoff {
			delete(s.entries, grantID)
		}
	}
}
