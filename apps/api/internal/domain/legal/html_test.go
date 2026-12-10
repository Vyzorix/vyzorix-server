package legal

import (
	"strings"
	"testing"
)

func TestSanitizeHTMLStripsActiveContent(t *testing.T) {
	input := `<h2 id="intro" onclick="steal()">Intro</h2><p>Hello <script>alert(1)</script><iframe src="https://evil"></iframe><a href="javascript:alert(1)">bad</a></p>`
	got := SanitizeHTML(input)

	for _, forbidden := range []string{"script", "iframe", "onclick", "javascript:"} {
		if strings.Contains(strings.ToLower(got), forbidden) {
			t.Fatalf("sanitised HTML still contains %q: %s", forbidden, got)
		}
	}
	if !strings.Contains(got, `id="intro"`) || !strings.Contains(got, "Intro") || !strings.Contains(got, "Hello") {
		t.Fatalf("sanitised HTML lost allowed content: %s", got)
	}
}

func TestSanitizeHTMLKeepsSafeLinksAndAddsRel(t *testing.T) {
	got := SanitizeHTML(`<p><a href="https://example.com/doc">Docs</a></p>`)

	if !strings.Contains(got, `href="https://example.com/doc"`) {
		t.Fatalf("safe link was removed: %s", got)
	}
	if !strings.Contains(got, `rel="noopener noreferrer"`) {
		t.Fatalf("external link did not get rel: %s", got)
	}
}

func TestSanitizeHTMLDropsStylesAndImagesFromUnsafeSchemes(t *testing.T) {
	got := SanitizeHTML(`<p style="background:url(javascript:alert(1))">Text</p><img src="javascript:alert(1)" alt="x">`)

	if strings.Contains(strings.ToLower(got), "javascript:") || strings.Contains(got, "style=") {
		t.Fatalf("unsafe style or src survived: %s", got)
	}
	if !strings.Contains(got, "Text") {
		t.Fatalf("text content was lost: %s", got)
	}
}

func TestPlainTextFromHTML(t *testing.T) {
	got := PlainTextFromHTML(`<h2>Heading</h2><p>One <strong>two</strong>.</p><ul><li>Alpha</li><li>Beta</li></ul>`)

	for _, want := range []string{"Heading", "One two.", "• Alpha", "• Beta"} {
		if !strings.Contains(got, want) {
			t.Fatalf("plain text %q missing from %q", want, got)
		}
	}
}

func TestValidKindCoversPublishedKinds(t *testing.T) {
	for _, kind := range []string{KindTerms, KindPrivacy, KindCookies, KindSecurity} {
		if !ValidKind(kind) {
			t.Fatalf("%s should be a valid kind", kind)
		}
	}
	if ValidKind("marketing") {
		t.Fatal("unknown kind must be rejected")
	}
}
