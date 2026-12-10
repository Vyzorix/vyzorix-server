package assets

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type fakeFetcher struct {
	err      error
	releases []RemoteRelease
	calls    int
}

func (f *fakeFetcher) FetchReleases(context.Context) ([]RemoteRelease, error) {
	f.calls++

	return f.releases, f.err
}

func release(tag, published string, assets ...RemoteAsset) RemoteRelease {
	return RemoteRelease{TagName: tag, PublishedAt: published, Assets: assets}
}

func asset(name, digest string) RemoteAsset {
	return RemoteAsset{Name: name, Digest: digest, Size: 42, BrowserDownloadURL: "https://example/" + name}
}

func TestClassifyAndArch(t *testing.T) {
	cases := []struct {
		name string
		kind string
		arch string
	}{
		{"vyzorix-app-v0.2.9-release-arm64.apk", "apk", "arm64"},
		{"vyzorix-cli-x86_64.tar.gz", "cli", "x86_64"},
		{"adb-arm64.tar.gz", "adb", "arm64"},
		{"docker-arm64.tar.gz", "docker", "arm64"},
		{"runsc-x86_64.tar.gz", "runsc", "x86_64"},
		{"debian-core-arm64.tar.gz", "rootfs-core", "arm64"},
		{"debian-extended-x86_64.tar.gz", "rootfs-extended", "x86_64"},
		{"debian-container-x86_64.tar.gz", "container-tier", "x86_64"},
		{"layer3-arm64.tar.gz", "builder", "arm64"},
		{"vfd-engine-arm64", "template", "arm64"},
		{"version.json", "manifest", ""},
		{"SHA256SUMS", "manifest", ""},
		{"BUILD-arm64.md", "manifest", "arm64"},
		{"something-new.bin", "other", ""},
	}

	for _, c := range cases {
		kind, arch := Classify(c.name)
		if kind != c.kind || arch != c.arch {
			t.Errorf("Classify(%q) = (%q, %q), want (%q, %q)", c.name, kind, arch, c.kind, c.arch)
		}
	}
}

func TestListMapsAssetsAndSortsNewestFirst(t *testing.T) {
	fetcher := &fakeFetcher{releases: []RemoteRelease{
		release("app-v0.2.7", "2026-11-01T00:00:00Z", asset("app-v0.2.7.apk", "sha256:aaa")),
		release("app-v0.2.9", "2026-11-13T00:00:00Z", asset("app-v0.2.9-arm64.apk", "sha256:bbb")),
		{TagName: "draft", Draft: true},
	}}

	got, err := NewService(fetcher).List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("want 2 non-draft releases, got %d", len(got))
	}
	if got[0].Tag != "app-v0.2.9" || got[1].Tag != "app-v0.2.7" {
		t.Fatalf("releases not newest first: %v", []string{got[0].Tag, got[1].Tag})
	}
	a := got[0].Assets[0]
	if a.Kind != "apk" || a.Arch != "arm64" || a.SHA256 != "bbb" {
		t.Fatalf("asset not mapped: %+v", a)
	}
}

func TestListCachesForTTL(t *testing.T) {
	fetcher := &fakeFetcher{releases: []RemoteRelease{release("v1", "2026-01-01T00:00:00Z")}}
	svc := NewService(fetcher)

	if _, err := svc.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fetcher.calls != 1 {
		t.Fatalf("a second read inside the TTL must use the cache; calls=%d", fetcher.calls)
	}
}

func TestListFallsBackToCacheWhenTheRepoIsUnreachable(t *testing.T) {
	fetcher := &fakeFetcher{releases: []RemoteRelease{release("v1", "2026-01-01T00:00:00Z")}}
	svc := NewService(fetcher)

	if _, err := svc.List(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Expire the cache, then fail the next fetch.
	svc.cachedAt = svc.now().Add(-2 * svc.ttl)
	fetcher.err = errors.New("rate limited")

	got, err := svc.List(context.Background())
	if err != nil {
		t.Fatalf("a cached list must survive a fetch failure, got %v", err)
	}
	if len(got) != 1 || got[0].Tag != "v1" {
		t.Fatalf("want the cached release, got %+v", got)
	}
}

func TestGetReturnsNilForAnUnknownTag(t *testing.T) {
	fetcher := &fakeFetcher{releases: []RemoteRelease{release("v1", "2026-01-01T00:00:00Z")}}
	svc := NewService(fetcher)

	got, err := svc.Get(context.Background(), "missing")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("want nil for an unknown tag, got %+v", got)
	}
}

