// Package impersonation holds the rules for break-glass access: an administrator
// acting as another member. The privacy contract forbids silent impersonation, so
// every grant carries a reason, a fresh step-up and a hard expiry, and the client
// must show a banner for the whole lifetime of the grant.
package impersonation

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrActorRequired     = errors.New("impersonation requires an actor")
	ErrSubjectRequired   = errors.New("impersonation requires a subject")
	ErrSelfImpersonation = errors.New("an administrator cannot impersonate themselves")
	ErrReasonRequired    = errors.New("impersonation requires a reason")
	ErrStepUpRequired    = errors.New("impersonation requires a fresh step-up")
	ErrDurationInvalid   = errors.New("impersonation duration is invalid")
)

const (
	// MaxDuration is the longest a single grant may run. Break-glass is for a
	// bounded investigation, not for working as someone else all day.
	MaxDuration = 30 * time.Minute

	// StepUpMaxAge is how fresh the step-up proof must be. Reusing an hours-old
	// step-up would defeat the point of asking again.
	StepUpMaxAge = 5 * time.Minute

	// MinReasonLength keeps "x" from passing as justification.
	MinReasonLength = 8
)

// Grant is one authorised impersonation.
type Grant struct {
	CreatedAt time.Time
	ExpiresAt time.Time
	StepUpAt  time.Time
	ActorID   string
	SubjectID string
	Reason    string
}

// Request is the untrusted input for NewGrant.
type Request struct {
	StepUpAt  time.Time
	ActorID   string
	SubjectID string
	Reason    string
	TTL       time.Duration
}

// NewGrant validates a request and returns the grant it authorises.
//
// now is passed in rather than read from the clock so the rules are testable and
// callers cannot accidentally validate against a stale time.
func NewGrant(req Request, now time.Time) (Grant, error) {
	actor := strings.TrimSpace(req.ActorID)
	subject := strings.TrimSpace(req.SubjectID)
	reason := strings.TrimSpace(req.Reason)

	if actor == "" {
		return Grant{}, ErrActorRequired
	}
	if subject == "" {
		return Grant{}, ErrSubjectRequired
	}
	if actor == subject {
		return Grant{}, ErrSelfImpersonation
	}
	if len(reason) < MinReasonLength {
		return Grant{}, fmt.Errorf("%w: at least %d characters", ErrReasonRequired, MinReasonLength)
	}
	if req.StepUpAt.IsZero() || now.Sub(req.StepUpAt) > StepUpMaxAge {
		return Grant{}, ErrStepUpRequired
	}

	ttl := req.TTL
	if ttl <= 0 {
		ttl = MaxDuration
	}
	if ttl > MaxDuration {
		return Grant{}, fmt.Errorf("%w: at most %s", ErrDurationInvalid, MaxDuration)
	}

	return Grant{
		ActorID:   actor,
		SubjectID: subject,
		Reason:    reason,
		StepUpAt:  req.StepUpAt,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
	}, nil
}
