package auth

import (
	"context"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/impersonation"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
)

// CreateImpersonationSession mints a short-lived session for the subject that
// records the acting administrator and the reason. The caller has already
// checked that the actor is an organisation admin and passed a forced step-up;
// the domain rules here are the second line of defence, not the first.
func (s *AuthService) CreateImpersonationSession(
	ctx context.Context,
	actorID, actorSessionID, subjectID, reason string,
	ttl time.Duration,
	stepUpAt time.Time,
	meta SessionMeta,
) (*session.Session, error) {
	grant, err := impersonation.NewGrant(impersonation.Request{
		ActorID:   actorID,
		SubjectID: subjectID,
		Reason:    reason,
		TTL:       ttl,
		StepUpAt:  stepUpAt,
	}, time.Now())
	if err != nil {
		return nil, err
	}

	meta.Impersonation = &ImpersonationMeta{
		ActorID:        grant.ActorID,
		ActorSessionID: actorSessionID,
		Reason:         grant.Reason,
		TTL:            time.Until(grant.ExpiresAt),
	}

	return s.CreateSession(ctx, subjectID, meta)
}

// EndImpersonation revokes the current break-glass session. It refuses a normal
// session: ending impersonation must not become a way to sign someone out.
func (s *AuthService) EndImpersonation(ctx context.Context, sess *session.Session) error {
	if sess == nil || sess.ImpersonatedBy == "" {
		return application.ErrForbidden
	}
	if err := s.sessionRepo.AddSessionRevocation(ctx, sess.ID, "impersonation_ended"); err != nil {
		return err
	}

	return s.sessionRepo.Delete(ctx, sess.ID)
}
