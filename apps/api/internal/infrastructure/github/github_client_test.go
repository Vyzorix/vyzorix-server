package github

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchLatestAppManifestPicksHighestVersionCode(t *testing.T) {
	releases := `[
	  {"tag_name":"app-v0.2.9","draft":false,"prerelease":false,"assets":[{"name":"version.json","browser_download_url":"https://example.test/v9.json"}]},
	  {"tag_name":"app-v0.2.10","draft":false,"prerelease":false,"assets":[{"name":"version.json","browser_download_url":"https://example.test/v10.json"}]}
	]`
	manifests := map[string]string{
		"https://example.test/v9.json":  `{"version":"0.2.9","version_code":19,"apk_filename":"a.apk","apk_sha256":"x","apk_size_bytes":1}`,
		"https://example.test/v10.json": `{"version":"0.2.10","version_code":20,"apk_filename":"b.apk","apk_sha256":"y","apk_size_bytes":1}`,
	}

	c := NewClient("o", "r", "")
	c.httpClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := ""
			switch req.URL.String() {
			case "https://api.github.com/repos/o/r/releases":
				body = releases
			default:
				body = manifests[req.URL.String()]
			}

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	got, err := c.FetchLatestAppManifest(context.Background())
	if err != nil {
		t.Fatalf("FetchLatestAppManifest: %v", err)
	}
	if got.Version != "0.2.10" {
		t.Fatalf("got %s, want 0.2.10 (highest version code wins, not list order)", got.Version)
	}
}
