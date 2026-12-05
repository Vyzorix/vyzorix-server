package storage

import (
	"context"
	"database/sql"
	"strings"
	"time"

	devicestore "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/devicestore"
)

// KnownDeviceRepository is the SQLite persistence for known-device tracking used by
// new-device login notifications. It implements auth.DeviceStoreBackend.
//
// Both tables are bounded here, in SQL, so the storage cannot grow without limit
// regardless of how often a client changes its IP or User-Agent:
//   - at most maxKnownDevicesPerUser rows per user, evicting the
//     least-recently-seen device, and
//   - at most maxSignalsPerDevice signals per (device, kind), evicting the oldest.
type KnownDeviceRepository struct {
	db *sql.DB
}

// Bounds mirror the in-memory store's caps.
const (
	maxKnownDevicesPerUser = 50
	maxSignalsPerDevice    = 20
)

// NewKnownDeviceRepository creates a new KnownDeviceRepository.
func NewKnownDeviceRepository(db *sql.DB) *KnownDeviceRepository {
	return &KnownDeviceRepository{db: db}
}

// IsKnownDevice reports whether the user has a device with this fingerprint.
func (r *KnownDeviceRepository) IsKnownDevice(ctx context.Context, userID, fingerprint string) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx,
		`SELECT 1 FROM known_devices WHERE user_id = ? AND fingerprint = ? AND revoked_at IS NULL LIMIT 1`,
		userID, fingerprint).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// HasSignal reports whether the device has been seen from this value of kind.
func (r *KnownDeviceRepository) HasSignal(ctx context.Context, userID, fingerprint, kind, value string) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx,
		`SELECT 1 FROM known_device_signals
		  WHERE user_id = ? AND fingerprint = ? AND kind = ? AND value = ? LIMIT 1`,
		userID, fingerprint, kind, value).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// RegisterDevice records the device and the observed IP / User-Agent, creating the
