package origin

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func requestWithForwardedOrigin(origin, forwardedHost string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/v1/ws", nil)
	r.Header.Set("Origin", origin)
	r.Header.Set("X-Forwarded-Host", forwardedHost)
	return r
}

func TestSameOriginMatchesForwardedHost(t *testing.T) {
	r := requestWithForwardedOrigin("https://work-1.example.test", "work-1.example.test")

	if !SameOrigin(r, "https://work-1.example.test") {
		t.Fatal("same-origin should match the forwarded host")
	}
	if SameOrigin(r, "https://evil.example.test") {
		t.Fatal("a different origin must not match")
	}
}

func TestSameOriginIgnoresSchemeAndUsesFirstForwardedHost(t *testing.T) {
	r := requestWithForwardedOrigin("http://localhost:12000", "localhost:12000, edge.internal")

	if !SameOrigin(r, "http://localhost:12000") {
		t.Fatal("same-origin should ignore the scheme and use the first forwarded host")
	}
}

func TestSameOriginNormalizesDefaultPorts(t *testing.T) {
	https := requestWithForwardedOrigin("https://example.test", "example.test:443")
	if !SameOrigin(https, "https://example.test") {
		t.Fatal("https default port should match the portless host")
	}

	http := requestWithForwardedOrigin("http://example.test", "example.test")
	if !SameOrigin(http, "http://example.test") {
		t.Fatal("http default port should match the portless host")
	}
}

func TestCheckOriginAllowsSameOriginWithEmptyAllowlist(t *testing.T) {
	v := NewValidator(nil)

	r := requestWithForwardedOrigin("https://work-1.example.test", "work-1.example.test")
	if !v.CheckOriginWithoutLogging()(r) {
		t.Fatal("same-origin must be allowed even with an empty allowlist")
	}

	evil := requestWithForwardedOrigin("https://evil.example.test", "work-1.example.test")
	if v.CheckOriginWithoutLogging()(evil) {
		t.Fatal("cross-origin must still be rejected")
	}
}
