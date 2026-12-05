package auth

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

// TestPreferenceLanguagesMatchFrontend keeps the language allowlist in step with
// the client's locale registry. The client is the source of truth for which
// languages exist; the server rejects anything outside its allowlist, so adding
// a locale on one side without the other would silently break saving the
// preference.
func TestPreferenceLanguagesMatchFrontend(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "VyzoriX_web", "src", "lib", "i18n", "vyzor-i18n-config.ts")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("frontend locale registry not readable at %s: %v", path, err)
	}

	block := regexp.MustCompile(`(?s)VYZOR_AVAILABLE_LANGUAGES\s*=\s*\[(.*?)\]`).FindSubmatch(raw)
	if block == nil {
		t.Fatalf("could not find VYZOR_AVAILABLE_LANGUAGES in %s", path)
	}
	values := regexp.MustCompile(`value:\s*'([a-z-]+)'`).FindAllSubmatch(block[1], -1)
	frontend := make([]string, 0, len(values))
	for _, match := range values {
		frontend = append(frontend, string(match[1]))
	}

	sort.Strings(frontend)
	server := append([]string(nil), supportedPreferenceLanguages...)
	sort.Strings(server)

	if len(frontend) != len(server) {
		t.Fatalf("language lists differ: client %v, server %v", frontend, server)
	}
	for i := range frontend {
		if frontend[i] != server[i] {
			t.Fatalf("language lists differ: client %v, server %v", frontend, server)
		}
	}
}
