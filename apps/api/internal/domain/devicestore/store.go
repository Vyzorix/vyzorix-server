// Package devicestore defines the persistence port for known-device tracking used
// by new-device login notifications and the account security surface.
//
// The port lives in domain (not application or infrastructure) so both the
// in-memory implementation in application/auth and the SQL implementation in
// infrastructure/storage can satisfy it without an import cycle: application/auth
// is imported by infrastructure/storage, so a port defined in application/auth
// could not be referenced from storage.
package devicestore

import (
	"context"
	"errors"
	"time"
)

// Signal kinds recorded per device.
const (
	KindIP        = "ip"
	KindUserAgent = "ua"
	// KindBrowser is a client-supplied browser fingerprint. It is a signal, never
	// a credential: the server records it but never authenticates with it.
	KindBrowser = "browser"
)

// ErrNotFound is returned when a device does not exist for the user.
var ErrNotFound = errors.New("known device not found")

// Device is one known browser/device for a user.
type Device struct {
	FirstSeenAt  time.Time
	LastSeenAt   time.Time
	TrustedAt    *time.Time
	TrustedUntil *time.Time
	Fingerprint  string
	Label        string
	Browser      string
	OS           string
	UserAgent    string
	LastIP       string
	Trusted      bool
	Blocked      bool
}

// Store tracks which devices a user has logged in from, so a login from an
// unrecognised device or IP can be flagged and the user can manage the list.
//
// All methods must be safe for concurrent use. Implementations are responsible for
// keeping their own storage bounded: the fingerprint is derived from request
// signals, so it is client-influenced.
type Store interface {
	// IsKnownDevice reports whether the user has a non-revoked device with this fingerprint.
	IsKnownDevice(ctx context.Context, userID, fingerprint string) (bool, error)

	// HasSignal reports whether the device has been seen from this value of kind
	// (KindIP, KindUserAgent or KindBrowser).
	HasSignal(ctx context.Context, userID, fingerprint, kind, value string) (bool, error)

	// RegisterDevice records the device and the observed IP / User-Agent.
	RegisterDevice(ctx context.Context, userID, fingerprint, ipAddress, userAgent string) error

	// ListDevices returns the user's non-revoked devices, most recently seen first.
	ListDevices(ctx context.Context, userID string) ([]Device, error)

	// GetDevice returns one non-revoked device, or ErrNotFound.
	GetDevice(ctx context.Context, userID, fingerprint string) (*Device, error)

	// ForgetDevice revokes the device and drops its signals.
	ForgetDevice(ctx context.Context, userID, fingerprint string) error

	// SetDeviceTrust marks a device trusted until the given time (nil means no
	// expiry). Passing trusted=false clears the trust window.
	SetDeviceTrust(ctx context.Context, userID, fingerprint string, trusted bool, until *time.Time) error

	// IsBlockedDevice reports whether the browser is blocked for the user.
	IsBlockedDevice(ctx context.Context, userID, fingerprint string) (bool, error)

	// BlockDevice blocks the browser and clears any revocation so it remains
	// visible in the list until unblocked.
	BlockDevice(ctx context.Context, userID, fingerprint string) error

	// UnblockDevice clears the block.
	UnblockDevice(ctx context.Context, userID, fingerprint string) error

	// RecordSignal records an arbitrary signal (for example KindBrowser).
	RecordSignal(ctx context.Context, userID, fingerprint, kind, value string) error
}
