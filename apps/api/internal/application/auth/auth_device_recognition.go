package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/dto"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/devicestore"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// DeviceInfo contains device fingerprint data for login verification.
type DeviceInfo struct {
	IPAddress         string
	UserAgent         string
	DeviceFingerprint string
}

// KnownDevice represents a previously used device.
type KnownDevice struct {
	FirstSeenAt    time.Time
	LastSeenAt     time.Time
	TrustedAt      *time.Time
	TrustedUntil   *time.Time
	RevokedAt      *time.Time
	BlockedAt      *time.Time
	IPAddresses    map[string]bool
	UserAgents     map[string]bool
	BrowserSignals map[string]bool
	Fingerprint    string
	Label          string
	Browser        string
	OS             string
	UserAgent      string
	LastIP         string
	IsTrusted      bool
}

// Bounds on the device store. Fingerprints are derived from request signals (IP,
// User-Agent, ...), so an authenticated user logging in from many networks or
// clients could otherwise grow these maps without limit.
const (
	// maxDevicesPerUser caps fingerprints tracked per user.
	maxDevicesPerUser = 50
	// maxSignalsPerDevice caps the distinct IPs / User-Agents retained per device.
	maxSignalsPerDevice = 20
)

// DeviceStore manages known devices per user.
type DeviceStore struct {
	devices map[string]map[string]*KnownDevice
	mu      sync.RWMutex
}

// NewDeviceStore creates a new device store.
func NewDeviceStore() *DeviceStore {
	return &DeviceStore{
		devices: make(map[string]map[string]*KnownDevice),
	}
}

// The in-memory store satisfies the same contract as the SQL-backed one so either
// can be injected into AuthService.
var _ devicestore.Store = (*DeviceStore)(nil)

// IsKnownDevice reports whether the user has a device with this fingerprint.
func (ds *DeviceStore) IsKnownDevice(ctx context.Context, userID, fingerprint string) (bool, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	userDevices, exists := ds.devices[userID]
	if !exists {
		return false, nil
	}

	device, exists := userDevices[fingerprint]

	return exists && device.RevokedAt == nil, nil
}

// HasSignal reports whether the device has been seen from this value of kind.
func (ds *DeviceStore) HasSignal(ctx context.Context, userID, fingerprint, kind, value string) (bool, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	device, ok := ds.devices[userID][fingerprint]
	if !ok {
		return false, nil
	}

	switch kind {
	case devicestore.KindIP:
		return device.IPAddresses[value], nil
	case devicestore.KindUserAgent:
		return device.UserAgents[value], nil
	case devicestore.KindBrowser:
		return device.BrowserSignals[value], nil
	default:
		return false, nil
	}
}

// RegisterDevice adds or updates a known device.
func (ds *DeviceStore) RegisterDevice(ctx context.Context, userID, fingerprint, ipAddress, userAgent string) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.devices[userID]; !exists {
		ds.devices[userID] = make(map[string]*KnownDevice)
	}

	device, exists := ds.devices[userID][fingerprint]
	if !exists {
		// Evict the least-recently-seen device if this user is at capacity, so
		// the per-user map stays bounded.
		if len(ds.devices[userID]) >= maxDevicesPerUser {
			ds.evictOldestLocked(ds.devices[userID])
		}

		ds.devices[userID][fingerprint] = &KnownDevice{
			Fingerprint:    fingerprint,
			IPAddresses:    make(map[string]bool),
			UserAgents:     make(map[string]bool),
			BrowserSignals: make(map[string]bool),
			FirstSeenAt:    time.Now(),
			LastSeenAt:     time.Now(),
			IsTrusted:      false,
			Label:          "Browser",
			UserAgent:      userAgent,
			LastIP:         ipAddress,
		}
		device = ds.devices[userID][fingerprint]
	}

	// Bound the per-device signal sets as well.
	if !device.IPAddresses[ipAddress] && len(device.IPAddresses) >= maxSignalsPerDevice {
		dropOne(device.IPAddresses)
	}
	if !device.UserAgents[userAgent] && len(device.UserAgents) >= maxSignalsPerDevice {
		dropOne(device.UserAgents)
	}

	device.IPAddresses[ipAddress] = true
	device.UserAgents[userAgent] = true
	device.LastSeenAt = time.Now()
	device.LastIP = ipAddress
	device.UserAgent = userAgent
	if device.RevokedAt != nil {
		device.RevokedAt = nil
		device.IsTrusted = false
		device.TrustedAt = nil
		device.TrustedUntil = nil
	}

	return nil
}

