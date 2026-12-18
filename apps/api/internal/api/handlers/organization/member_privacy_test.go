package organization

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	appOrganization "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	orgdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	policydomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	domainprivacy "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

type memberPrivacyRepo struct {
	settings map[string]domainprivacy.Settings
	access   []domainprivacy.AccessEvent
}

func (r *memberPrivacyRepo) GetMember(_ context.Context, userID string) (domainprivacy.Settings, error) {
	return r.settings[userID].Normalise(), nil
}

func (r *memberPrivacyRepo) GetMembers(_ context.Context, userIDs []string) (map[string]domainprivacy.Settings, error) {
	out := make(map[string]domainprivacy.Settings, len(userIDs))
	for _, userID := range userIDs {
		out[userID] = r.settings[userID].Normalise()
	}

	return out, nil
}

func (r *memberPrivacyRepo) RecordAccess(_ context.Context, event domainprivacy.AccessEvent) error {
	r.access = append(r.access, event)
	return nil
}

func (r *memberPrivacyRepo) ListAccess(_ context.Context, _, _ string, _ int) ([]domainprivacy.AccessEvent, error) {
	return r.access, nil
}

func (r *memberPrivacyRepo) SaveMember(_ context.Context, _ string, _ domainprivacy.Settings) error {
	return nil
}

type memberPrivacyPolicies struct {
	values map[string]appOrganization.Resolved
}

func (p *memberPrivacyPolicies) Effective(_ context.Context, _ string) (map[string]appOrganization.Resolved, error) {
	return p.values, nil
}

type memberRepoFake struct {
	orgdomain.MemberRepository
	members []*orgdomain.OrganizationMember
	byID    map[string]*orgdomain.OrganizationMember
	viewer  *orgdomain.OrganizationMember
	privacy *memberPrivacyRepo
}

func (r *memberRepoFake) FindAllByOrganization(_ context.Context, _ string) ([]*orgdomain.OrganizationMember, error) {
	return r.members, nil
}

func (r *memberRepoFake) FindByID(_ context.Context, id string) (*orgdomain.OrganizationMember, error) {
	member, ok := r.byID[id]
	if !ok {
		return nil, orgdomain.ErrMemberNotFound
	}

	return member, nil
}

func (r *memberRepoFake) FindByUserAndOrg(_ context.Context, _, _ string) (*orgdomain.OrganizationMember, error) {
	return r.viewer, nil
}

func newMemberPrivacyHandler(t *testing.T, viewerRole orgdomain.OrganizationRole, viewerID string, settings map[string]domainprivacy.Settings, policyValues ...map[string]appOrganization.Resolved) (*MemberHandler, *memberRepoFake) {
	t.Helper()

	lastSeen := time.Now().Add(-time.Minute)
	subject := orgdomain.NewMember("member-1", "org-a", "subject-1", orgdomain.RoleViewer)
	subject.LastSeenAt = &lastSeen
	subject.UserEmail = "subject@example.test"
	subject.AvatarURL = "https://example.test/avatar.png"
	viewer := orgdomain.NewMember("member-viewer", "org-a", viewerID, viewerRole)

	privacyRepo := &memberPrivacyRepo{settings: settings}
	repo := &memberRepoFake{
		members: []*orgdomain.OrganizationMember{subject},
		byID:    map[string]*orgdomain.OrganizationMember{"member-1": subject},
		viewer:  viewer,
		privacy: privacyRepo,
	}
	service := appOrganization.NewMemberService(repo, nil, nil, nil)
	handler := NewMemberHandler(service, response.NewPresenter(nil, nil, nil))
	policies := &memberPrivacyPolicies{}
	if len(policyValues) > 0 {
		policies.values = policyValues[0]
	}
	handler.SetPrivacy(privacyapp.NewService(privacyRepo, policies))

	return handler, repo
}

func memberListContext(viewerID string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/organizations/org-a/members", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "org-a"}}
	ctx.Set("user_id", viewerID)

	return ctx, recorder
}

func decodeMembers(t *testing.T, recorder *httptest.ResponseRecorder) openapi.OrganizationMemberListResult {
	t.Helper()

	var result openapi.OrganizationMemberListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	return result
}

func TestMemberListHidesLastSeenFromMembers(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", map[string]domainprivacy.Settings{
		"subject-1": {HideLastSeen: true},
	})
	ctx, recorder := memberListContext("viewer-1")

	handler.List(ctx)

	result := decodeMembers(t, recorder)
	if len(result.Members) != 1 {
		t.Fatalf("members = %d, want 1", len(result.Members))
	}
	if result.Members[0].LastSeen != nil {
		t.Fatal("a member saw a hidden last seen")
	}
}

func TestMemberListShowsLastSeenToFallbackAdmin(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleAdmin, "admin-1", map[string]domainprivacy.Settings{
		"subject-1": {HideLastSeen: true},
	})
	ctx, recorder := memberListContext("admin-1")

	handler.List(ctx)

	result := decodeMembers(t, recorder)
	if result.Members[0].LastSeen == nil {
		t.Fatal("an admin resolved from the service saw a hidden last seen")
	}
}

