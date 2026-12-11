package password

import "testing"

func TestArgon2idHasherWithConfigRoundTrip(t *testing.T) {
	// Small parameters keep the test fast; the production defaults are exercised
	// by config tests and are far more expensive.
	params := Argon2idParams{
		Memory:      8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
	h := NewArgon2idHasherWithConfig(params, 2)

	hash, err := h.Hash("correct horse battery staple")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if err := h.Verify("correct horse battery staple", hash); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if err := h.Verify("wrong", hash); err == nil {
		t.Fatal("Verify accepted the wrong password")
	}
}

func TestPackageHasherRoundTrip(t *testing.T) {
	hash, err := HashPassword("secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if err := VerifyPassword("secret", hash); err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
}
