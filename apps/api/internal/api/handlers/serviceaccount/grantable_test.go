package serviceaccount

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

func testContext(t *testing.T, role string, instanceRole permission.InstanceRole) *gin.Context {
	t.Helper()

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set(middleware.ContextKeyPermissionEvaluator,
		permission.NewEvaluator(role, nil).WithInstanceAuthority(instanceRole == permission.InstanceAdmin))
	if instanceRole != "" {
		c.Set(middleware.ContextKeyUser, &user.User{ID: "u1", InstanceRole: instanceRole})
	}

	return c
}

func TestAssertGrantableRefusesARoleTheCallerDoesNotHold(t *testing.T) {
	c := testContext(t, "operator", "")

	if err := assertGrantable(c, "admin", nil); err == nil {
		t.Fatal("an operator must not grant the admin basic role")
	}
	if err := assertGrantable(c, "", []permission.FixedRoleGrant{
		{Role: "members:writer", Scope: permission.ScopeOrgFixed},
	}); err == nil {
		t.Fatal("an operator must not grant members:writer")
	}
	if err := assertGrantable(c, "", []permission.FixedRoleGrant{
		{Role: "alerting:reader", Scope: permission.ScopeOrgFixed},
	}); err != nil {
		t.Fatalf("an operator may grant a role it holds: %v", err)
	}
}

func TestAssertGrantableLimitsBreadthToTheCallersScopes(t *testing.T) {
	c := testContext(t, "admin", "")

	if err := assertGrantable(c, "", []permission.FixedRoleGrant{
		{Role: "devices:reader", Scope: permission.ScopeAllFixed},
	}); err == nil {
		t.Fatal("an organisation member must not grant the cross-organisation breadth")
	}
}

// The catalog the picker reads is the same answer the enforcement gives: every
// offered role carries the breadths the caller can back, and nothing else.
func TestRoleCatalogOffersOnlyWhatTheCallerHolds(t *testing.T) {
	catalog := func(t *testing.T, role string, instanceRole permission.InstanceRole) openapi.FixedRoleCatalogResult {
		t.Helper()

		gin.SetMode(gin.TestMode)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Set(middleware.ContextKeyPermissionEvaluator,
			permission.NewEvaluator(role, nil).WithInstanceAuthority(instanceRole == permission.InstanceAdmin))

		h := &Handler{}
		h.ListFixedRoles(c)

		var out openapi.FixedRoleCatalogResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("catalog must be JSON: %v", err)
		}

		return out
	}

	member := catalog(t, "admin", "")
	if len(member.Roles) == 0 {
		t.Fatal("an admin holds roles and must be offered them")
	}
	for _, role := range member.Roles {
		if len(role.Scopes) != 1 || role.Scopes[0] != string(permission.ScopeOrgFixed) {
			t.Fatalf("%s offered at %v, want only the org breadth", role.ID, role.Scopes)
		}
	}
	if len(member.Resources) == 0 {
		t.Fatal("the catalog must report the scopes the member actually holds")
	}

	instanceAdmin := catalog(t, "admin", permission.InstanceAdmin)
	for _, role := range instanceAdmin.Roles {
		if len(role.Scopes) != 2 || role.Scopes[1] != string(permission.ScopeAllFixed) {
			t.Fatalf("%s offered at %v, want both breadths for an instance admin", role.ID, role.Scopes)
		}
	}
}
