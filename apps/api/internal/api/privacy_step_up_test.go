package api

import "testing"

func TestPrivacyVisibilityChanged(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"hide ip", `{"settings":{"hide_ip":true}}`, true},
		{"invisible", `{"settings":{"invisible_until":123}}`, true},
		{"location", `{"settings":{"hide_location":true}}`, true},
		{"dnd only", `{"settings":{"dnd":{"enabled":true}}}`, false},
		{"empty settings", `{"settings":{}}`, false},
		{"unknown field", `{"settings":{"nope":true}}`, false},
		{"invalid json", `{`, false},
		{"no settings", `{}`, false},
	}
	for _, tc := range cases {
		if got := privacyVisibilityChanged([]byte(tc.body)); got != tc.want {
			t.Errorf("%s: privacyVisibilityChanged = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPrivacyVisibilityChangedIsCaseInsensitive(t *testing.T) {
	// encoding/json matches struct tags case-insensitively, so these bodies change
	// the same fields as their lowercase spelling and must need the step-up too.
	for _, body := range []string{
		`{"settings":{"HIDE_IP":true}}`,
		`{"settings":{"Hide_Last_Seen":true}}`,
		`{"settings":{"INVISIBLE_UNTIL":1700000000000}}`,
	} {
		if !privacyVisibilityChanged([]byte(body)) {
			t.Fatalf("%s bypassed the privacy step-up guard", body)
		}
	}
}
