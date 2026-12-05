package totp

import (
	"strings"
	"testing"
	"time"
)

// RFC 6238 test secret: the ASCII bytes of "12345678901234567890" in base32.
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestGenerateCodeRFC6238SHA1(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Digits = 8
	cfg.Algorithm = "SHA1"
	totp := New(rfcSecret, cfg)

	cases := []struct {
		unix int64
		want string
	}{
		{59, "94287082"},
		{1111111109, "07081804"},
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"},
		{20000000000, "65353130"},
	}

	for _, tc := range cases {
		got, err := totp.GenerateCodeAt(time.Unix(tc.unix, 0))
		if err != nil {
			t.Fatalf("GenerateCodeAt(%d): %v", tc.unix, err)
		}
		if got != tc.want {
			t.Errorf("code at %d = %s, want %s", tc.unix, got, tc.want)
		}
	}
}

func TestDefaultAlgorithmIsSHA1(t *testing.T) {
	if got := DefaultConfig().Algorithm; got != "SHA1" {
		t.Fatalf("default algorithm = %q, want SHA1", got)
	}
}

func TestVerifyAcceptsSHA1Code(t *testing.T) {
	totp := New(rfcSecret, DefaultConfig())
	code, err := totp.GenerateCode()
	if err != nil {
		t.Fatalf("GenerateCode: %v", err)
	}
	if !totp.Verify(code) {
		t.Fatal("fresh SHA-1 code rejected")
	}
}

// A legacy enrollment advertised SHA-512, so its app produces SHA-512 codes.
// The default verifier must still accept them until those users re-enroll.
func TestVerifyAcceptsLegacySHA512Code(t *testing.T) {
	legacyCfg := DefaultConfig()
	legacyCfg.Algorithm = "SHA512"
	legacy := New(rfcSecret, legacyCfg)
	code, err := legacy.GenerateCode()
	if err != nil {
		t.Fatalf("GenerateCode: %v", err)
	}

	current := New(rfcSecret, DefaultConfig())
	if !current.Verify(code) {
		t.Fatal("legacy SHA-512 code rejected by SHA-1 verifier")
	}
}

func TestProvisioningURIAdvertisesSHA1AndStableIssuer(t *testing.T) {
	cfg := DefaultConfig()
	cfg.AccountName = "user@example.com"
	uri := New(rfcSecret, cfg).ProvisioningURI()

	if !strings.HasPrefix(uri, "otpauth://totp/Vyzorix:") {
		t.Fatalf("uri = %q, want stable Vyzorix issuer", uri)
	}
	if !strings.Contains(uri, "algorithm=SHA1") {
		t.Fatalf("uri = %q, want algorithm=SHA1", uri)
	}
}
