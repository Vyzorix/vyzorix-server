package alert

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	alertapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/alert"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

func TestHistoryExportCSV(t *testing.T) {
	s, err := storage.Open(storage.DefaultConfig(filepath.Join(t.TempDir(), "alert-handler.db")))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	ctx := context.Background()

	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Severity: alert.SeverityCritical, Enabled: true,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}
	if err := history.Append(ctx, &alert.Event{
		ID: "evt-1", RuleID: rule.ID, RuleName: "offline",
		Severity:  alert.SeverityCritical,
		Labels:    map[string]string{"device_class": "tablet"},
		FromState: alert.StateInactive, ToState: alert.StateFiring,
		Value: 2, Reason: "threshold breached", CreatedAt: time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}

	handler := NewHandler(alertapp.NewService(rules, states, history), nil, nil)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyOrganizationID, "org-1")
		c.Next()
	})
	router.GET("/history/export", handler.HistoryExport)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/history/export?format=csv", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("content type = %q, want text/csv", recorder.Header().Get("Content-Type"))
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"time,rule_id,rule_name,severity,labels,from_state,to_state,value,reason",
		"offline",
		"critical",
		"device_class=tablet",
		"threshold breached",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("CSV body missing %q:\n%s", want, body)
		}
	}
}
