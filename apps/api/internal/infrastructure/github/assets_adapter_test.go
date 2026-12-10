package github

import (
	"context"
	"os"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/assets"
)

func TestLiveReleases(t *testing.T) {
	if os.Getenv("VYZORIX_LIVE_ASSETS") == "" {
		t.Skip("set VYZORIX_LIVE_ASSETS=1 to read the live release repo")
	}

	client := NewClient("VinnsEdesigner", "gz-_ASSETS", "")
	releases, err := assets.NewService(NewAssetsFetcher(client)).List(context.Background())
	if err != nil {
		t.Fatalf("live release read: %v", err)
	}
	if len(releases) == 0 {
		t.Fatal("the live release repo returned no releases")
	}
}