func TestMemberListShowsLastSeenToSelf(t *testing.T) {
	handler, repo := newMemberPrivacyHandler(t, orgdomain.RoleViewer, "subject-1", map[string]domainprivacy.Settings{
		"subject-1": {HideLastSeen: true},
	})
	repo.viewer.Role = orgdomain.RoleOperator
	ctx, recorder := memberListContext("subject-1")

	handler.List(ctx)

	result := decodeMembers(t, recorder)
	if result.Members[0].LastSeen == nil {
		t.Fatal("the subject saw their own last seen hidden")
	}
}

func TestMemberGetHidesLastSeenFromMembers(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", map[string]domainprivacy.Settings{
		"subject-1": {HideLastSeen: true},
	})
	ctx, recorder := memberListContext("viewer-1")
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/organizations/org-a/members/member-1", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "org-a"}, {Key: "memberId", Value: "member-1"}}

	handler.Get(ctx)

	var member openapi.OrganizationMember
	if err := json.Unmarshal(recorder.Body.Bytes(), &member); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if member.LastSeen != nil {
		t.Fatal("a member saw a hidden last seen")
	}
}

func TestMemberGetShowsLastSeenToFallbackAdmin(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleAdmin, "admin-1", map[string]domainprivacy.Settings{
		"subject-1": {HideLastSeen: true},
	})
	ctx, recorder := memberListContext("admin-1")
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/organizations/org-a/members/member-1", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "org-a"}, {Key: "memberId", Value: "member-1"}}

	handler.Get(ctx)

	var member openapi.OrganizationMember
	if err := json.Unmarshal(recorder.Body.Bytes(), &member); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if member.LastSeen == nil {
		t.Fatal("an admin resolved from the service saw a hidden last seen")
	}
}

func TestMemberListHidesProfileFieldsFromMembers(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", map[string]domainprivacy.Settings{
		"subject-1": {
			HideLastSeen: true, HideActiveStatus: true, HideEmail: true,
			HideAvatar: true, HideRole: true, HideJoinedAt: true,
		},
	})
	ctx, recorder := memberListContext("viewer-1")

	handler.List(ctx)

	member := decodeMembers(t, recorder).Members[0]
	if member.LastSeen != nil || member.Active || member.UserEmail != "" || member.AvatarURL != "" || member.Role != "" || member.JoinedAt != nil {
		t.Fatalf("profile fields leaked: %+v", member)
	}
}

func TestMemberListShowsProfileFieldsToAdmin(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleAdmin, "admin-1", map[string]domainprivacy.Settings{
		"subject-1": {
			HideLastSeen: true, HideActiveStatus: true, HideEmail: true,
			HideAvatar: true, HideRole: true, HideJoinedAt: true,
		},
	})
	ctx, recorder := memberListContext("admin-1")

	handler.List(ctx)

	member := decodeMembers(t, recorder).Members[0]
	if member.LastSeen == nil || !member.Active || member.UserEmail == "" || member.AvatarURL == "" || member.Role == "" || member.JoinedAt == nil {
		t.Fatalf("admin saw redacted profile fields: %+v", member)
	}
}

func TestMemberListRedactsEmailByDefault(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", nil)
	ctx, recorder := memberListContext("viewer-1")

	handler.List(ctx)

	member := decodeMembers(t, recorder).Members[0]
	if member.UserEmail != "" {
		t.Fatalf("email was not redacted by default: %+v", member)
	}
	if member.AvatarURL == "" || member.Role == "" || member.JoinedAt == nil {
		t.Fatalf("unrelated profile fields were redacted: %+v", member)
	}
}

func TestMemberListShowsEmailWhenPolicyAllows(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", nil, map[string]appOrganization.Resolved{
		policydomain.KeyRedactMemberEmails: {Value: false},
	})
	ctx, recorder := memberListContext("viewer-1")

	handler.List(ctx)

	member := decodeMembers(t, recorder).Members[0]
	if member.UserEmail != "subject@example.test" {
		t.Fatalf("email = %q, want the subject email", member.UserEmail)
	}
}

func TestMemberListHidesActiveWhenStale(t *testing.T) {
	handler, repo := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", nil)
	stale := time.Now().Add(-10 * time.Minute)
	repo.members[0].LastSeenAt = &stale
	ctx, recorder := memberListContext("viewer-1")

	handler.List(ctx)

	member := decodeMembers(t, recorder).Members[0]
	if member.Active {
		t.Fatal("a stale member must not be active")
	}
	if member.LastSeen == nil {
		t.Fatal("last seen should still be visible when only active status is stale")
	}
}

func TestMemberListHidesInvisibleMember(t *testing.T) {
	future := time.Now().Add(time.Hour).UnixMilli()
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", map[string]domainprivacy.Settings{
		"subject-1": {InvisibleUntil: future},
	})
	ctx, recorder := memberListContext("viewer-1")

	handler.List(ctx)

	member := decodeMembers(t, recorder).Members[0]
	if member.LastSeen != nil || member.Active || member.UserEmail != "" || member.AvatarURL != "" || member.Role != "" || member.JoinedAt != nil {
		t.Fatalf("invisible member leaked: %+v", member)
	}
}

