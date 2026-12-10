package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	wa "github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/stepup"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/webauthn"
)

const webauthnSessionTTL = 5 * time.Minute

var (
	// ErrWebAuthnUnavailable is returned when the passkey store is not wired.
	ErrWebAuthnUnavailable = errors.New("webauthn unavailable")
	// ErrWebAuthnNoCredential is returned when the account has no passkey.
	ErrWebAuthnNoCredential = errors.New("no passkey registered")
	// ErrWebAuthnAccountDisabled is returned when a passkey resolves to a
	// disabled account.
	ErrWebAuthnAccountDisabled = errors.New("passkey account disabled")
)

// SetWebAuthnRepository wires the passkey store.
func (s *AuthService) SetWebAuthnRepository(repo webauthn.Repository) {
	s.webauthnRepo = repo
}

// webAuthnUser adapts the account and its stored credentials to the library.
type webAuthnUser struct {
	user  *userdomain.User
	creds []wa.Credential
}

func (u webAuthnUser) WebAuthnID() []byte {
	return []byte(u.user.ID)
}

func (u webAuthnUser) WebAuthnName() string {
	return u.user.Email
}

func (u webAuthnUser) WebAuthnDisplayName() string {
	if u.user.Name != "" {
		return u.user.Name
	}
	return u.user.Email
}

func (u webAuthnUser) WebAuthnCredentials() []wa.Credential {
	return u.creds
}

func newWebAuthn(rpID, origin string) (*wa.WebAuthn, error) {
	return wa.New(&wa.Config{
		RPID:          rpID,
		RPDisplayName: "VyzoRiX",
		RPOrigins:     []string{origin},
	})
}

func originHost(origin string) string {
	if u, err := url.Parse(origin); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return origin
}

func (s *AuthService) loadWebAuthnUser(ctx context.Context, userID string) (webAuthnUser, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return webAuthnUser{}, err
	}
	records, err := s.webauthnRepo.ListCredentials(ctx, userID)
	if err != nil {
		return webAuthnUser{}, err
	}
	creds := make([]wa.Credential, 0, len(records))
	for _, record := range records {
		var cred wa.Credential
		if json.Unmarshal([]byte(record.CredentialJSON), &cred) == nil {
			creds = append(creds, cred)
		}
	}
	return webAuthnUser{user: user, creds: creds}, nil
}

// BeginWebAuthnRegistration starts a platform-passkey registration for the
// account. The returned session id must be passed to FinishWebAuthnRegistration.
func (s *AuthService) BeginWebAuthnRegistration(ctx context.Context, userID, origin string) (*protocol.CredentialCreation, string, error) {
	if s.webauthnRepo == nil {
		return nil, "", ErrWebAuthnUnavailable
	}
	user, err := s.loadWebAuthnUser(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	rpID := originHost(origin)
	webAuthn, err := newWebAuthn(rpID, origin)
	if err != nil {
		return nil, "", err
	}

	exclusions := make([]protocol.CredentialDescriptor, 0, len(user.creds))
	for _, cred := range user.creds {
		exclusions = append(exclusions, protocol.CredentialDescriptor{
			Type:         protocol.PublicKeyCredentialType,
			CredentialID: cred.ID,
		})
	}

	creation, session, err := webAuthn.BeginRegistration(user,
		wa.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			AuthenticatorAttachment: protocol.Platform,
			ResidentKey:             protocol.ResidentKeyRequirementPreferred,
			UserVerification:        protocol.VerificationRequired,
		}),
		wa.WithConveyancePreference(protocol.PreferNoAttestation),
		wa.WithRegistrationOrigin(origin),
		wa.WithExclusions(exclusions),
	)
	if err != nil {
		return nil, "", err
	}

	data, err := json.Marshal(session)
	if err != nil {
		return nil, "", err
	}

	now := time.Now()
	_ = s.webauthnRepo.DeleteExpiredSessions(ctx, now)
	sessionID := uuid.NewString()
	if err := s.webauthnRepo.SaveSession(ctx, &webauthn.Session{
		ID:        sessionID,
		UserID:    userID,
		Kind:      webauthn.KindRegistration,
		Data:      string(data),
		ExpiresAt: now.Add(webauthnSessionTTL),
		CreatedAt: now,
	}); err != nil {
		return nil, "", err
	}

	return creation, sessionID, nil
}

