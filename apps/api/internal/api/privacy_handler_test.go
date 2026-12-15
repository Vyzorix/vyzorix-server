package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	orgapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	domainprivacy "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

type privacyHandlerRepository struct {
	settings      map[string]domainprivacy.Settings
	saved         map[string]domainprivacy.Settings
	access        []domainprivacy.AccessEvent
	getMembersErr error
}

func (r *privacyHandlerRepository) GetMember(_ context.Context, userID string) (domainprivacy.Settings, error) {
	return r.settings[userID].Normalise(), nil
}

func (r *privacyHandlerRepository) GetMembers(_ context.Context, userIDs []string) (map[string]domainprivacy.Settings, error) {
	if r.getMembersErr != nil {
		return nil, r.getMembersErr
	}
	out := make(map[string]domainprivacy.Settings, len(userIDs))
	for _, userID := range userIDs {
		out[userID] = r.settings[userID].Normalise()
	}

	return out, nil
}

func (r *privacyHandlerRepository) RecordAccess(_ context.Context, event domainprivacy.AccessEvent) error {
	r.access = append(r.access, event)
	return nil
}

func (r *privacyHandlerRepository) ListAccess(_ context.Context, _, _ string, _ int) ([]domainprivacy.AccessEvent, error) {
	return r.access, nil
}

func (r *privacyHandlerRepository) SaveMember(_ context.Context, userID string, settings domainprivacy.Settings) error {
	if r.saved == nil {
		r.saved = make(map[string]domainprivacy.Settings)
	}
	r.saved[userID] = settings
	if r.settings == nil {
		r.settings = make(map[string]domainprivacy.Settings)
	}
	r.settings[userID] = settings

	return nil
}

type privacyHandlerPolicies struct {
	values map[string]orgapp.Resolved
}

func (p *privacyHandlerPolicies) Effective(_ context.Context, _ string) (map[string]orgapp.Resolved, error) {
	return p.values, nil
}

func privacyHandlerContext(t *testing.T, method, target, body, orgID, userID string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(method, target, strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	if orgID != "" {
		ctx.Set(middleware.ContextKeyOrganizationID, orgID)
	}
	if userID != "" {
		ctx.Set("user_id", userID)
	}

	return ctx, recorder
}

func newPrivacyHandlerServer(repo privacyapp.Repository, policies privacyapp.PolicyReader) *Server {
	return &Server{Privacy: privacyapp.NewService(repo, policies)}
}

func TestGetMyPrivacyReturnsSettingsPolicyAndActive(t *testing.T) {
	future := time.Now().Add(time.Hour).UnixMilli()
	repo := &privacyHandlerRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {HideLastSeen: true, HideLocation: true, InvisibleUntil: future, DND: domainprivacy.DND{Timezone: "UTC", Days: []int{}}},
	}}
	policies := &privacyHandlerPolicies{values: map[string]orgapp.Resolved{
		policy.KeyMemberPrivacyOverrides: {Value: false},
		policy.KeyPresenceVisibility:     {Value: domainprivacy.PresenceAdmins},
		policy.KeyPresenceAllowList:      {Value: []string{"oncall-1"}},
		policy.KeyRedactMemberIPs:        {Value: false},
		policy.KeyRedactMemberLocations:  {Value: false},
		policy.KeyHonourAuditHiding:      {Value: false},
	}}
	server := newPrivacyHandlerServer(repo, policies)

	ctx, recorder := privacyHandlerContext(t, http.MethodGet, "/v1/me/privacy", "", "org-1", "user-1")
	server.getMyPrivacy(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result openapi.PrivacyResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !result.Settings.HideLastSeen || !result.Settings.HideLocation || result.Settings.HideIP {
		t.Fatalf("settings = %+v", result.Settings)
	}
	if result.Settings.InvisibleUntil != future || !result.Invisible {
		t.Fatalf("invisible state = %d/%v, want %d/true", result.Settings.InvisibleUntil, result.Invisible, future)
	}
	if result.Policy.MemberPrivacyOverrides || result.Policy.PresenceVisibility != domainprivacy.PresenceAdmins ||
		result.Policy.RedactMemberIps || result.Policy.HonourAuditHiding {
		t.Fatalf("policy = %+v", result.Policy)
	}
	if len(result.Policy.PresenceAllowList) != 1 || result.Policy.PresenceAllowList[0] != "oncall-1" {
		t.Fatalf("presence allow-list = %v", result.Policy.PresenceAllowList)
	}
	if result.Policy.RedactMemberLocations {
		t.Fatal("redact_member_locations = true, want false")
	}
	if result.DndActive {
		t.Fatal("DND must be inactive")
	}
}

