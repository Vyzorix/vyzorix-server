package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security/oauth"
)

type stubOAuthStates struct {
	attempts map[string]*notificationdomain.ProviderOAuthState
}

func newStubOAuthStates() *stubOAuthStates {
	return &stubOAuthStates{attempts: make(map[string]*notificationdomain.ProviderOAuthState)}
}

func (s *stubOAuthStates) Create(_ context.Context, attempt *notificationdomain.ProviderOAuthState) error {
	s.attempts[attempt.State] = attempt
	return nil
}

func (s *stubOAuthStates) Consume(_ context.Context, state string) (*notificationdomain.ProviderOAuthState, error) {
	attempt, ok := s.attempts[state]
	if !ok {
		return nil, notificationdomain.ErrProviderOAuthStateInvalid
	}
	delete(s.attempts, state)
	return attempt, nil
}

type stubTokenSource struct{ token string }

func (s stubTokenSource) AccessToken(_ context.Context, _ *notificationdomain.ProviderConnection) (string, error) {
	return s.token, nil
}

type stubConnectionResolver struct {
	connection *notificationdomain.ProviderConnection
}

func (s stubConnectionResolver) Resolve(_ context.Context, _, _ string, _ notificationdomain.Provider) (*notificationdomain.ProviderConnection, error) {
	return s.connection, nil
}

type stubIncidentStore struct {
	incidents map[string]string
}

func newStubIncidentStore() *stubIncidentStore {
	return &stubIncidentStore{incidents: make(map[string]string)}
}

func (s *stubIncidentStore) Remember(_ context.Context, orgID, dedupKey, incidentID string) error {
	s.incidents[orgID+"/"+dedupKey] = incidentID
	return nil
}

func (s *stubIncidentStore) Lookup(_ context.Context, orgID, dedupKey string) (string, bool, error) {
	incidentID, ok := s.incidents[orgID+"/"+dedupKey]
	return incidentID, ok, nil
}

func (s *stubIncidentStore) Forget(_ context.Context, orgID, dedupKey string) error {
	delete(s.incidents, orgID+"/"+dedupKey)
	return nil
}