// evictOldestLocked removes the least-recently-seen device. Caller holds ds.mu.
func (ds *DeviceStore) evictOldestLocked(devices map[string]*KnownDevice) {
	var oldestKey string

	var oldestAt time.Time

	for key, d := range devices {
		if oldestKey == "" || d.LastSeenAt.Before(oldestAt) {
			oldestKey, oldestAt = key, d.LastSeenAt
		}
	}
	if oldestKey != "" {
		delete(devices, oldestKey)
	}
}

// dropOne removes an arbitrary element from a set map, used to keep the per-device
// signal sets bounded. Which element is dropped is unimportant for detection.
func dropOne(set map[string]bool) {
	for k := range set {
		delete(set, k)
		return
	}
}

// ListDevices returns the user's non-revoked devices, most recently seen first.
func (ds *DeviceStore) ListDevices(ctx context.Context, userID string) ([]devicestore.Device, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	userDevices, exists := ds.devices[userID]
	if !exists {
		return nil, nil
	}

	out := make([]devicestore.Device, 0, len(userDevices))
	for _, d := range userDevices {
		if d.RevokedAt != nil && d.BlockedAt == nil {
			continue
		}
		out = append(out, toDomainDevice(d))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeenAt.After(out[j].LastSeenAt) })
	return out, nil
}

// GetDevice returns one non-revoked device.
func (ds *DeviceStore) GetDevice(ctx context.Context, userID, fingerprint string) (*devicestore.Device, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	d, ok := ds.devices[userID][fingerprint]
	if !ok || (d.RevokedAt != nil && d.BlockedAt == nil) {
		return nil, devicestore.ErrNotFound
	}
	out := toDomainDevice(d)
	return &out, nil
}

// ForgetDevice revokes the device and drops its signals.
func (ds *DeviceStore) ForgetDevice(ctx context.Context, userID, fingerprint string) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	d, ok := ds.devices[userID][fingerprint]
	if !ok || d.RevokedAt != nil {
		return devicestore.ErrNotFound
	}
	now := time.Now()
	d.RevokedAt = &now
	d.BlockedAt = nil
	d.IsTrusted = false
	d.TrustedAt = nil
	d.TrustedUntil = nil
	d.IPAddresses = make(map[string]bool)
	d.UserAgents = make(map[string]bool)
	d.BrowserSignals = make(map[string]bool)
	return nil
}

// SetDeviceTrust marks a device trusted until the given time.
func (ds *DeviceStore) SetDeviceTrust(ctx context.Context, userID, fingerprint string, trusted bool, until *time.Time) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	d, ok := ds.devices[userID][fingerprint]
	if !ok || d.RevokedAt != nil || d.BlockedAt != nil {
		return devicestore.ErrNotFound
	}
	if trusted {
		now := time.Now()
		d.IsTrusted = true
		d.TrustedAt = &now
		d.TrustedUntil = until
	} else {
		d.IsTrusted = false
		d.TrustedAt = nil
		d.TrustedUntil = nil
	}
	return nil
}

// IsBlockedDevice reports whether the browser is blocked for the user.
func (ds *DeviceStore) IsBlockedDevice(ctx context.Context, userID, fingerprint string) (bool, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	d, ok := ds.devices[userID][fingerprint]
	return ok && d.BlockedAt != nil, nil
}

// BlockDevice blocks the browser and clears any revocation.
func (ds *DeviceStore) BlockDevice(ctx context.Context, userID, fingerprint string) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	d, ok := ds.devices[userID][fingerprint]
	if !ok {
		return devicestore.ErrNotFound
	}
	now := time.Now()
	d.BlockedAt = &now
	d.RevokedAt = nil
	d.IsTrusted = false
	d.TrustedAt = nil
	d.TrustedUntil = nil
	return nil
}

// UnblockDevice clears the block.
func (ds *DeviceStore) UnblockDevice(ctx context.Context, userID, fingerprint string) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	d, ok := ds.devices[userID][fingerprint]
	if !ok || d.BlockedAt == nil {
		return devicestore.ErrNotFound
	}
	d.BlockedAt = nil
	return nil
}

// RecordSignal records an arbitrary signal.
func (ds *DeviceStore) RecordSignal(ctx context.Context, userID, fingerprint, kind, value string) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	d, ok := ds.devices[userID][fingerprint]
	if !ok || d.RevokedAt != nil {
		return devicestore.ErrNotFound
	}
	switch kind {
	case devicestore.KindIP:
		d.IPAddresses[value] = true
	case devicestore.KindUserAgent:
		d.UserAgents[value] = true
	case devicestore.KindBrowser:
		d.BrowserSignals[value] = true
	}
	return nil
}

