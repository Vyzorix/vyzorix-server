package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/stepup"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// StepUpActionCatalog is the set of account actions a member may protect with a
// fresh proof. `destructive` is separate: it is controlled by the existing
// confirm_destructive boolean and applies to the destructive group.
var StepUpActionCatalog = []string{
	"api-keys",
	"sessions",
	"secret-rotate",
	"password-change",
	"mfa-disable",
	"org-delete",
	"member-role-change",
	"app-expose",
	"terminal",
	"privacy-change",
	"impersonate",
}

// StepUpTerminal is the action name for opening a terminal session.
const StepUpTerminal = "terminal"

// StepUpDestructive is the action name for the confirm_destructive group.
const StepUpDestructive = "destructive"

// High-risk actions always need a fresh challenge. Phase 3 may let a trusted
// browser satisfy the medium-risk sets, but never these.
var highRiskStepUp = map[string]bool{
	"password-change":    true,
	"mfa-disable":        true,
	"org-delete":         true,
	"member-role-change": true,
	"app-expose":         true,
	StepUpDestructive:    true,
}

const (
	// StepUpProofTTL is how long a verified action stays usable.
	StepUpProofTTL = 5 * time.Minute
	// stepUpChallengeTTL bounds how long a code request is valid.
	stepUpChallengeTTL = 10 * time.Minute
	stepUpMaxAttempts  = 5
)

// ErrStepUpUnavailable is returned when the step-up persistence/email layer is
// not wired.
var ErrStepUpUnavailable = errors.New("step-up service unavailable")

// StepUpPolicy is the effective set of protected actions for a member.
type StepUpPolicy struct {
	Actions     map[string]bool
	Destructive bool
}

// Requires reports whether action needs a fresh proof.
func (p StepUpPolicy) Requires(action string) bool {
	if action == StepUpDestructive {
		return p.Destructive
	}
	// High-risk actions always need a fresh proof, whatever the member's
	// preference says. A preference can add actions; it cannot remove these.
	if highRiskStepUp[action] {
		return true
	}
	return p.Actions[action]
}

// StepUpPolicySource resolves the preferences cascade into the step-up policy.
type StepUpPolicySource interface {
	StepUpPolicy(ctx context.Context, userID, orgID string) (StepUpPolicy, error)
}

// StepUpEmailSender delivers an email OTP for a member without MFA.
type StepUpEmailSender interface {
	SendStepUpCodeEmail(ctx context.Context, to, name, code string) error
}

// StepUpChallengeIssued is what the client needs to open the modal.
type StepUpChallengeIssued struct {
	ExpiresAt   time.Time
	ChallengeID string
	Action      string
	Methods     []string
	Required    bool
}

// StepUpVerifyResult is the successful proof response.
type StepUpVerifyResult struct {
	ExpiresAt time.Time
	Action    string
}

func stepUpHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func generateEmailCode() (string, error) {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	n := int(buf[0])<<24 | int(buf[1])<<16 | int(buf[2])<<8 | int(buf[3])
	return fmt.Sprintf("%06d", n%1000000), nil
}

// StepUpPolicyFor returns the effective policy for a member.
func (s *AuthService) StepUpPolicyFor(ctx context.Context, userID, orgID string) (StepUpPolicy, error) {
	if s.stepUpPolicy == nil {
		return StepUpPolicy{Actions: map[string]bool{}}, nil
	}
	return s.stepUpPolicy.StepUpPolicy(ctx, userID, orgID)
}

// RequestStepUp issues a challenge for action. A member with MFA can use TOTP, a
// backup code, or an emailed code; a member without MFA gets an emailed code and
// the enrollment path. A registered passkey is offered first on any platform.
// Password alone is never accepted.
func (s *AuthService) RequestStepUp(ctx context.Context, userID, sessionID, action, resource string) (*StepUpChallengeIssued, error) {
	return s.requestStepUp(ctx, userID, sessionID, action, resource, false)
}

// RequestStepUpForced issues a challenge for an action the *server* requires,
// regardless of the member's step-up preferences.
//
// A critical device action is gated on a verified second factor, not on the
// member having opted into the destructive group. Without this the client is
// told to step up by a gate it can never satisfy, which is what left the
// terminal dead.
func (s *AuthService) RequestStepUpForced(ctx context.Context, userID, sessionID, action, resource string) (*StepUpChallengeIssued, error) {
	return s.requestStepUp(ctx, userID, sessionID, action, resource, true)
}

