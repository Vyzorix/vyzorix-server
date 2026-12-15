// Code in this file owns the legal documents and the consent records.

package migrations

import (
	"context"
	"database/sql"

	legaldomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

// migrateLegalDocuments creates the legacy one-row-per-kind table. New
// deployments keep it only for the copy step below; the versioned table is the
// source of truth and preserves every published text.
func migrateLegalDocuments(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS legal_documents (
			kind         TEXT PRIMARY KEY,
			version      TEXT NOT NULL,
			title        TEXT NOT NULL,
			body_md      TEXT NOT NULL,
			effective_at INTEGER NOT NULL,
			updated_by   TEXT NOT NULL DEFAULT '',
			updated_at   INTEGER NOT NULL
		)`)

	return err
}

// migrateLegalDocumentVersions creates the append-only table of published
// documents. A version's text never changes: the consent rows name only the
// version, so keeping the text is what lets an administrator show what a person
// actually agreed to.
func migrateLegalDocumentVersions(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
CREATE TABLE IF NOT EXISTS legal_document_versions (
kind         TEXT NOT NULL,
version      TEXT NOT NULL,
title        TEXT NOT NULL,
body_md      TEXT NOT NULL,
body_html    TEXT NOT NULL DEFAULT '',
effective_at INTEGER NOT NULL,
updated_by   TEXT NOT NULL DEFAULT '',
updated_at   INTEGER NOT NULL,
published_at INTEGER NOT NULL,
content_hash TEXT NOT NULL DEFAULT '',

PRIMARY KEY (kind, version)
)`)

	return err
}

// migrateCopyLegalDocumentsToVersions moves rows from the legacy table into the
// versioned one. INSERT OR IGNORE makes it safe to run after a partial upgrade.
func migrateCopyLegalDocumentsToVersions(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
INSERT OR IGNORE INTO legal_document_versions
(kind, version, title, body_md, effective_at, updated_by, updated_at, published_at)
SELECT kind, version, title, body_md, effective_at, updated_by, updated_at, updated_at
FROM legal_documents`)

	return err
}

// migrateAddLegalVersionContentHash adds the hash column to a database created
// before hashes existed. A fresh database already has it from the CREATE.
func migrateAddLegalVersionContentHash(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`ALTER TABLE legal_document_versions ADD COLUMN content_hash TEXT NOT NULL DEFAULT ''`)
	if err != nil && !isColumnExistsError(err) {
		return err
	}

	return nil
}

func migrateAddUserConsentContentHash(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`ALTER TABLE user_consents ADD COLUMN content_hash TEXT NOT NULL DEFAULT ''`)
	if err != nil && !isColumnExistsError(err) {
		return err
	}

	return nil
}

// migrateAddLegalVersionBodyHTML adds the HTML column to a database created
// before documents carried rendered HTML. A fresh database already has it.
func migrateAddLegalVersionBodyHTML(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`ALTER TABLE legal_document_versions ADD COLUMN body_html TEXT NOT NULL DEFAULT ''`)
	if err != nil && !isColumnExistsError(err) {
		return err
	}

	return nil
}

// migrateBackfillLegalContentHashes fills the hash for rows written before the
// column existed, then copies the version hash onto the consent rows that name
// the same (kind, version).
func migrateBackfillLegalContentHashes(tx *sql.Tx) error {
	ctx := context.Background()

	type version struct {
		kind, version, title, body string
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT kind, version, title, body_md FROM legal_document_versions WHERE content_hash = ''`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	var pending []version
	for rows.Next() {
		var item version
		if scanErr := rows.Scan(&item.kind, &item.version, &item.title, &item.body); scanErr != nil {
			return scanErr
		}
		pending = append(pending, item)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return rowsErr
	}

	for _, item := range pending {
		hash := legaldomain.DocumentHash(legaldomain.Document{
			Kind: item.kind, Version: item.version, Title: item.title, BodyMD: item.body,
		})
		if _, execErr := tx.ExecContext(ctx,
			`UPDATE legal_document_versions SET content_hash = ? WHERE kind = ? AND version = ?`,
			hash, item.kind, item.version); execErr != nil {
			return execErr
		}
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE user_consents
		SET content_hash = COALESCE((
			SELECT v.content_hash FROM legal_document_versions v
			WHERE v.kind = user_consents.kind AND v.version = user_consents.version
		), '')
		WHERE content_hash = ''`)

	return err
}

// migrateUserConsents creates the append-only record of what each person
// accepted and when. The primary key is (user, kind, version), so re-accepting
// the same version is idempotent and a new version adds a row.
func migrateUserConsents(tx *sql.Tx) error {
	ctx := context.Background()

	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS user_consents (
			user_id     TEXT NOT NULL,
			kind        TEXT NOT NULL,
			version     TEXT NOT NULL,
			accepted_at INTEGER NOT NULL,
			ip_address  TEXT NOT NULL DEFAULT '',
			user_agent  TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '',

			PRIMARY KEY (user_id, kind, version),

			CONSTRAINT fk_user_consents_user
				FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_user_consents_user
			ON user_consents(user_id)`)

	return err
}

// migrateUserConsentArchive keeps a consent record after the account row is
// deleted, when an organisation asks for it. The live table cascades with the
// user; this table has no foreign key, so it is the proof that survives.
func migrateUserConsentArchive(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
                CREATE TABLE IF NOT EXISTS user_consent_archive (
                        id           TEXT PRIMARY KEY,
                        user_id      TEXT NOT NULL,
                        org_id       TEXT NOT NULL DEFAULT '',
                        kind         TEXT NOT NULL,
                        version      TEXT NOT NULL,
                        accepted_at  INTEGER NOT NULL,
                        content_hash TEXT NOT NULL DEFAULT '',
                        archived_at  INTEGER NOT NULL
                )`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(context.Background(), `
                CREATE INDEX IF NOT EXISTS idx_user_consent_archive_user
                        ON user_consent_archive(user_id)`)

	return err
}

// groupLegal is the legal-document and consent schema.
var groupLegal = Group{
	Name: "legal",
	Steps: []Step{
		{ID: "create_legal_documents_table", Apply: migrateLegalDocuments},
		{ID: "create_user_consents_table", Apply: migrateUserConsents},
		{ID: "create_legal_document_versions", Apply: migrateLegalDocumentVersions},
		{ID: "copy_legal_documents_to_versions", Apply: migrateCopyLegalDocumentsToVersions},
		{ID: "add_legal_version_content_hash", Apply: migrateAddLegalVersionContentHash},
		{ID: "add_legal_version_body_html", Apply: migrateAddLegalVersionBodyHTML},
		{ID: "add_user_consent_content_hash", Apply: migrateAddUserConsentContentHash},
		{ID: "backfill_legal_content_hashes", Apply: migrateBackfillLegalContentHashes},
		{ID: "user_consent_archive", Apply: migrateUserConsentArchive},
	},
}
