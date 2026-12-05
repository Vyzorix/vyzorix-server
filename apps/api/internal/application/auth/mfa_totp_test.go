package auth

import (
	"strings"
	"testing"
)

// mfaTOTP must present one stable issuer; a per-user issuer fragmented the
// account list in authenticator apps.
func TestMFATOTPStableIssuer(t *testing.T) {
	s := &AuthService{}
	uri := s.mfaTOTP("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", "user@example.com").ProvisioningURI()

	if !strings.HasPrefix(uri, "otpauth://totp/Vyzorix:") {
		t.Fatalf("uri = %q, want otpauth://totp/Vyzorix:<account>", uri)
	}
	if strings.Contains(uri, "Vyzorix-") {
		t.Fatalf("uri = %q still carries a per-user issuer", uri)
	}
}
