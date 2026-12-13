// Package session provides session cookie management.
package session

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	CookieName = "vyz_session"
	// CookieMaxAge is the fallback when a caller has no session expiry. It matches
	// the 14-day never-expire inactivity window; callers should prefer
	// CreateCookieForExpiry so the cookie and the session expire together.
	CookieMaxAge     = 14 * 24 * 60 * 60
	CookiePath       = "/"
	EncryptionKeyLen = 32
)

var (
	ErrInvalidCookie    = errors.New("invalid session cookie")
	ErrExpiredCookie    = errors.New("session cookie expired")
	ErrDecryptionFailed = errors.New("cookie decryption failed")
)

// Repository defines the interface for session persistence.
type Repository interface {
	FindByID(ctx context.Context, id string) (*Session, error)
	FindByUserID(ctx context.Context, userID string) ([]*Session, error)
	Create(ctx context.Context, s *Session) error
	// UpdateSessionMeta backfills the client IP and user agent on a session
	// created before those fields were captured.
	UpdateSessionMeta(ctx context.Context, id, ipAddress, userAgent string) error
	// TouchActivity records the last authenticated request on a session.
	TouchActivity(ctx context.Context, id string, at time.Time) error
	// SetStepUp records or clears the action-scoped proof on a session.
	SetStepUp(ctx context.Context, id string, at *time.Time, actions []string) error
	Delete(ctx context.Context, id string) error
	DeleteByUserID(ctx context.Context, userID string) error
	DeleteExpired(ctx context.Context) (int, error)
	Extend(ctx context.Context, id string, newExpiry time.Time) error
	RevokeAllUserSessions(ctx context.Context, userID string) error
}

// Session represents an authentication session.
type Session struct {
	ExpiresAt              time.Time
	CreatedAt              time.Time
	LastActivityAt         *time.Time
	StepUpAt               *time.Time
	MFAVerifiedAt          *time.Time
	ID                     string
	UserID                 string
	SelectedOrganizationID string
	IPAddress              string
	UserAgent              string
	StepUpActions          []string
}

// Manager handles encrypted session cookies for HttpOnly cookie auth.
type Manager struct {
	sessionRepo   Repository
	encryptionKey []byte
	// cookieSecure is the Secure attribute on the session cookie. It defaults to
	// true and only a development build turns it off: a Secure cookie is never sent
	// over plain HTTP, so a local run against http://localhost cannot authenticate at
	// all. Production must keep it on, or the session cookie travels in the clear.
	cookieSecure bool
}

// NewManager creates a new session manager with the given secret.
func NewManager(secret string) *Manager {
	h := sha512.New()
	h.Write([]byte(secret))
	fullHash := h.Sum(nil)
	key := make([]byte, EncryptionKeyLen)
	copy(key, fullHash)

	return &Manager{
		encryptionKey: key,
		// Secure by default. SetInsecureCookie flips it for a development build that
		// runs over plain HTTP.
		cookieSecure: true,
	}
}

// SetInsecureCookie disables the Secure attribute on the session cookie.
//
// It exists for local development over http://, where a Secure cookie is dropped
// by every client and authentication is impossible. It must never be called in
// production: without Secure, the session cookie is sent over plain HTTP.
func (sm *Manager) SetInsecureCookie(insecure bool) {
	sm.cookieSecure = !insecure
}

// SetRepository sets the session repository for session management.
func (sm *Manager) SetRepository(repo Repository) {
	sm.sessionRepo = repo
}

