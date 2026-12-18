package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// TestSessionRepository_FindWithUser exercises the single-query hot path against
// a real migrated database: it must return the session, its owning user and the
// revocation flag, and map fields the same way FindByID / UserRepository do.
func TestSessionRepository_FindWithUser(t *testing.T) {
	s, err := Open(DefaultConfig(filepath.Join(t.TempDir(), "test.db")))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	db := s.DB()
	ctx := context.Background()
	now := time.Now().UnixMilli()

	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, email, name, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		"u1", "u1@example.com", "User One", "", now, now); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO auth_sessions (id, user_id, token_hash, expires_at, created_at, ip_address, user_agent, device_fingerprint) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"s1", "u1", "hash1", now+3_600_000, now, "203.0.113.9", "UA-1", "fp1"); err != nil {
		t.Fatalf("insert session: %v", err)
	}

	repo := NewSessionRepository(db)

	sess, usr, revoked, err := repo.FindWithUser(ctx, "s1")
	if err != nil {
		t.Fatalf("FindWithUser: %v", err)
	}
	if sess.ID != "s1" || sess.UserID != "u1" || sess.DeviceFingerprint != "fp1" || sess.IPAddress != "203.0.113.9" {
		t.Fatalf("session mapping wrong: %+v", sess)
	}
	if usr.ID != "u1" || usr.Email != "u1@example.com" || usr.Name != "User One" {
		t.Fatalf("user mapping wrong: %+v", usr)
	}
	if revoked {
		t.Fatal("expected session not revoked")
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO session_revocations (session_id, revoked_at) VALUES (?, ?)`, "s1", now); err != nil {
		t.Fatalf("insert revocation: %v", err)
	}
	if _, _, revoked, err = repo.FindWithUser(ctx, "s1"); err != nil {
		t.Fatalf("FindWithUser after revoke: %v", err)
	}
	if !revoked {
		t.Fatal("expected session revoked")
	}

	if _, _, _, err := repo.FindWithUser(ctx, "missing"); err == nil {
		t.Fatal("expected an error for a missing session")
	}
}
