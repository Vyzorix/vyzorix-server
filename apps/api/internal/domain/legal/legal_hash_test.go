package legal

import "testing"

func TestDocumentHashIsStableAndSensitiveToContent(t *testing.T) {
	base := Document{Kind: KindTerms, Version: "1", Title: "Terms", BodyMD: "Use the service lawfully."}
	hash := DocumentHash(base)

	if hash == "" {
		t.Fatal("expected a hash")
	}
	if again := DocumentHash(base); again != hash {
		t.Fatalf("hash must be deterministic: %q != %q", again, hash)
	}

	for name, changed := range map[string]Document{
		"kind":    {Kind: KindPrivacy, Version: "1", Title: "Terms", BodyMD: "Use the service lawfully."},
		"version": {Kind: KindTerms, Version: "2", Title: "Terms", BodyMD: "Use the service lawfully."},
		"title":   {Kind: KindTerms, Version: "1", Title: "Terms v2", BodyMD: "Use the service lawfully."},
		"body":    {Kind: KindTerms, Version: "1", Title: "Terms", BodyMD: "Use the service lawfully, please."},
	} {
		if DocumentHash(changed) == hash {
			t.Fatalf("%s must change the hash", name)
		}
	}
}

func TestDocumentHashDoesNotCollideOnFieldBoundaries(t *testing.T) {
	first := Document{Kind: KindTerms, Version: "1", Title: "ab", BodyMD: "c"}
	second := Document{Kind: KindTerms, Version: "1", Title: "a", BodyMD: "bc"}

	if DocumentHash(first) == DocumentHash(second) {
		t.Fatal("length prefixes must keep field boundaries unambiguous")
	}
}