func TestMemberListShowsInvisibleMemberToAdmin(t *testing.T) {
	future := time.Now().Add(time.Hour).UnixMilli()
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleAdmin, "admin-1", map[string]domainprivacy.Settings{
		"subject-1": {InvisibleUntil: future},
	})
	ctx, recorder := memberListContext("admin-1")

	handler.List(ctx)

	member := decodeMembers(t, recorder).Members[0]
	if member.LastSeen == nil || !member.Active || member.UserEmail == "" || member.Role == "" || member.JoinedAt == nil {
		t.Fatalf("admin saw a redacted invisible member: %+v", member)
	}
}

func TestMemberListPresenceAllowList(t *testing.T) {
	settings := map[string]domainprivacy.Settings{
		"subject-1": {HideLastSeen: true, HideActiveStatus: true},
	}
	policies := map[string]appOrganization.Resolved{
		policydomain.KeyPresenceVisibility: {Value: domainprivacy.PresenceAdmins},
		policydomain.KeyPresenceAllowList:  {Value: []string{"viewer-1"}},
	}

	allowedHandler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", settings, policies)
	allowedCtx, allowedRecorder := memberListContext("viewer-1")
	allowedHandler.List(allowedCtx)
	allowed := decodeMembers(t, allowedRecorder).Members[0]
	if allowed.LastSeen == nil || !allowed.Active {
		t.Fatalf("allow-listed viewer saw presence hidden: %+v", allowed)
	}

	otherHandler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-2", settings, policies)
	otherCtx, otherRecorder := memberListContext("viewer-2")
	otherHandler.List(otherCtx)
	other := decodeMembers(t, otherRecorder).Members[0]
	if other.LastSeen != nil || other.Active {
		t.Fatalf("other viewer saw presence: %+v", other)
	}
}

func TestMemberGetRecordsAdminProfileView(t *testing.T) {
	handler, repo := newMemberPrivacyHandler(t, orgdomain.RoleAdmin, "admin-1", nil)
	ctx, recorder := memberListContext("admin-1")
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/organizations/org-a/members/member-1", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "org-a"}, {Key: "memberId", Value: "member-1"}}

	handler.Get(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if len(repo.privacy.access) != 1 {
		t.Fatalf("access events = %d, want 1", len(repo.privacy.access))
	}
	if repo.privacy.access[0].Action != domainprivacy.AccessViewProfile || repo.privacy.access[0].SubjectUserID != "subject-1" {
		t.Fatalf("access event = %+v", repo.privacy.access[0])
	}
}

func directoryAdminsPolicy() map[string]appOrganization.Resolved {
	return map[string]appOrganization.Resolved{
		policydomain.KeyMemberDirectoryVisibility: {Value: "admins"},
	}
}

func TestMemberListDeniedWhenDirectoryIsAdminOnly(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", nil, directoryAdminsPolicy())
	ctx, recorder := memberListContext("viewer-1")

	handler.List(ctx)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func TestMemberListAllowedForAdminWhenDirectoryIsAdminOnly(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleAdmin, "admin-1", nil, directoryAdminsPolicy())
	ctx, recorder := memberListContext("admin-1")

	handler.List(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
}

func TestMemberGetDeniedForOtherMemberWhenDirectoryIsAdminOnly(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "viewer-1", nil, directoryAdminsPolicy())
	ctx, recorder := memberListContext("viewer-1")
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/organizations/org-a/members/member-1", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "org-a"}, {Key: "memberId", Value: "member-1"}}

	handler.Get(ctx)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func TestMemberGetAllowsSelfWhenDirectoryIsAdminOnly(t *testing.T) {
	handler, _ := newMemberPrivacyHandler(t, orgdomain.RoleOperator, "subject-1", nil, directoryAdminsPolicy())
	ctx, recorder := memberListContext("subject-1")
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/organizations/org-a/members/member-1", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "org-a"}, {Key: "memberId", Value: "member-1"}}

	handler.Get(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: a member must always see their own record", recorder.Code)
	}
}

func (r *memberPrivacyRepo) CreateErasure(context.Context, *domainprivacy.ErasureRequest) error {
	return nil
}

func (r *memberPrivacyRepo) OpenErasure(context.Context, string, string) (*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *memberPrivacyRepo) ListErasureByUser(context.Context, string, string, int) ([]*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *memberPrivacyRepo) ListErasureByOrg(context.Context, string, string, int) ([]*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *memberPrivacyRepo) FindErasure(context.Context, string) (*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *memberPrivacyRepo) ResolveErasure(context.Context, string, string, string, string, string, time.Time) (bool, error) {
	return false, nil
}

func (r *memberPrivacyRepo) RecentUnmask(context.Context, string, string, string, time.Time) (bool, error) {
	return false, nil
}

func (r *memberPrivacyRepo) AnonymiseAccessActorEmail(context.Context, string, string) error {
	return nil
}

func (r *memberPrivacyRepo) AnonymiseErasureReason(context.Context, string, string) error {
	return nil
}

func (r *memberPrivacyRepo) DeleteAccessForSubject(context.Context, string, string) error {
	return nil
}
