package command

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func bulkContext(t *testing.T, body any) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/devices/commands", strings.NewReader(string(payload)))
	c.Request.Header.Set("Content-Type", "application/json")

	return c, rec
}

func TestBulkHandleRejectsEmptySelection(t *testing.T) {
	c, _ := bulkContext(t, map[string]any{"device_ids": []string{}, "command": "WAKE_UP_UPDATER"})

	(&ExecuteHandler{}).BulkHandle(c)

	if len(c.Errors) == 0 {
		t.Fatal("an empty selection must be rejected")
	}
}

func TestBulkHandleRejectsMoreThan100Devices(t *testing.T) {
	ids := make([]string, 101)
	for i := range ids {
		ids[i] = "dev"
	}
	c, _ := bulkContext(t, map[string]any{"device_ids": ids, "command": "WAKE_UP_UPDATER"})

	(&ExecuteHandler{}).BulkHandle(c)

	if len(c.Errors) == 0 {
		t.Fatal("more than 100 devices must be rejected")
	}
}

func TestBulkHandleRejectsInvalidCommand(t *testing.T) {
	c, _ := bulkContext(t, map[string]any{"device_ids": []string{"dev-1"}, "command": ""})

	(&ExecuteHandler{}).BulkHandle(c)

	if len(c.Errors) == 0 {
		t.Fatal("an empty command must be rejected")
	}
}
