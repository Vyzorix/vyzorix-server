package github

import (
	"context"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/assets"
)

// AssetsFetcher adapts Client to the assets application service's ports. It lives
// in infrastructure so the application layer does not import this package.
type AssetsFetcher struct {
	client *Client
}

// NewAssetsFetcher wraps a client for the assets service.
func NewAssetsFetcher(client *Client) *AssetsFetcher {
	return &AssetsFetcher{client: client}
}

// FetchReleases maps the GitHub releases into the application's remote shape.
func (f *AssetsFetcher) FetchReleases(ctx context.Context) ([]assets.RemoteRelease, error) {
	raw, err := f.client.FetchReleases(ctx)
	if err != nil {
		return nil, err
	}

	return remoteReleases(raw), nil
}

// FetchReleasesConditional is the ETag-aware variant.
func (f *AssetsFetcher) FetchReleasesConditional(
	ctx context.Context,
	etag string,
) ([]assets.RemoteRelease, string, bool, error) {
	raw, newETag, notModified, err := f.client.FetchReleasesConditional(ctx, etag)
	if err != nil {
		return nil, "", false, err
	}

	return remoteReleases(raw), newETag, notModified, nil
}

// FetchAssetChecksum reads the publisher's SHA256SUMS entry for an asset.
func (f *AssetsFetcher) FetchAssetChecksum(
	ctx context.Context,
	releaseTag, assetName string,
) (string, error) {
	return f.client.FetchAssetChecksum(ctx, releaseTag, assetName)
}

func remoteReleases(raw []GitHubRelease) []assets.RemoteRelease {
	out := make([]assets.RemoteRelease, 0, len(raw))
	for _, r := range raw {
		releaseAssets := make([]assets.RemoteAsset, 0, len(r.Assets))
		for _, a := range r.Assets {
			releaseAssets = append(releaseAssets, assets.RemoteAsset{
				Name:               a.Name,
				BrowserDownloadURL: a.BrowserDownloadURL,
				Size:               a.Size,
				Digest:             a.Digest,
				ContentType:        a.ContentType,
			})
		}
		out = append(out, assets.RemoteRelease{
			TagName:     r.TagName,
			Name:        r.Name,
			Body:        r.Body,
			PublishedAt: r.PublishedAt,
			Draft:       r.Draft,
			Prerelease:  r.Prerelease,
			Assets:      releaseAssets,
		})
	}

	return out
}
