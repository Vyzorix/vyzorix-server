package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/refresh_token"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/transaction"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// Ensure SessionRepository implements session.Repository.
var _ session.Repository = (*SessionRepository)(nil)

// SessionRepository implements session.Repository using SQLite.
type SessionRepository struct {
	db *sql.DB
}

// NewSessionRepository creates a new SessionRepository.
func NewSessionRepository(db *sql.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

// getQuerier returns the transaction from context when one is active, otherwise the
// pool. This repository is used from inside organisation deletion, which runs in a
// transaction: writing through the pool while that transaction holds the write lock
// waits on a lock the caller itself is holding, until the request context expires.
func (r *SessionRepository) getQuerier(ctx context.Context) Querier {
	if tx, ok := transaction.TxFromContext(ctx); ok {
		return tx
	}

	return instrumentQuerier(r.db)
}

// FindByID retrieves a session by ID.
func (r *SessionRepository) FindByID(ctx context.Context, id string) (*session.Session, error) {
	query := `SELECT id, user_id, expires_at, created_at, ip_address, user_agent, organization_id, mfa_verified_at, last_activity_at, step_up_at, step_up_actions, signing_key, device_fingerprint, impersonated_by, impersonation_reason, impersonation_actor_session_id FROM auth_sessions WHERE id = ?`

	var s session.Session

	var ipAddress, userAgent, orgID, signingKey, deviceFingerprint, impersonatedBy, impersonationReason sql.NullString
	var impersonationActorSessionID sql.NullString
	var expiresAt, createdAt, mfaVerifiedAt, lastActivityAt, stepUpAt sql.NullInt64
	var stepUpActions sql.NullString

	err := r.getQuerier(ctx).QueryRowContext(ctx, query, id).Scan(
		&s.ID, &s.UserID, &expiresAt, &createdAt, &ipAddress, &userAgent, &orgID, &mfaVerifiedAt, &lastActivityAt, &stepUpAt, &stepUpActions, &signingKey, &deviceFingerprint,
		&impersonatedBy, &impersonationReason, &impersonationActorSessionID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, session.ErrNotFound
	}

	if err != nil {
		return nil, err
	}

	s.IPAddress = ipAddress.String
	s.UserAgent = userAgent.String
	s.SelectedOrganizationID = orgID.String
	s.SigningKey = signingKey.String
	s.DeviceFingerprint = deviceFingerprint.String
	s.ImpersonatedBy = impersonatedBy.String
	s.ImpersonationReason = impersonationReason.String
	s.ImpersonationActorSessionID = impersonationActorSessionID.String

	// Parse timestamps from Unix milliseconds.
	if expiresAt.Valid {
		s.ExpiresAt = time.UnixMilli(expiresAt.Int64)
	}
	if createdAt.Valid {
		s.CreatedAt = time.UnixMilli(createdAt.Int64)
	}
	if mfaVerifiedAt.Valid {
		t := time.UnixMilli(mfaVerifiedAt.Int64)
		s.MFAVerifiedAt = &t
	}
	s.LastActivityAt = lastActivityOrCreated(lastActivityAt, s.CreatedAt)
	s.StepUpAt = nullableTime(stepUpAt)
	s.StepUpActions = decodeStringList(stepUpActions)

	return &s, nil
}

// FindWithUser loads a session, its owning user and the revocation flag in a
// single round trip. It is the hot-path equivalent of FindByID + user FindByID
// + IsSessionRevoked, used by ValidateSession so an authenticated request costs
// one control-plane query instead of three sequential ones.
func (r *SessionRepository) FindWithUser(ctx context.Context, id string) (*session.Session, *userdomain.User, bool, error) {
	query := `
		SELECT
			s.id, s.user_id, s.expires_at, s.created_at, s.ip_address, s.user_agent,
			s.organization_id, s.mfa_verified_at, s.last_activity_at, s.step_up_at,
			s.step_up_actions, s.signing_key, s.device_fingerprint,
			s.impersonated_by, s.impersonation_reason, s.impersonation_actor_session_id,
			u.id, u.email, u.name, u.avatar_url, u.password_hash, u.google_id, u.github_id,
			u.mfa_secret, u.mfa_secret_mac, u.mfa_enabled, u.mfa_enabled_at, u.backup_codes,
			u.email_verified, u.created_at, u.updated_at, u.fcm_token, u.last_organization_id,
			u.instance_role, u.disabled_at,
			(SELECT COUNT(*) FROM session_revocations r WHERE r.session_id = s.id) AS revoked
		FROM auth_sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.id = ?`

	var (
		sess session.Session
		usr  userdomain.User
	)

	var ipAddress, userAgent, orgID, signingKey, deviceFingerprint sql.NullString
	var impersonatedBy, impersonationReason, impersonationActorSessionID sql.NullString
	var expiresAt, createdAt, mfaVerifiedAt, lastActivityAt, stepUpAt sql.NullInt64
	var stepUpActions sql.NullString

	var uGoogleID, uGithubID, uMfaSecret, uMfaSecretMAC, uBackupCodes sql.NullString
	var uFcmToken, uLastOrgID, uInstanceRole sql.NullString
	var uMfaEnabledAt, uDisabledAt sql.NullInt64
	var uCreatedAt, uUpdatedAt interface{} // TEXT or INTEGER, see parseTimestamp.
	var revokedCount int

	err := r.getQuerier(ctx).QueryRowContext(ctx, query, id).Scan(
		&sess.ID, &sess.UserID, &expiresAt, &createdAt, &ipAddress, &userAgent,
		&orgID, &mfaVerifiedAt, &lastActivityAt, &stepUpAt,
		&stepUpActions, &signingKey, &deviceFingerprint,
		&impersonatedBy, &impersonationReason, &impersonationActorSessionID,
		&usr.ID, &usr.Email, &usr.Name, &usr.AvatarURL, &usr.PasswordHash, &uGoogleID, &uGithubID,
		&uMfaSecret, &uMfaSecretMAC, &usr.MFAEnabled, &uMfaEnabledAt, &uBackupCodes,
		&usr.EmailVerified, &uCreatedAt, &uUpdatedAt, &uFcmToken, &uLastOrgID,
		&uInstanceRole, &uDisabledAt,
		&revokedCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false, session.ErrNotFound
	}
	if err != nil {
		return nil, nil, false, err
	}

	// Session mapping mirrors FindByID.
	sess.IPAddress = ipAddress.String
	sess.UserAgent = userAgent.String
	sess.SelectedOrganizationID = orgID.String
	sess.SigningKey = signingKey.String
	sess.DeviceFingerprint = deviceFingerprint.String
	sess.ImpersonatedBy = impersonatedBy.String
	sess.ImpersonationReason = impersonationReason.String
	sess.ImpersonationActorSessionID = impersonationActorSessionID.String
	if expiresAt.Valid {
		sess.ExpiresAt = time.UnixMilli(expiresAt.Int64)
	}
	if createdAt.Valid {
		sess.CreatedAt = time.UnixMilli(createdAt.Int64)
	}
	if mfaVerifiedAt.Valid {
		t := time.UnixMilli(mfaVerifiedAt.Int64)
		sess.MFAVerifiedAt = &t
	}
	sess.LastActivityAt = lastActivityOrCreated(lastActivityAt, sess.CreatedAt)
	sess.StepUpAt = nullableTime(stepUpAt)
	sess.StepUpActions = decodeStringList(stepUpActions)

	// User mapping mirrors UserRepository.FindByID.
	usr.GoogleID = uGoogleID.String
	usr.GitHubID = uGithubID.String
	usr.MFASecret = uMfaSecret.String
	usr.MFASecretMAC = uMfaSecretMAC.String
	usr.FCMToken = uFcmToken.String
	usr.LastOrganizationID = uLastOrgID.String
	usr.InstanceRole = permission.ParseInstanceRole(uInstanceRole.String)
	usr.Disabled = uDisabledAt.Valid
	usr.CreatedAt = parseTimestamp(uCreatedAt)
	usr.UpdatedAt = parseTimestamp(uUpdatedAt)
	if uMfaEnabledAt.Valid {
		t := time.UnixMilli(uMfaEnabledAt.Int64)
		usr.MFAEnabledAt = &t
	}
	if uBackupCodes.Valid && uBackupCodes.String != "" {
		if err := json.Unmarshal([]byte(uBackupCodes.String), &usr.BackupCodes); err != nil {
			usr.BackupCodes = []string{}
		}
	} else {
		usr.BackupCodes = []string{}
	}

	return &sess, &usr, revokedCount > 0, nil
}

func nullableTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.UnixMilli(v.Int64)
	return &t
}

