// Package stepup models the short-lived, action-scoped proof required before a
// sensitive account action. It is deliberately separate from a session's MFA
// state: proving a code for one action never elevates the whole session.
package stepup

import (
	"context"
	"errors"
	"time"
)

// ErrChallengeNotFound is returned when a challenge id is unknown.
var ErrChallengeNotFound = errors.New("step-up challenge not found")

// Method is how the member can prove possession.
const (
	MethodTOTP       = "totp"
	MethodBackupCode = "backup_code"
	MethodEmail      = "email"
	MethodWebAuthn   = "webauthn"
)

// Challenge is one issued proof request.
type Challenge struct {
	ID         string
	UserID     string
	SessionID  string
	Action     string
	Resource   string
	Method     string
	CodeHash   string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	ConsumedAt *time.Time
	Attempts   int
}

// IsExpired reports whether the challenge is past its window.
func (c *Challenge) IsExpired(now time.Time) bool {
	return now.After(c.ExpiresAt)
}

// IsConsumed reports whether the challenge has already been used.
func (c *Challenge) IsConsumed() bool {
	return c.ConsumedAt != nil
}

// Repository persists challenges.
type Repository interface {
	Create(ctx context.Context, c *Challenge) error
	GetByID(ctx context.Context, id string) (*Challenge, error)
	IncrementAttempts(ctx context.Context, id string) error
	Consume(ctx context.Context, id string, at time.Time) error
	DeleteExpired(ctx context.Context, before time.Time) (int, error)
}
