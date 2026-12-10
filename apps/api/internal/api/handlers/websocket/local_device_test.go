package websocket_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	websockethandlers "github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers/websocket"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// recordingAudit captures what a buffered flush wrote, so a test can assert on
// the fields the audit trail actually carries.
type recordingAudit struct {
	sessions []audit.PTYSessionEvent
	files    []audit.FileAccessEvent
	mu       sync.Mutex
}

func (r *recordingAudit) PTYSession(_ context.Context, e audit.PTYSessionEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.sessions = append(r.sessions, e)
}

func (r *recordingAudit) FileAccess(_ context.Context, e audit.FileAccessEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.files = append(r.files, e)
}

// sentFrames records the text frames pushed to the device.
type sentFrames struct {
	frames []map[string]any
	mu     sync.Mutex
	fail   bool
}

func (s *sentFrames) SendText(_ string, frame []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.fail {
		return false
	}

	var decoded map[string]any
	if err := json.Unmarshal(frame, &decoded); err != nil {
		return false
	}
	s.frames = append(s.frames, decoded)

	return true
}

func newLocalDeviceRouter(t *testing.T, auditLog websockethandlers.LocalAudit, store *hub.LocalGrantRevocations) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	// Handlers record refusals with c.Error and let the server's ErrorHandler turn
	// them into a status; the test needs the same translation to assert on it.
	router.Use(middleware.ErrorHandler(slog.New(slog.NewTextHandler(io.Discard, nil))))
	handler := websockethandlers.NewLocalDeviceHandler(store, auditLog, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router.GET("/v1/device/:imei/terminal/local-revocations", handler.ListRevocations)
	router.POST("/v1/device/:imei/terminal/local-audit", handler.ReportLocalAudit)

	return router
}

func TestListRevocationsAnswersTheDeviceList(t *testing.T) {
	store := hub.NewLocalGrantRevocations(time.Hour)
	store.Revoke("grant-1", "device-1", "user-1")
	store.Revoke("grant-2", "device-2", "user-2")

	router := newLocalDeviceRouter(t, &recordingAudit{}, store)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/device/device-1/terminal/local-revocations", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var body openapi.TerminalLocalRevocationList
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Revocations) != 1 || body.Revocations[0].GrantID != "grant-1" {
		t.Fatalf("expected only device-1's revocation, got %+v", body.Revocations)
	}
}

func TestListRevocationsWithoutAStoreIsUnavailable(t *testing.T) {
	router := newLocalDeviceRouter(t, &recordingAudit{}, nil)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/device/device-1/terminal/local-revocations", nil))

	if recorder.Code == http.StatusOK {
		t.Fatal("a handler without a store must not answer as if it had one")
	}
}

func TestReportLocalAuditRecordsSessionAndFileEvents(t *testing.T) {
	auditLog := &recordingAudit{}
	router := newLocalDeviceRouter(t, auditLog, hub.NewLocalGrantRevocations(time.Hour))

	batch := openapi.TerminalLocalAuditBatch{Events: []openapi.TerminalLocalAuditEvent{
		{
			Kind:      "session",
			UserID:    "user-1",
			SessionID: "session-1",
			GrantID:   "grant-1",
			Op:        "open",
			Recording: true,
			Mode:      "local-offline",
		},
		{
			Kind:      "session",
			UserID:    "user-1",
			SessionID: "session-1",
			GrantID:   "grant-1",
			Op:        "close",
			Reason:    "idle_timeout",
			Mode:      "local-offline",
		},
		{
			Kind:   "file",
			UserID: "user-1",
			Op:     "write",
			Path:   "/home/apps/config.json",
			Mode:   "local-offline",
		},
	}}
	payload, err := json.Marshal(batch)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/device/device-1/terminal/local-audit", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var accepted openapi.TerminalLocalAuditAccepted
	if err := json.Unmarshal(recorder.Body.Bytes(), &accepted); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if accepted.Accepted != 3 {
		t.Fatalf("expected 3 accepted events, got %d", accepted.Accepted)
	}

	if len(auditLog.sessions) != 2 {
		t.Fatalf("expected 2 session events, got %d", len(auditLog.sessions))
	}
	if !auditLog.sessions[0].Opened || auditLog.sessions[1].Opened {
		t.Fatal("the open/close order was not preserved")
	}
	if auditLog.sessions[0].Mode != "local-offline" || auditLog.sessions[0].GrantID != "grant-1" {
		t.Fatalf("the session event lost its local-mode facts: %+v", auditLog.sessions[0])
	}
	if !auditLog.sessions[0].Recording {
		t.Fatal("the recording flag was dropped")
	}

	if len(auditLog.files) != 1 || auditLog.files[0].Op != "write" || auditLog.files[0].Path != "/home/apps/config.json" {
		t.Fatalf("the file event was not recorded as sent: %+v", auditLog.files)
	}
	if auditLog.files[0].Mode != "local-offline" || auditLog.files[0].DeviceID != "device-1" {
		t.Fatalf("the file event lost its device or mode: %+v", auditLog.files[0])
	}
}

