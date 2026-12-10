package assets

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// RemoteAsset is one asset from the release API. It mirrors the GitHub fields the
// service maps, but lives here so the application layer does not import
// infrastructure; the GitHub client adapts to it.
type RemoteAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
	ContentType        string `json:"content_type"`
	Size               int64  `json:"size"`
}

// RemoteRelease is one release from the release API.
type RemoteRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	PublishedAt string        `json:"published_at"`
	Assets      []RemoteAsset `json:"assets"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
}

// Fetcher is the one release call the service needs. An interface so the mapping
// and classification are testable without a network, and so the client can be
// swapped.
type Fetcher interface {
	FetchReleases(ctx context.Context) ([]RemoteRelease, error)
}

// ConditionalFetcher is the ETag-aware variant. When the client implements it, the
// service revalidates with If-None-Match instead of re-reading the full list.
type ConditionalFetcher interface {
	FetchReleasesConditional(ctx context.Context, etag string) ([]RemoteRelease, string, bool, error)
}

// ChecksumFetcher resolves the publisher's SHA256SUMS entry for an asset, so the
// service can cross-check the authoritative GitHub digest before an install.
type ChecksumFetcher interface {
	FetchAssetChecksum(ctx context.Context, releaseTag, assetName string) (string, error)
}

// Asset is one downloadable artifact in a release.
type Asset struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Arch        string `json:"arch"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"download_url"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

// Release is one release with its classified assets.
type Release struct {
	Tag         string  `json:"tag"`
	Name        string  `json:"name"`
	Body        string  `json:"body"`
	PublishedAt string  `json:"published_at"`
	Assets      []Asset `json:"assets"`
	Prerelease  bool    `json:"prerelease"`
}

// Service reads the release repo live and maps it to the wire shape.
//
// It deliberately keeps no database copy: the release repo is the source of truth,
// and a cached row is a row that can disagree with what a device will download. A
// short in-memory cache absorbs a page refresh, which otherwise burns the anonymous
// GitHub rate limit; when the client supports ETags the cache is revalidated rather
// than re-read.
type Service struct {
	cachedAt  time.Time
	fetcher   Fetcher
	checksums ChecksumFetcher
	now       func() time.Time
	etag      string
	cache     []Release
	ttl       time.Duration
	mu        sync.Mutex
}

// NewService builds the reader. A one-minute TTL is enough for a page refresh and
// short enough that a newly published release appears promptly.
func NewService(fetcher Fetcher) *Service {
	return &Service{fetcher: fetcher, ttl: time.Minute, now: time.Now}
}

// WithChecksumFetcher attaches the publisher-checksum reader used to cross-check
// the GitHub digest before an install. Returns the service for chaining.
func (s *Service) WithChecksumFetcher(fetcher ChecksumFetcher) *Service {
	s.checksums = fetcher

	return s
}

// List returns every non-draft release, newest first.
//
// A fetch failure is a soft failure when a cache exists: the caller gets the last
// good list rather than an empty page, because "GitHub is rate-limiting us" must not
// look like "there are no releases".
func (s *Service) List(ctx context.Context) ([]Release, error) {
	s.mu.Lock()
	if !s.cachedAt.IsZero() && s.now().Sub(s.cachedAt) < s.ttl {
		out := clone(s.cache)
		s.mu.Unlock()

		return out, nil
	}
	etag := s.etag
	s.mu.Unlock()

	var (
		raw         []RemoteRelease
		newETag     string
		notModified bool
		err         error
	)
	if conditional, ok := s.fetcher.(ConditionalFetcher); ok {
		raw, newETag, notModified, err = conditional.FetchReleasesConditional(ctx, etag)
	} else {
		raw, err = s.fetcher.FetchReleases(ctx)
	}
	if err != nil {
		s.mu.Lock()
		cached := clone(s.cache)
		s.mu.Unlock()
		if len(cached) > 0 {
			return cached, nil
		}

		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if newETag != "" {
		s.etag = newETag
	}
	if notModified && len(s.cache) > 0 {
		s.cachedAt = s.now()

		return clone(s.cache), nil
	}

	releases := mapReleases(raw)
	s.cache = releases
	s.cachedAt = s.now()

	return clone(releases), nil
}

// Get returns one release by tag, or nil when it does not exist.
func (s *Service) Get(ctx context.Context, tag string) (*Release, error) {
	releases, err := s.List(ctx)
	if err != nil {
		return nil, err
	}

	for i := range releases {
		if releases[i].Tag == tag {
			release := releases[i]

			return &release, nil
		}
	}

	return nil, nil //nolint:nilnil // a missing tag is not an error
}

// FetchedAt is when the current cache was filled, or the zero time.
func (s *Service) FetchedAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.cachedAt
}

