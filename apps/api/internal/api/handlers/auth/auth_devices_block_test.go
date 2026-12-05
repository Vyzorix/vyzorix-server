package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestDevicesHandler_BlockAndUnblock(t *testing.T) {
	router, _, store := newDevicesTestServer(t)
	registerTestDevice(t, store)

	if w := serve(router, http.MethodPost, "/auth/devices/fp-1/block"); w.Code != http.StatusNoContent {
		t.Fatalf("block status = %d, want 204; body=%s", w.Code, w.Body.String())
	}

	blocked, err := store.IsBlockedDevice(context.Background(), "u1", "fp-1")
	if err != nil {
		t.Fatalf("IsBlockedDevice: %v", err)
	}
	if !blocked {
		t.Fatal("device should be blocked")
	}

	w := serve(router, http.MethodGet, "/auth/devices")
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", w.Code)
	}
	var got knownDevicesResult
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Devices) != 1 || !got.Devices[0].Blocked {
		t.Fatalf("devices = %+v, want one blocked", got.Devices)
	}

	if w := serve(router, http.MethodDelete, "/auth/devices/fp-1/block"); w.Code != http.StatusNoContent {
		t.Fatalf("unblock status = %d, want 204", w.Code)
	}
	blocked, err = store.IsBlockedDevice(context.Background(), "u1", "fp-1")
	if err != nil {
		t.Fatalf("IsBlockedDevice after unblock: %v", err)
	}
	if blocked {
		t.Fatal("device should be unblocked")
	}
}