// device row if needed and applying the per-user and per-device bounds.
func (r *KnownDeviceRepository) RegisterDevice(ctx context.Context, userID, fingerprint, ipAddress, userAgent string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UnixMilli()
	browser, osName := parseUserAgent(userAgent)
	label := browser
	if osName != "" && osName != "Unknown" {
		label = browser + " on " + osName
	}

	var revoked sql.NullInt64
	err = tx.QueryRowContext(ctx,
		`SELECT revoked_at FROM known_devices WHERE user_id = ? AND fingerprint = ? LIMIT 1`,
		userID, fingerprint).Scan(&revoked)
	switch {
	case err == sql.ErrNoRows:
		// Bound the per-user device count before inserting a new one.
		if err := r.evictOldestDeviceIfFull(ctx, tx, userID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO known_devices
			 (user_id, fingerprint, first_seen_at, last_seen_at, is_trusted, label, browser, os, user_agent, last_ip)
			 VALUES (?, ?, ?, ?, 0, ?, ?, ?, ?, ?)`,
			userID, fingerprint, now, now, label, browser, osName, userAgent, ipAddress)
		if err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if revoked.Valid {
			// A forgotten browser that signs in again is a new, untrusted device.
			_, err = tx.ExecContext(ctx,
				`UPDATE known_devices SET last_seen_at = ?, is_trusted = 0, trusted_at = NULL,
				 trusted_until = NULL, revoked_at = NULL, label = ?, browser = ?, os = ?,
				 user_agent = ?, last_ip = ? WHERE user_id = ? AND fingerprint = ?`,
				now, label, browser, osName, userAgent, ipAddress, userID, fingerprint)
		} else {
			_, err = tx.ExecContext(ctx,
				`UPDATE known_devices SET last_seen_at = ?, label = ?, browser = ?, os = ?,
				 user_agent = ?, last_ip = ? WHERE user_id = ? AND fingerprint = ?`,
				now, label, browser, osName, userAgent, ipAddress, userID, fingerprint)
		}
		if err != nil {
			return err
		}
	}

	if err := r.recordSignal(ctx, tx, userID, fingerprint, devicestore.KindIP, ipAddress, now); err != nil {
		return err
	}
	if err := r.recordSignal(ctx, tx, userID, fingerprint, devicestore.KindUserAgent, userAgent, now); err != nil {
		return err
	}

	return tx.Commit()
}

// recordSignal inserts a signal, evicting the oldest for that (device, kind) when
// the per-device cap is reached.
func (r *KnownDeviceRepository) recordSignal(ctx context.Context, tx *sql.Tx, userID, fingerprint, kind, value string, now int64) error {
	if value == "" {
		return nil
	}

	var exists int
	err := tx.QueryRowContext(ctx,
		`SELECT 1 FROM known_device_signals
		  WHERE user_id = ? AND fingerprint = ? AND kind = ? AND value = ? LIMIT 1`,
		userID, fingerprint, kind, value).Scan(&exists)
	if err == nil {
		// Already recorded.
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}

	var count int
	err = tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM known_device_signals
		  WHERE user_id = ? AND fingerprint = ? AND kind = ?`,
		userID, fingerprint, kind).Scan(&count)
	if err != nil {
		return err
	}

	if count >= maxSignalsPerDevice {
		// Evict the oldest signal of this kind.
		_, err = tx.ExecContext(ctx,
			`DELETE FROM known_device_signals
			  WHERE rowid IN (
				SELECT rowid FROM known_device_signals
				 WHERE user_id = ? AND fingerprint = ? AND kind = ?
				 ORDER BY seen_at ASC LIMIT 1
			  )`,
			userID, fingerprint, kind)
		if err != nil {
			return err
		}
	}

	_, err = tx.ExecContext(ctx,
		`INSERT OR REPLACE INTO known_device_signals (user_id, fingerprint, kind, value, seen_at)
		 VALUES (?, ?, ?, ?, ?)`,
		userID, fingerprint, kind, value, now)
	return err
}

// evictOldestDeviceIfFull drops the least-recently-seen device for the user when
// the per-user cap has been reached.
func (r *KnownDeviceRepository) evictOldestDeviceIfFull(ctx context.Context, tx *sql.Tx, userID string) error {
	// Revoked, unblocked rows are dead weight; drop them so they do not count
	// against the active-device cap. Blocked rows must persist.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM known_devices WHERE user_id = ? AND revoked_at IS NOT NULL AND blocked_at IS NULL`, userID); err != nil {
		return err
	}

	var count int
	err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM known_devices WHERE user_id = ? AND revoked_at IS NULL AND blocked_at IS NULL`, userID).Scan(&count)
	if err != nil {
		return err
	}
	if count < maxKnownDevicesPerUser {
		return nil
	}

	var oldest string
	err = tx.QueryRowContext(ctx,
		`SELECT fingerprint FROM known_devices WHERE user_id = ? AND revoked_at IS NULL AND blocked_at IS NULL
		  ORDER BY last_seen_at ASC LIMIT 1`, userID).Scan(&oldest)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx,
		`DELETE FROM known_devices WHERE user_id = ? AND fingerprint = ?`,
		userID, oldest)
	if err != nil {
		return err
	}
	// SQLite does not enforce ON DELETE CASCADE unless foreign_keys is on, so drop
	// the signals explicitly.
	_, err = tx.ExecContext(ctx,
		`DELETE FROM known_device_signals WHERE user_id = ? AND fingerprint = ?`,
		userID, oldest)
	return err
}

// ListDevices returns the user's devices, most recently seen first. Forgotten
// rows are reclaimed here; blocked rows are kept so the block survives sign-in
// attempts. Legacy rows with no label/browser/OS are enriched from their stored
// User-Agent and IP signals.
func (r *KnownDeviceRepository) ListDevices(ctx context.Context, userID string) ([]devicestore.Device, error) {
	if _, err := r.db.ExecContext(ctx,
		`DELETE FROM known_devices WHERE user_id = ? AND revoked_at IS NOT NULL AND blocked_at IS NULL`, userID); err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT k.fingerprint, COALESCE(k.label, ''), COALESCE(k.browser, ''), COALESCE(k.os, ''),
		       COALESCE(k.user_agent, ''), COALESCE(k.last_ip, ''), k.first_seen_at, k.last_seen_at,
		       k.is_trusted, k.trusted_at, k.trusted_until, k.blocked_at,
		       (SELECT s.value FROM known_device_signals s
		         WHERE s.user_id = k.user_id AND s.fingerprint = k.fingerprint AND s.kind = 'ua'
		         ORDER BY s.seen_at DESC LIMIT 1),
		       (SELECT s.value FROM known_device_signals s
		         WHERE s.user_id = k.user_id AND s.fingerprint = k.fingerprint AND s.kind = 'ip'
		         ORDER BY s.seen_at DESC LIMIT 1)
		FROM known_devices k
		WHERE k.user_id = ? AND (k.revoked_at IS NULL OR k.blocked_at IS NOT NULL)
		ORDER BY k.last_seen_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]devicestore.Device, 0, 8)
	for rows.Next() {
		d, err := scanKnownDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}

	return out, rows.Err()
}

// GetDevice returns one device, or devicestore.ErrNotFound. Blocked rows are
// returned so the UI can offer an unblock.
func (r *KnownDeviceRepository) GetDevice(ctx context.Context, userID, fingerprint string) (*devicestore.Device, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT k.fingerprint, COALESCE(k.label, ''), COALESCE(k.browser, ''), COALESCE(k.os, ''),
		       COALESCE(k.user_agent, ''), COALESCE(k.last_ip, ''), k.first_seen_at, k.last_seen_at,
		       k.is_trusted, k.trusted_at, k.trusted_until, k.blocked_at,
		       (SELECT s.value FROM known_device_signals s
		         WHERE s.user_id = k.user_id AND s.fingerprint = k.fingerprint AND s.kind = 'ua'
		         ORDER BY s.seen_at DESC LIMIT 1),
		       (SELECT s.value FROM known_device_signals s
		         WHERE s.user_id = k.user_id AND s.fingerprint = k.fingerprint AND s.kind = 'ip'
		         ORDER BY s.seen_at DESC LIMIT 1)
		FROM known_devices k
		WHERE k.user_id = ? AND k.fingerprint = ? AND (k.revoked_at IS NULL OR k.blocked_at IS NOT NULL)`,
		userID, fingerprint)
	d, err := scanKnownDevice(row)
	if err == sql.ErrNoRows {
		return nil, devicestore.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// ForgetDevice revokes the device and drops its signals.
func (r *KnownDeviceRepository) ForgetDevice(ctx context.Context, userID, fingerprint string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE known_devices SET revoked_at = ?, blocked_at = NULL, is_trusted = 0, trusted_at = NULL, trusted_until = NULL
		 WHERE user_id = ? AND fingerprint = ? AND revoked_at IS NULL`,
		time.Now().UnixMilli(), userID, fingerprint)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return devicestore.ErrNotFound
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM known_device_signals WHERE user_id = ? AND fingerprint = ?`,
		userID, fingerprint); err != nil {
		return err
	}

	return tx.Commit()
}

