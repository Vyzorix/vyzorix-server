// Package webauthn models passkey (WebAuthn) credentials and the short-lived
// ceremony sessions that bind a begin step to its finish step.
package webauthn

import (
	"context"
	"errors"
	"time"
)

// Session kinds.
const (
	KindRegistration = "registration"
	KindStepUp       = "step_up"
	// KindLogin is a passkey-first sign-in ceremony. It has no user until the
	// assertion identifies one, so the session row stores an empty user id.
	KindLogin = "login"
)

// ErrNotFound is returned when a credential or ceremony session is unknown.
var ErrNotFound = errors.New("webauthn record not found")

// Credential is one registered passkey. CredentialJSON is the serialized
// go-webauthn credential record; the ID is its base64url credential id.
type Credential struct {
	CreatedAt      time.Time
	LastUsedAt     *time.Time
	ID             string
	UserID         string
	CredentialJSON string
	Label          string
	RPID           string
}

// Session is a ceremony in progress. Data is the serialized WebAuthn
// SessionData; it must be returned unchanged to the finish call.
type Session struct {
	ExpiresAt time.Time
	CreatedAt time.Time
	ID        string
	UserID    string
	Kind      string
	Action    string
	Resource  string
	Data      string
}

// IsExpired reports whether the ceremony window has closed.
func (s *Session) IsExpired(now time.Time) bool {
	return now.After(s.ExpiresAt)
}

// Repository persists credentials and ceremony sessions.
type Repository interface {
	ListCredentials(ctx context.Context, userID string) ([]Credential, error)
	GetCredential(ctx context.Context, id string) (*Credential, error)
	SaveCredential(ctx context.Context, c *Credential) error
	DeleteCredential(ctx context.Context, userID, id string) error

	SaveSession(ctx context.Context, s *Session) error
	GetSession(ctx context.Context, id string) (*Session, error)
	DeleteSession(ctx context.Context, id string) error
	DeleteExpiredSessions(ctx context.Context, before time.Time) error
}