func TestReportLocalAuditSkipsUnattributableEvents(t *testing.T) {
	auditLog := &recordingAudit{}
	router := newLocalDeviceRouter(t, auditLog, hub.NewLocalGrantRevocations(time.Hour))

	batch := openapi.TerminalLocalAuditBatch{Events: []openapi.TerminalLocalAuditEvent{
		{Kind: "session", SessionID: "session-1", Op: "open"},
		{Kind: "file", UserID: "user-1", Op: "write"},
		{Kind: "mystery", UserID: "user-1"},
		{Kind: "session", UserID: "user-1", SessionID: "session-2", Op: "open"},
	}}
	payload, _ := json.Marshal(batch)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/device/device-1/terminal/local-audit", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	var accepted openapi.TerminalLocalAuditAccepted
	if err := json.Unmarshal(recorder.Body.Bytes(), &accepted); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if accepted.Accepted != 1 {
		t.Fatalf("expected only the complete event to be accepted, got %d", accepted.Accepted)
	}
}

func TestReportLocalAuditRejectsAnOversizedBatch(t *testing.T) {
	auditLog := &recordingAudit{}
	router := newLocalDeviceRouter(t, auditLog, hub.NewLocalGrantRevocations(time.Hour))

	events := make([]openapi.TerminalLocalAuditEvent, 0, 513)
	for i := 0; i < 513; i++ {
		events = append(events, openapi.TerminalLocalAuditEvent{Kind: "session", UserID: "user-1", Op: "open"})
	}
	payload, _ := json.Marshal(openapi.TerminalLocalAuditBatch{Events: events})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/device/device-1/terminal/local-audit", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if recorder.Code == http.StatusOK {
		t.Fatal("an oversized batch must be refused")
	}
	if len(auditLog.sessions) != 0 {
		t.Fatal("a refused batch must not write anything")
	}
}

func TestReportLocalAuditMapsASecretReadToARestrictedFileRead(t *testing.T) {
	auditLog := &recordingAudit{}
	router := newLocalDeviceRouter(t, auditLog, hub.NewLocalGrantRevocations(time.Hour))

	batch := openapi.TerminalLocalAuditBatch{Events: []openapi.TerminalLocalAuditEvent{
		{Kind: "file", UserID: "user-1", Op: "read-secret", Path: "/home/apps/secrets/a"},
	}}
	payload, _ := json.Marshal(batch)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/device/device-1/terminal/local-audit", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if len(auditLog.files) != 1 {
		t.Fatalf("expected one file event, got %d", len(auditLog.files))
	}
	event := auditLog.files[0]
	if event.Op != "read" || !event.Secret {
		t.Fatalf("a secret read must land as a restricted read: %+v", event)
	}
}

// TestRevokeLocalGrantRecordsAndPushes covers the online half of R-L-5: the
// revocation is stored for a device that reconnects later, and pushed now to a
// device that is online.
func TestRevokeLocalGrantRecordsAndPushes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := hub.NewLocalGrantRevocations(time.Hour)
	sender := &sentFrames{}
	auditLog := &recordingAudit{}

	handler := websockethandlers.NewUserTerminalHandler(nil, nil, nil, nil, auditLog, "", nil, nil)
	handler.SetRevocations(store)
	handler.SetTextSender(sender)

	router := gin.New()
	router.DELETE("/v1/dashboard/device/:imei/terminal/local-grant/:grantId", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, &user.User{ID: "user-1"})
		c.Set(middleware.ContextKeyOrganizationID, "org-1")
		handler.RevokeLocalGrant(c)
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/v1/dashboard/device/device-1/terminal/local-grant/grant-1", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var body openapi.TerminalLocalGrantRevoked
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Revoked || !body.Pushed || body.GrantID != "grant-1" {
		t.Fatalf("unexpected response: %+v", body)
	}

	if !store.IsRevoked("grant-1") {
		t.Fatal("the revocation was not recorded")
	}
	if len(sender.frames) != 1 {
		t.Fatalf("expected one pushed frame, got %d", len(sender.frames))
	}
	if sender.frames[0]["type"] != "local_revoke" || sender.frames[0]["grantId"] != "grant-1" {
		t.Fatalf("unexpected pushed frame: %+v", sender.frames[0])
	}

	if len(auditLog.sessions) != 1 {
		t.Fatalf("expected one audit event, got %d", len(auditLog.sessions))
	}
	event := auditLog.sessions[0]
	if event.Opened || event.GrantID != "grant-1" || event.Mode != "local" {
		t.Fatalf("the revocation audit lost its facts: %+v", event)
	}
}

// TestRevokeLocalGrantSurvivesAFailedPush is the offline half: the device is not
// reachable, so the push fails, but the revocation is still recorded and the
// device learns it on reconnect.
func TestRevokeLocalGrantSurvivesAFailedPush(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := hub.NewLocalGrantRevocations(time.Hour)
	sender := &sentFrames{fail: true}

	handler := websockethandlers.NewUserTerminalHandler(nil, nil, nil, nil, &recordingAudit{}, "", nil, nil)
	handler.SetRevocations(store)
	handler.SetTextSender(sender)

	router := gin.New()
	router.DELETE("/v1/dashboard/device/:imei/terminal/local-grant/:grantId", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, &user.User{ID: "user-1"})
		c.Set(middleware.ContextKeyOrganizationID, "org-1")
		handler.RevokeLocalGrant(c)
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/v1/dashboard/device/device-1/terminal/local-grant/grant-1", nil))

	var body openapi.TerminalLocalGrantRevoked
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Pushed {
		t.Fatal("an offline device must not be reported as pushed")
	}
	if !store.IsRevoked("grant-1") {
		t.Fatal("a failed push must not lose the revocation")
	}
	if got := store.ForDevice("device-1"); len(got) != 1 || !strings.EqualFold(got[0].GrantID, "grant-1") {
		t.Fatalf("the reconnect list lost the revocation: %+v", got)
	}
}
