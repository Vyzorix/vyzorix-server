package fs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"

	"github.com/gin-gonic/gin"
)

type fakeRequester struct {
	err    error
	args   map[string]any
	op     string
	path   string
	result json.RawMessage
}

func (f *fakeRequester) Request(
	_ context.Context,
	_, op, path string,
	args map[string]any,
) (json.RawMessage, error) {
	f.op, f.path, f.args = op, path, args

	return f.result, f.err
}

type fakeDevices struct{ org string }

func (f fakeDevices) DeviceOrganization(_ context.Context, _ string) string { return f.org }

func router(requester Requester, devices DeviceResolver) *gin.Engine {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, &user.User{ID: "u1"})
		c.Set(middleware.ContextKeyOrganizationID, "org-1")
		c.Next()
	})

	h := NewHandler(requester, devices, nil)
	r.GET("/device/:imei/fs", h.List)
	r.PUT("/device/:imei/fs/write", h.Write)

	return r
}

func TestListRelaysToTheDevice(t *testing.T) {
	requester := &fakeRequester{result: json.RawMessage(`{"path":"/home/apps","entries":[]}`)}
	r := router(requester, fakeDevices{org: "org-1"})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/device/dev-1/fs?path=/home/apps", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if requester.op != "list" || requester.path != "/home/apps" {
		t.Fatalf("unexpected relay: op=%q path=%q", requester.op, requester.path)
	}
	if w.Body.String() != `{"path":"/home/apps","entries":[]}` {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
}

func TestRejectsAnotherOrganizationsDevice(t *testing.T) {
	requester := &fakeRequester{}
	r := router(requester, fakeDevices{org: "org-2"})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/device/dev-1/fs", nil))

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
	if requester.op != "" {
		t.Fatalf("the device must not be called, got op %q", requester.op)
	}
}

func TestOfflineDeviceIs503(t *testing.T) {
	requester := &fakeRequester{err: hub.ErrFsDeviceOffline}
	r := router(requester, fakeDevices{org: "org-1"})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/device/dev-1/fs", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}

func TestWriteBase64EncodesTheBody(t *testing.T) {
	requester := &fakeRequester{result: json.RawMessage(`{"written":5}`)}
	r := router(requester, fakeDevices{org: "org-1"})

	body := strings.NewReader("hello")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/device/dev-1/fs/write?path=/tmp/x&truncate=true", body))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if requester.op != "write" || requester.path != "/tmp/x" {
		t.Fatalf("unexpected relay: op=%q path=%q", requester.op, requester.path)
	}
	if got := requester.args["data"]; got != base64.StdEncoding.EncodeToString([]byte("hello")) {
		t.Fatalf("unexpected data: %v", got)
	}
	if requester.args["truncate"] != true {
		t.Fatalf("truncate was not passed through: %v", requester.args["truncate"])
	}
}

type fakeAuditor struct {
	events []audit.FileAccessEvent
}

func (f *fakeAuditor) FileAccess(_ context.Context, e audit.FileAccessEvent) {
	f.events = append(f.events, e)
}

func fullRouter(requester Requester, devices DeviceResolver, auditor Auditor) *gin.Engine {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, &user.User{ID: "u1"})
		c.Set(middleware.ContextKeyOrganizationID, "org-1")
		c.Next()
	})

	h := NewHandler(requester, devices, nil)
	h.SetAuditService(auditor)
	r.GET("/device/:imei/fs", h.List)
	r.GET("/device/:imei/fs/stat", h.Stat)
	r.GET("/device/:imei/fs/read", h.Read)
	r.GET("/device/:imei/fs/read-secret", h.ReadSecret)
	r.PUT("/device/:imei/fs/write", h.Write)
	r.POST("/device/:imei/fs/mkdir", h.Mkdir)
	r.POST("/device/:imei/fs/rename", h.Rename)
	r.POST("/device/:imei/fs/copy", h.Copy)
	r.DELETE("/device/:imei/fs", h.Remove)

	return r
}

func TestReadSecretConfirmsAndAudits(t *testing.T) {
	requester := &fakeRequester{result: json.RawMessage(`{"data":"U0VDUkVU","eof":true,"size":6,"secret":true}`)}
	auditor := &fakeAuditor{}
	r := fullRouter(requester, fakeDevices{org: "org-1"}, auditor)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/device/dev-1/fs/read-secret?path=/home/apps/demo/.env", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if requester.args["confirm"] != true {
		t.Fatalf("secret read must confirm, args=%v", requester.args)
	}
	if len(auditor.events) != 1 {
		t.Fatalf("expected one audit event, got %d", len(auditor.events))
	}
	event := auditor.events[0]
	if event.Op != "read" || !event.Secret || event.Path != "/home/apps/demo/.env" || event.Result != audit.ResultSuccess {
		t.Fatalf("unexpected audit event: %+v", event)
	}
}

func TestPlainReadDoesNotConfirm(t *testing.T) {
	requester := &fakeRequester{result: json.RawMessage(`{"data":"","eof":true,"size":0}`)}
	r := fullRouter(requester, fakeDevices{org: "org-1"}, &fakeAuditor{})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/device/dev-1/fs/read?path=/sdcard/notes.txt", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if requester.args["confirm"] != false {
		t.Fatalf("plain read must not confirm, args=%v", requester.args)
	}
}

func TestCopyPassesTheRequestAndAudits(t *testing.T) {
	requester := &fakeRequester{result: json.RawMessage(`{"copied":true,"size":6,"mtime":10}`)}
	auditor := &fakeAuditor{}
	r := fullRouter(requester, fakeDevices{org: "org-1"}, auditor)

	body := strings.NewReader(`{"from":"/sdcard/a.txt","to":"/sdcard/b.txt","overwrite":true,"confirm":true}`)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/device/dev-1/fs/copy", body))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if requester.op != "copy" {
		t.Fatalf("op = %q, want copy", requester.op)
	}
	if requester.args["overwrite"] != true || requester.args["confirm"] != true {
		t.Fatalf("copy flags were not relayed: %v", requester.args)
	}
	if len(auditor.events) != 1 || auditor.events[0].Op != "copy" || auditor.events[0].Secret != true {
		t.Fatalf("unexpected audit event: %+v", auditor.events)
	}
}

func TestWritePassesPreconditions(t *testing.T) {
	requester := &fakeRequester{result: json.RawMessage(`{"written":5,"size":5,"mtime":12}`)}
	r := fullRouter(requester, fakeDevices{org: "org-1"}, &fakeAuditor{})

	body := strings.NewReader("hello")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(
		http.MethodPut,
		"/device/dev-1/fs/write?path=/tmp/x&truncate=true&expectedMtime=11&expectedSize=4",
		body,
	))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if requester.args["expectedMtime"] != int64(11) || requester.args["expectedSize"] != int64(4) {
		t.Fatalf("preconditions were not relayed: %v", requester.args)
	}
}

func TestAuditRecordsFailure(t *testing.T) {
	requester := &fakeRequester{err: hub.ErrFsDeviceOffline}
	auditor := &fakeAuditor{}
	r := fullRouter(requester, fakeDevices{org: "org-1"}, auditor)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/device/dev-1/fs?path=/", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
	if len(auditor.events) != 1 || auditor.events[0].Result != audit.ResultFailure {
		t.Fatalf("unexpected audit event: %+v", auditor.events)
	}
	if auditor.events[0].Reason == "" {
		t.Fatal("a failed audit event must carry the reason")
	}
}
