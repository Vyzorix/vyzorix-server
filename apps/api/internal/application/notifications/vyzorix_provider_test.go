package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

type stubProviderRepo struct {
	connections map[string]*notificationdomain.ProviderConnection
}

func newStubProviderRepo() *stubProviderRepo {
	return &stubProviderRepo{connections: make(map[string]*notificationdomain.ProviderConnection)}
}

func providerKey(orgID, userID string, provider notificationdomain.Provider) string {
	return orgID + "/" + userID + "/" + string(provider)
}

func (r *stubProviderRepo) Save(_ context.Context, connection *notificationdomain.ProviderConnection) error {
	r.connections[providerKey(connection.OrgID, connection.UserID, connection.Provider)] = connection
	return nil
}

func (r *stubProviderRepo) Get(_ context.Context, orgID, userID string, provider notificationdomain.Provider) (*notificationdomain.ProviderConnection, error) {
	connection, ok := r.connections[providerKey(orgID, userID, provider)]
	if !ok {
		return nil, notificationdomain.ErrProviderConnectionNotFound
	}
	return connection, nil
}

func (r *stubProviderRepo) ListByUser(_ context.Context, orgID, userID string) ([]*notificationdomain.ProviderConnection, error) {
	var out []*notificationdomain.ProviderConnection
	for _, connection := range r.connections {
		if connection.OrgID == orgID && connection.UserID == userID {
			out = append(out, connection)
		}
	}
	return out, nil
}

func (r *stubProviderRepo) ListByProvider(_ context.Context, orgID string, provider notificationdomain.Provider) ([]*notificationdomain.ProviderConnection, error) {
	var out []*notificationdomain.ProviderConnection
	for _, connection := range r.connections {
		if connection.OrgID == orgID && connection.Provider == provider {
			out = append(out, connection)
		}
	}
	return out, nil
}

func (r *stubProviderRepo) Delete(_ context.Context, orgID, userID string, provider notificationdomain.Provider) (bool, error) {
	key := providerKey(orgID, userID, provider)
	if _, ok := r.connections[key]; !ok {
		return false, nil
	}
	delete(r.connections, key)
	return true, nil
}

type stubResolver struct {
	secrets map[string]string
}

func (r stubResolver) Resolve(_ context.Context, _ string, userID string, _ notificationdomain.Provider) (*notificationdomain.ProviderConnection, error) {
	secret, ok := r.secrets[userID]
	if !ok {
		return nil, notificationdomain.ErrProviderConnectionNotFound
	}
	return &notificationdomain.ProviderConnection{UserID: userID, Secret: secret}, nil
}

func TestProviderServiceOpsgenieVerification(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/whoami" || r.Header.Get("Authorization") != "GenieKey good-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": map[string]string{"username": "alice@example.com"},
		})
	}))
	defer server.Close()
	t.Setenv("OPSGENIE_API_URL", server.URL)

	repo := newStubProviderRepo()
	service := NewProviderService(repo, nil)
	connection, err := service.Connect(context.Background(), "org-1", "u1", notificationdomain.ProviderOpsgenie, "good-key", "")
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if connection.Label != "alice@example.com" {
		t.Fatalf("label = %q, want the whoami username", connection.Label)
	}
	members, err := service.Members(context.Background(), "org-1", notificationdomain.ProviderOpsgenie)
	if err != nil || len(members) != 1 || members[0].UserID != "u1" {
		t.Fatalf("members = %+v err=%v", members, err)
	}

	if _, err := service.Connect(context.Background(), "org-1", "u2", notificationdomain.ProviderOpsgenie, "bad-key", ""); err == nil {
		t.Fatal("a rejected key must not be stored")
	}
}

func TestProviderServiceRejectsPagerDutyKey(t *testing.T) {
	repo := newStubProviderRepo()
	service := NewProviderService(repo, nil)
	if _, err := service.Connect(context.Background(), "org-1", "u1", notificationdomain.ProviderPagerDuty, "rk-test", "Platform"); err == nil {
		t.Fatal("a PagerDuty routing key must not be accepted")
	}
	if _, err := repo.Get(context.Background(), "org-1", "u1", notificationdomain.ProviderPagerDuty); err == nil {
		t.Fatal("a rejected PagerDuty key must not be stored")
	}
}

func TestOpsgenieChannelFansOutToMembers(t *testing.T) {
	var aliases []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		aliases = append(aliases, body["alias"].(string))
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	channel := NewOpsgenieChannel(server.URL, stubResolver{secrets: map[string]string{
		"u1": "key-u1", "u2": "key-u2",
	}})
	point := &notificationdomain.ContactPoint{
		ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypeOpsgenie,
		Config: map[string]string{"members": `["u1","u2"]`}, Enabled: true,
	}
	msg := &notificationdomain.Message{
		Subject: "firing: CPU", Event: "firing",
		Data: map[string]string{"ruleId": "rule-1"},
	}
	if err := channel.Send(context.Background(), point, msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(aliases) != 2 {
		t.Fatalf("requests = %d, want one per member", len(aliases))
	}
	for _, alias := range aliases {
		if alias != "rule-1:u1" && alias != "rule-1:u2" {
			t.Fatalf("alias = %q, want a member-scoped alias", alias)
		}
	}
}
