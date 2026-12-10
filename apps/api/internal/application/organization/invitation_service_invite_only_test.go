package organization

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

type pendingInvitationRepo struct {
	domain.InvitationRepository
	byEmail map[string][]*domain.Invitation
	err     error
}

func (r *pendingInvitationRepo) FindPendingByEmail(_ context.Context, email string) ([]*domain.Invitation, error) {
	return r.byEmail[email], r.err
}

func TestHasPendingInvitationForEmail(t *testing.T) {
	repo := &pendingInvitationRepo{byEmail: map[string][]*domain.Invitation{
		"invited@example.com": {{
			Lifecycle: domain.InvitationLifecyclePending,
			Status:    domain.InvitationStatusPending,
			ExpiresAt: time.Now().Add(time.Hour),
		}},
		"expired@example.com": {{
			Lifecycle: domain.InvitationLifecyclePending,
			Status:    domain.InvitationStatusPending,
			ExpiresAt: time.Now().Add(-time.Hour),
		}},
	}}
	service := &InvitationService{invitationRepo: repo}
	ctx := context.Background()

	if ok, err := service.HasPendingInvitationForEmail(ctx, "Invited@Example.com"); err != nil || !ok {
		t.Fatalf("expected a pending invitation, got ok=%v err=%v", ok, err)
	}
	if ok, err := service.HasPendingInvitationForEmail(ctx, "expired@example.com"); err != nil || ok {
		t.Fatalf("an expired invitation must not allow registration, got ok=%v err=%v", ok, err)
	}
	if ok, err := service.HasPendingInvitationForEmail(ctx, "unknown@example.com"); err != nil || ok {
		t.Fatalf("an unknown address must not allow registration, got ok=%v err=%v", ok, err)
	}
	if ok, err := service.HasPendingInvitationForEmail(ctx, "  "); err != nil || ok {
		t.Fatalf("an empty address must not allow registration, got ok=%v err=%v", ok, err)
	}
}

func TestHasPendingInvitationForEmailPropagatesLookupFailure(t *testing.T) {
	service := &InvitationService{invitationRepo: &pendingInvitationRepo{err: errors.New("storage down")}}

	if ok, err := service.HasPendingInvitationForEmail(context.Background(), "invited@example.com"); err == nil || ok {
		t.Fatal("a lookup failure must fail closed")
	}
}
