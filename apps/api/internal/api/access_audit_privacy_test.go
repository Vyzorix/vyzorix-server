package api

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	orgapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	domainprivacy "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

const (
	auditActorID    = "actor-1"
	auditActorEmail = "actor@example.test"
	auditActorIP    = "203.0.113.5"
)

func auditViewerContext(t *testing.T, orgID, viewerID string, role organization.OrganizationRole) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	ctx, recorder := permissionTestContext(t, http.MethodGet, "/v1/organizations/"+orgID+"/audit", orgID, orgID)
	ctx.Set("user_id", viewerID)
	ctx.Set(middleware.ContextKeyMembership, &organization.OrganizationMember{UserID: viewerID, Role: role})

	return ctx, recorder
}

func seedHiddenAuditEntry(t *testing.T, repo *audit.Repository) {
	t.Helper()
	logAccessEntry(t, repo, audit.Entry{
		OrgID:        "org-a",
		UserID:       auditActorID,
		ActorEmail:   auditActorEmail,
		IPAddress:    auditActorIP,
		Action:       audit.ActionMemberRoleChanged,
		ResourceType: "member",
		ResourceID:   "member-1",
	})
}

func hiddenActorServer(t *testing.T, policies map[string]orgapp.Resolved) (*Server, *audit.Repository) {
	t.Helper()

	server, repo := auditHandlerTestServer(t)
	server.Privacy = privacyapp.NewService(&privacyHandlerRepository{
		settings: map[string]domainprivacy.Settings{
			auditActorID: {HideFromAudit: true, HideIP: true},
		},
	}, &privacyHandlerPolicies{values: policies})
	seedHiddenAuditEntry(t, repo)

	return server, repo
}

func TestAccessAuditHandlerRedactsHiddenActor(t *testing.T) {
	server, _ := hiddenActorServer(t, nil)
	ctx, recorder := auditViewerContext(t, "org-a", "viewer-1", organization.RoleOperator)

	server.accessAuditHandler(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result openapi.AccessAuditListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(result.Entries))
	}
	entry := result.Entries[0]
	if entry.ActorID != domainprivacy.Pseudonym("org-a", auditActorID) {
		t.Fatalf("actor id = %q, want a pseudonym", entry.ActorID)
	}
	if entry.ActorEmail != "" || entry.IPAddress != "" {
		t.Fatalf("actor email/IP leaked: %+v", entry)
	}
	if entry.ResourceID != "member-1" {
		t.Fatalf("resource was redacted: %+v", entry)
	}
}

func TestAccessAuditHandlerShowsAdminEverything(t *testing.T) {
	server, _ := hiddenActorServer(t, nil)
	ctx, recorder := auditViewerContext(t, "org-a", "admin-1", organization.RoleAdmin)

	server.accessAuditHandler(ctx)

	var result openapi.AccessAuditListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	entry := result.Entries[0]
	if entry.ActorID != auditActorID || entry.ActorEmail != auditActorEmail || entry.IPAddress != auditActorIP {
		t.Fatalf("admin saw redacted data: %+v", entry)
	}
}

func TestAccessAuditHandlerShowsSelf(t *testing.T) {
	server, _ := hiddenActorServer(t, nil)
	ctx, recorder := auditViewerContext(t, "org-a", auditActorID, organization.RoleOperator)

	server.accessAuditHandler(ctx)

	var result openapi.AccessAuditListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	entry := result.Entries[0]
	if entry.ActorID != auditActorID || entry.ActorEmail != auditActorEmail || entry.IPAddress != auditActorIP {
		t.Fatalf("subject saw redacted data: %+v", entry)
	}
}

func TestAccessAuditHandlerHonoursOrganisationPolicy(t *testing.T) {
	server, repo := auditHandlerTestServer(t)
	server.Privacy = privacyapp.NewService(&privacyHandlerRepository{
		settings: map[string]domainprivacy.Settings{
			auditActorID: {HideFromAudit: true},
		},
	}, &privacyHandlerPolicies{values: map[string]orgapp.Resolved{
		policy.KeyHonourAuditHiding: {Value: false},
		policy.KeyRedactMemberIPs:   {Value: false},
	}})
	seedHiddenAuditEntry(t, repo)

	ctx, recorder := auditViewerContext(t, "org-a", "viewer-1", organization.RoleOperator)
	server.accessAuditHandler(ctx)

	var result openapi.AccessAuditListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	entry := result.Entries[0]
	if entry.ActorID != auditActorID || entry.ActorEmail != auditActorEmail || entry.IPAddress != auditActorIP {
		t.Fatalf("policy was not honoured: %+v", entry)
	}
}

