package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/session"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

type idleSessionRepo struct {
	session.Repository
	touchErr  error
	sess      *session.Session
	created   *session.Session
	touchedAt *time.Time
	deleted   bool
	revoked   bool
}

func (r *idleSessionRepo) ListActiveByUser(_ context.Context, _ string) ([]*session.Session, error) {
	return nil, nil
}

func (r *idleSessionRepo) Create(_ context.Context, s *session.Session) error {
	r.created = s
	return nil
}

func (r *idleSessionRepo) FindByID(_ context.Context, _ string) (*session.Session, error) {
	return r.sess, nil
}

func (r *idleSessionRepo) IsSessionRevoked(_ context.Context, _ string) (bool, error) {
	return r.revoked, nil
}

func (r *idleSessionRepo) Delete(_ context.Context, _ string) error {
	r.deleted = true
	return nil
}

func (r *idleSessionRepo) TouchActivity(_ context.Context, _ string, at time.Time) error {
	if r.touchErr != nil {
		return r.touchErr
	}
	r.touchedAt = &at
	return nil
}

type idleUserRepo struct {
	userdomain.Repository
	user *userdomain.User
}

func (r *idleUserRepo) FindByID(_ context.Context, _ string) (*userdomain.User, error) {
	return r.user, nil
}

func (r *idleUserRepo) RecordLogin(_ context.Context, _ string, _ time.Time) error {
	return nil
}

type fakeIdleSource struct {
	err     error
	minutes int
}

func (f fakeIdleSource) IdleTimeoutMinutes(_ context.Context, _, _ string) (int, error) {
	return f.minutes, f.err
}

func sessionAged(age time.Duration) *session.Session {
	last := time.Now().Add(-age)
	created := time.Now().Add(-2 * time.Hour)
	return &session.Session{
		ID:             "s-1",
		UserID:         "u-1",
		CreatedAt:      created,
		LastActivityAt: &last,
		ExpiresAt:      time.Now().Add(time.Hour),
	}
}

func newIdleService(repo *idleSessionRepo, source IdleTimeoutSource) *AuthService {
	return &AuthService{
		sessionRepo: repo,
		userRepo:    &idleUserRepo{user: &userdomain.User{ID: "u-1"}},
		idleTimeout: source,
	}
}

func TestValidateSession_RejectsIdleExpiredSession(t *testing.T) {
	repo := &idleSessionRepo{sess: sessionAged(30 * time.Minute)}
	svc := newIdleService(repo, fakeIdleSource{minutes: 15})

	_, _, err := svc.ValidateSession(context.Background(), "s-1")
	if !errors.Is(err, application.ErrSessionIdleExpired) {
		t.Fatalf("err = %v, want ErrSessionIdleExpired", err)
	}
	if !repo.deleted {
		t.Error("an idle-expired session must be deleted")
	}
}

func TestValidateSession_AllowsSessionInsideIdleWindow(t *testing.T) {
	repo := &idleSessionRepo{sess: sessionAged(5 * time.Minute)}
	svc := newIdleService(repo, fakeIdleSource{minutes: 15})

	_, user, err := svc.ValidateSession(context.Background(), "s-1")
	if err != nil {
		t.Fatalf("ValidateSession returned %v", err)
	}
	if user == nil || user.ID != "u-1" {
		t.Fatalf("user = %+v", user)
	}
}

func TestValidateSession_ZeroIdleTimeoutNeverExpires(t *testing.T) {
	repo := &idleSessionRepo{sess: sessionAged(24 * time.Hour)}
	svc := newIdleService(repo, fakeIdleSource{minutes: 0})

	if _, _, err := svc.ValidateSession(context.Background(), "s-1"); err != nil {
		t.Fatalf("ValidateSession returned %v, want nil", err)
	}
}

func TestValidateSession_IdleResolverErrorFailsOpen(t *testing.T) {
	repo := &idleSessionRepo{sess: sessionAged(24 * time.Hour)}
	svc := newIdleService(repo, fakeIdleSource{err: errors.New("prefs unavailable")})

	if _, _, err := svc.ValidateSession(context.Background(), "s-1"); err != nil {
		t.Fatalf("a transient policy read must not sign the member out: %v", err)
	}
}

func TestValidateSession_TouchesActivityAfterInterval(t *testing.T) {
	repo := &idleSessionRepo{sess: sessionAged(2 * time.Minute)}
	svc := newIdleService(repo, fakeIdleSource{minutes: 15})

	if _, _, err := svc.ValidateSession(context.Background(), "s-1"); err != nil {
		t.Fatalf("ValidateSession returned %v", err)
	}
	if repo.touchedAt == nil {
		t.Fatal("expected activity to be touched after the throttle interval")
	}
}

