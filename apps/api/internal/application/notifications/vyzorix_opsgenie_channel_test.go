package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

func alertMessage(event, severity string) *notificationdomain.Message {
	return &notificationdomain.Message{
		Subject: "critical: CPU high",
		Body:    "CPU above 90%",
		Event:   event,
		Data: map[string]string{
			"ruleId":     "rule-1",
			"ruleName":   "CPU high",
			"orgId":      "org-1",
			"severity":   severity,
			"reason":     "threshold breached",
			"label.team": "platform",
		},
	}
}

func opsgeniePoint() *notificationdomain.ContactPoint {
	return &notificationdomain.ContactPoint{
		ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypeOpsgenie,
		Config: map[string]string{"members": `["u1"]`}, Enabled: true,
	}
}

func TestOpsgenieChannelCreatesAndCloses(t *testing.T) {
	var paths []string
	var auth []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		auth = append(auth, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	channel := NewOpsgenieChannel(server.URL, stubResolver{secrets: map[string]string{"u1": "genie-key"}})

	if err := channel.Send(context.Background(), opsgeniePoint(), alertMessage("firing", "critical")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := channel.Send(context.Background(), opsgeniePoint(), alertMessage("resolved", "critical")); err != nil {
		t.Fatalf("close: %v", err)
	}
	if len(paths) != 2 {
		t.Fatalf("requests = %d, want 2", len(paths))
	}
	if paths[0] != "/v2/alerts" || !strings.Contains(paths[1], "/close") {
		t.Fatalf("paths = %v", paths)
	}
	if auth[0] != "GenieKey genie-key" {
		t.Fatalf("authorization = %q", auth[0])
	}
}

func TestOpsgenieRequiresMembers(t *testing.T) {
	channel := NewOpsgenieChannel("http://127.0.0.1:1")
	point := &notificationdomain.ContactPoint{ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypeOpsgenie}
	if err := channel.Send(context.Background(), point, alertMessage("firing", "warning")); err == nil {
		t.Fatal("opsgenie without members must fail")
	}
}

func TestOpsgenieTruncatesMessage(t *testing.T) {
	var body map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	channel := NewOpsgenieChannel(server.URL, stubResolver{secrets: map[string]string{"u1": "genie-key"}})
	msg := &notificationdomain.Message{Subject: strings.Repeat("a", 200), Event: "firing"}
	if err := channel.Send(context.Background(), opsgeniePoint(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
	message, _ := body["message"].(string)
	if len([]rune(message)) != 130 {
		t.Fatalf("message length = %d, want 130", len([]rune(message)))
	}
}

func TestOpsgenieEndpointFromEnv(t *testing.T) {
	t.Setenv("OPSGENIE_API_URL", "https://og.example.test")
	if got := NewOpsgenieChannel("").endpoint; got != "https://og.example.test" {
		t.Fatalf("opsgenie endpoint = %q", got)
	}
}