// SetDeviceTrust marks a device trusted until the given time (nil means no
// expiry). trusted=false clears the trust window.
func (r *KnownDeviceRepository) SetDeviceTrust(ctx context.Context, userID, fingerprint string, trusted bool, until *time.Time) error {
	var res sql.Result
	var err error
	if trusted {
		var untilVal any
		if until != nil {
			untilVal = until.UnixMilli()
		}
		res, err = r.db.ExecContext(ctx,
			`UPDATE known_devices SET is_trusted = 1, trusted_at = ?, trusted_until = ?
			 WHERE user_id = ? AND fingerprint = ? AND revoked_at IS NULL AND blocked_at IS NULL`,
			time.Now().UnixMilli(), untilVal, userID, fingerprint)
	} else {
		res, err = r.db.ExecContext(ctx,
			`UPDATE known_devices SET is_trusted = 0, trusted_at = NULL, trusted_until = NULL
			 WHERE user_id = ? AND fingerprint = ? AND revoked_at IS NULL AND blocked_at IS NULL`,
			userID, fingerprint)
	}
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return devicestore.ErrNotFound
	}
	return nil
}

// IsBlockedDevice reports whether the browser is blocked for the user.
func (r *KnownDeviceRepository) IsBlockedDevice(ctx context.Context, userID, fingerprint string) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx,
		`SELECT 1 FROM known_devices WHERE user_id = ? AND fingerprint = ? AND blocked_at IS NOT NULL LIMIT 1`,
		userID, fingerprint).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// BlockDevice blocks the browser and clears any revocation so it remains listed.
func (r *KnownDeviceRepository) BlockDevice(ctx context.Context, userID, fingerprint string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE known_devices SET blocked_at = ?, revoked_at = NULL, is_trusted = 0,
		 trusted_at = NULL, trusted_until = NULL
		 WHERE user_id = ? AND fingerprint = ?`,
		time.Now().UnixMilli(), userID, fingerprint)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return devicestore.ErrNotFound
	}
	return nil
}

// UnblockDevice clears the block.
func (r *KnownDeviceRepository) UnblockDevice(ctx context.Context, userID, fingerprint string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE known_devices SET blocked_at = NULL
		 WHERE user_id = ? AND fingerprint = ? AND blocked_at IS NOT NULL`,
		userID, fingerprint)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return devicestore.ErrNotFound
	}
	return nil
}