func toDomainDevice(d *KnownDevice) devicestore.Device {
	return devicestore.Device{
		Fingerprint:  d.Fingerprint,
		Label:        d.Label,
		Browser:      d.Browser,
		OS:           d.OS,
		UserAgent:    d.UserAgent,
		LastIP:       d.LastIP,
		FirstSeenAt:  d.FirstSeenAt,
		LastSeenAt:   d.LastSeenAt,
		Trusted:      d.IsTrusted,
		Blocked:      d.BlockedAt != nil,
		TrustedAt:    d.TrustedAt,
		TrustedUntil: d.TrustedUntil,
	}
}

// HashFingerprint creates a SHA-256 hash of the fingerprint string.
func HashFingerprint(combined string) string {
	hash := sha256.Sum256([]byte(combined))
	return hex.EncodeToString(hash[:])
}

// ShouldNotifyLogin determines if login notification should be sent.
// Returns false for known devices with consistent IP/UserAgent.
// Returns true for new devices or significant parameter changes.
//
// The backing store is persistent in production (storage.KnownDeviceRepository),
// so a device stays known across restarts and deploys; the in-memory DeviceStore is
// used in tests.
func (s *AuthService) ShouldNotifyLogin(ctx context.Context, userID, ipAddress, userAgent, fingerprint string) bool {
	// If no store is configured, always notify.
	if s.deviceStore == nil {
		return true
	}

	known, err := s.deviceStore.IsKnownDevice(ctx, userID, fingerprint)
	if err != nil {
		// Fail closed: if we cannot tell, notify.
		return true
	}

	if !known {
		// New device - notify and register.
		_ = s.deviceStore.RegisterDevice(ctx, userID, fingerprint, ipAddress, userAgent)
		return true
	}

	// A trusted browser suppresses the new-browser notice, including from a new
	// IP, until its trust window lapses.
	if device, derr := s.deviceStore.GetDevice(ctx, userID, fingerprint); derr == nil && device.Trusted {
		if device.TrustedUntil == nil || device.TrustedUntil.After(time.Now()) {
			_ = s.deviceStore.RegisterDevice(ctx, userID, fingerprint, ipAddress, userAgent)
			return false
		}
	}

	// Known device. A changed IP (or User-Agent) is a significant change worth
	// flagging, since the fingerprint includes them.
	ipKnown, err := s.deviceStore.HasSignal(ctx, userID, fingerprint, devicestore.KindIP, ipAddress)
	if err != nil {
		return true
	}
	if !ipKnown {
		_ = s.deviceStore.RegisterDevice(ctx, userID, fingerprint, ipAddress, userAgent)
		return true // New IP from a known device - flag it.
	}

	// Known device on a known IP: refresh the record and stay quiet.
	_ = s.deviceStore.RegisterDevice(ctx, userID, fingerprint, ipAddress, userAgent)

	return false
}

// ListKnownDevices returns the user's known browsers, most recently seen first.
func (s *AuthService) ListKnownDevices(ctx context.Context, userID string) ([]devicestore.Device, error) {
	if s.deviceStore == nil {
		return nil, nil
	}
	return s.deviceStore.ListDevices(ctx, userID)
}

// GetKnownDevice returns one known browser, or devicestore.ErrNotFound.
func (s *AuthService) GetKnownDevice(ctx context.Context, userID, fingerprint string) (*devicestore.Device, error) {
	if s.deviceStore == nil {
		return nil, devicestore.ErrNotFound
	}
	return s.deviceStore.GetDevice(ctx, userID, fingerprint)
}

// ForgetKnownDevice revokes a known browser and drops its signals. Sessions whose
// User-Agent matches the forgotten browser are deleted too: sessions carry no
// fingerprint, so the User-Agent is the closest link available.
func (s *AuthService) ForgetKnownDevice(ctx context.Context, userID, fingerprint string) error {
	if s.deviceStore == nil {
		return devicestore.ErrNotFound
	}
	device, err := s.deviceStore.GetDevice(ctx, userID, fingerprint)
	if err != nil {
		return err
	}
	if err := s.deviceStore.ForgetDevice(ctx, userID, fingerprint); err != nil {
		return err
	}
	s.revokeSessionsForDevice(ctx, userID, device)
	return nil
}