// pagerDutyOAuthServer serves the token, users/me and services endpoints the
// account link needs.
func pagerDutyOAuthServer(t *testing.T, tokenRequests *[]url.Values) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/oauth/token":
			_ = r.ParseForm()
			*tokenRequests = append(*tokenRequests, r.PostForm)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token": "at-1", "refresh_token": "rt-1",
				"token_type": "bearer", "expires_in": 3600,
			})
		case r.URL.Path == "/users/me":
			if r.Header.Get("Authorization") != "Bearer at-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"user": map[string]string{
					"id": "PU1", "name": "Alice", "email": "alice@acme.test",
					"html_url": "https://acme.pagerduty.com/users/PU1",
				},
			})
		case r.URL.Path == "/services":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"more": false,
				"services": []map[string]string{
					{"id": "P-SVC", "name": "Platform", "html_url": "https://acme.pagerduty.com/service-directory/P-SVC"},
				},
			})
		case r.URL.Path == "/services/P-SVC":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"service": map[string]string{"id": "P-SVC", "name": "Platform"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func newPagerDutyTestService(server *httptest.Server, repo notificationdomain.ProviderConnectionRepository, states notificationdomain.ProviderOAuthStateRepository, now time.Time) *ProviderService {
	client := oauth.NewPagerDutyClient(oauth.PagerDutyConfig{
		ClientID: "client-id", ClientSecret: "client-secret",
		RedirectURI:  "https://console.example/v1/notifications/providers/pagerduty/oauth/callback",
		AuthorizeURL: server.URL + "/oauth/authorize",
		TokenURL:     server.URL + "/oauth/token",
		APIURL:       server.URL,
	})
	return NewProviderService(repo, nil).SetPagerDutyOAuth(states, client).SetClock(func() time.Time { return now })
}

func TestPagerDutyOAuthLinkAndServiceSelection(t *testing.T) {
	var tokenRequests []url.Values
	server := pagerDutyOAuthServer(t, &tokenRequests)
	defer server.Close()

	repo := newStubProviderRepo()
	states := newStubOAuthStates()
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	service := newPagerDutyTestService(server, repo, states, now)

	authorizeURL, err := service.StartPagerDutyOAuth(context.Background(), "org-1", "u1", "https://console.example/profile?tab=notifications")
	if err != nil {
		t.Fatalf("StartPagerDutyOAuth: %v", err)
	}
	parsed, err := url.Parse(authorizeURL)
	if err != nil {
		t.Fatalf("authorize url: %v", err)
	}
	query := parsed.Query()
	if query.Get("client_id") != "client-id" || query.Get("code_challenge_method") != "S256" || query.Get("code_challenge") == "" {
		t.Fatalf("authorize query = %v", query)
	}
	state := query.Get("state")
	attempt, ok := states.attempts[state]
	if !ok {
		t.Fatal("state was not persisted")
	}

	connection, redirectURL, err := service.CompletePagerDutyOAuth(context.Background(), state, "code-1")
	if err != nil {
		t.Fatalf("CompletePagerDutyOAuth: %v", err)
	}
	if redirectURL != "https://console.example/profile?tab=notifications" {
		t.Fatalf("redirect = %q", redirectURL)
	}
	if !connection.UsesOAuth() || connection.AccountSubdomain != "acme" || connection.UserEmail != "alice@acme.test" {
		t.Fatalf("connection = %+v", connection)
	}
	if connection.Label != "Alice (acme)" {
		t.Fatalf("label = %q", connection.Label)
	}
	if len(tokenRequests) != 1 {
		t.Fatalf("token requests = %d", len(tokenRequests))
	}
	if tokenRequests[0].Get("code_verifier") != attempt.CodeVerifier || tokenRequests[0].Get("client_secret") != "client-secret" {
		t.Fatalf("token form = %v", tokenRequests[0])
	}

	// A link without a service cannot deliver, so the admin picker hides it.
	members, err := service.Members(context.Background(), "org-1", notificationdomain.ProviderPagerDuty)
	if err != nil || len(members) != 0 {
		t.Fatalf("members before selection = %+v err=%v", members, err)
	}

	services, err := service.PagerDutyServices(context.Background(), "org-1", "u1")
	if err != nil {
		t.Fatalf("PagerDutyServices: %v", err)
	}
	if len(services) != 1 || services[0].ID != "P-SVC" || services[0].Name != "Platform" {
		t.Fatalf("services = %+v", services)
	}

	selected, err := service.SelectPagerDutyService(context.Background(), "org-1", "u1", "P-SVC")
	if err != nil {
		t.Fatalf("SelectPagerDutyService: %v", err)
	}
	if selected.ServiceID != "P-SVC" || selected.ServiceName != "Platform" {
		t.Fatalf("selected = %+v", selected)
	}
	members, err = service.Members(context.Background(), "org-1", notificationdomain.ProviderPagerDuty)
	if err != nil || len(members) != 1 {
		t.Fatalf("members after selection = %+v err=%v", members, err)
	}
}

func TestPagerDutyAccessTokenRefreshesWhenExpired(t *testing.T) {
	var tokenRequests []url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		tokenRequests = append(tokenRequests, r.PostForm)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token": "at-2", "refresh_token": "rt-2", "token_type": "bearer", "expires_in": 3600,
		})
	}))
	defer server.Close()

	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	repo := newStubProviderRepo()
	connection := &notificationdomain.ProviderConnection{
		ID: "pc-1", OrgID: "org-1", UserID: "u1", Provider: notificationdomain.ProviderPagerDuty,
		AuthKind: notificationdomain.AuthKindOAuth, AccessToken: "at-1", RefreshToken: "rt-1",
		TokenExpiresAt: now.Add(-time.Minute), CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.Save(context.Background(), connection); err != nil {
		t.Fatalf("Save: %v", err)
	}

	service := newPagerDutyTestService(server, repo, newStubOAuthStates(), now)
	token, err := service.AccessToken(context.Background(), connection)
	if err != nil {
		t.Fatalf("AccessToken: %v", err)
	}
	if token != "at-2" {
		t.Fatalf("token = %q", token)
	}
	if len(tokenRequests) != 1 || tokenRequests[0].Get("grant_type") != "refresh_token" || tokenRequests[0].Get("refresh_token") != "rt-1" {
		t.Fatalf("token requests = %v", tokenRequests)
	}
	stored, err := repo.Get(context.Background(), "org-1", "u1", notificationdomain.ProviderPagerDuty)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if stored.AccessToken != "at-2" || stored.RefreshToken != "rt-2" {
		t.Fatalf("stored = %+v", stored)
	}
}