func TestGetMyPrivacyRequiresAuthentication(t *testing.T) {
	server := newPrivacyHandlerServer(&privacyHandlerRepository{}, &privacyHandlerPolicies{})
	ctx, recorder := privacyHandlerContext(t, http.MethodGet, "/v1/me/privacy", "", "org-1", "")

	server.getMyPrivacy(ctx)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", recorder.Code)
	}
}

func TestGetMyPrivacyWithoutService(t *testing.T) {
	server := &Server{}
	ctx, recorder := privacyHandlerContext(t, http.MethodGet, "/v1/me/privacy", "", "org-1", "user-1")

	server.getMyPrivacy(ctx)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
}

func TestUpdateMyPrivacyAppliesPartialPatch(t *testing.T) {
	repo := &privacyHandlerRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {
			HideLastSeen: true,
			DND:          domainprivacy.DND{StartMinute: 60, EndMinute: 120, Timezone: "Europe/London"},
		},
	}}
	server := newPrivacyHandlerServer(repo, &privacyHandlerPolicies{})

	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{"hide_ip":true,"hide_location":true,"dnd":{"start_minute":120}}}`, "org-1", "user-1")
	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	saved := repo.saved["user-1"]
	if !saved.HideIP || !saved.HideLastSeen || !saved.HideLocation {
		t.Fatalf("saved settings = %+v", saved)
	}
	if saved.DND.StartMinute != 120 || saved.DND.EndMinute != 120 || saved.DND.Timezone != "Europe/London" {
		t.Fatalf("saved DND = %+v", saved.DND)
	}
}

func TestUpdateMyPrivacyRejectsUnknownField(t *testing.T) {
	server := newPrivacyHandlerServer(&privacyHandlerRepository{}, &privacyHandlerPolicies{})
	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{"hide_ip":true,"unknown":true}}`, "org-1", "user-1")

	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestUpdateMyPrivacyRejectsTrailingJSON(t *testing.T) {
	server := newPrivacyHandlerServer(&privacyHandlerRepository{}, &privacyHandlerPolicies{})
	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{}}{}`, "org-1", "user-1")

	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestUpdateMyPrivacyRejectsInvalidValue(t *testing.T) {
	server := newPrivacyHandlerServer(&privacyHandlerRepository{}, &privacyHandlerPolicies{})
	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{"dnd":{"timezone":"Mars/Olympus"}}}`, "org-1", "user-1")

	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestUpdateMyPrivacyRejectsVisibilityWhenOverridesDisabled(t *testing.T) {
	policies := &privacyHandlerPolicies{values: map[string]orgapp.Resolved{
		policy.KeyMemberPrivacyOverrides: {Value: false},
	}}
	server := newPrivacyHandlerServer(&privacyHandlerRepository{}, policies)
	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{"hide_ip":true}}`, "org-1", "user-1")

	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func TestUpdateMyPrivacyAllowsDNDWhenOverridesDisabled(t *testing.T) {
	policies := &privacyHandlerPolicies{values: map[string]orgapp.Resolved{
		policy.KeyMemberPrivacyOverrides: {Value: false},
	}}
	repo := &privacyHandlerRepository{}
	server := newPrivacyHandlerServer(repo, policies)
	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{"dnd":{"enabled":true,"start_minute":60,"end_minute":120}}}`, "org-1", "user-1")

	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !repo.saved["user-1"].DND.Enabled {
		t.Fatalf("saved settings = %+v", repo.saved["user-1"])
	}
}

