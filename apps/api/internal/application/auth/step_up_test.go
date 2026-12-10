package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/stepup"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/webauthn"
	infraauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security"
)

type stepUpChallengeRepo struct {
	stepup.Repository
	challenges map[string]*stepup.Challenge
}

func newStepUpChallengeRepo() *stepUpChallengeRepo {
	return &stepUpChallengeRepo{challenges: map[string]*stepup.Challenge{}}
}

func (r *stepUpChallengeRepo) Create(_ context.Context, c *stepup.Challenge) error {
	cp := *c
	r.challenges[c.ID] = &cp
	return nil
}

func (r *stepUpChallengeRepo) GetByID(_ context.Context, id string) (*stepup.Challenge, error) {
	if c, ok := r.challenges[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, stepup.ErrChallengeNotFound
}

func (r *stepUpChallengeRepo) IncrementAttempts(_ context.Context, id string) error {
	if c, ok := r.challenges[id]; ok {
		c.Attempts++
	}
	return nil
}

func (r *stepUpChallengeRepo) Consume(_ context.Context, id string, at time.Time) error {
	if c, ok := r.challenges[id]; ok {
		c.ConsumedAt = &at
		return nil
	}
	return stepup.ErrChallengeNotFound
}

func (r *stepUpChallengeRepo) DeleteExpired(_ context.Context, _ time.Time) (int, error) {
	return 0, nil
}

type stepUpSessionRepo struct {
	session.Repository
	sess *session.Session
}

func (r *stepUpSessionRepo) FindByID(_ context.Context, _ string) (*session.Session, error) {
	return r.sess, nil
}

func (r *stepUpSessionRepo) SetStepUp(_ context.Context, _ string, at *time.Time, actions []string) error {
	r.sess.StepUpAt = at
	r.sess.StepUpActions = append([]string(nil), actions...)
	return nil
}

type fakeStepUpPolicy struct {
	err    error
	policy StepUpPolicy
}

func (f fakeStepUpPolicy) StepUpPolicy(_ context.Context, _, _ string) (StepUpPolicy, error) {
	return f.policy, f.err
}

type captureStepUpEmail struct {
	err  error
	code string
}

func (f *captureStepUpEmail) SendStepUpCodeEmail(_ context.Context, _, _, code string) error {
	f.code = code
	return f.err
}

type fakeStepUpAPIKey struct {
	err    error
	userID string
	exempt bool
}

func (f fakeStepUpAPIKey) StepUpExemption(_ context.Context, _ string) (string, bool, error) {
	return f.userID, f.exempt, f.err
}

func newStepUpTestService(user *userdomain.User, sess *session.Session, policy StepUpPolicy) (*AuthService, *stepUpChallengeRepo, *stepUpSessionRepo, *captureStepUpEmail) {
	repo := newStepUpChallengeRepo()
	sessions := &stepUpSessionRepo{sess: sess}
	email := &captureStepUpEmail{}
	svc := &AuthService{
		userRepo:     &idleUserRepo{user: user},
		sessionRepo:  sessions,
		stepUpRepo:   repo,
		stepUpEmail:  email,
		stepUpPolicy: fakeStepUpPolicy{policy: policy},
	}
	return svc, repo, sessions, email
}

func userWithMFA(t *testing.T) *userdomain.User {
	t.Helper()
	secret := "JBSWY3DPEHPK3PXP"
	binding := infraauth.CreateMFASecretBinding("user-0001", secret)
	return &userdomain.User{ID: "user-0001", Email: "u1@example.test", Name: "User One", MFAEnabled: true, MFASecret: secret, MFASecretMAC: binding.MAC}
}

func activeSession() *session.Session {
	return &session.Session{ID: "s-1", UserID: "user-0001", CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
}

func TestRequireStepUpAny_RequiresChallengeThenAllowsFreshProof(t *testing.T) {
	user := userWithMFA(t)
	sess := activeSession()
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, sessions, _ := newStepUpTestService(user, sess, policy)

	allowed, issued, err := svc.RequireStepUpAny(context.Background(), user, sess, "api-keys")
	if err != nil {
		t.Fatalf("RequireStepUpAny: %v", err)
	}
	if allowed || issued == nil || !issued.Required {
		t.Fatalf("want a required challenge, got allowed=%v issued=%+v", allowed, issued)
	}
	if len(issued.Methods) != 3 {
		t.Fatalf("methods = %v, want email, totp and backup_code", issued.Methods)
	}

	code, err := svc.mfaTOTP(user.MFASecret, user.Email).GenerateCode()
	if err != nil {
		t.Fatalf("generate TOTP: %v", err)
	}
	if _, err := svc.VerifyStepUp(context.Background(), user.ID, sess.ID, issued.ChallengeID, code); err != nil {
		t.Fatalf("VerifyStepUp: %v", err)
	}
	if !sessions.sess.HasStepUpProof("api-keys", time.Now(), StepUpProofTTL) {
		t.Fatal("session does not hold the action-scoped proof")
	}

	allowed, _, err = svc.RequireStepUpAny(context.Background(), user, sessions.sess, "api-keys")
	if err != nil || !allowed {
		t.Fatalf("fresh proof should allow: allowed=%v err=%v", allowed, err)
	}
}

func TestRequireStepUpAny_ConsumesHighRiskProof(t *testing.T) {
	user := userWithMFA(t)
	now := time.Now()
	sess := activeSession()
	sess.StepUpAt = &now
	sess.StepUpActions = []string{"mfa-disable"}
	policy := StepUpPolicy{Actions: map[string]bool{"mfa-disable": true}}
	svc, _, sessions, _ := newStepUpTestService(user, sess, policy)

	allowed, _, err := svc.RequireStepUpAny(context.Background(), user, sessions.sess, "mfa-disable")
	if err != nil || !allowed {
		t.Fatalf("high-risk proof should allow once: allowed=%v err=%v", allowed, err)
	}
	if sessions.sess.StepUpAt != nil || len(sessions.sess.StepUpActions) != 0 {
		t.Fatalf("high-risk proof should be consumed, got at=%v actions=%v", sessions.sess.StepUpAt, sessions.sess.StepUpActions)
	}
}

func TestVerifyStepUp_EmailCodeForUserWithoutMFA(t *testing.T) {
	user := &userdomain.User{ID: "user-0001", Email: "u1@example.test", Name: "User One"}
	sess := activeSession()
	policy := StepUpPolicy{Actions: map[string]bool{"sessions": true}}
	svc, _, _, email := newStepUpTestService(user, sess, policy)

	issued, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "sessions", "")
	if err != nil {
		t.Fatalf("RequestStepUp: %v", err)
	}
	if len(issued.Methods) != 2 || issued.Methods[0] != "email" || issued.Methods[1] != "mfa_enroll" {
		t.Fatalf("methods = %v", issued.Methods)
	}
	if email.code == "" {
		t.Fatal("email code was not sent")
	}
	if _, err := svc.VerifyStepUp(context.Background(), user.ID, sess.ID, issued.ChallengeID, email.code); err != nil {
		t.Fatalf("VerifyStepUp email: %v", err)
	}
}

func TestVerifyStepUp_RejectsWrongCode(t *testing.T) {
	user := userWithMFA(t)
	sess := activeSession()
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, _, _ := newStepUpTestService(user, sess, policy)

	issued, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "api-keys", "")
	if err != nil {
		t.Fatalf("RequestStepUp: %v", err)
	}
	if _, err := svc.VerifyStepUp(context.Background(), user.ID, sess.ID, issued.ChallengeID, "000000"); err == nil {
		t.Fatal("wrong code must not verify")
	}
}