// RecordSignal records an arbitrary signal (for example KindBrowser).
func (r *KnownDeviceRepository) RecordSignal(ctx context.Context, userID, fingerprint, kind, value string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var one int
	if err := tx.QueryRowContext(ctx,
		`SELECT 1 FROM known_devices WHERE user_id = ? AND fingerprint = ? AND revoked_at IS NULL LIMIT 1`,
		userID, fingerprint).Scan(&one); err != nil {
		if err == sql.ErrNoRows {
			return devicestore.ErrNotFound
		}
		return err
	}

	if err := r.recordSignal(ctx, tx, userID, fingerprint, kind, value, time.Now().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// parseUserAgent derives a coarse browser and OS label from a User-Agent.
func parseUserAgent(ua string) (browser, osName string) {
	lower := strings.ToLower(ua)
	switch {
	case strings.Contains(lower, "edg/"):
		browser = "Edge"
	case strings.Contains(lower, "opr/"), strings.Contains(lower, "opera"):
		browser = "Opera"
	case strings.Contains(lower, "firefox/"):
		browser = "Firefox"
	case strings.Contains(lower, "chrome/"), strings.Contains(lower, "crios/"):
		browser = "Chrome"
	case strings.Contains(lower, "safari/"):
		browser = "Safari"
	case strings.Contains(lower, "curl/"):
		browser = "curl"
	case strings.Contains(lower, "python-urllib"), strings.Contains(lower, "python-requests"), strings.Contains(lower, "python/"):
		browser = "Python client"
	case strings.Contains(lower, "go-http-client"):
		browser = "Go client"
	default:
		browser = "Browser"
	}

	switch {
	case strings.Contains(lower, "windows"):
		osName = "Windows"
	case strings.Contains(lower, "iphone"), strings.Contains(lower, "ipad"), strings.Contains(lower, "ios"):
		osName = "iOS"
	case strings.Contains(lower, "android"):
		osName = "Android"
	case strings.Contains(lower, "mac os"), strings.Contains(lower, "macintosh"):
		osName = "macOS"
	case strings.Contains(lower, "linux"):
		osName = "Linux"
	default:
		osName = "Unknown"
	}

	return browser, osName
}

func scanKnownDevice(scanner interface{ Scan(dest ...any) error }) (devicestore.Device, error) {
	var (
		d                                  devicestore.Device
		firstSeen, lastSeen                int64
		trusted                            int
		trustedAt, trustedUntil, blockedAt sql.NullInt64
		uaSignal, ipSignal                 sql.NullString
	)
	err := scanner.Scan(
		&d.Fingerprint, &d.Label, &d.Browser, &d.OS, &d.UserAgent, &d.LastIP,
		&firstSeen, &lastSeen, &trusted, &trustedAt, &trustedUntil, &blockedAt,
		&uaSignal, &ipSignal)
	if err != nil {
		return devicestore.Device{}, err
	}
	d.FirstSeenAt = time.UnixMilli(firstSeen)
	d.LastSeenAt = time.UnixMilli(lastSeen)
	d.Trusted = trusted != 0
	d.Blocked = blockedAt.Valid
	if trustedAt.Valid {
		t := time.UnixMilli(trustedAt.Int64)
		d.TrustedAt = &t
	}
	if trustedUntil.Valid {
		t := time.UnixMilli(trustedUntil.Int64)
		d.TrustedUntil = &t
	}

	// Legacy rows predate the label/browser/OS/ip columns; fill them from the
	// signals that were recorded at the time so the list is readable.
	if d.UserAgent == "" && uaSignal.Valid {
		d.UserAgent = uaSignal.String
	}
	if d.LastIP == "" && ipSignal.Valid {
		d.LastIP = ipSignal.String
	}
	if d.Browser == "" && d.UserAgent != "" {
		d.Browser, d.OS = parseUserAgent(d.UserAgent)
	}
	if d.Label == "" && d.Browser != "" {
		if d.OS != "" && d.OS != "Unknown" {
			d.Label = d.Browser + " on " + d.OS
		} else {
			d.Label = d.Browser
		}
	}

	return d, nil
}

// Compile-time check that the repository satisfies the auth contract.
var _ devicestore.Store = (*KnownDeviceRepository)(nil)
