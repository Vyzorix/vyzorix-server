package migrations

import "testing"

func TestDeriveHandle(t *testing.T) {
	cases := map[string]string{
		"alice@example.com":     "alice",
		"Bob_Smith@example.com": "bob_smith",
		"123@example.com":       "u123",
		"weird!chars@example.com": "weirdchars",
		"@example.com":          "u",
	}
	for in, want := range cases {
		if got := deriveHandle(in); got != want {
			t.Errorf("deriveHandle(%q) = %q, want %q", in, got, want)
		}
	}
}
