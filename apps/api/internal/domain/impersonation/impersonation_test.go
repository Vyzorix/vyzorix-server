package impersonation_test

import (
	"errors"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/impersonation"
)

func freshStepUp(now time.Time) time.Time {
	return now.Add(-time.Minute)
}

func TestNewGrantAcceptsAJustifiedRequest(t *testing.T) {
	now := time.Now()
	grant, err := impersonation.NewGrant(impersonation.Request{
		ActorID:   "admin-1",
		SubjectID: "member-1",
		Reason:    "investigating ticket 4471",
		StepUpAt:  freshStepUp(now),
	}, now)
	if err != nil {
		t.Fatalf("NewGrant returned %v", err)
	}
	if grant.ActorID != "admin-1" || grant.SubjectID != "member-1" {
		t.Fatalf("grant identities = %+v", grant)
	}
	if !grant.ExpiresAt.Equal(now.Add(impersonation.MaxDuration)) {
		t.Fatalf("expiry = %s, want default max duration", grant.ExpiresAt)
	}
}

func TestNewGrantRejectsSelfImpersonation(t *testing.T) {
	now := time.Now()
	_, err := impersonation.NewGrant(impersonation.Request{
		ActorID: "admin-1", SubjectID: "admin-1", Reason: "curious about my own data",
		StepUpAt: freshStepUp(now),
	}, now)
	if !errors.Is(err, impersonation.ErrSelfImpersonation) {
		t.Fatalf("err = %v, want ErrSelfImpersonation", err)
	}
}

func TestNewGrantRejectsAThinReason(t *testing.T) {
	now := time.Now()
	_, err := impersonation.NewGrant(impersonation.Request{
		ActorID: "admin-1", SubjectID: "member-1", Reason: "   x   ",
		StepUpAt: freshStepUp(now),
	}, now)
	if !errors.Is(err, impersonation.ErrReasonRequired) {
		t.Fatalf("err = %v, want ErrReasonRequired", err)
	}
}

func TestNewGrantRejectsAStaleStepUp(t *testing.T) {
	now := time.Now()
	_, err := impersonation.NewGrant(impersonation.Request{
		ActorID: "admin-1", SubjectID: "member-1", Reason: "investigating ticket 4471",
		StepUpAt: now.Add(-impersonation.StepUpMaxAge - time.Second),
	}, now)
	if !errors.Is(err, impersonation.ErrStepUpRequired) {
		t.Fatalf("err = %v, want ErrStepUpRequired", err)
	}
}

func TestNewGrantRejectsAMissingStepUp(t *testing.T) {
	now := time.Now()
	_, err := impersonation.NewGrant(impersonation.Request{
		ActorID: "admin-1", SubjectID: "member-1", Reason: "investigating ticket 4471",
	}, now)
	if !errors.Is(err, impersonation.ErrStepUpRequired) {
		t.Fatalf("err = %v, want ErrStepUpRequired", err)
	}
}

func TestNewGrantCapsTheDuration(t *testing.T) {
	now := time.Now()
	_, err := impersonation.NewGrant(impersonation.Request{
		ActorID: "admin-1", SubjectID: "member-1", Reason: "investigating ticket 4471",
		StepUpAt: freshStepUp(now), TTL: impersonation.MaxDuration + time.Minute,
	}, now)
	if !errors.Is(err, impersonation.ErrDurationInvalid) {
		t.Fatalf("err = %v, want ErrDurationInvalid", err)
	}

	grant, err := impersonation.NewGrant(impersonation.Request{
		ActorID: "admin-1", SubjectID: "member-1", Reason: "investigating ticket 4471",
		StepUpAt: freshStepUp(now), TTL: 5 * time.Minute,
	}, now)
	if err != nil {
		t.Fatalf("NewGrant returned %v", err)
	}
	if !grant.ExpiresAt.Equal(now.Add(5 * time.Minute)) {
		t.Fatalf("expiry = %s, want five minutes", grant.ExpiresAt)
	}
}