// EncryptSessionID encrypts a session ID for storage in a cookie value.
func (sm *Manager) EncryptSessionID(sessionID string) (string, error) {
	block, err := aes.NewCipher(sm.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := make([]byte, aesGCM.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	ciphertext := aesGCM.Seal(nonce, nonce, []byte(sessionID), nil)

	return base64.RawURLEncoding.EncodeToString(ciphertext), nil
}

// DecryptSessionID decrypts a session ID from a cookie value.
func (sm *Manager) DecryptSessionID(cookieValue string) (string, error) {
	ciphertext, err := base64.RawURLEncoding.DecodeString(cookieValue)
	if err != nil {
		return "", fmt.Errorf("%w: invalid base64 encoding", ErrDecryptionFailed)
	}

	block, err := aes.NewCipher(sm.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := aesGCM.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("%w: ciphertext too short", ErrDecryptionFailed)
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]

	plaintext, err := aesGCM.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}

	return string(plaintext), nil
}

// CreateCookie creates an HttpOnly session cookie for the given session.
// The sessionID is encrypted and stored in the cookie value.
func (sm *Manager) CreateCookie(sessionID string) (*http.Cookie, error) {
	encryptedID, err := sm.EncryptSessionID(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt session: %w", err)
	}

	return &http.Cookie{
		Name:     CookieName,
		Value:    encryptedID,
		Path:     CookiePath,
		MaxAge:   CookieMaxAge,
		HttpOnly: true,
		Secure:   sm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}, nil
}

// CreateCookieWithExpiry creates an HttpOnly session cookie with custom expiry.
// The sessionID is encrypted and stored in the cookie value.
func (sm *Manager) CreateCookieWithExpiry(sessionID string, maxAge int) (*http.Cookie, error) {
	encryptedID, err := sm.EncryptSessionID(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt session: %w", err)
	}

	return &http.Cookie{
		Name:     CookieName,
		Value:    encryptedID,
		Path:     CookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   sm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}, nil
}

// CreateCookieForExpirySameSite creates the session cookie with an explicit
// SameSite policy. OAuth callbacks use None so the cookie survives the
// provider-to-app redirect; None always implies Secure.
func (sm *Manager) CreateCookieForExpirySameSite(sessionID string, expiresAt time.Time, sameSite http.SameSite) (*http.Cookie, error) {
	cookie, err := sm.CreateCookieForExpiry(sessionID, expiresAt)
	if err != nil {
		return nil, err
	}
	cookie.SameSite = sameSite
	if sameSite == http.SameSiteNoneMode {
		cookie.Secure = true
	}

	return cookie, nil
}

// CreateCookieForExpiry creates a cookie whose MaxAge matches the session's
// absolute expiry. The cookie and the server session then expire together.
func (sm *Manager) CreateCookieForExpiry(sessionID string, expiresAt time.Time) (*http.Cookie, error) {
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge <= 0 {
		maxAge = CookieMaxAge
	}

	return sm.CreateCookieWithExpiry(sessionID, maxAge)
}

// ClearCookie creates an expired cookie to clear the session.
func (sm *Manager) ClearCookie() *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     CookiePath,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   sm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
}

// ExtractFromCookie extracts the session ID from a session cookie value.
func (sm *Manager) ExtractFromCookie(cookieValue string) (string, error) {
	if cookieValue == "" {
		return "", ErrInvalidCookie
	}

	return sm.DecryptSessionID(cookieValue)
}

// HashUserID creates a SHA-512 hash of a user ID for database lookups.
// Uses SHA-512 for stronger security.
func HashUserID(userID string) string {
	h := sha512.Sum512([]byte(userID))
	return hex.EncodeToString(h[:])
}

// EffectiveLastActivity returns the timestamp the idle clock runs from.
func (s *Session) EffectiveLastActivity() time.Time {
	if s.LastActivityAt != nil {
		return *s.LastActivityAt
	}

	return s.CreatedAt
}

// IdleExpiresAt returns the absolute idle deadline for an idle timeout in
// minutes. A timeout of 0 means no idle limit and returns the zero time.
func (s *Session) IdleExpiresAt(idleTimeoutMinutes int) time.Time {
	if idleTimeoutMinutes <= 0 {
		return time.Time{}
	}

	return s.EffectiveLastActivity().Add(time.Duration(idleTimeoutMinutes) * time.Minute)
}

// ListActiveSessions returns all active (non-expired) sessions for a user.
func (sm *Manager) ListActiveSessions(ctx context.Context, userID string) ([]*Session, error) {
	if sm.sessionRepo == nil {
		return nil, errors.New("session repository not configured")
	}

	sessions, err := sm.sessionRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Filter out expired sessions.
	active := make([]*Session, 0, len(sessions))
	now := time.Now()
	for _, s := range sessions {
		if s.ExpiresAt.After(now) {
			active = append(active, s)
		}
	}

	return active, nil
}

// RevokeSession revokes a specific session by ID.
func (sm *Manager) RevokeSession(ctx context.Context, sessionID string) error {
	if sm.sessionRepo == nil {
		return errors.New("session repository not configured")
	}

	return sm.sessionRepo.Delete(ctx, sessionID)
}