func TestRequireStepUpAny_ResolverErrorFailsClosed(t *testing.T) {
	user := userWithMFA(t)
	sess := activeSession()
	svc := &AuthService{
		userRepo:     &idleUserRepo{user: user},
		sessionRepo:  &stepUpSessionRepo{sess: sess},
		stepUpRepo:   newStepUpChallengeRepo(),
		stepUpPolicy: fakeStepUpPolicy{err: errors.New("prefs unavailable")},
	}
	allowed, _, err := svc.RequireStepUpAny(context.Background(), user, sess, "api-keys")
	if err == nil || allowed {
		t.Fatalf("policy read error must fail closed: allowed=%v err=%v", allowed, err)
	}
}

func TestStepUpRequiredFor_UsesEffectivePolicy(t *testing.T) {
	svc := &AuthService{stepUpPolicy: fakeStepUpPolicy{policy: StepUpPolicy{Actions: map[string]bool{"api-keys": true}}}}
	required, err := svc.StepUpRequiredFor(context.Background(), "user-0001", "", "api-keys")
	if err != nil || !required {
		t.Fatalf("required=%v err=%v, want true", required, err)
	}
	required, err = svc.StepUpRequiredFor(context.Background(), "user-0001", "", "sessions")
	if err != nil || required {
		t.Fatalf("required=%v err=%v, want false", required, err)
	}
}