type fakeChecksums struct {
	err error
	sum string
}

func (f *fakeChecksums) FetchAssetChecksum(context.Context, string, string) (string, error) {
	return f.sum, f.err
}

func TestVerifyDigest(t *testing.T) {
	svc := NewService(&fakeFetcher{}).WithChecksumFetcher(&fakeChecksums{sum: "abc"})
	if err := svc.VerifyDigest(context.Background(), "v1", "a", "abc"); err != nil {
		t.Fatalf("a matching sum must pass: %v", err)
	}
	if err := svc.VerifyDigest(context.Background(), "v1", "a", "def"); err == nil {
		t.Fatal("a mismatched sum must be refused")
	}

	// A release with no SHA256SUMS entry is not a broken release.
	missing := NewService(&fakeFetcher{}).WithChecksumFetcher(&fakeChecksums{err: errors.New("not found")})
	if err := missing.VerifyDigest(context.Background(), "v1", "a", "abc"); err != nil {
		t.Fatalf("a missing checksum entry must not fail: %v", err)
	}
}

// recordedReleases is a trimmed GitHub /releases payload: the shape the client
// unmarshals, so the mapping is tested against the real field names and digest
// format rather than hand-built values.
const recordedReleases = `[
  {
    "tag_name": "runtime-assets-20261203",
    "name": "Runtime assets",
    "body": "notes",
    "published_at": "2026-12-03T07:21:33Z",
    "prerelease": false,
    "draft": false,
    "assets": [
      {"name": "adb-x86_64.tar.gz", "browser_download_url": "https://example/adb", "size": 4544269, "digest": "sha256:5a0aefaf", "content_type": "application/gzip"},
      {"name": "debian-core-arm64.tar.gz", "browser_download_url": "https://example/rootfs", "size": 58864168, "digest": "sha256:fb49d61c", "content_type": "application/gzip"},
      {"name": "vfd-engine-arm64.tar.gz", "browser_download_url": "https://example/vfd", "size": 1, "digest": "sha256:aa", "content_type": "application/gzip"},
      {"name": "debian-container-x86_64.tar.gz", "browser_download_url": "https://example/tier", "size": 259000000, "digest": "sha256:cc", "content_type": "application/gzip"},
      {"name": "SHA256SUMS", "browser_download_url": "https://example/sums", "size": 10, "digest": "sha256:bb", "content_type": "text/plain"}
    ]
  },
  {
    "tag_name": "app-v0.2.9",
    "name": "App",
    "body": "",
    "published_at": "2026-11-13T20:35:15Z",
    "prerelease": false,
    "draft": false,
    "assets": [
      {"name": "vyzorix-app-v0.2.9-release-arm64.apk", "browser_download_url": "https://example/apk", "size": 73314153, "digest": "sha256:efb318dd", "content_type": "application/vnd.android.package-archive"}
    ]
  }
]`

func TestRecordedGitHubPayloadMaps(t *testing.T) {
	var raw []RemoteRelease
	if err := json.Unmarshal([]byte(recordedReleases), &raw); err != nil {
		t.Fatalf("the recorded payload must unmarshal: %v", err)
	}

	got := mapReleases(raw)
	if len(got) != 2 {
		t.Fatalf("want 2 releases, got %d", len(got))
	}
	if got[0].Tag != "runtime-assets-20261203" || got[1].Tag != "app-v0.2.9" {
		t.Fatalf("releases must be newest first: %v", []string{got[0].Tag, got[1].Tag})
	}

	want := map[string][2]string{
		"adb-x86_64.tar.gz":                    {"adb", "x86_64"},
		"debian-core-arm64.tar.gz":             {"rootfs-core", "arm64"},
		"vfd-engine-arm64.tar.gz":              {"template", "arm64"},
		"SHA256SUMS":                           {"manifest", ""},
		"vyzorix-app-v0.2.9-release-arm64.apk": {"apk", "arm64"},
	}
	seen := 0
	for _, rel := range got {
		for _, a := range rel.Assets {
			expected, ok := want[a.Name]
			if !ok {
				continue
			}
			seen++
			if a.Kind != expected[0] || a.Arch != expected[1] {
				t.Errorf("%s = (%s, %s), want (%s, %s)", a.Name, a.Kind, a.Arch, expected[0], expected[1])
			}
			if strings.Contains(a.SHA256, "sha256:") {
				t.Errorf("%s kept the digest prefix: %q", a.Name, a.SHA256)
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("mapped %d of %d recorded assets", seen, len(want))
	}
}
