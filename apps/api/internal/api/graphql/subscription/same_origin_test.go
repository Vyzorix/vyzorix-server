package subscription

import "testing"

func TestAllowedOrigins_SameOriginViaForwardedHost(t *testing.T) {
	check := originChecker()

	same := requestWithOrigin("https://work-1.example.test")
	same.Header.Set("X-Forwarded-Host", "work-1.example.test")
	if !check(same) {
		t.Fatal("same-origin must be allowed even with an empty allowlist")
	}

	evil := requestWithOrigin("https://evil.example.test")
	evil.Header.Set("X-Forwarded-Host", "work-1.example.test")
	if check(evil) {
		t.Fatal("cross-origin must still be rejected")
	}
}