func TestAPIKeyStepUpAllowed_FailsClosedWithoutOwnerMFA(t *testing.T) {
	user := &userdomain.User{ID: "user-0001"}
	svc := &AuthService{
		userRepo:     &idleUserRepo{user: user},
		stepUpAPIKey: fakeStepUpAPIKey{userID: "user-0001", exempt: true},
	}
	allowed, err := svc.APIKeyStepUpAllowed(context.Background(), "key-1")
	if err != nil {
		t.Fatalf("APIKeyStepUpAllowed: %v", err)
	}
	if allowed {
		t.Fatal("an exempt key whose owner has no MFA must be refused")
	}
}

func TestAPIKeyStepUpAllowed_AllowsExemptKeyWithOwnerMFA(t *testing.T) {
	user := userWithMFA(t)
	svc := &AuthService{
		userRepo:     &idleUserRepo{user: user},
		stepUpAPIKey: fakeStepUpAPIKey{userID: "user-0001", exempt: true},
	}
	allowed, err := svc.APIKeyStepUpAllowed(context.Background(), "key-1")
	if err != nil || !allowed {
		t.Fatalf("allowed=%v err=%v, want true", allowed, err)
	}
}

type fakeWebAuthnRepo struct {
	webauthn.Repository
	sessions map[string]*webauthn.Session
	creds    []webauthn.Credential
}

func (r *fakeWebAuthnRepo) ListCredentials(context.Context, string) ([]webauthn.Credential, error) {
	return r.creds, nil
}

func (r *fakeWebAuthnRepo) SaveSession(_ context.Context, session *webauthn.Session) error {
	if r.sessions == nil {
		r.sessions = map[string]*webauthn.Session{}
	}
	r.sessions[session.ID] = session

	return nil
}

func (r *fakeWebAuthnRepo) GetSession(_ context.Context, id string) (*webauthn.Session, error) {
	if session, ok := r.sessions[id]; ok {
		return session, nil
	}

	return nil, webauthn.ErrNotFound
}

func (r *fakeWebAuthnRepo) DeleteExpiredSessions(context.Context, time.Time) error {
	return nil
}

func (r *fakeWebAuthnRepo) DeleteSession(_ context.Context, id string) error {
	delete(r.sessions, id)

	return nil
}

func methodIndex(methods []string, want string) int {
	for i, m := range methods {
		if m == want {
			return i
		}
	}
	return -1
}

const androidChromeUA = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Mobile Safari/537.36"
const desktopChromeUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

func TestRequestStepUp_AndroidWithPasskeyPrefersDeviceUnlock(t *testing.T) {
	user := userWithMFA(t)
	sess := activeSession()
	sess.UserAgent = androidChromeUA
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, _, email := newStepUpTestService(user, sess, policy)
	svc.webauthnRepo = &fakeWebAuthnRepo{creds: []webauthn.Credential{{ID: "cred-1", UserID: user.ID}}}

	issued, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "api-keys", "")
	if err != nil {
		t.Fatalf("RequestStepUp: %v", err)
	}
	if len(issued.Methods) == 0 || issued.Methods[0] != stepup.MethodWebAuthn {
		t.Fatalf("methods = %v, want webauthn first", issued.Methods)
	}
	if methodIndex(issued.Methods, stepup.MethodEmail) != -1 {
		t.Fatalf("methods = %v, email must not be offered when device unlock is available", issued.Methods)
	}
	if email.code != "" {
		t.Fatal("an email code must not be sent when device unlock is available")
	}
}

func TestRequestStepUp_AndroidWithoutPasskeyFallsBackToEmail(t *testing.T) {
	user := userWithMFA(t)
	sess := activeSession()
	sess.UserAgent = androidChromeUA
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, _, email := newStepUpTestService(user, sess, policy)
	svc.webauthnRepo = &fakeWebAuthnRepo{}

	issued, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "api-keys", "")
	if err != nil {
		t.Fatalf("RequestStepUp: %v", err)
	}
	if len(issued.Methods) == 0 || issued.Methods[0] != stepup.MethodEmail {
		t.Fatalf("methods = %v, want email first", issued.Methods)
	}
	if methodIndex(issued.Methods, stepup.MethodWebAuthn) != -1 {
		t.Fatalf("methods = %v, webauthn must not be offered without a credential", issued.Methods)
	}
	if email.code == "" {
		t.Fatal("email code was not sent")
	}
}

