package device

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	"github.com/gin-gonic/gin"
)

func TestCanSeePersonalDevice(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name     string
		personal bool
		ownerID  string
		viewerID string
		role     organization.OrganizationRole
		want     bool
	}{
		{"shared device", false, "owner-1", "viewer-1", organization.RoleOperator, true},
		{"owner sees personal", true, "owner-1", "owner-1", organization.RoleOperator, true},
		{"member cannot see personal", true, "owner-1", "viewer-1", organization.RoleOperator, false},
		{"admin sees personal", true, "owner-1", "admin-1", organization.RoleAdmin, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Set("user_id", tc.viewerID)
			ctx.Set(middleware.ContextKeyMembership, &organization.OrganizationMember{
				UserID: tc.viewerID,
				Role:   tc.role,
			})
			if got := canSeePersonalDevice(ctx, tc.personal, tc.ownerID); got != tc.want {
				t.Fatalf("canSeePersonalDevice = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUnmaskSeverityFailsClosedWithoutPolicy: without the policy the notice stays
// critical, because a notice that might be held back is the failure the setting
// exists to avoid.
func TestUnmaskSeverityFailsClosedWithoutPolicy(t *testing.T) {
	handler := &ListHandler{}
	if got := handler.unmaskSeverity(context.Background(), "org-1"); got != "critical" {
		t.Fatalf("unmaskSeverity = %q, want critical", got)
	}
}