func TestUpdateMyPrivacyWritesAuditEvent(t *testing.T) {
	server, repo := auditHandlerTestServer(t)
	server.Privacy = privacyapp.NewService(&privacyHandlerRepository{}, &privacyHandlerPolicies{})

	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{"hide_ip":true}}`, "org-1", "user-1")
	ctx.Request = ctx.Request.WithContext(audit.WithOrg(ctx.Request.Context(), "org-1"))
	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		entries, err := repo.List(context.Background(), audit.Query{
			OrgID:  "org-1",
			Action: audit.ActionSettingsChanged,
			Limit:  10,
		})
		if err != nil {
			t.Fatalf("list audit: %v", err)
		}
		if len(entries) > 0 {
			if entries[0].Metadata["section"] != "privacy" || entries[0].Metadata["changed"] != "hide_ip" {
				t.Fatalf("audit metadata = %+v", entries[0].Metadata)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("privacy change was not audited")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestUpdateMyPrivacySetsInvisibleUntil(t *testing.T) {
	repo := &privacyHandlerRepository{}
	server := newPrivacyHandlerServer(repo, &privacyHandlerPolicies{})
	future := time.Now().Add(time.Hour).UnixMilli()

	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{"invisible_until":`+strconv.FormatInt(future, 10)+`}}`, "org-1", "user-1")
	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if repo.saved["user-1"].InvisibleUntil != future {
		t.Fatalf("saved invisible_until = %d, want %d", repo.saved["user-1"].InvisibleUntil, future)
	}
	var result openapi.PrivacyResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !result.Invisible {
		t.Fatal("a future invisible_until must report invisible")
	}
}

func TestUpdateMyPrivacyRejectsNegativeInvisibleUntil(t *testing.T) {
	server := newPrivacyHandlerServer(&privacyHandlerRepository{}, &privacyHandlerPolicies{})
	ctx, recorder := privacyHandlerContext(t, http.MethodPatch, "/v1/me/privacy",
		`{"settings":{"invisible_until":-1}}`, "org-1", "user-1")

	server.updateMyPrivacy(ctx)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestGetMyPrivacyAccessReturnsEvents(t *testing.T) {
	repo := &privacyHandlerRepository{access: []domainprivacy.AccessEvent{{
		ID: "event-1", OrgID: "org-1", SubjectUserID: "user-1", ActorUserID: "admin-1",
		ActorEmail: "admin@example.test", Action: domainprivacy.AccessViewProfile,
		ResourceType: "member", ResourceID: "member-1",
	}}}
	server := newPrivacyHandlerServer(repo, &privacyHandlerPolicies{})

	ctx, recorder := privacyHandlerContext(t, http.MethodGet, "/v1/me/privacy/access", "", "org-1", "user-1")
	server.getMyPrivacyAccess(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result openapi.PrivacyAccessResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Events) != 1 || result.Events[0].ActorUserID != "admin-1" ||
		result.Events[0].Action != string(domainprivacy.AccessViewProfile) {
		t.Fatalf("events = %+v", result.Events)
	}
}

func (r *privacyHandlerRepository) CreateErasure(context.Context, *domainprivacy.ErasureRequest) error {
	return nil
}

func (r *privacyHandlerRepository) OpenErasure(context.Context, string, string) (*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *privacyHandlerRepository) ListErasureByUser(context.Context, string, string, int) ([]*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *privacyHandlerRepository) ListErasureByOrg(context.Context, string, string, int) ([]*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *privacyHandlerRepository) FindErasure(context.Context, string) (*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *privacyHandlerRepository) ResolveErasure(context.Context, string, string, string, string, string, time.Time) (bool, error) {
	return false, nil
}

func (r *privacyHandlerRepository) RecentUnmask(context.Context, string, string, string, time.Time) (bool, error) {
	return false, nil
}

func (r *privacyHandlerRepository) AnonymiseAccessActorEmail(context.Context, string, string) error {
	return nil
}

func (r *privacyHandlerRepository) AnonymiseErasureReason(context.Context, string, string) error {
	return nil
}

func (r *privacyHandlerRepository) DeleteAccessForSubject(context.Context, string, string) error {
	return nil
}