func nullableTimeMillis(t *time.Time) interface{} {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

func decodeStringList(v sql.NullString) []string {
	if !v.Valid || v.String == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(v.String), &out); err != nil {
		return nil
	}
	return out
}

func encodeStringList(values []string) interface{} {
	if len(values) == 0 {
		return nil
	}
	data, err := json.Marshal(values)
	if err != nil {
		return nil
	}
	return string(data)
}

// lastActivityOrCreated falls back to created_at for rows written before
// activity tracking existed. The idle clock then starts where the session did,
// instead of treating a legacy row as infinitely fresh.
func lastActivityOrCreated(lastActivity sql.NullInt64, createdAt time.Time) *time.Time {
	if lastActivity.Valid {
		t := time.UnixMilli(lastActivity.Int64)
		return &t
	}
	if createdAt.IsZero() {
		return nil
	}
	return &createdAt
}

// FindByUserID retrieves all sessions for a user.
func (r *SessionRepository) FindByUserID(ctx context.Context, userID string) ([]*session.Session, error) {
	query := `SELECT id, user_id, expires_at, created_at, ip_address, user_agent, organization_id, mfa_verified_at, last_activity_at, step_up_at, step_up_actions, device_fingerprint FROM auth_sessions WHERE user_id = ?`

	rows, err := r.getQuerier(ctx).QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	var sessions []*session.Session

	for rows.Next() {
		var s session.Session

		var ipAddress, userAgent, orgID, deviceFingerprint sql.NullString
		var expiresAt, createdAt, mfaVerifiedAt, lastActivityAt, stepUpAt sql.NullInt64
		var stepUpActions sql.NullString

		if err := rows.Scan(&s.ID, &s.UserID, &expiresAt, &createdAt, &ipAddress, &userAgent, &orgID, &mfaVerifiedAt, &lastActivityAt, &stepUpAt, &stepUpActions, &deviceFingerprint); err != nil {
			return nil, err
		}

		s.IPAddress = ipAddress.String
		s.UserAgent = userAgent.String
		s.SelectedOrganizationID = orgID.String
		s.DeviceFingerprint = deviceFingerprint.String

		// Parse timestamps from Unix milliseconds.
		if expiresAt.Valid {
			s.ExpiresAt = time.UnixMilli(expiresAt.Int64)
		}
		if createdAt.Valid {
			s.CreatedAt = time.UnixMilli(createdAt.Int64)
		}
		if mfaVerifiedAt.Valid {
			t := time.UnixMilli(mfaVerifiedAt.Int64)
			s.MFAVerifiedAt = &t
		}
		s.LastActivityAt = lastActivityOrCreated(lastActivityAt, s.CreatedAt)
		s.StepUpAt = nullableTime(stepUpAt)
		s.StepUpActions = decodeStringList(stepUpActions)

		sessions = append(sessions, &s)
	}

	return sessions, rows.Err()
}

