package facebook_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/facebook"
)

// TestClientVerifyAgainstGraphAPI is opt-in: it calls the real Graph API with a
// Page token. Run it with FACEBOOK_PAGE_TOKEN and FACEBOOK_PAGE_ID set.
func TestClientVerifyAgainstGraphAPI(t *testing.T) {
	token := os.Getenv("FACEBOOK_PAGE_TOKEN")
	pageID := os.Getenv("FACEBOOK_PAGE_ID")
	if token == "" || pageID == "" {
		t.Skip("set FACEBOOK_PAGE_TOKEN and FACEBOOK_PAGE_ID to run the live check")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	info, err := facebook.New(token, pageID).Verify(ctx)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if info.ID != pageID {
		t.Fatalf("expected page %s, got %s", pageID, info.ID)
	}
	if info.Name == "" {
		t.Fatal("Graph API returned no page name")
	}
	t.Logf("verified page %s (%s)", info.Name, info.ID)

	publishID, publishToken, err := facebook.New(token, pageID).ResolvePage(ctx)
	if err != nil {
		t.Fatalf("resolve page: %v", err)
	}
	if publishID == "" || publishToken == "" {
		t.Fatal("resolve page returned no publish id or token")
	}
	t.Logf("publishable page %s", publishID)
}
