package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestUserResolveHandle(t *testing.T) {
	s, err := Open(DefaultConfig(filepath.Join(t.TempDir(), "handle.db")))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	db := s.DB()
	now := time.Now().UnixMilli()
	if _, err := db.ExecContext(context.Background(),
		`INSERT INTO users (id, email, name, created_at, updated_at, handle) VALUES (?, ?, ?, ?, ?, ?)`,
		"u1", "alice@example.com", "Alice", now, now, "alice"); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	repo := NewUserRepository(db)
	ctx := context.Background()

	if id, ok, err := repo.ResolveHandle(ctx, "alice"); err != nil || !ok || id != "u1" {
		t.Fatalf("ResolveHandle(alice) = %q,%v,%v", id, ok, err)
	}
	if id, ok, _ := repo.ResolveHandle(ctx, "  Alice "); !ok || id != "u1" {
		t.Fatalf("ResolveHandle should be case/space-insensitive, got %q,%v", id, ok)
	}
	if _, ok, _ := repo.ResolveHandle(ctx, "bob"); ok {
		t.Fatal("unknown handle must not resolve")
	}
	if _, ok, _ := repo.ResolveHandle(ctx, ""); ok {
		t.Fatal("empty handle must not resolve")
	}

	if _, err := db.ExecContext(ctx, `UPDATE users SET disabled_at = ? WHERE id = 'u1'`, now); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	if _, ok, _ := repo.ResolveHandle(ctx, "alice"); ok {
		t.Fatal("a disabled user's handle must not resolve")
	}
}