func TestValidateSession_DoesNotTouchActivityWithinInterval(t *testing.T) {
	repo := &idleSessionRepo{sess: sessionAged(10 * time.Second)}
	svc := newIdleService(repo, fakeIdleSource{minutes: 15})

	if _, _, err := svc.ValidateSession(context.Background(), "s-1"); err != nil {
		t.Fatalf("ValidateSession returned %v", err)
	}
	if repo.touchedAt != nil {
		t.Fatalf("activity touched too early: %v", repo.touchedAt)
	}
}

func TestValidateSession_NeverExpireSkipsAbsoluteExpiryWhileActive(t *testing.T) {
	// Absolute expiry is already in the past, but the member chose "never
	// expire" and was active a day ago: the session must stay valid.
	last := time.Now().Add(-24 * time.Hour)
	repo := &idleSessionRepo{sess: &session.Session{
		ID:             "s-1",
		UserID:         "u-1",
		CreatedAt:      time.Now().Add(-30 * 24 * time.Hour),
		LastActivityAt: &last,
		ExpiresAt:      time.Now().Add(-time.Hour),
	}}
	svc := newIdleService(repo, fakeIdleSource{minutes: 0})

	if _, _, err := svc.ValidateSession(context.Background(), "s-1"); err != nil {
		t.Fatalf("a never-expire session inside its inactivity window must stay valid: %v", err)
	}
}

func TestValidateSession_NeverExpireExpiresAfterInactivity(t *testing.T) {
	last := time.Now().Add(-(NeverExpireInactivityTimeout + time.Hour))
	repo := &idleSessionRepo{sess: &session.Session{
		ID:             "s-1",
		UserID:         "u-1",
		CreatedAt:      time.Now().Add(-30 * 24 * time.Hour),
		LastActivityAt: &last,
		ExpiresAt:      time.Now().Add(100 * 24 * time.Hour),
	}}
	svc := newIdleService(repo, fakeIdleSource{minutes: 0})

	_, _, err := svc.ValidateSession(context.Background(), "s-1")
	if !errors.Is(err, application.ErrSessionIdleExpired) {
		t.Fatalf("err = %v, want ErrSessionIdleExpired", err)
	}
	if !repo.deleted {
		t.Error("an abandoned never-expire session must be deleted")
	}
}

func TestValidateSession_NeverExpireAllowsJustInsideInactivityWindow(t *testing.T) {
	last := time.Now().Add(-(NeverExpireInactivityTimeout - time.Hour))
	repo := &idleSessionRepo{sess: &session.Session{
		ID:             "s-1",
		UserID:         "u-1",
		CreatedAt:      time.Now().Add(-30 * 24 * time.Hour),
		LastActivityAt: &last,
		ExpiresAt:      time.Now().Add(100 * 24 * time.Hour),
	}}
	svc := newIdleService(repo, fakeIdleSource{minutes: 0})

	if _, _, err := svc.ValidateSession(context.Background(), "s-1"); err != nil {
		t.Fatalf("ValidateSession returned %v, want nil", err)
	}
}

func TestCreateSession_NeverExpireLiftsAbsoluteCap(t *testing.T) {
	repo := &idleSessionRepo{}
	svc := &AuthService{
		sessionRepo: repo,
		userRepo:    &idleUserRepo{user: &userdomain.User{ID: "u-1"}},
		idleTimeout: fakeIdleSource{minutes: 0},
		sessionTTL:  7 * 24 * time.Hour,
	}

	sess, err := svc.CreateSession(context.Background(), "u-1", SessionMeta{})
	if err != nil {
		t.Fatalf("CreateSession returned %v", err)
	}
	if time.Until(sess.ExpiresAt) < 50*365*24*time.Hour {
		t.Fatalf("never-expire session got a short absolute cap: %v", sess.ExpiresAt)
	}
}

func TestCreateSession_UsesConfiguredTTL(t *testing.T) {
	repo := &idleSessionRepo{}
	ttl := 3 * time.Hour
	svc := &AuthService{
		sessionRepo: repo,
		userRepo:    &idleUserRepo{user: &userdomain.User{ID: "u-1"}},
		idleTimeout: fakeIdleSource{minutes: 30},
		sessionTTL:  ttl,
	}

	sess, err := svc.CreateSession(context.Background(), "u-1", SessionMeta{})
	if err != nil {
		t.Fatalf("CreateSession returned %v", err)
	}
	got := time.Until(sess.ExpiresAt)
	if got > ttl+time.Minute || got < ttl-time.Minute {
		t.Fatalf("expiry is %v from now, want about %v", got, ttl)
	}
}