func (s *AuthService) requestStepUp(ctx context.Context, userID, sessionID, action, resource string, forced bool) (*StepUpChallengeIssued, error) {
	if s.stepUpRepo == nil {
		return nil, ErrStepUpUnavailable
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	orgID := ""
	if sess, findErr := s.sessionRepo.FindByID(ctx, sessionID); findErr == nil {
		orgID = sess.SelectedOrganizationID
	}

	policy, err := s.StepUpPolicyFor(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	if !forced && !policy.Requires(action) {
		return &StepUpChallengeIssued{Action: action, Required: false}, nil
	}

	// A registered passkey is a valid step-up factor on every platform, not only
	// Android: desktop browsers use Touch ID, Windows Hello or screen lock through
	// the same platform authenticator. Offer it first so the client opens the
	// device prompt immediately.
	hasPasskey := s.hasWebAuthnCredential(ctx, userID)

	methods := make([]string, 0, 5)
	method := ""
	if hasPasskey {
		methods = append(methods, stepup.MethodWebAuthn)
		method = stepup.MethodWebAuthn
	}

	// Email is the fallback when there is no passkey, or when there is no
	// authenticator to fall back on if the passkey prompt is cancelled.
	codeHash := ""
	if s.stepUpEmail != nil && (!hasPasskey || !user.HasMFA()) {
		hash, emailErr := s.issueEmailCode(ctx, user, !hasPasskey && !user.HasMFA())
		if emailErr != nil {
			return nil, emailErr
		}
		if hash != "" {
			codeHash = hash
			methods = append(methods, stepup.MethodEmail)
			if method == "" {
				method = stepup.MethodEmail
			}
		}
	}

	if user.HasMFA() {
		methods = append(methods, stepup.MethodTOTP, stepup.MethodBackupCode)
		if method == "" {
			method = stepup.MethodTOTP
		}
	}

	if method == "" {
		return nil, ErrStepUpUnavailable
	}

	if !user.HasMFA() {
		methods = append(methods, "mfa_enroll")
	}

	now := time.Now()
	challenge := &stepup.Challenge{
		ID:        uuid.NewString(),
		UserID:    userID,
		SessionID: sessionID,
		Action:    action,
		Resource:  resource,
		Method:    method,
		CodeHash:  codeHash,
		ExpiresAt: now.Add(stepUpChallengeTTL),
		CreatedAt: now,
	}
	if err := s.stepUpRepo.Create(ctx, challenge); err != nil {
		return nil, err
	}

	return &StepUpChallengeIssued{
		ChallengeID: challenge.ID,
		Action:      action,
		Methods:     methods,
		ExpiresAt:   challenge.ExpiresAt,
		Required:    true,
	}, nil
}

// issueEmailCode generates a step-up code and emails it. It returns an empty
// hash when email delivery failed but another factor is still available, and an
// error when email was the only factor.
func (s *AuthService) issueEmailCode(ctx context.Context, user *userdomain.User, emailIsOnlyFactor bool) (string, error) {
	code, err := generateEmailCode()
	if err == nil {
		err = s.stepUpEmail.SendStepUpCodeEmail(ctx, user.Email, user.Name, code)
	}
	if err != nil {
		if emailIsOnlyFactor {
			return "", fmt.Errorf("%w: %v", ErrStepUpUnavailable, err)
		}
		return "", nil
	}
	return stepUpHash(code), nil
}

// VerifyStepUp consumes a challenge and records an action-scoped proof on the
// session. The proof is merged with any still-fresh actions, never widened to
// the whole session.
func (s *AuthService) VerifyStepUp(ctx context.Context, userID, sessionID, challengeID, code string) (*StepUpVerifyResult, error) {
	if s.stepUpRepo == nil {
		return nil, ErrStepUpUnavailable
	}

	challenge, err := s.stepUpRepo.GetByID(ctx, challengeID)
	if err != nil {
		return nil, application.ErrInvalidInput
	}
	if challenge.UserID != userID || challenge.SessionID != sessionID {
		return nil, application.ErrForbidden
	}

	now := time.Now()
	if challenge.IsConsumed() || challenge.IsExpired(now) || challenge.Attempts >= stepUpMaxAttempts {
		return nil, application.ErrInvalidCredentials
	}

	// The challenge may offer several code methods (email, TOTP, backup); accept
	// whichever one the member used.
	verified := challenge.CodeHash != "" && subtle.ConstantTimeCompare([]byte(stepUpHash(code)), []byte(challenge.CodeHash)) == 1

	if !verified {
		if _, totpErr := s.VerifyTOTPForUser(ctx, userID, code); totpErr == nil {
			verified = true
		} else if ok, backupErr := s.VerifyBackupCode(ctx, userID, code); backupErr == nil && ok {
			verified = true
		}
	}

	if !verified {
		_ = s.stepUpRepo.IncrementAttempts(ctx, challenge.ID)
		return nil, application.ErrInvalidCredentials
	}

	if err := s.stepUpRepo.Consume(ctx, challenge.ID, now); err != nil {
		return nil, err
	}
	if err := s.markStepUpProof(ctx, userID, sessionID, challenge, now); err != nil {
		return nil, err
	}

	return &StepUpVerifyResult{Action: challenge.Action, ExpiresAt: now.Add(StepUpProofTTL)}, nil
}

// markStepUpProof merges the action into the session's still-fresh proof set and
// trusts the browser for the user's personal window.
func (s *AuthService) markStepUpProof(ctx context.Context, userID, sessionID string, challenge *stepup.Challenge, now time.Time) error {
	sess, err := s.sessionRepo.FindByID(ctx, sessionID)
	if err != nil {
		return err
	}

	actions := make([]string, 0, len(sess.StepUpActions)+1)
	if sess.StepUpAt != nil && now.Sub(*sess.StepUpAt) <= StepUpProofTTL {
		actions = append(actions, sess.StepUpActions...)
	}
	if !slices.Contains(actions, challenge.Action) {
		actions = append(actions, challenge.Action)
	}

	if err := s.sessionRepo.SetStepUp(ctx, sessionID, &now, actions); err != nil {
		return err
	}

	if sess.DeviceFingerprint != "" {
		until := s.TrustWindowUntil(ctx, userID)
		_ = s.TrustKnownDevice(ctx, userID, sess.DeviceFingerprint, &until)
	}
	return nil
}

// SessionMFAVerified reports whether a session has proven a second factor.
//
// Either the session was verified at login, or the member completed a step-up
// within the proof window. Both are possession proofs, and a critical device
// action needs one of them: checking only the login flag meant a passkey step-up
// satisfied the challenge but still left the shell gate closed.
func SessionMFAVerified(sess *session.Session) bool {
	if sess == nil {
		return false
	}
	if sess.MFAVerifiedAt != nil {
		return true
	}

	return sess.HasStepUpProof(StepUpDestructive, time.Now(), StepUpProofTTL)
}

// StepUpAPIKeySource reports an API key's owner and whether the key is
// step-up exempt.
type StepUpAPIKeySource interface {
	StepUpExemption(ctx context.Context, keyID string) (userID string, exempt bool, err error)
}

// StepUpRequiredFor reports whether any of actions is currently protected by
// the member's effective policy.
func (s *AuthService) StepUpRequiredFor(ctx context.Context, userID, orgID string, actions ...string) (bool, error) {
	policy, err := s.StepUpPolicyFor(ctx, userID, orgID)
	if err != nil {
		return false, err
	}
	for _, action := range actions {
		if policy.Requires(action) {
			return true, nil
		}
	}
	return false, nil
}

// APIKeyStepUpAllowed reports whether an API key may perform a protected
// action. The exemption only holds while the owner still has MFA enabled.
func (s *AuthService) APIKeyStepUpAllowed(ctx context.Context, keyID string) (bool, error) {
	if s.stepUpAPIKey == nil {
		return false, nil
	}
	userID, exempt, err := s.stepUpAPIKey.StepUpExemption(ctx, keyID)
	if err != nil || !exempt {
		return false, err
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return false, err
	}
	return user.HasMFA(), nil
}

// RequireStepUpAny answers whether any of actions may proceed. When none may,
// it issues a challenge for the first required action.
func (s *AuthService) RequireStepUpAny(ctx context.Context, user *userdomain.User, sess *session.Session, actions ...string) (bool, *StepUpChallengeIssued, error) {
	if user == nil || sess == nil {
		return false, nil, application.ErrUnauthorized
	}

	policy, err := s.StepUpPolicyFor(ctx, user.ID, sess.SelectedOrganizationID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to resolve step-up policy; refusing action",
				"userID", user.ID, "actions", actions, "error", err)
		}
		return false, nil, err
	}

	required := make([]string, 0, len(actions))
	for _, action := range actions {
		if policy.Requires(action) {
			required = append(required, action)
		}
	}
	if len(required) == 0 {
		return true, nil, nil
	}

	now := time.Now()
	for _, action := range required {
		if sess.HasStepUpProof(action, now, StepUpProofTTL) {
			if highRiskStepUp[action] {
				s.consumeStepUpAction(ctx, sess, action)
			}
			return true, nil, nil
		}
	}

	issued, err := s.RequestStepUp(ctx, user.ID, sess.ID, required[0], "")
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to issue step-up challenge",
				"userID", user.ID, "action", required[0], "error", err)
		}
		return false, nil, err
	}
	return false, issued, nil
}

