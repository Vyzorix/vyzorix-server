package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

type fakeSecurityActivity struct {
	entries []audit.Entry
	query   audit.Query
}

func (f *fakeSecurityActivity) List(_ context.Context, q audit.Query) ([]audit.Entry, error) {
	f.query = q
	return f.entries, nil
}

func TestSecurityActivityHandler_ListsPersonalSecurityEvents(t *testing.T) {
	source := &fakeSecurityActivity{entries: []audit.Entry{
		{
			Action:    audit.ActionLoginSuccess,
			Message:   "Signed in",
			CreatedAt: time.UnixMilli(1767225600000),
			IPAddress: "203.0.113.5",
			Result:    audit.ResultSuccess,
		},
	}}
	handler := NewSecurityActivityHandler(source, response.NewPresenter(nil, nil, nil))

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, &userdomain.User{ID: "u1", Email: "u@example.test"})
		c.Next()
	})
	router.GET("/auth/security/activity", handler.List)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/security/activity?limit=5", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	var got securityActivityResult
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Entries) != 1 || got.Entries[0].Action != "login_success" || got.Entries[0].Message != "Signed in" {
		t.Fatalf("entries = %+v, want the login event", got.Entries)
	}

	if source.query.UserID != "u1" {
		t.Fatalf("query user = %q, want u1", source.query.UserID)
	}
	if len(source.query.Actions) == 0 {
		t.Fatal("query must restrict to the security action set")
	}
	if source.query.Limit != 5 {
		t.Fatalf("query limit = %d, want 5", source.query.Limit)
	}
}