func TestPagerDutyOAuthChannelCreatesAndResolvesIncident(t *testing.T) {
	var methods, paths []string
	var bodies []map[string]interface{}
	var from, authorization []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		from = append(from, r.Header.Get("From"))
		authorization = append(authorization, r.Header.Get("Authorization"))
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"incident": map[string]string{"id": "PINC-1"}})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := oauth.NewPagerDutyClient(oauth.PagerDutyConfig{
		ClientID: "client-id", ClientSecret: "client-secret", APIURL: server.URL,
	})
	incidents := newStubIncidentStore()
	connection := &notificationdomain.ProviderConnection{
		ID: "pc-1", OrgID: "org-1", UserID: "u1", Provider: notificationdomain.ProviderPagerDuty,
		AuthKind: notificationdomain.AuthKindOAuth, AccessToken: "at-1", ServiceID: "P-SVC",
		UserEmail: "alice@acme.test",
	}
	channel := NewPagerDutyChannel(client, stubTokenSource{token: "at-1"}, incidents,
		stubConnectionResolver{connection: connection})
	point := &notificationdomain.ContactPoint{
		ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypePagerDuty,
		Config: map[string]string{"members": `["u1"]`}, Enabled: true,
	}

	if err := channel.Send(context.Background(), point, alertMessage("firing", "critical")); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	if len(paths) != 1 || paths[0] != "/incidents" || methods[0] != http.MethodPost {
		t.Fatalf("trigger requests = %v %v", methods, paths)
	}
	if authorization[0] != "Bearer at-1" || from[0] != "alice@acme.test" {
		t.Fatalf("headers = %q %q", authorization[0], from[0])
	}
	incident, _ := bodies[0]["incident"].(map[string]interface{})
	if incident["title"] != "critical: CPU high" || incident["urgency"] != "high" {
		t.Fatalf("incident body = %+v", incident)
	}
	service, _ := incident["service"].(map[string]interface{})
	if service["id"] != "P-SVC" {
		t.Fatalf("service = %+v", service)
	}
	if incidents.incidents["org-1/rule-1:platform:u1"] != "PINC-1" {
		t.Fatalf("incident store = %+v", incidents.incidents)
	}

	if err := channel.Send(context.Background(), point, alertMessage("resolved", "critical")); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(paths) != 2 || paths[1] != "/incidents/PINC-1" || methods[1] != http.MethodPut {
		t.Fatalf("resolve requests = %v %v", methods, paths)
	}
	resolve, _ := bodies[1]["incident"].(map[string]interface{})
	if resolve["status"] != "resolved" {
		t.Fatalf("resolve body = %+v", bodies[1])
	}
	if len(incidents.incidents) != 0 {
		t.Fatalf("incident store after resolve = %+v", incidents.incidents)
	}
}

func TestPagerDutyOAuthChannelRequiresService(t *testing.T) {
	client := oauth.NewPagerDutyClient(oauth.PagerDutyConfig{ClientID: "id", ClientSecret: "secret"})
	connection := &notificationdomain.ProviderConnection{
		ID: "pc-1", OrgID: "org-1", UserID: "u1", Provider: notificationdomain.ProviderPagerDuty,
		AuthKind: notificationdomain.AuthKindOAuth, AccessToken: "at-1",
	}
	channel := NewPagerDutyChannel(client, stubTokenSource{token: "at-1"}, newStubIncidentStore(),
		stubConnectionResolver{connection: connection})
	point := &notificationdomain.ContactPoint{
		ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypePagerDuty,
		Config: map[string]string{"members": `["u1"]`}, Enabled: true,
	}
	if err := channel.Send(context.Background(), point, alertMessage("firing", "critical")); err == nil {
		t.Fatal("a member without a selected service must not deliver")
	}
}

// multiConnectionResolver returns a different connection per member, so the
// fan-out path is exercised without a database.
type multiConnectionResolver struct {
	connections map[string]*notificationdomain.ProviderConnection
}

func (r multiConnectionResolver) Resolve(_ context.Context, _, userID string, _ notificationdomain.Provider) (*notificationdomain.ProviderConnection, error) {
	connection, ok := r.connections[userID]
	if !ok {
		return nil, notificationdomain.ErrProviderConnectionNotFound
	}
	return connection, nil
}