// RequireForcedStepUp answers whether action may proceed for this session
// regardless of the member's step-up preferences. It is used where the server
// itself requires a fresh proof, such as changing visibility settings.
func (s *AuthService) RequireForcedStepUp(ctx context.Context, user *userdomain.User, sess *session.Session, action string) (bool, *StepUpChallengeIssued, error) {
	if user == nil || sess == nil {
		return false, nil, application.ErrUnauthorized
	}

	now := time.Now()
	if sess.HasStepUpProof(action, now, StepUpProofTTL) {
		if highRiskStepUp[action] {
			s.consumeStepUpAction(ctx, sess, action)
		}
		return true, nil, nil
	}

	issued, err := s.RequestStepUpForced(ctx, user.ID, sess.ID, action, "")
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to issue forced step-up challenge",
				"userID", user.ID, "action", action, "error", err)
		}
		return false, nil, err
	}

	return false, issued, nil
}

// RequireStepUp answers whether action may proceed for this session. When it
// may not, it issues a challenge and returns it so the caller can write 428.
func (s *AuthService) RequireStepUp(ctx context.Context, user *userdomain.User, sess *session.Session, action string) (bool, *StepUpChallengeIssued, error) {
	if user == nil || sess == nil {
		return false, nil, application.ErrUnauthorized
	}

	policy, err := s.StepUpPolicyFor(ctx, user.ID, sess.SelectedOrganizationID)
	if err != nil {
		// Fail closed: a policy that cannot be read must not silently allow a
		// sensitive action.
		if s.logger != nil {
			s.logger.Warn("failed to resolve step-up policy; refusing action",
				"userID", user.ID, "action", action, "error", err)
		}
		return false, nil, err
	}
	if !policy.Requires(action) {
		return true, nil, nil
	}

	now := time.Now()
	if sess.HasStepUpProof(action, now, StepUpProofTTL) {
		if highRiskStepUp[action] {
			s.consumeStepUpAction(ctx, sess, action)
		}
		return true, nil, nil
	}

	issued, err := s.RequestStepUp(ctx, user.ID, sess.ID, action, "")
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to issue step-up challenge",
				"userID", user.ID, "action", action, "error", err)
		}
		return false, nil, err
	}
	return false, issued, nil
}

func (s *AuthService) consumeStepUpAction(ctx context.Context, sess *session.Session, action string) {
	remaining := make([]string, 0, len(sess.StepUpActions))
	for _, existing := range sess.StepUpActions {
		if existing != action {
			remaining = append(remaining, existing)
		}
	}
	at := sess.StepUpAt
	if len(remaining) == 0 {
		at = nil
	}
	if err := s.sessionRepo.SetStepUp(ctx, sess.ID, at, remaining); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to consume step-up proof", "sessionID", sess.ID, "action", action, "error", err)
		}
		return
	}
	sess.StepUpActions = remaining
	sess.StepUpAt = at
}

// StepUpMethods returns the methods a member can use right now.
func (s *AuthService) StepUpMethods(ctx context.Context, userID string) []string {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil
	}
	if user.HasMFA() {
		return []string{stepup.MethodTOTP, stepup.MethodBackupCode}
	}
	return []string{stepup.MethodEmail, "mfa_enroll"}
}

// Ensure slog is referenced when the logger is nil in tests.
var _ = slog.LevelInfo
