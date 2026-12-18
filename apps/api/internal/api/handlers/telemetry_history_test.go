package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

func TestTelemetryHistoryEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/telemetry/history", func(c *gin.Context) {
		deviceID := c.Query("deviceId")
		if deviceID == "" {
			responses.RespondStructured(c, http.StatusBadRequest, "deviceId required")
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"success":  true,
			"deviceId": deviceID,
			"entries":  []interface{}{},
		})
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/telemetry/history?deviceId=device-1", nil)

	r.ServeHTTP(w, c.Request)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["success"] != true {
		t.Error("expected success true")
	}
}

func TestTelemetryHistoryMissingDevice(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/telemetry/history", func(c *gin.Context) {
		deviceID := c.Query("deviceId")
		if deviceID == "" {
			responses.RespondStructured(c, http.StatusBadRequest, "deviceId required")
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/telemetry/history", nil)

	r.ServeHTTP(w, c.Request)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestTelemetryExportCSV(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/telemetry/export", func(c *gin.Context) {
		c.Header("Content-Type", "text/csv")
		c.String(http.StatusOK, "deviceId,timestamp,riskScore\ndevice-1,1234567890,50")
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/telemetry/export?deviceId=device-1&format=csv", nil)

	r.ServeHTTP(w, c.Request)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if w.Header().Get("Content-Type") != "text/csv" {
		t.Error("expected CSV content type")
	}
	if !bytes.Contains(w.Body.Bytes(), []byte("deviceId")) {
		t.Error("expected CSV headers")
	}
}

func TestRedactTelemetryHistoryLocation(t *testing.T) {
	entry := openapi.TelemetryHistoryEntry{
		DNSServers:            "1.1.1.1",
		IPAddresses:           "203.0.113.5",
		WifiBssid:             "aa:bb:cc:dd:ee:ff",
		WifiSsid:              "home",
		WifiIdentityAvailable: true,
		LocationArea:          "area",
		LocationCountry:       "GB",
		LocationProvider:      "gps",
		Latitude:              51.5,
		Longitude:             -0.1,
		LocationAccuracyM:     10,
		LocationAvailable:     true,
	}
	redactTelemetryHistoryLocation(&entry)
	if entry.DNSServers != "" || entry.IPAddresses != "" || entry.WifiBssid != "" || entry.WifiSsid != "" ||
		entry.LocationArea != "" || entry.LocationCountry != "" || entry.LocationProvider != "" ||
		entry.Latitude != 0 || entry.Longitude != 0 || entry.LocationAccuracyM != 0 ||
		entry.WifiIdentityAvailable || entry.LocationAvailable {
		t.Fatalf("location was not redacted: %+v", entry)
	}
}

func TestRedactTelemetryEntryLocation(t *testing.T) {
	entry := openapi.TelemetryEntry{
		DNSServers:            "1.1.1.1",
		IPAddresses:           "203.0.113.5",
		WifiBssid:             "aa:bb:cc:dd:ee:ff",
		WifiSsid:              "home",
		WifiIdentityAvailable: true,
		LocationArea:          "area",
		LocationCountry:       "GB",
		LocationProvider:      "gps",
		Latitude:              51.5,
		Longitude:             -0.1,
		LocationAccuracyM:     10,
		LocationAvailable:     true,
	}
	redactTelemetryEntryLocation(&entry)
	if entry.DNSServers != "" || entry.IPAddresses != "" || entry.WifiBssid != "" || entry.WifiSsid != "" ||
		entry.LocationArea != "" || entry.LocationCountry != "" || entry.LocationProvider != "" ||
		entry.Latitude != 0 || entry.Longitude != 0 || entry.LocationAccuracyM != 0 ||
		entry.WifiIdentityAvailable || entry.LocationAvailable {
		t.Fatalf("location was not redacted: %+v", entry)
	}
}

func TestRedactLegacyTelemetryLocation(t *testing.T) {
	entry := telemetryEntry{
		DNSServers:        "1.1.1.1",
		IPAddresses:       "203.0.113.5",
		WifiBssid:         "aa:bb:cc:dd:ee:ff",
		WifiSsid:          "home",
		LocationArea:      "area",
		LocationCountry:   "GB",
		LocationProvider:  "gps",
		Latitude:          51.5,
		Longitude:         -0.1,
		LocationAccuracyM: 10,
	}
	redactLegacyTelemetryLocation(&entry)
	if entry.DNSServers != "" || entry.IPAddresses != "" || entry.WifiBssid != "" || entry.WifiSsid != "" ||
		entry.LocationArea != "" || entry.LocationCountry != "" || entry.LocationProvider != "" ||
		entry.Latitude != 0 || entry.Longitude != 0 || entry.LocationAccuracyM != 0 {
		t.Fatalf("location was not redacted: %+v", entry)
	}
}

func TestTelemetryHistoryCacheKey(t *testing.T) {
	if got := telemetryHistoryCacheKey("base", false, false); got != "base" {
		t.Fatalf("unwired privacy key = %q, want base", got)
	}
	if got := telemetryHistoryCacheKey("base", true, true); got != "base:full" {
		t.Fatalf("full key = %q, want base:full", got)
	}
	if got := telemetryHistoryCacheKey("base", true, false); got != "base:redacted" {
		t.Fatalf("redacted key = %q, want base:redacted", got)
	}
}

func TestRedactTelemetryPayloadRemovesLocationAndNetwork(t *testing.T) {
	payload := `{"type":"telemetry","cpuPercent":12.5,"latitude":51.5,"longitude":-0.12,` +
		`"wifiSsid":"home","wifiBssid":"aa:bb:cc","ipAddresses":"10.0.0.2","dnsServers":"1.1.1.1",` +
		`"locationArea":"London","networkInterfaces":[{"name":"wlan0","ip":"10.0.0.2"}]}`

	out := redactTelemetryPayload(payload)

	var frame map[string]any
	if err := json.Unmarshal([]byte(out), &frame); err != nil {
		t.Fatalf("redacted payload is not JSON: %v", err)
	}
	if _, ok := frame["cpuPercent"]; !ok {
		t.Fatal("a metric was dropped from the payload")
	}
	for _, key := range []string{
		"latitude", "longitude", "wifiSsid", "wifiBssid", "ipAddresses",
		"dnsServers", "locationArea", "networkInterfaces",
	} {
		if _, leaked := frame[key]; leaked {
			t.Fatalf("%s leaked in the redacted payload", key)
		}
	}
}

func TestRedactTelemetryPayloadMatchesKeysCaseInsensitively(t *testing.T) {
	out := redactTelemetryPayload(`{"LATITUDE":51.5,"WifiSsid":"home","cpuPercent":1}`)
	if strings.Contains(out, "51.5") || strings.Contains(out, "home") {
		t.Fatalf("mixed-case keys leaked: %s", out)
	}
}

func TestRedactTelemetryPayloadDropsOpaquePayload(t *testing.T) {
	// A payload that cannot be decoded cannot be proven clean, so it is dropped.
	if got := redactTelemetryPayload("not json"); got != "" {
		t.Fatalf("opaque payload = %q, want empty", got)
	}
}

func TestRedactTelemetryHistoryLocationClearsPayload(t *testing.T) {
	entry := openapi.TelemetryHistoryEntry{Payload: `{"latitude":51.5,"cpuPercent":2}`}
	redactTelemetryHistoryLocation(&entry)
	if strings.Contains(entry.Payload, "51.5") {
		t.Fatalf("location survived in the payload: %s", entry.Payload)
	}
}
