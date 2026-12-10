// Command seedlegal publishes the repository's HTML legal documents into a
// database. It is intended to run after the schema migration:
//
//	go run ./cmd/migrate --url "$TURSO_DB_URL" --token "$TURSO_Vyzorix_main_TOKEN"
//	go run ./cmd/seedlegal --url "$TURSO_DB_URL" --token "$TURSO_Vyzorix_main_TOKEN"
//
// Locally it uses DATABASE_URL, so the same documents can be seeded into the
// development database.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	applegal "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/legal"
	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

var documents = []struct {
	kind  string
	title string
	file  string
}{
	{kind: domain.KindTerms, title: "Terms of Service", file: "terms.html"},
	{kind: domain.KindPrivacy, title: "Privacy Policy", file: "privacy.html"},
	{kind: domain.KindCookies, title: "Cookie Policy", file: "cookies.html"},
	{kind: domain.KindSecurity, title: "Security overview", file: "security.html"},
}

func main() {
	var (
		url     = flag.String("url", "", "libsql:// URL (default: $TURSO_DB_URL)")
		token   = flag.String("token", "", "auth token for --url (default: $TURSO_DB_URL_TOKEN)")
		path    = flag.String("path", "", "local database file (default: $DATABASE_URL)")
		dir     = flag.String("dir", "legal-docs", "directory holding terms.html, privacy.html, cookies.html and security.html")
		version = flag.String("version", time.Now().UTC().Format("2006-01-02"), "immutable document version to publish")
	)
	flag.Parse()

	cfg, target, err := config(*url, *token, *path)
	if err != nil {
		fail(err)
	}

	db, err := storage.Open(cfg)
	if err != nil {
		fail(err)
	}
	defer func() { _ = db.Close() }()

	service := applegal.NewService(storage.NewLegalRepository(db.DB()))
	now := time.Now().UTC().UnixMilli()

	fmt.Printf("target: %s\nversion: %s\n", target, *version)
	for _, entry := range documents {
		body, err := os.ReadFile(filepath.Join(*dir, entry.file))
		if err != nil {
			fail(fmt.Errorf("read %s: %w", entry.file, err))
		}

		published, err := service.Publish(context.Background(), domain.Document{
			Kind:        entry.kind,
			Version:     *version,
			Title:       entry.title,
			BodyHTML:    string(body),
			EffectiveAt: now,
		})
		if err != nil {
			fail(fmt.Errorf("publish %s: %w", entry.kind, err))
		}

		fmt.Printf("  %-9s v%s  %d bytes html, %d bytes text\n", published.Kind, published.Version, len(published.BodyHTML), len(published.BodyMD))
	}
}

func config(url, token, path string) (*storage.Config, string, error) {
	if url != "" && path != "" {
		return nil, "", fmt.Errorf("pass --url or --path, not both")
	}
	if path == "" && url == "" {
		url = os.Getenv("TURSO_DB_URL")
	}
	if url != "" {
		if token == "" {
			token = os.Getenv("TURSO_DB_URL_TOKEN")
		}
		if token == "" {
			return nil, "", fmt.Errorf("--url needs --token or $TURSO_DB_URL_TOKEN")
		}

		return storage.DefaultTursoConfig(url, token), redact(url), nil
	}
	if path == "" {
		path = os.Getenv("DATABASE_URL")
	}
	if path == "" {
		return nil, "", fmt.Errorf("no target: pass --path or --url, or set DATABASE_URL")
	}

	return storage.DefaultConfig(path), path, nil
}

func redact(url string) string {
	host := strings.TrimPrefix(strings.TrimPrefix(url, "libsql://"), "https://")
	if i := strings.IndexAny(host, "/?"); i >= 0 {
		host = host[:i]
	}

	return "libsql://" + host
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