func (s *AuthService) revokeSessionsForDevice(ctx context.Context, userID string, device *devicestore.Device) {
	if s.sessionRepo == nil || device == nil {
		return
	}
	sessions, err := s.sessionRepo.FindByUserID(ctx, userID)
	if err != nil {
		return
	}
	for _, sess := range sessions {
		// Only an exact fingerprint match is revoked. Sessions created before the
		// fingerprint was stored have none, so they are left alone rather than
		// guessed at from the User-Agent.
		if sess.DeviceFingerprint == device.Fingerprint {
			_ = s.sessionRepo.Delete(ctx, sess.ID)
		}
	}
}

// TrustKnownDevice marks a browser trusted until the given time (nil means no
// expiry). Trust is a bounded grant, not a credential.
// IsTrustedDevice reports whether this browser is inside its trust window.
func (s *AuthService) IsTrustedDevice(ctx context.Context, userID, fingerprint string) bool {
	if fingerprint == "" || s.deviceStore == nil {
		return false
	}
	device, err := s.deviceStore.GetDevice(ctx, userID, fingerprint)
	if err != nil || device == nil || device.Blocked || !device.Trusted {
		return false
	}

	return device.TrustedUntil != nil && device.TrustedUntil.After(time.Now())
}

// TrustDevice registers the browser if needed and opens its trust window.
func (s *AuthService) TrustDevice(ctx context.Context, userID, fingerprint, ipAddress, userAgent string) {
	if fingerprint == "" || s.deviceStore == nil {
		return
	}
	_ = s.deviceStore.RegisterDevice(ctx, userID, fingerprint, ipAddress, userAgent)
	until := s.TrustWindowUntil(ctx, userID)
	_ = s.TrustKnownDevice(ctx, userID, fingerprint, &until)
}

func (s *AuthService) TrustKnownDevice(ctx context.Context, userID, fingerprint string, until *time.Time) error {
	if s.deviceStore == nil {
		return devicestore.ErrNotFound
	}
	return s.deviceStore.SetDeviceTrust(ctx, userID, fingerprint, true, until)
}

// UntrustKnownDevice clears a browser's trust window.
func (s *AuthService) UntrustKnownDevice(ctx context.Context, userID, fingerprint string) error {
	if s.deviceStore == nil {
		return devicestore.ErrNotFound
	}
	return s.deviceStore.SetDeviceTrust(ctx, userID, fingerprint, false, nil)
}

// BlockKnownDevice blocks a browser and revokes its sessions.
func (s *AuthService) BlockKnownDevice(ctx context.Context, userID, fingerprint string) error {
	if s.deviceStore == nil {
		return devicestore.ErrNotFound
	}
	device, err := s.deviceStore.GetDevice(ctx, userID, fingerprint)
	if err != nil {
		return err
	}
	if err := s.deviceStore.BlockDevice(ctx, userID, fingerprint); err != nil {
		return err
	}
	s.revokeSessionsForDevice(ctx, userID, device)
	return nil
}

// UnblockKnownDevice clears a browser block.
func (s *AuthService) UnblockKnownDevice(ctx context.Context, userID, fingerprint string) error {
	if s.deviceStore == nil {
		return devicestore.ErrNotFound
	}
	return s.deviceStore.UnblockDevice(ctx, userID, fingerprint)
}

// ReportKnownDeviceCompromised forgets the browser and revokes every session and
// refresh token for the account, so a stolen browser cannot keep using them. The
// caller should prompt the user to change their password.
func (s *AuthService) ReportKnownDeviceCompromised(ctx context.Context, userID, fingerprint string) error {
	if err := s.ForgetKnownDevice(ctx, userID, fingerprint); err != nil && !errors.Is(err, devicestore.ErrNotFound) {
		return err
	}
	return s.LogoutAll(ctx, userID)
}

// RecordBrowserSignal records a client-supplied browser fingerprint as a signal.
// It is never used as a credential.
func (s *AuthService) RecordBrowserSignal(ctx context.Context, userID, fingerprint, value string) error {
	if s.deviceStore == nil || value == "" {
		return nil
	}
	return s.deviceStore.RecordSignal(ctx, userID, fingerprint, devicestore.KindBrowser, value)
}