// ListActiveByUser retrieves active (non-expired) sessions for a user, ordered by creation time.
func (r *SessionRepository) ListActiveByUser(ctx context.Context, userID string) ([]*session.Session, error) {
	query := `SELECT id, user_id, expires_at, created_at, ip_address, user_agent, organization_id, mfa_verified_at, last_activity_at, step_up_at, step_up_actions
		FROM auth_sessions
		WHERE user_id = ? AND expires_at > ?
		ORDER BY created_at ASC`

	rows, err := r.getQuerier(ctx).QueryContext(ctx, query, userID, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	var sessions []*session.Session

	for rows.Next() {
		var s session.Session

		var ipAddress, userAgent, orgID sql.NullString
		var expiresAt, createdAt, mfaVerifiedAt, lastActivityAt, stepUpAt sql.NullInt64
		var stepUpActions sql.NullString

		if err := rows.Scan(&s.ID, &s.UserID, &expiresAt, &createdAt, &ipAddress, &userAgent, &orgID, &mfaVerifiedAt, &lastActivityAt, &stepUpAt, &stepUpActions); err != nil {
			return nil, err
		}

		s.IPAddress = ipAddress.String
		s.UserAgent = userAgent.String
		s.SelectedOrganizationID = orgID.String

		// Parse timestamps from Unix milliseconds.
		if expiresAt.Valid {
			s.ExpiresAt = time.UnixMilli(expiresAt.Int64)
		}
		if createdAt.Valid {
			s.CreatedAt = time.UnixMilli(createdAt.Int64)
		}
		if mfaVerifiedAt.Valid {
			t := time.UnixMilli(mfaVerifiedAt.Int64)
			s.MFAVerifiedAt = &t
		}
		s.LastActivityAt = lastActivityOrCreated(lastActivityAt, s.CreatedAt)
		s.StepUpAt = nullableTime(stepUpAt)
		s.StepUpActions = decodeStringList(stepUpActions)

		sessions = append(sessions, &s)
	}

	return sessions, rows.Err()
}

// Create creates a new session.
func (r *SessionRepository) Create(ctx context.Context, s *session.Session) error {
	query := `INSERT INTO auth_sessions (id, user_id, token_hash, expires_at, created_at, ip_address, user_agent, organization_id, mfa_verified_at, last_activity_at, step_up_at, step_up_actions, signing_key, device_fingerprint, impersonated_by, impersonation_reason, impersonation_actor_session_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	var mfaVerifiedAt interface{}
	if s.MFAVerifiedAt != nil {
		mfaVerifiedAt = s.MFAVerifiedAt.UnixMilli()
	}

	lastActivityAt := s.CreatedAt
	if s.LastActivityAt != nil {
		lastActivityAt = *s.LastActivityAt
	}

	_, err := r.getQuerier(ctx).ExecContext(ctx, query,
		s.ID, s.UserID, s.ID, s.ExpiresAt.UnixMilli(), s.CreatedAt.UnixMilli(),
		nullString(s.IPAddress), nullString(s.UserAgent), nullString(s.SelectedOrganizationID), mfaVerifiedAt, lastActivityAt.UnixMilli(),
		nullableTimeMillis(s.StepUpAt), encodeStringList(s.StepUpActions), nullString(s.SigningKey), nullString(s.DeviceFingerprint),
		nullString(s.ImpersonatedBy), nullString(s.ImpersonationReason), nullString(s.ImpersonationActorSessionID),
	)

	return err
}

// UpdateSessionMeta sets the client IP address and user agent on a session.
// It is used to backfill sessions created before those fields were captured.
func (r *SessionRepository) UpdateSessionMeta(ctx context.Context, id, ipAddress, userAgent string) error {
	result, err := r.getQuerier(ctx).ExecContext(ctx,
		"UPDATE auth_sessions SET ip_address = ?, user_agent = ? WHERE id = ?",
		nullString(ipAddress), nullString(userAgent), id,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return session.ErrNotFound
	}

	return nil
}

// SetStepUp records or clears the session's action-scoped proof.
func (r *SessionRepository) SetStepUp(ctx context.Context, id string, at *time.Time, actions []string) error {
	result, err := r.getQuerier(ctx).ExecContext(ctx,
		"UPDATE auth_sessions SET step_up_at = ?, step_up_actions = ? WHERE id = ?",
		nullableTimeMillis(at), encodeStringList(actions), id,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return session.ErrNotFound
	}

	return nil
}

// TouchActivity records the last authenticated request on a session. The
// caller throttles writes, so this is a straight update.
func (r *SessionRepository) TouchActivity(ctx context.Context, id string, at time.Time) error {
	result, err := r.getQuerier(ctx).ExecContext(ctx,
		"UPDATE auth_sessions SET last_activity_at = ? WHERE id = ?",
		at.UnixMilli(), id,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return session.ErrNotFound
	}

	return nil
}

// Delete deletes a session.
func (r *SessionRepository) Delete(ctx context.Context, id string) error {
	result, err := r.getQuerier(ctx).ExecContext(ctx, "DELETE FROM auth_sessions WHERE id = ?", id)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return session.ErrNotFound
	}

	return nil
}

// DeleteByUserID deletes all sessions for a user.
func (r *SessionRepository) DeleteByUserID(ctx context.Context, userID string) error {
	_, err := r.getQuerier(ctx).ExecContext(ctx, "DELETE FROM auth_sessions WHERE user_id = ?", userID)
	return err
}

// DeleteExpired deletes all expired sessions.
func (r *SessionRepository) DeleteExpired(ctx context.Context) (int, error) {
	result, err := r.getQuerier(ctx).ExecContext(ctx, "DELETE FROM auth_sessions WHERE expires_at < ?", time.Now().UnixMilli())
	if err != nil {
		return 0, err
	}

	deleted, err := result.RowsAffected()

	return int(deleted), err
}

// Extend extends a session's expiration time.
func (r *SessionRepository) Extend(ctx context.Context, id string, newExpiry time.Time) error {
	result, err := r.getQuerier(ctx).ExecContext(ctx,
		"UPDATE auth_sessions SET expires_at = ? WHERE id = ?",
		newExpiry.UnixMilli(), id,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return session.ErrNotFound
	}

	return nil
}

// UpdateOrganizationID updates the selected organization ID for a session.
func (r *SessionRepository) UpdateOrganizationID(ctx context.Context, sessionID, organizationID string) error {
	result, err := r.getQuerier(ctx).ExecContext(ctx,
		"UPDATE auth_sessions SET organization_id = ? WHERE id = ?",
		nullString(organizationID), sessionID,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return session.ErrNotFound
	}

	return nil
}

// UpdateUserSessionsOrgID sets the selected org on all active sessions
// for a user (used when an invite is accepted).
func (r *SessionRepository) UpdateUserSessionsOrgID(ctx context.Context, userID, organizationID string) error {
	// Via the querier so this joins the caller's transaction. Writing through the pool
	// while that transaction holds the write lock deadlocks until the request context
	// expires — which is exactly what made accepting an invitation take 30s and 500.
	_, err := r.getQuerier(ctx).ExecContext(ctx,
		"UPDATE auth_sessions SET organization_id = ? WHERE user_id = ? AND expires_at > ?",
		nullString(organizationID), userID, time.Now().Unix(),
	)
	return err
}

// SetMFAVerifiedAt sets the MFAVerifiedAt timestamp for a session.
// This is called after successful MFA verification during login.
func (r *SessionRepository) SetMFAVerifiedAt(ctx context.Context, sessionID string, verifiedAt time.Time) error {
	result, err := r.getQuerier(ctx).ExecContext(ctx,
		"UPDATE auth_sessions SET mfa_verified_at = ? WHERE id = ?",
		verifiedAt.UnixMilli(), sessionID,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return session.ErrNotFound
	}

	return nil
}

// AddSessionRevocation adds a session token hash to the revocation list.
//
// It is idempotent: more than one path can revoke the same session (a password
// change revokes every session, and the next login then evicts the oldest one to
// stay under the concurrent limit). A plain INSERT made the second revocation a
// primary-key violation, which surfaced as a 500 on a perfectly normal login.
func (r *SessionRepository) AddSessionRevocation(ctx context.Context, tokenHash, reason string) error {
	query := `INSERT INTO session_revocations (session_id, revoked_at, reason) VALUES (?, ?, ?)
		ON CONFLICT(session_id) DO NOTHING`
	_, err := r.getQuerier(ctx).ExecContext(ctx, query, tokenHash, time.Now().UnixMilli(), reason)

	return err
}

// IsSessionRevoked checks if a session token hash is in the revocation list.
func (r *SessionRepository) IsSessionRevoked(ctx context.Context, tokenHash string) (bool, error) {
	query := `SELECT COUNT(*) FROM session_revocations WHERE session_id = ?`

	var count int

	err := r.getQuerier(ctx).QueryRowContext(ctx, query, tokenHash).Scan(&count)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// RemoveSessionRevocation removes a session from the revocation list.
func (r *SessionRepository) RemoveSessionRevocation(ctx context.Context, tokenHash string) error {
	query := `DELETE FROM session_revocations WHERE session_id = ?`
	_, err := r.getQuerier(ctx).ExecContext(ctx, query, tokenHash)

	return err
}

// ListSessionRevocations retrieves all revoked sessions, optionally filtered by reason.
func (r *SessionRepository) ListSessionRevocations(ctx context.Context, reason string, limit int) ([]*session.SessionRevocation, error) {
	if limit <= 0 {
		limit = 100
	}

	if limit > 1000 {
		limit = 1000
	}

	var query string

	var args []interface{}

	if reason != "" {
		query = `SELECT token_hash, revoked_at, reason FROM session_revocation_list WHERE reason = ? ORDER BY revoked_at DESC LIMIT ?`
		args = []interface{}{reason, limit}
	} else {
		query = `SELECT token_hash, revoked_at, reason FROM session_revocation_list ORDER BY revoked_at DESC LIMIT ?`
		args = []interface{}{limit}
	}

	rows, err := r.getQuerier(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	var revocations []*session.SessionRevocation

	for rows.Next() {
		var rev session.SessionRevocation

		var revokedAt int64

		var reasonVal sql.NullString
		if err := rows.Scan(&rev.TokenHash, &revokedAt, &reasonVal); err != nil {
			return nil, err
		}

		rev.RevokedAt = time.UnixMilli(revokedAt)
		if reasonVal.Valid {
			rev.Reason = reasonVal.String
		}

		revocations = append(revocations, &rev)
	}

	return revocations, rows.Err()
}

// CleanupSessionRevocations removes revocation entries older than the specified duration.
func (r *SessionRepository) CleanupSessionRevocations(ctx context.Context, olderThan time.Duration) (int, error) {
	cutoff := time.Now().Add(-olderThan).UnixMilli()
	query := `DELETE FROM session_revocation_list WHERE revoked_at < ?`

	result, err := r.getQuerier(ctx).ExecContext(ctx, query, cutoff)
	if err != nil {
		return 0, err
	}

	n, _ := result.RowsAffected()

	return int(n), nil
}

// RevokeAllUserSessions revokes all sessions for a specific user.
func (r *SessionRepository) RevokeAllUserSessions(ctx context.Context, userID string) error {
	query := `SELECT id FROM auth_sessions WHERE user_id = ?`

	rows, err := r.getQuerier(ctx).QueryContext(ctx, query, userID)
	if err != nil {
		return err
	}

	// Collected and CLOSED inside the helper, so the cursor is gone before any write
	// below. Iterating rows while writing deadlocks when the caller is inside a
	// transaction: the open cursor holds the read lock and each revocation write waits on
	// that same connection's write lock until the request context expires. Deleting an
	// organisation paid 30s for exactly that.
	sessionIDs, err := drainSessionIDs(rows)
	if err != nil {
		return err
	}

	for _, sessionID := range sessionIDs {
		if err := r.AddSessionRevocation(ctx, sessionID, "operator_logout"); err != nil {
			return err
		}
	}

	return nil
}

// =============================================================================.
// Refresh Token Repository (Implements refresh_token.Repository).
// =============================================================================.

// Ensure RefreshTokenRepository implements refresh_token.Repository.
var _ refresh_token.Repository = (*RefreshTokenRepository)(nil)

// RefreshTokenRepository implements refresh_token.Repository using SQLite.
type RefreshTokenRepository struct {
	db *sql.DB
}

// NewRefreshTokenRepository creates a new RefreshTokenRepository.
func NewRefreshTokenRepository(db *sql.DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{db: db}
}

// getQuerier returns the transaction from context when one is active, otherwise
// the instrumented pool.
func (r *RefreshTokenRepository) getQuerier(ctx context.Context) Querier {
	if tx, ok := transaction.TxFromContext(ctx); ok {
		return tx
	}
	return instrumentQuerier(r.db)
}

// Create creates a new refresh token.
func (r *RefreshTokenRepository) Create(ctx context.Context, rt *refresh_token.RefreshToken) error {
	query := `
		INSERT INTO refresh_tokens (id, token_hash, user_id, session_id, expires_at, created_at, revoked_at, replaced_by_id, is_revoked)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

	// replaced_by_id is a self-reference (refresh-token rotation). An unset value
	// must be SQL NULL, not the empty string: the column is a FOREIGN KEY, and an
	// empty string is not a row, so it fails the constraint. This made every login
	// 500 with "FOREIGN KEY constraint failed".
	_, err := r.getQuerier(ctx).ExecContext(ctx, query,
		rt.ID, rt.TokenHash, rt.UserID, rt.SessionID, rt.ExpiresAt, rt.CreatedAt, rt.RevokedAt, nullString(rt.ReplacedByID), rt.IsRevoked,
	)

	return err
}

// FindByID retrieves a refresh token by ID.
func (r *RefreshTokenRepository) FindByID(ctx context.Context, id string) (*refresh_token.RefreshToken, error) {
	query := `
		SELECT id, token_hash, user_id, session_id, expires_at, created_at, revoked_at, replaced_by_id, is_revoked
		FROM refresh_tokens WHERE id = ?`

	var rt refresh_token.RefreshToken

	err := r.getQuerier(ctx).QueryRowContext(ctx, query, id).Scan(
		&rt.ID, &rt.TokenHash, &rt.UserID, &rt.SessionID, &rt.ExpiresAt, &rt.CreatedAt, &rt.RevokedAt, &rt.ReplacedByID, &rt.IsRevoked,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, refresh_token.ErrNotFound
	}

	return &rt, err
}

// FindByTokenHash retrieves a refresh token by its hash.
func (r *RefreshTokenRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*refresh_token.RefreshToken, error) {
	query := `
		SELECT id, token_hash, user_id, session_id, expires_at, created_at, revoked_at, replaced_by_id, is_revoked
		FROM refresh_tokens WHERE token_hash = ?`

	var rt refresh_token.RefreshToken

	err := r.getQuerier(ctx).QueryRowContext(ctx, query, tokenHash).Scan(
		&rt.ID, &rt.TokenHash, &rt.UserID, &rt.SessionID, &rt.ExpiresAt, &rt.CreatedAt, &rt.RevokedAt, &rt.ReplacedByID, &rt.IsRevoked,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, refresh_token.ErrNotFound
	}

	return &rt, err
}

// Revoke revokes a refresh token by ID.
func (r *RefreshTokenRepository) Revoke(ctx context.Context, id string) error {
	query := `UPDATE refresh_tokens SET is_revoked = true, revoked_at = ? WHERE id = ?`

	result, err := r.getQuerier(ctx).ExecContext(ctx, query, time.Now(), id)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return refresh_token.ErrNotFound
	}

	return nil
}

