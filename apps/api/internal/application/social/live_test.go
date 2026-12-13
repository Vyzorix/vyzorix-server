package social_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	appsoc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/social"
	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/social"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/facebook"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

// TestServiceConnectAgainstGraphAPI is opt-in: it stores a real Page connection
// using a real token. It never publishes. Run with FACEBOOK_PAGE_TOKEN and
// FACEBOOK_PAGE_ID set.
func TestServiceConnectAgainstGraphAPI(t *testing.T) {
	token := os.Getenv("FACEBOOK_PAGE_TOKEN")
	pageID := os.Getenv("FACEBOOK_PAGE_ID")
	if token == "" || pageID == "" {
		t.Skip("set FACEBOOK_PAGE_TOKEN and FACEBOOK_PAGE_ID to run the live check")
	}

	store, err := storage.Open(storage.DefaultConfig(filepath.Join(t.TempDir(), "live.db")))
	if err != nil {
		t.Fatalf("open storage: %v", err)
	}
	defer func() { _ = store.Close() }()

	repo := storage.NewSocialRepository(store.DB())
	service := appsoc.NewService(repo, "live-encryption-key", func(tok, pid string) domain.Client {
		return facebook.New(tok, pid)
	}, slog.New(slog.DiscardHandler))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, err := service.Connect(ctx, "org-live", "user-live", appsoc.ConnectionInput{
		PageID:      pageID,
		AccessToken: token,
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if !conn.Connected() {
		t.Fatalf("connection is not usable: %+v", conn)
	}
	if conn.PageID == "" || conn.PageID == pageID {
		t.Logf("publish id %s differs from the global id %s", conn.PageID, pageID)
	}
	t.Logf("connected %s (%s) publishable as %s", conn.PageName, conn.PageID, conn.PageID)

	stored, err := repo.GetConnection(ctx, "org-live")
	if err != nil || stored == nil {
		t.Fatalf("stored connection: %v", err)
	}
	if stored.TokenEnc == token {
		t.Fatal("token was stored in plaintext")
	}
	if err := service.Disconnect(ctx, "org-live"); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
}