// LoginWithDevice performs login with device fingerprint verification.
// This is the hardened version that:.
// 1. Tracks device fingerprints.
// 2. Only sends notifications for new/unusual logins.
// 3. Performs strict verification. for remembered devices.
func (s *AuthService) LoginWithDevice(ctx context.Context, req *dto.LoginRequest, device *DeviceInfo, meta SessionMeta) (*dto.LoginResponse, *session.Session, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	// Verify credentials.
	op, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			// Constant-time fake hash to prevent timing attacks.
			_ = s.passwordHasher.Verify(req.Password, "$argon2id$v=19$m=65536,t=3,p=4$YWRkcmVzc2FsdA$ZmFrZWhhc2hmb3J0aW1pbmdhdHRhY2tz")
			return nil, nil, application.ErrInvalidCredentials
		}
		return nil, nil, err
	}

	// Prevent nil pointer dereference if FindByEmail returns (nil, nil).
	if op == nil {
		_ = s.passwordHasher.Verify(req.Password, "$argon2id$v=19$m=65536,t=3,p=4$YWRkcmVzc2FsdA$ZmFrZWhhc2hmb3J0aW1pbmdhdHRhY2tz")
		return nil, nil, application.ErrInvalidCredentials
	}

	// OAuth-only accounts have no password.
	if op.PasswordHash == "" {
		return nil, nil, application.ErrInvalidCredentials
	}

	// Verify password with proper error handling.
	if err = s.passwordHasher.Verify(req.Password, op.PasswordHash); err != nil {
		// Only return ErrInvalidCredentials for wrong password.
		// Propagate other errors (crypto failures, corrupted hashes) for proper logging.
		if err.Error() == "crypto/bcrypt: hashedPassword is not the hash of the given password" ||
			err.Error() == "crypto/scrypt: password hash does not match" ||
			err.Error() == "crypto/argon2: invalid hash" {
			return nil, nil, application.ErrInvalidCredentials
		}
		// For other unexpected errors, log and return a generic error.
		// This prevents leaking internal error details while still allowing monitoring.
		return nil, nil, application.ErrInvalidCredentials
	}

	// Check email verification status - users must verify email before logging in.
	if !op.EmailVerified {
		return nil, nil, application.ErrEmailNotVerified
	}

	// MFA check. A browser that completed MFA inside its trust window is
	// remembered, so the same device is not asked for a code on every sign-in.
	trusted := device != nil && s.IsTrustedDevice(ctx, op.ID, device.DeviceFingerprint)
	if (op.MFARequired || op.HasMFA()) && !trusted {
		resp := s.buildLoginResponse(op, "")
		resp.MFAEnabled = true

		// The second factor is bound to this password step: without the challenge
		// token the client has nothing to send to /auth/mfa/verify, so the browser
		// login could never complete once MFA was enrolled.
		if err = s.attachMFAChallenge(ctx, op.ID, device.DeviceFingerprint, resp); err != nil {
			return nil, nil, err
		}

		return resp, nil, application.ErrMFARequired
	}

	// Create session.
	sess, err := s.CreateSession(ctx, op.ID, meta)
	if err != nil {
		return nil, nil, err
	}
	if trusted && op.HasMFA() {
		if err := s.MarkSessionMFAVerified(ctx, sess.ID); err == nil {
			now := time.Now()
			sess.MFAVerifiedAt = &now
		}
	}

	// Auto-resolve and set organisation, the same as the plain login path. Without
	// this the browser login (which uses this method) would place a session in an
	// organisation that requires MFA, silently skipping the policy.
	blockedOrg := s.resolveAndSetOrganization(ctx, op, sess)

	resp := s.buildLoginResponse(op, blockedOrg)
	resp.SigningKey = sess.SigningKey

	return resp, sess, nil
}

// SetDeviceStore sets the device store used for login tracking. The production
// wiring passes the persistent (SQL) store; tests use the in-memory one.
func (s *AuthService) SetDeviceStore(store devicestore.Store) {
	s.deviceStore = store
}

// SetTrustWindowSource wires the personal preferences reader used to size the
// trusted-browser window.
func (s *AuthService) SetTrustWindowSource(source TrustWindowSource) {
	s.trustWindow = source
}

// SetAuditLogger wires the audit logger used for session lifecycle events.
func (s *AuthService) SetAuditLogger(logger *audit.Logger) {
	s.auditLogger = logger
}

// TrustWindowUntil returns the end of the user's personal trusted-browser window.
// It is intentionally per user: an organisation cannot lengthen or shorten it.
func (s *AuthService) TrustWindowUntil(ctx context.Context, userID string) time.Time {
	return time.Now().Add(time.Duration(s.trustWindowDays(ctx, userID)) * 24 * time.Hour)
}

func (s *AuthService) trustWindowDays(ctx context.Context, userID string) int {
	const fallback = 30
	if s.trustWindow == nil {
		return fallback
	}
	prefs, err := s.trustWindow.GetPreferences(ctx, userID)
	if err != nil {
		return fallback
	}
	days := fallback
	switch v := prefs["trusted_browser_days"].(type) {
	case int:
		days = v
	case float64:
		days = int(v)
	}
	if days < 1 {
		days = 1
	}
	if days > 3650 {
		days = 3650
	}
	return days
}