func TestRequestStepUp_DesktopWithPasskeyOffersDeviceUnlock(t *testing.T) {
	user := userWithMFA(t)
	sess := activeSession()
	sess.UserAgent = desktopChromeUA
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, _, email := newStepUpTestService(user, sess, policy)
	svc.webauthnRepo = &fakeWebAuthnRepo{creds: []webauthn.Credential{{ID: "cred-1", UserID: user.ID}}}

	issued, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "api-keys", "")
	if err != nil {
		t.Fatalf("RequestStepUp: %v", err)
	}
	want := []string{stepup.MethodWebAuthn, stepup.MethodTOTP, stepup.MethodBackupCode}
	if len(issued.Methods) != len(want) {
		t.Fatalf("methods = %v, want %v", issued.Methods, want)
	}
	for i, m := range want {
		if issued.Methods[i] != m {
			t.Fatalf("methods = %v, want %v", issued.Methods, want)
		}
	}
	if email.code != "" {
		t.Fatal("an email code must not be sent when a passkey and an authenticator are available")
	}
}

func TestRequestStepUp_DesktopWithoutPasskeyOffersEmailThenCode(t *testing.T) {
	user := userWithMFA(t)
	sess := activeSession()
	sess.UserAgent = desktopChromeUA
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, _, email := newStepUpTestService(user, sess, policy)
	svc.webauthnRepo = &fakeWebAuthnRepo{}

	issued, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "api-keys", "")
	if err != nil {
		t.Fatalf("RequestStepUp: %v", err)
	}
	want := []string{stepup.MethodEmail, stepup.MethodTOTP, stepup.MethodBackupCode}
	if len(issued.Methods) != len(want) {
		t.Fatalf("methods = %v, want %v", issued.Methods, want)
	}
	for i, m := range want {
		if issued.Methods[i] != m {
			t.Fatalf("methods = %v, want %v", issued.Methods, want)
		}
	}
	if methodIndex(issued.Methods, stepup.MethodWebAuthn) != -1 {
		t.Fatalf("methods = %v, webauthn must not be offered without a credential", issued.Methods)
	}
	if email.code == "" {
		t.Fatal("email code was not sent")
	}
}

func TestRequestStepUp_EmailFailureKeepsAuthenticatorMethods(t *testing.T) {
	user := userWithMFA(t)
	sess := activeSession()
	sess.UserAgent = desktopChromeUA
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, _, email := newStepUpTestService(user, sess, policy)
	svc.webauthnRepo = &fakeWebAuthnRepo{}
	email.err = errors.New("smtp down")

	issued, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "api-keys", "")
	if err != nil {
		t.Fatalf("RequestStepUp: %v", err)
	}
	if len(issued.Methods) != 2 || issued.Methods[0] != stepup.MethodTOTP || issued.Methods[1] != stepup.MethodBackupCode {
		t.Fatalf("methods = %v, want totp and backup_code", issued.Methods)
	}
}

func TestRequestStepUp_PasskeySurvivesEmailFailureWithoutMFA(t *testing.T) {
	user := &userdomain.User{ID: "user-0001", Email: "u1@example.test", Name: "User One"}
	sess := activeSession()
	sess.UserAgent = desktopChromeUA
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, _, email := newStepUpTestService(user, sess, policy)
	svc.webauthnRepo = &fakeWebAuthnRepo{creds: []webauthn.Credential{{ID: "cred-1", UserID: user.ID}}}
	email.err = errors.New("BREVO_API_KEY not configured")

	issued, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "api-keys", "")
	if err != nil {
		t.Fatalf("a passkey must keep step-up available when email fails: %v", err)
	}
	if len(issued.Methods) == 0 || issued.Methods[0] != stepup.MethodWebAuthn {
		t.Fatalf("methods = %v, want webauthn first", issued.Methods)
	}
	if methodIndex(issued.Methods, stepup.MethodEmail) != -1 {
		t.Fatalf("methods = %v, email must not be offered after a failed send", issued.Methods)
	}
	if methodIndex(issued.Methods, "mfa_enroll") == -1 {
		t.Fatalf("methods = %v, want the enrollment fallback", issued.Methods)
	}
}

func TestRequestStepUp_NoFactorReturnsUnavailable(t *testing.T) {
	user := &userdomain.User{ID: "user-0001", Email: "u1@example.test", Name: "User One"}
	sess := activeSession()
	policy := StepUpPolicy{Actions: map[string]bool{"api-keys": true}}
	svc, _, _, email := newStepUpTestService(user, sess, policy)
	svc.webauthnRepo = &fakeWebAuthnRepo{}
	email.err = errors.New("BREVO_API_KEY not configured")

	_, err := svc.RequestStepUp(context.Background(), user.ID, sess.ID, "api-keys", "")
	if !errors.Is(err, ErrStepUpUnavailable) {
		t.Fatalf("err = %v, want ErrStepUpUnavailable", err)
	}
}