// FinishWebAuthnRegistration verifies the attestation and stores the passkey.
func (s *AuthService) FinishWebAuthnRegistration(ctx context.Context, userID, sessionID, label string, r *http.Request) (*webauthn.Credential, error) {
	if s.webauthnRepo == nil {
		return nil, ErrWebAuthnUnavailable
	}
	ceremony, err := s.webauthnRepo.GetSession(ctx, sessionID)
	if err != nil {
		return nil, application.ErrInvalidInput
	}
	if ceremony.UserID != userID || ceremony.Kind != webauthn.KindRegistration || ceremony.IsExpired(time.Now()) {
		return nil, application.ErrInvalidInput
	}

	var data wa.SessionData
	if err = json.Unmarshal([]byte(ceremony.Data), &data); err != nil {
		return nil, application.ErrInvalidInput
	}
	rpID := data.RelyingPartyID
	if rpID == "" {
		rpID = originHost(data.Origin)
	}
	webAuthn, err := newWebAuthn(rpID, data.Origin)
	if err != nil {
		return nil, err
	}
	user, err := s.loadWebAuthnUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	cred, err := webAuthn.FinishRegistration(user, data, r)
	if err != nil {
		return nil, application.ErrInvalidInput
	}
	credJSON, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}
	if label == "" {
		label = "This device"
	}
	record := &webauthn.Credential{
		ID:             base64.RawURLEncoding.EncodeToString(cred.ID),
		UserID:         userID,
		CredentialJSON: string(credJSON),
		Label:          label,
		RPID:           rpID,
		CreatedAt:      time.Now(),
	}
	if err := s.webauthnRepo.SaveCredential(ctx, record); err != nil {
		return nil, err
	}
	_ = s.webauthnRepo.DeleteSession(ctx, sessionID)

	if s.auditLogger != nil {
		s.auditLogger.Record(ctx, audit.ActionWebAuthnRegistered, "passkey", record.ID,
			"Registered a passkey", map[string]string{"label": label})
	}
	return record, nil
}

