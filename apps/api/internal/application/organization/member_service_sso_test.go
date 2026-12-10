package organization

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

type ssoMemberRepo struct {
	organization.MemberRepository
	member  *organization.OrganizationMember
	updated bool
}

func (r *ssoMemberRepo) FindIncludingRemoved(_ context.Context, _, _ string) (*organization.OrganizationMember, error) {
	if r.member == nil {
		return nil, organization.ErrMemberNotFound
	}

	return r.member, nil
}

func (r *ssoMemberRepo) Update(_ context.Context, member *organization.OrganizationMember) error {
	r.updated = true
	r.member = member

	return nil
}

func ssoMemberService(member *organization.OrganizationMember) (*MemberService, *ssoMemberRepo) {
	repo := &ssoMemberRepo{member: member}

	return &MemberService{memberRepo: repo, logger: slog.Default()}, repo
}

func TestEnsureSSOMembershipKeepsAnActiveRole(t *testing.T) {
	member := organization.NewMember("m1", "org-1", "u1", organization.RoleViewer)
	service, repo := ssoMemberService(member)

	if err := service.EnsureSSOMembership(context.Background(), "org-1", "u1", organization.RoleOperator); err != nil {
		t.Fatalf("EnsureSSOMembership: %v", err)
	}
	if repo.updated || member.Role != organization.RoleViewer {
		t.Fatalf("an active member must keep its role, got %+v", member)
	}
}

func TestEnsureSSOMembershipRefusesASuspendedMember(t *testing.T) {
	member := organization.NewMember("m1", "org-1", "u1", organization.RoleViewer)
	if err := member.Suspend(); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	service, _ := ssoMemberService(member)

	if err := service.EnsureSSOMembership(context.Background(), "org-1", "u1", organization.RoleOperator); !errors.Is(err, ErrMemberSuspended) {
		t.Fatalf("expected ErrMemberSuspended, got %v", err)
	}
}

func TestEnsureSSOMembershipReactivatesARemovedMember(t *testing.T) {
	member := organization.NewMember("m1", "org-1", "u1", organization.RoleViewer)
	if err := member.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	service, repo := ssoMemberService(member)

	if err := service.EnsureSSOMembership(context.Background(), "org-1", "u1", organization.RoleOperator); err != nil {
		t.Fatalf("EnsureSSOMembership: %v", err)
	}
	if !repo.updated || !member.IsActive() || member.Role != organization.RoleOperator {
		t.Fatalf("expected a reactivated member with the SSO role, got %+v", member)
	}
}