func TestAccessAuditHandlerWithoutPrivacyFailsClosed(t *testing.T) {
	server, repo := auditHandlerTestServer(t)
	seedHiddenAuditEntry(t, repo)

	memberCtx, memberRecorder := auditViewerContext(t, "org-a", "viewer-1", organization.RoleOperator)
	server.accessAuditHandler(memberCtx)

	var memberResult openapi.AccessAuditListResult
	if err := json.Unmarshal(memberRecorder.Body.Bytes(), &memberResult); err != nil {
		t.Fatalf("decode: %v", err)
	}
	memberEntry := memberResult.Entries[0]
	if memberEntry.ActorID == auditActorID || memberEntry.ActorEmail != "" || memberEntry.IPAddress != "" {
		t.Fatalf("member saw protected data without a privacy service: %+v", memberEntry)
	}

	adminCtx, adminRecorder := auditViewerContext(t, "org-a", "admin-1", organization.RoleAdmin)
	server.accessAuditHandler(adminCtx)

	var adminResult openapi.AccessAuditListResult
	if err := json.Unmarshal(adminRecorder.Body.Bytes(), &adminResult); err != nil {
		t.Fatalf("decode: %v", err)
	}
	adminEntry := adminResult.Entries[0]
	if adminEntry.ActorID != auditActorID || adminEntry.IPAddress != auditActorIP {
		t.Fatalf("admin saw redacted data without a privacy service: %+v", adminEntry)
	}
}

func TestAccessAuditHandlerFailsClosedOnPrivacyReadError(t *testing.T) {
	server, repo := auditHandlerTestServer(t)
	server.Privacy = privacyapp.NewService(&privacyHandlerRepository{
		getMembersErr: errors.New("database unavailable"),
	}, &privacyHandlerPolicies{})
	seedHiddenAuditEntry(t, repo)

	ctx, recorder := auditViewerContext(t, "org-a", "viewer-1", organization.RoleOperator)
	server.accessAuditHandler(ctx)

	var result openapi.AccessAuditListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	entry := result.Entries[0]
	if entry.ActorID == auditActorID || entry.ActorEmail != "" || entry.IPAddress != "" {
		t.Fatalf("a privacy read error leaked protected data: %+v", entry)
	}
}

func TestAccessAuditExportRedactsHiddenActor(t *testing.T) {
	server, _ := hiddenActorServer(t, nil)
	ctx, recorder := auditViewerContext(t, "org-a", "viewer-1", organization.RoleOperator)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/organizations/org-a/audit/export", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "org-a"}}

	server.accessAuditExportHandler(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	rows, err := csv.NewReader(strings.NewReader(recorder.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want header + one row", len(rows))
	}
	byColumn := make(map[string]string, len(rows[0]))
	for i, name := range rows[0] {
		byColumn[name] = rows[1][i]
	}
	if byColumn["actor_id"] != domainprivacy.Pseudonym("org-a", auditActorID) {
		t.Fatalf("actor_id = %q, want a pseudonym", byColumn["actor_id"])
	}
	if byColumn["actor_email"] != "" || byColumn["ip_address"] != "" {
		t.Fatalf("export leaked protected data: %+v", byColumn)
	}
}

func TestAccessAuditHandlerScrubsMemberEmailsFromNonAdmins(t *testing.T) {
	server, repo := auditHandlerTestServer(t)
	logAccessEntry(t, repo, audit.Entry{
		OrgID:        "org-a",
		UserID:       "actor-1",
		Action:       audit.ActionMemberRemoved,
		Message:      "Removed member victim@example.test",
		ResourceType: "organization_member",
		ResourceID:   "victim@example.test",
		Metadata:     map[string]string{"note": "contact victim@example.test"},
	})

	ctx, recorder := auditViewerContext(t, "org-a", "viewer-1", organization.RoleOperator)
	server.accessAuditHandler(ctx)

	var result openapi.AccessAuditListResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(result.Entries))
	}
	entry := result.Entries[0]
	if strings.Contains(entry.Message, "victim@example.test") ||
		strings.Contains(entry.ResourceID, "victim@example.test") ||
		strings.Contains(entry.Metadata["note"], "victim@example.test") {
		t.Fatalf("a member email reached a non-admin reader: %+v", entry)
	}

	adminCtx, adminRecorder := auditViewerContext(t, "org-a", "admin-1", organization.RoleAdmin)
	server.accessAuditHandler(adminCtx)

	var adminResult openapi.AccessAuditListResult
	if err := json.Unmarshal(adminRecorder.Body.Bytes(), &adminResult); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if adminResult.Entries[0].ResourceID != "victim@example.test" {
		t.Fatalf("an admin lost the audit detail: %+v", adminResult.Entries[0])
	}
}