// RevokeByTokenHash revokes a refresh token by its hash.
func (r *RefreshTokenRepository) RevokeByTokenHash(ctx context.Context, tokenHash string) error {
	query := `UPDATE refresh_tokens SET is_revoked = true, revoked_at = ? WHERE token_hash = ?`
	_, err := r.getQuerier(ctx).ExecContext(ctx, query, time.Now(), tokenHash)

	return err
}

// RevokeAllForUser revokes all refresh tokens for a user.
func (r *RefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID string) error {
	query := `UPDATE refresh_tokens SET is_revoked = true, revoked_at = ? WHERE user_id = ? AND is_revoked = false`
	_, err := r.getQuerier(ctx).ExecContext(ctx, query, time.Now(), userID)

	return err
}

// CleanupExpired removes expired refresh tokens older than the specified duration.
func (r *RefreshTokenRepository) CleanupExpired(ctx context.Context, olderThan time.Duration) (int, error) {
	cutoff := time.Now().Add(-olderThan)
	query := `DELETE FROM refresh_tokens WHERE expires_at < ? AND is_revoked = true AND revoked_at < ?`

	result, err := r.getQuerier(ctx).ExecContext(ctx, query, cutoff, cutoff)
	if err != nil {
		return 0, err
	}

	rows, err := result.RowsAffected()

	return int(rows), err
}

// drainSessionIDs reads every id from a session-id result set and closes it.
//
// The close must happen BEFORE the caller writes, which is why it is not a plain defer in
// the caller: an open cursor holds the transaction's read lock, and each revocation write
// then waits on that same connection's write lock until the request context expires.
// Deleting an organisation paid 30s for exactly that.
func drainSessionIDs(rows *sql.Rows) ([]string, error) {
	defer func() { _ = rows.Close() }()

	var ids []string

	for rows.Next() {
		var sessionID string
		if err := rows.Scan(&sessionID); err != nil {
			continue
		}

		ids = append(ids, sessionID)
	}

	return ids, rows.Err()
}