// VerifyDigest cross-checks the authoritative GitHub digest against the
// publisher's SHA256SUMS when the release publishes one. A mismatch is a broken
// release and must block the install; a missing entry is not a failure.
func (s *Service) VerifyDigest(ctx context.Context, tag, assetName, digest string) error {
	if s.checksums == nil || digest == "" {
		return nil
	}

	sum, err := s.checksums.FetchAssetChecksum(ctx, tag, assetName)
	if err != nil {
		// A release that publishes no SHA256SUMS entry is not a broken release.
		return nil //nolint:nilerr // a missing checksum entry is not a failure
	}
	if sum == "" {
		return nil
	}
	if !strings.EqualFold(sum, digest) {
		return fmt.Errorf("SHA256SUMS for %s disagrees with the release digest", assetName)
	}

	return nil
}

func mapReleases(raw []RemoteRelease) []Release {
	out := make([]Release, 0, len(raw))
	for _, r := range raw {
		if r.Draft {
			continue
		}

		release := Release{
			Tag:         r.TagName,
			Name:        r.Name,
			Body:        r.Body,
			PublishedAt: r.PublishedAt,
			Prerelease:  r.Prerelease,
			Assets:      make([]Asset, 0, len(r.Assets)),
		}
		for _, a := range r.Assets {
			kind, arch := Classify(a.Name)
			release.Assets = append(release.Assets, Asset{
				Name:        a.Name,
				Kind:        kind,
				Arch:        arch,
				Size:        a.Size,
				SHA256:      strings.TrimPrefix(a.Digest, "sha256:"),
				DownloadURL: a.BrowserDownloadURL,
				ContentType: a.ContentType,
			})
		}
		out = append(out, release)
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt > out[j].PublishedAt })

	return out
}

// Classify maps a file name to the kind a member thinks in and the architecture it
// targets. It never returns an empty kind: an unrecognised name is "other", because
// the page must not hide an asset just because a naming convention changed.
func Classify(name string) (kind, arch string) {
	lower := strings.ToLower(name)

	return classifyKind(lower), ArchOf(lower)
}

func classifyKind(lower string) string {
	switch {
	case strings.HasSuffix(lower, ".apk"):
		return "apk"
	case lower == "version.json", lower == "sha256sums", strings.HasPrefix(lower, "sha256sums."),
		strings.HasPrefix(lower, "build-"),
		strings.HasSuffix(lower, ".sha256"), strings.HasSuffix(lower, ".md"),
		strings.HasSuffix(lower, ".json"), strings.HasSuffix(lower, ".txt"):
		// Reference files: a digest, a manifest or a note. Nothing installs them, so
		// they must not read as an artifact that is "not installed".
		return "manifest"
	case strings.HasPrefix(lower, "vyzorix-cli-"):
		return "cli"
	case strings.HasPrefix(lower, "adb-"):
		return "adb"
	case strings.HasPrefix(lower, "docker-"):
		return "docker"
	case strings.HasPrefix(lower, "runsc-"):
		return "runsc"
	case strings.HasPrefix(lower, "debian-container-"):
		// The full runtime tier: the userspace plus the container engines.
		return "container-tier"
	case strings.HasPrefix(lower, "debian-core-"):
		return "rootfs-core"
	case strings.HasPrefix(lower, "debian-extended-"):
		return "rootfs-extended"
	case strings.HasPrefix(lower, "layer3-"):
		return "builder"
	case strings.HasPrefix(lower, "vfd-"):
		// VFD is a working self-host template, not an artifact a device installs.
		return "template"
	default:
		return "other"
	}
}

// ArchOf extracts a normalised architecture token from a file name, or "".
//
// GitHub filenames use both the Android ABI name and the Debian one, so both are
// mapped to the Android vocabulary the device uses.
func ArchOf(name string) string {
	switch {
	case strings.Contains(name, "arm64"), strings.Contains(name, "aarch64"):
		return "arm64"
	case strings.Contains(name, "x86_64"), strings.Contains(name, "amd64"):
		return "x86_64"
	case strings.Contains(name, "armeabi-v7a"), strings.Contains(name, "armhf"):
		return "armeabi-v7a"
	default:
		return ""
	}
}

func clone(in []Release) []Release {
	if in == nil {
		return nil
	}

	out := make([]Release, len(in))
	for i, r := range in {
		out[i] = r
		// Copy into a non-nil slice: `append([]Asset(nil))` returns nil for an empty
		// release, which JSON-encodes as `null` and breaks a client that maps it.
		out[i].Assets = append(make([]Asset, 0, len(r.Assets)), r.Assets...)
	}

	return out
}
