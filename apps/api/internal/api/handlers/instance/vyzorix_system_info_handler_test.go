package instance

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSystemInfo_GetWithoutDB(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := NewSystemInfoHandler("", nil)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/instance/system", nil)

	h.Get(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	if got := body["version"]; got != "dev" {
		t.Errorf("version = %v, want dev", got)
	}
	if got := body["database"]; got != "unknown" {
		t.Errorf("database = %v, want unknown", got)
	}
	if _, ok := body["uptime_seconds"]; !ok {
		t.Error("uptime_seconds missing")
	}
	if _, ok := body["go_version"]; !ok {
		t.Error("go_version missing")
	}
}
