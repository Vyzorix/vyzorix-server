package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Client handles GitHub API interactions.
type Client struct {
	httpClient *http.Client
	owner      string
	repo       string
	token      string
}

// ParseRepo splits an "owner/repo" value into its parts, or uses the default
// owner for a bare repo name. The default keeps older deployments that set only
// the repo working while the documented form is owner/repo.
func ParseRepo(value string) (owner, repo string) {
	if i := strings.IndexByte(value, '/'); i > 0 {
		return value[:i], value[i+1:]
	}

	return "VinnsEdesigner", value
}

// NewClient creates a new GitHub client.
func NewClient(owner, repo, token string) *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		owner: owner,
		repo:  repo,
		token: token,
	}
}

// GitHubAsset is one downloadable file attached to a release.
type GitHubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
	ContentType        string `json:"content_type"`
	Size               int64  `json:"size"`
}

// GitHubRelease represents a GitHub release from the API.
type GitHubRelease struct {
	Name        string        `json:"name"`
	TagName     string        `json:"tag_name"`
	Body        string        `json:"body"`
	PublishedAt string        `json:"published_at"`
	Assets      []GitHubAsset `json:"assets"`
	ID          int64         `json:"id"`
	Latest      bool          `json:"latest"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
}

// FetchReleases fetches releases from a GitHub repository.
func (c *Client) FetchReleases(ctx context.Context) ([]GitHubRelease, error) {
	releases, _, _, err := c.FetchReleasesConditional(ctx, "")

	return releases, err
}

// FetchReleasesConditional fetches releases, sending If-None-Match when etag is
// non-empty. It returns the new ETag and whether GitHub answered 304 (not
// modified), so a caller can reuse its cache without re-reading the body.
func (c *Client) FetchReleasesConditional(
	ctx context.Context,
	etag string,
) ([]GitHubRelease, string, bool, error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases", c.owner, c.repo)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, "", false, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github.v3+json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	req.Header.Set("User-Agent", "Vyzorix-Update-Server")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", false, fmt.Errorf("failed to fetch releases: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	newETag := resp.Header.Get("ETag")
	if resp.StatusCode == http.StatusNotModified {
		return nil, newETag, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, "", false, fmt.Errorf("GitHub API error: status %d, body: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", false, fmt.Errorf("failed to read response body: %w", err)
	}

	var releases []GitHubRelease
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, "", false, fmt.Errorf("failed to unmarshal releases: %w", err)
	}

	return releases, newETag, false, nil
}

// FetchVersionInfo fetches version information from GitHub.
func (c *Client) FetchVersionInfo(ctx context.Context, version string) (*VersionInfo, error) {
	tagURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", c.owner, c.repo, version)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tagURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github.v3+json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("User-Agent", "Vyzorix-Update-Server")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch version info: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("version %s not found", version)
		}
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("GitHub API error: status %d, body: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var release GitHubRelease
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, fmt.Errorf("failed to unmarshal release: %w", err)
	}

	assets := make([]struct {
		Name               string
		BrowserDownloadURL string
		Size               int64
	}, len(release.Assets))
	for i, a := range release.Assets {
		assets[i] = struct {
			Name               string
			BrowserDownloadURL string
			Size               int64
		}{
			Name:               a.Name,
			BrowserDownloadURL: a.BrowserDownloadURL,
			Size:               a.Size,
		}
	}

	return &VersionInfo{
		Version:   release.TagName,
		Notes:     release.Body,
		Published: release.PublishedAt,
		Assets:    assets,
	}, nil
}

// VersionInfo represents version information from GitHub.
type VersionInfo struct {
	Version   string
	Notes     string
	Published string
	Assets    []struct {
		Name               string
		BrowserDownloadURL string
		Size               int64
	}
}

// extractVersionFromTag extracts version from a tag name (removes 'v' prefix).
// extractVersionFromTag turns a release tag into the agent version. The release
// pipeline tags agent builds `app-v0.2.10`; older tags are plain `v0.2.10`.
func extractVersionFromTag(tag string) string {
	trimmed := strings.TrimSpace(tag)
	if strings.HasPrefix(strings.ToLower(trimmed), "app-") {
		trimmed = strings.TrimSpace(trimmed[len("app-"):])
	}
	if len(trimmed) > 0 && (trimmed[0] == 'v' || trimmed[0] == 'V') {
		return trimmed[1:]
	}
	return trimmed
}

// checksumFileNames are the checksum asset names the publisher may attach.
var checksumFileNames = []string{"SHA256SUMS", "SHA256SUMS.txt", "checksums.txt", "checksums.txt.sha256"}

// FetchAssetChecksum fetches the SHA256 checksum for an asset from a checksums file.
//
// The checksums file is a release asset, not a file committed to the repository, so
// it is read from the release's own assets first; releases that committed it to the
// tag tree fall back to raw.githubusercontent.
func (c *Client) FetchAssetChecksum(ctx context.Context, releaseTag, assetName string) (string, error) {
	if sum, err := c.fetchChecksumFromReleaseAsset(ctx, releaseTag, assetName); err == nil && sum != "" {
		return sum, nil
	}

	for _, filename := range checksumFileNames {
		url := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", c.owner, c.repo, releaseTag, filename)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Vyzorix-Update-Server")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			continue
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			continue
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			continue
		}

		if sum := digestFromChecksums(string(body), assetName); sum != "" {
			return sum, nil
		}
	}

	return "", fmt.Errorf("checksum not found for asset %s", assetName)
}

// fetchChecksumFromReleaseAsset downloads the checksum file attached to a release
// and returns the digest for assetName.
func (c *Client) fetchChecksumFromReleaseAsset(ctx context.Context, releaseTag, assetName string) (string, error) {
	release, err := c.fetchReleaseByTag(ctx, releaseTag)
	if err != nil {
		return "", err
	}

	for _, asset := range release.Assets {
		if !slices.Contains(checksumFileNames, asset.Name) {
			continue
		}
		body, err := c.downloadAsset(ctx, asset.BrowserDownloadURL)
		if err != nil {
			continue
		}
		if sum := digestFromChecksums(string(body), assetName); sum != "" {
			return sum, nil
		}
	}

	return "", fmt.Errorf("no checksum asset for %s", releaseTag)
}

// fetchReleaseByTag reads one release document from the API.
func (c *Client) fetchReleaseByTag(ctx context.Context, tag string) (*GitHubRelease, error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", c.owner, c.repo, tag)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("User-Agent", "Vyzorix-Update-Server")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API error: status %d", resp.StatusCode)
	}

	var release GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, err
	}

	return &release, nil
}

// downloadAsset reads a release asset body.
func (c *Client) downloadAsset(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Vyzorix-Update-Server")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("asset download failed: status %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

// digestFromChecksums reads the "sha256  filename" line for one asset.
func digestFromChecksums(content, assetName string) string {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		if name == assetName {
			return fields[0]
		}
	}

	return ""
}

// FetchAssetURL returns the download URL of a named asset on the newest release
// that carries it.
//
// Used by the updater's /v1/apk route: the server no longer bakes the APK into its
// image, so a device that asks for a release's APK is redirected to the release
// asset rather than 404ing. Drafts and prereleases are skipped, as everywhere else.
func (c *Client) FetchAssetURL(ctx context.Context, filename string) (string, error) {
	releases, err := c.FetchReleases(ctx)
	if err != nil {
		return "", err
	}

	for _, release := range releases {
		if release.Draft || release.Prerelease {
			continue
		}

		for _, asset := range release.Assets {
			if asset.Name == filename {
				return asset.BrowserDownloadURL, nil
			}
		}
	}

	return "", fmt.Errorf("no release carries the asset %s", filename)
}

// AppManifest is the current agent release, as published.
//
// It is the same shape as the server's `VersionManifest` and the release's
// `version.json` asset, so the server can serve one straight through: the release is
// the single place a build is published, and reading it means "what is the current
// app version" is answered without a server redeploy.
type AppManifest struct {
	Version      string `json:"version"`
	APKFilename  string `json:"apk_filename"`
	APKSHA256    string `json:"apk_sha256"`
	VersionCode  int    `json:"version_code"`
	APKSizeBytes int64  `json:"apk_size_bytes"`
}

// FetchLatestAppManifest returns the newest release's `version.json` asset.
//
// The releases are listed newest-first, and the first non-draft, non-prerelease one
// that carries a `version.json` asset is used. The asset is read from the release's
// download URL, so the manifest and the APK always come from the same release.
//
// Drafts and prereleases are skipped deliberately: an unpublished build must not be
// offered to devices. A repository whose releases do not carry `version.json` yields
// an error, which the caller treats as "no GitHub source" and falls back to the
// baked manifest.
func (c *Client) FetchLatestAppManifest(ctx context.Context) (*AppManifest, error) {
	releases, err := c.FetchReleases(ctx)
	if err != nil {
		return nil, err
	}

	var best *AppManifest
	for _, release := range releases {
		if release.Draft || release.Prerelease {
			continue
		}

		for _, asset := range release.Assets {
			if asset.Name != "version.json" {
				continue
			}

			manifest, err := c.fetchManifestAsset(ctx, asset.BrowserDownloadURL)
			if err != nil {
				return nil, err
			}

			if manifest.VersionCode == 0 || manifest.APKFilename == "" {
				return nil, fmt.Errorf("release %s has an incomplete version.json", release.TagName)
			}

			// GitHub orders releases by creation time, and a release can be
			// published long after it was created (or a draft created earlier
			// can be published later). The first entry is therefore not
			// necessarily the newest build. Pick the highest version code so a
			// later publish always wins.
			if best == nil || manifest.VersionCode > best.VersionCode {
				best = manifest
			}
		}
	}

	if best == nil {
		return nil, fmt.Errorf("no release with a version.json asset was found")
	}

	return best, nil
}

// fetchManifestAsset downloads and decodes a `version.json` asset.
func (c *Client) fetchManifestAsset(ctx context.Context, url string) (*AppManifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", "Vyzorix-Update-Server")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("version.json fetch failed: status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var manifest AppManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		return nil, fmt.Errorf("invalid version.json: %w", err)
	}

	return &manifest, nil
}
