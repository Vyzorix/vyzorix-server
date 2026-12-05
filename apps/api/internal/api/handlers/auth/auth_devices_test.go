package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/devicestore"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

type fakePreferences struct {
	prefs map[string]any
}

func (f fakePreferences) GetPreferences(context.Context, string) (map[string]any, error) {
	return f.prefs, nil
}

func newDevicesTestServer(t *testing.T) (*gin.Engine, *appauth.AuthService, *appauth.DeviceStore) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	store := appauth.NewDeviceStore()
	service := &appauth.AuthService{}
	service.SetDeviceStore(store)

	handler := NewDevicesHandler(service, nil, response.NewPresenter(nil, nil, nil))

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUser, &userdomain.User{ID: "u1", Email: "u@example.test"})
		c.Next()
	})
	router.GET("/auth/devices", handler.List)
	router.DELETE("/auth/devices/:id", handler.Forget)
	router.POST("/auth/devices/:id/trust", handler.Trust)
	router.DELETE("/auth/devices/:id/trust", handler.Untrust)
	router.POST("/auth/devices/:id/block", handler.Block)
	router.DELETE("/auth/devices/:id/block", handler.Unblock)

	return router, service, store
}

func serve(router *gin.Engine, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	router.ServeHTTP(w, req)
	return w
}

func registerTestDevice(t *testing.T, store *appauth.DeviceStore) {
	t.Helper()
	if err := store.RegisterDevice(context.Background(), "u1", "fp-1", "203.0.113.10", "Mozilla/5.0 (Windows NT 10.0) Chrome/120.0.0.0 Safari/537.36"); err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
}

func TestDevicesHandler_List(t *testing.T) {
	router, _, store := newDevicesTestServer(t)
	registerTestDevice(t, store)

	w := serve(router, http.MethodGet, "/auth/devices")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	var got knownDevicesResult
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Devices) != 1 || got.Devices[0].ID != "fp-1" {
		t.Fatalf("devices = %+v, want fp-1", got.Devices)
	}
	if got.Devices[0].Trusted {
		t.Fatal("a new browser must be reported untrusted")
	}
}

func TestDevicesHandler_TrustUsesPersonalWindow(t *testing.T) {
	router, service, store := newDevicesTestServer(t)
	registerTestDevice(t, store)
	service.SetTrustWindowSource(fakePreferences{prefs: map[string]any{"trusted_browser_days": 7}})

	before := time.Now()
	if w := serve(router, http.MethodPost, "/auth/devices/fp-1/trust"); w.Code != http.StatusNoContent {
		t.Fatalf("trust status = %d, want 204; body=%s", w.Code, w.Body.String())
	}

	device, err := store.GetDevice(context.Background(), "u1", "fp-1")
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if !device.Trusted || device.TrustedUntil == nil {
		t.Fatalf("trusted=%v until=%v, want a trust window", device.Trusted, device.TrustedUntil)
	}
	want := before.Add(7 * 24 * time.Hour)
	if device.TrustedUntil.Before(want.Add(-time.Minute)) || device.TrustedUntil.After(want.Add(time.Minute)) {
		t.Fatalf("trusted until = %v, want about %v", device.TrustedUntil, want)
	}

	if w := serve(router, http.MethodDelete, "/auth/devices/fp-1/trust"); w.Code != http.StatusNoContent {
		t.Fatalf("untrust status = %d, want 204", w.Code)
	}
	device, err = store.GetDevice(context.Background(), "u1", "fp-1")
	if err != nil {
		t.Fatalf("GetDevice after untrust: %v", err)
	}
	if device.Trusted {
		t.Fatal("untrust must clear the trust flag")
	}
}

func TestDevicesHandler_Forget(t *testing.T) {
	router, _, store := newDevicesTestServer(t)
	registerTestDevice(t, store)

	if w := serve(router, http.MethodDelete, "/auth/devices/fp-1"); w.Code != http.StatusNoContent {
		t.Fatalf("forget status = %d, want 204; body=%s", w.Code, w.Body.String())
	}

	known, err := store.IsKnownDevice(context.Background(), "u1", "fp-1")
	if err != nil {
		t.Fatalf("IsKnownDevice: %v", err)
	}
	if known {
		t.Fatal("a forgotten browser must no longer be known")
	}
	if _, err := store.GetDevice(context.Background(), "u1", "fp-1"); !errors.Is(err, devicestore.ErrNotFound) {
		t.Fatalf("GetDevice after forget = %v, want ErrNotFound", err)
	}
}

func TestDevicesHandler_ForgetUnknownIs404(t *testing.T) {
	router, _, _ := newDevicesTestServer(t)

	if w := serve(router, http.MethodDelete, "/auth/devices/nope"); w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}
