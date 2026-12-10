package migrations

import (
	"database/sql"
	"testing"

	legaldomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
	_ "github.com/mattn/go-sqlite3"
)

func openLegalTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func withTx(t *testing.T, db *sql.DB, fn func(*sql.Tx) error) {
	t.Helper()

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("migration: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func TestBackfillLegalContentHashes(t *testing.T) {
	db := openLegalTestDB(t)
	ctx := t.Context()

	withTx(t, db, migrateLegalDocumentVersions)
	withTx(t, db, migrateUserConsents)

	if _, err := db.ExecContext(ctx, `
INSERT INTO legal_document_versions (kind, version, title, body_md, effective_at, updated_by, updated_at, published_at, content_hash)
VALUES ('terms', '1', 'Terms', 'Body', 1, 'u0', 1, 1, '')`); err != nil {
		t.Fatalf("insert version: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO user_consents (user_id, kind, version, accepted_at, ip_address, user_agent, content_hash)
VALUES ('u1', 'terms', '1', 1, '', '', '')`); err != nil {
		t.Fatalf("insert consent: %v", err)
	}

	withTx(t, db, migrateBackfillLegalContentHashes)

	want := legaldomain.DocumentHash(legaldomain.Document{
		Kind: "terms", Version: "1", Title: "Terms", BodyMD: "Body",
	})

	var versionHash, consentHash string
	if err := db.QueryRowContext(ctx,
		`SELECT content_hash FROM legal_document_versions WHERE kind = 'terms' AND version = '1'`).Scan(&versionHash); err != nil {
		t.Fatalf("read version hash: %v", err)
	}
	if err := db.QueryRowContext(ctx,
		`SELECT content_hash FROM user_consents WHERE user_id = 'u1' AND kind = 'terms' AND version = '1'`).Scan(&consentHash); err != nil {
		t.Fatalf("read consent hash: %v", err)
	}

	if versionHash != want || consentHash != want {
		t.Fatalf("hashes = %q / %q, want %q", versionHash, consentHash, want)
	}
}

func TestAddContentHashColumnsIsIdempotent(t *testing.T) {
	db := openLegalTestDB(t)
	ctx := t.Context()

	withTx(t, db, migrateLegalDocumentVersions)
	withTx(t, db, migrateUserConsents)
	withTx(t, db, migrateAddLegalVersionContentHash)
	withTx(t, db, migrateAddUserConsentContentHash)

	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('legal_document_versions') WHERE name = 'content_hash'`).Scan(&count); err != nil {
		t.Fatalf("version column: %v", err)
	}
	if count != 1 {
		t.Fatalf("version content_hash columns = %d, want 1", count)
	}
}
