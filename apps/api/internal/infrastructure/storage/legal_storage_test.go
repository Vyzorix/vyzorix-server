package storage

import (
	"context"
	"errors"
	"testing"
	"time"

	legaldomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

func newLegalTestRepo(t *testing.T) (*LegalRepository, *SQLite) {
	t.Helper()

	s, err := Open(DefaultConfig(t.TempDir() + "/legal_test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	return NewLegalRepository(s.DB()), s
}

func TestLegalRepositoryPublishesVersionsAndConsents(t *testing.T) {
	repo, s := newLegalTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	doc := legaldomain.Document{
		Kind:        legaldomain.KindTerms,
		Version:     "1",
		Title:       "Terms",
		BodyMD:      "Use the service lawfully.",
		EffectiveAt: now.Add(-time.Hour).UnixMilli(),
		UpdatedAt:   now.UnixMilli(),
		PublishedAt: now.UnixMilli(),
	}
	doc.ContentHash = legaldomain.DocumentHash(doc)

	if _, err := repo.Publish(ctx, doc); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	current, err := repo.Current(ctx, now)
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if len(current) != 1 || current[0].ContentHash != doc.ContentHash {
		t.Fatalf("expected the published hash on the current document, got %+v", current)
	}

	changed := doc
	changed.BodyMD = "Different words."
	if _, err := repo.Publish(ctx, changed); !errors.Is(err, legaldomain.ErrVersionExists) {
		t.Fatalf("expected ErrVersionExists, got %v", err)
	}

	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO users (id, email, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"u1", "u@example.com", "User", now.UnixMilli(), now.UnixMilli()); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	if err := repo.Accept(ctx, "u1", doc.Kind, doc.Version, doc.ContentHash, "127.0.0.1", "test"); err != nil {
		t.Fatalf("Accept: %v", err)
	}

	var storedHash string
	if err := s.DB().QueryRowContext(ctx,
		`SELECT content_hash FROM user_consents WHERE user_id = ? AND kind = ? AND version = ?`,
		"u1", doc.Kind, doc.Version).Scan(&storedHash); err != nil {
		t.Fatalf("read consent hash: %v", err)
	}
	if storedHash != doc.ContentHash {
		t.Fatalf("consent hash = %q, want %q", storedHash, doc.ContentHash)
	}

	accepted, total, err := repo.AcceptanceStats(ctx, doc.Kind, doc.Version)
	if err != nil {
		t.Fatalf("AcceptanceStats: %v", err)
	}
	if accepted != 1 || total != 1 {
		t.Fatalf("AcceptanceStats = %d/%d, want 1/1", accepted, total)
	}

	history, err := repo.History(ctx, doc.Kind)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history) != 1 || history[0].ContentHash != doc.ContentHash {
		t.Fatalf("expected the version in history with its hash, got %+v", history)
	}
}
