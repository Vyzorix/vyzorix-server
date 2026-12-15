package session

import (
	"errors"
	"slices"
	"time"
)

// ErrNotFound is returned when a session is not found.
var ErrNotFound = errors.New("session not found")

// Session represents an authentication session.
type Session struct {
	ExpiresAt              time.Time
	CreatedAt              time.Time
	LastActivityAt         *time.Time
	MFAVerifiedAt          *time.Time
	StepUpAt               *time.Time
	UserID                 string
	SelectedOrganizationID string
	ID                     string
	SigningKey             string
	IPAddress              string
	UserAgent              string
	DeviceFingerprint      string
	StepUpActions          []string
	// ImpersonatedBy is the administrator acting as UserID, empty for a normal
	// sign-in. ImpersonationReason is what they said they were doing; the client
	// shows both for the whole lifetime of the session.
	ImpersonatedBy      string
	ImpersonationReason string
	// ImpersonationActorSessionID is the administrator's own session. Ending the
	// break-glass session re-issues that cookie, so the admin returns to their own
	// account instead of being signed out.
	ImpersonationActorSessionID string
}

// IsExpired returns true if the session has expired.
func (s *Session) IsExpired() bool {
	return time.Now().After(s.ExpiresAt)
}

// IsValid returns true if the session is valid (not expired).
func (s *Session) IsValid() bool {
	return !s.IsExpired()
}

// EffectiveLastActivity returns the timestamp the idle clock runs from.
func (s *Session) EffectiveLastActivity() time.Time {
	if s.LastActivityAt != nil {
		return *s.LastActivityAt
	}

	return s.CreatedAt
}

// HasStepUpProof reports whether the session holds a fresh proof for action.
func (s *Session) HasStepUpProof(action string, now time.Time, ttl time.Duration) bool {
	if s.StepUpAt == nil || action == "" {
		return false
	}
	if now.Sub(*s.StepUpAt) > ttl {
		return false
	}

	return slices.Contains(s.StepUpActions, action)
}

// IdleExpiresAt returns the absolute idle deadline for an idle timeout in
// minutes. A timeout of 0 means no idle limit and returns the zero time.
func (s *Session) IdleExpiresAt(idleTimeoutMinutes int) time.Time {
	if idleTimeoutMinutes <= 0 {
		return time.Time{}
	}

	return s.EffectiveLastActivity().Add(time.Duration(idleTimeoutMinutes) * time.Minute)
}

// IsIdleExpired reports whether the idle timeout has elapsed. A timeout of 0
// means no idle limit, so it never expires.
func (s *Session) IsIdleExpired(idleTimeoutMinutes int, now time.Time) bool {
	if idleTimeoutMinutes <= 0 {
		return false
	}

	return now.After(s.IdleExpiresAt(idleTimeoutMinutes))
}

// TimeUntilExpiry returns the duration until the session expires.
func (s *Session) TimeUntilExpiry() time.Duration {
	return time.Until(s.ExpiresAt)
}

// RemainingLifetime returns the remaining lifetime as a percentage (0-100).
func (s *Session) RemainingLifetime() int {
	total := s.ExpiresAt.Sub(s.CreatedAt).Seconds()
	remaining := s.TimeUntilExpiry().Seconds()

	// Avoid division by zero.
	if total == 0 {
		return 0
	}

	return int((remaining / total) * 100)
}

// SessionRevocation represents a revoked session entry.
type SessionRevocation struct {
	TokenHash string
	RevokedAt time.Time
	Reason    string
}