func TestPagerDutyOAuthChannelFansOutToMembers(t *testing.T) {
	var services []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Incident struct {
				Service struct {
					ID string `json:"id"`
				} `json:"service"`
			} `json:"incident"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		services = append(services, body.Incident.Service.ID)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"incident": map[string]string{"id": "PINC-" + body.Incident.Service.ID}})
	}))
	defer server.Close()

	client := oauth.NewPagerDutyClient(oauth.PagerDutyConfig{ClientID: "id", ClientSecret: "secret", APIURL: server.URL})
	incidents := newStubIncidentStore()
	resolver := multiConnectionResolver{connections: map[string]*notificationdomain.ProviderConnection{
		"u1": {UserID: "u1", Provider: notificationdomain.ProviderPagerDuty, AuthKind: notificationdomain.AuthKindOAuth,
			AccessToken: "at-1", ServiceID: "P-SVC-1", UserEmail: "alice@acme.test"},
		"u2": {UserID: "u2", Provider: notificationdomain.ProviderPagerDuty, AuthKind: notificationdomain.AuthKindOAuth,
			AccessToken: "at-2", ServiceID: "P-SVC-2", UserEmail: "bob@acme.test"},
	}}
	channel := NewPagerDutyChannel(client, stubTokenSource{token: "at-1"}, incidents, resolver)
	point := &notificationdomain.ContactPoint{
		ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypePagerDuty,
		Config: map[string]string{"members": `["u1","u2"]`}, Enabled: true,
	}

	if err := channel.Send(context.Background(), point, alertMessage("firing", "critical")); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(services) != 2 {
		t.Fatalf("requests = %d, want one per member", len(services))
	}
	seen := map[string]bool{}
	for _, service := range services {
		seen[service] = true
	}
	if !seen["P-SVC-1"] || !seen["P-SVC-2"] {
		t.Fatalf("services = %v", services)
	}
	if incidents.incidents["org-1/rule-1:platform:u1"] != "PINC-P-SVC-1" || incidents.incidents["org-1/rule-1:platform:u2"] != "PINC-P-SVC-2" {
		t.Fatalf("incident store = %+v", incidents.incidents)
	}
}

func TestPagerDutyChannelRejectsRoutingKeyConnection(t *testing.T) {
	client := oauth.NewPagerDutyClient(oauth.PagerDutyConfig{ClientID: "id", ClientSecret: "secret"})
	connection := &notificationdomain.ProviderConnection{
		ID: "pc-1", OrgID: "org-1", UserID: "u1", Provider: notificationdomain.ProviderPagerDuty,
		AuthKind: notificationdomain.AuthKindKey, Secret: "rk-test",
	}
	channel := NewPagerDutyChannel(client, stubTokenSource{token: "at-1"}, newStubIncidentStore(),
		stubConnectionResolver{connection: connection})
	point := &notificationdomain.ContactPoint{
		ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypePagerDuty,
		Config: map[string]string{"members": `["u1"]`}, Enabled: true,
	}
	if err := channel.Send(context.Background(), point, alertMessage("firing", "critical")); err == nil {
		t.Fatal("a routing-key connection must not deliver")
	}
}

func TestPagerDutyTestMessageUsesContactPointDedup(t *testing.T) {
	var bodies []map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"incident": map[string]string{"id": "PINC-1"}})
	}))
	defer server.Close()

	client := oauth.NewPagerDutyClient(oauth.PagerDutyConfig{ClientID: "id", ClientSecret: "secret", APIURL: server.URL})
	incidents := newStubIncidentStore()
	connection := &notificationdomain.ProviderConnection{
		ID: "pc-1", OrgID: "org-1", UserID: "u1", Provider: notificationdomain.ProviderPagerDuty,
		AuthKind: notificationdomain.AuthKindOAuth, AccessToken: "at-1", ServiceID: "P-SVC",
		UserEmail: "alice@acme.test",
	}
	channel := NewPagerDutyChannel(client, stubTokenSource{token: "at-1"}, incidents,
		stubConnectionResolver{connection: connection})
	point := &notificationdomain.ContactPoint{
		ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypePagerDuty,
		Config: map[string]string{"members": `["u1"]`}, Enabled: true,
	}
	msg := &notificationdomain.Message{
		Subject: "Vyzorix contact point test", Event: "test",
		Data: map[string]string{"contactPointId": "cp-1", "channel": "pagerduty"},
	}
	if err := channel.Send(context.Background(), point, msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(bodies) != 1 {
		t.Fatalf("requests = %d", len(bodies))
	}
	if incidents.incidents["org-1/contact-point:cp-1:u1"] != "PINC-1" {
		t.Fatalf("incident store = %+v", incidents.incidents)
	}
}
