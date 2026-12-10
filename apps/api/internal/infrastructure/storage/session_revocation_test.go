package storage

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// newSessionRevocationDB opens an in-memory database with just the revocation table
// the repository writes to.
func newSessionRevocationDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`CREATE TABLE session_revocations (
		session_id TEXT PRIMARY KEY,
		revoked_at INTEGER NOT NULL,
		reason TEXT NOT NULL)`); err != nil {
		t.Fatalf("schema: %v", err)
	}

	return db
}

// TestAddSessionRevocationIsIdempotent is the guard on a 500 that hit a perfectly
// normal login: a password change revokes every session, and the next login then
// evicts the oldest one to stay under the concurrent limit — the same session,
// revoked twice. The second insert violated the primary key and the login failed.
func TestAddSessionRevocationIsIdempotent(t *testing.T) {
	db := newSessionRevocationDB(t)
	defer db.Close()

	repo := NewSessionRepository(db)
	ctx := context.Background()

	if err := repo.AddSessionRevocation(ctx, "session-1", "operator_logout"); err != nil {
		t.Fatalf("first revocation: %v", err)
	}
	if err := repo.AddSessionRevocation(ctx, "session-1", "max_sessions_reached"); err != nil {
		t.Fatalf("a second revocation of the same session must not fail: %v", err)
	}

	revoked, err := repo.IsSessionRevoked(ctx, "session-1")
	if err != nil {
		t.Fatalf("is revoked: %v", err)
	}
	if !revoked {
		t.Fatal("the session must still read as revoked")
	}
}