// BeginWebAuthnStepUp issues the assertion options for a step-up challenge.
func (s *AuthService) BeginWebAuthnStepUp(ctx context.Context, userID, sessionID, challengeID, origin string) (*protocol.CredentialAssertion, error) {
	if s.webauthnRepo == nil {
		return nil, ErrWebAuthnUnavailable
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

	user, err := s.loadWebAuthnUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(user.creds) == 0 {
		return nil, ErrWebAuthnNoCredential
	}

	rpID := originHost(origin)
	webAuthn, err := newWebAuthn(rpID, origin)
	if err != nil {
		return nil, err
	}
	assertion, data, err := webAuthn.BeginLogin(user,
		wa.WithUserVerification(protocol.VerificationRequired),
		wa.WithLoginOrigin(origin),
	)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	_ = s.webauthnRepo.DeleteExpiredSessions(ctx, now)
	if err := s.webauthnRepo.SaveSession(ctx, &webauthn.Session{
		ID:        challengeID,
		UserID:    userID,
		Kind:      webauthn.KindStepUp,
		Action:    challenge.Action,
		Resource:  challenge.Resource,
		Data:      string(raw),
		ExpiresAt: now.Add(webauthnSessionTTL),
		CreatedAt: now,
	}); err != nil {
		return nil, err
	}
	return assertion, nil
}

// FinishWebAuthnStepUp verifies the assertion and records the step-up proof.
func (s *AuthService) FinishWebAuthnStepUp(ctx context.Context, userID, sessionID, challengeID string, r *http.Request) (*StepUpVerifyResult, error) {
	if s.webauthnRepo == nil {
		return nil, ErrWebAuthnUnavailable
	}
	challenge, data, err := s.loadStepUpCeremony(ctx, userID, sessionID, challengeID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	rpID := data.RelyingPartyID
	if rpID == "" {
		rpID = originHost(data.Origin)
	}
	webAuthn, err := newWebAuthn(rpID, data.Origin)
	if err != nil {
		return nil, err
	}
	user, err := s.loadWebAuthnUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	cred, err := webAuthn.FinishLogin(user, data, r)
	if err != nil {
		return nil, application.ErrInvalidCredentials
	}

	// Persist the advanced signature counter (and detect clone warnings upstream).
	credID := base64.RawURLEncoding.EncodeToString(cred.ID)
	if existing, getErr := s.webauthnRepo.GetCredential(ctx, credID); getErr == nil {
		if raw, marshalErr := json.Marshal(cred); marshalErr == nil {
			existing.CredentialJSON = string(raw)
			existing.LastUsedAt = &now
			_ = s.webauthnRepo.SaveCredential(ctx, existing)
		}
	}

	if err := s.stepUpRepo.Consume(ctx, challenge.ID, now); err != nil {
		return nil, err
	}
	if err := s.markStepUpProof(ctx, userID, sessionID, challenge, now); err != nil {
		return nil, err
	}
	_ = s.webauthnRepo.DeleteSession(ctx, challengeID)

	return &StepUpVerifyResult{Action: challenge.Action, ExpiresAt: now.Add(StepUpProofTTL)}, nil
}

// loadStepUpCeremony validates the pending passkey ceremony and the step-up
// challenge it belongs to, and decodes the ceremony data.
func (s *AuthService) loadStepUpCeremony(ctx context.Context, userID, sessionID, challengeID string) (*stepup.Challenge, wa.SessionData, error) {
	var data wa.SessionData
	ceremony, err := s.webauthnRepo.GetSession(ctx, challengeID)
	if err != nil {
		return nil, data, application.ErrInvalidInput
	}
	if ceremony.UserID != userID || ceremony.Kind != webauthn.KindStepUp || ceremony.IsExpired(time.Now()) {
		return nil, data, application.ErrInvalidInput
	}
	challenge, err := s.stepUpRepo.GetByID(ctx, challengeID)
	if err != nil {
		return nil, data, application.ErrInvalidInput
	}
	if challenge.UserID != userID || challenge.SessionID != sessionID {
		return nil, data, application.ErrForbidden
	}
	if challenge.IsConsumed() || challenge.IsExpired(time.Now()) || challenge.Attempts >= stepUpMaxAttempts {
		return nil, data, application.ErrInvalidCredentials
	}
	if err := json.Unmarshal([]byte(ceremony.Data), &data); err != nil {
		return nil, data, application.ErrInvalidInput
	}
	return challenge, data, nil
}

// BeginWebAuthnLogin starts a discoverable-credential sign-in ceremony. The
// returned session id must be passed to FinishWebAuthnLogin.
func (s *AuthService) BeginWebAuthnLogin(ctx context.Context, origin string) (*protocol.CredentialAssertion, string, error) {
	if s.webauthnRepo == nil {
		return nil, "", ErrWebAuthnUnavailable
	}

	webAuthn, err := newWebAuthn(originHost(origin), origin)
	if err != nil {
		return nil, "", err
	}

	assertion, data, err := webAuthn.BeginDiscoverableLogin(
		wa.WithUserVerification(protocol.VerificationRequired),
		wa.WithLoginOrigin(origin),
	)
	if err != nil {
		return nil, "", err
	}

	raw, err := json.Marshal(data)
	if err != nil {
		return nil, "", err
	}

	now := time.Now()
	sessionID := uuid.New().String()
	_ = s.webauthnRepo.DeleteExpiredSessions(ctx, now)

	if err := s.webauthnRepo.SaveSession(ctx, &webauthn.Session{
		ID:        sessionID,
		UserID:    "",
		Kind:      webauthn.KindLogin,
		Data:      string(raw),
		ExpiresAt: now.Add(webauthnSessionTTL),
		CreatedAt: now,
	}); err != nil {
		return nil, "", err
	}

	return assertion, sessionID, nil
}

// FinishWebAuthnLogin verifies a discoverable assertion and returns the account
// it belongs to. The caller creates the session, because session policy belongs
// to the login path, not to the ceremony.
func (s *AuthService) FinishWebAuthnLogin(ctx context.Context, sessionID string, r *http.Request) (*userdomain.User, error) {
	if s.webauthnRepo == nil {
		return nil, ErrWebAuthnUnavailable
	}

	ceremony, err := s.webauthnRepo.GetSession(ctx, sessionID)
	if err != nil || ceremony.Kind != webauthn.KindLogin || ceremony.IsExpired(time.Now()) {
		return nil, application.ErrInvalidInput
	}

	var data wa.SessionData
	if decodeErr := json.Unmarshal([]byte(ceremony.Data), &data); decodeErr != nil {
		return nil, application.ErrInvalidInput
	}

	rpID := data.RelyingPartyID
	if rpID == "" {
		rpID = originHost(data.Origin)
	}
	webAuthn, err := newWebAuthn(rpID, data.Origin)
	if err != nil {
		return nil, err
	}

	handler := func(rawID, _ []byte) (wa.User, error) {
		record, getErr := s.webauthnRepo.GetCredential(ctx, base64.RawURLEncoding.EncodeToString(rawID))
		if getErr != nil {
			return nil, getErr
		}

		return s.loadWebAuthnUser(ctx, record.UserID)
	}

	waUser, cred, err := webAuthn.FinishPasskeyLogin(handler, data, r)
	if err != nil {
		return nil, application.ErrInvalidCredentials
	}

	resolved, ok := waUser.(webAuthnUser)
	if !ok || resolved.user.Disabled {
		return nil, ErrWebAuthnAccountDisabled
	}

	now := time.Now()
	credID := base64.RawURLEncoding.EncodeToString(cred.ID)
	if existing, getErr := s.webauthnRepo.GetCredential(ctx, credID); getErr == nil {
		if raw, marshalErr := json.Marshal(cred); marshalErr == nil {
			existing.CredentialJSON = string(raw)
			existing.LastUsedAt = &now
			_ = s.webauthnRepo.SaveCredential(ctx, existing)
		}
	}

	_ = s.webauthnRepo.DeleteSession(ctx, sessionID)

	return resolved.user, nil
}

// ListWebAuthnCredentials returns the account's registered passkeys.
func (s *AuthService) ListWebAuthnCredentials(ctx context.Context, userID string) ([]webauthn.Credential, error) {
	if s.webauthnRepo == nil {
		return nil, nil
	}
	return s.webauthnRepo.ListCredentials(ctx, userID)
}

// DeleteWebAuthnCredential removes a passkey.
func (s *AuthService) DeleteWebAuthnCredential(ctx context.Context, userID, id string) error {
	if s.webauthnRepo == nil {
		return ErrWebAuthnUnavailable
	}
	if err := s.webauthnRepo.DeleteCredential(ctx, userID, id); err != nil {
		return err
	}
	if s.auditLogger != nil {
		s.auditLogger.Record(ctx, audit.ActionWebAuthnRemoved, "passkey", id,
			"Removed a passkey", nil)
	}
	return nil
}

// hasWebAuthnCredential reports whether the account has at least one passkey.
func (s *AuthService) hasWebAuthnCredential(ctx context.Context, userID string) bool {
	if s.webauthnRepo == nil {
		return false
	}
	creds, err := s.webauthnRepo.ListCredentials(ctx, userID)
	return err == nil && len(creds) > 0
}
