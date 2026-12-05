package webhook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
)

func TestAlertNotifierOnlySendsFiringAndResolved(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	notifier := NewAlertNotifier(NewForConfig(true), "")
	rule := &alert.Rule{
		ID:         "rule-1",
		OrgID:      "org-1",
		Name:       "cpu",
		Metric:     alert.MetricDeviceCPUPercent,
		WebhookURL: server.URL,
	}
	ctx := context.Background()

	// pending is a contact-point event, not a legacy webhook event.
	if err := notifier.Notify(ctx, &alert.Notification{
		Rule:       rule,
		Transition: &alert.Transition{From: alert.StateInactive, To: alert.StatePending, Value: 91},
	}); err != nil {
		t.Fatalf("pending notify: %v", err)
	}
	if requests != 0 {
		t.Fatalf("pending transition posted %d requests, want 0", requests)
	}

	if err := notifier.Notify(ctx, &alert.Notification{
		Rule:       rule,
		Transition: &alert.Transition{From: alert.StatePending, To: alert.StateFiring, Value: 91},
	}); err != nil {
		t.Fatalf("firing notify: %v", err)
	}
	if requests != 1 {
		t.Fatalf("firing transition posted %d requests, want 1", requests)
	}
}
