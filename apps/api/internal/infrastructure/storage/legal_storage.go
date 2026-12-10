package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

// LegalRepository stores the published legal document versions and the consent
// records.
type LegalRepository struct {
	db *sql.DB
}

// NewLegalRepository creates the repository.
func NewLegalRepository(db *sql.DB) *LegalRepository {
	return &LegalRepository{db: db}
}

// Current returns the document of each kind in effect at at: the latest version
// whose effective_at has passed, with published_at breaking ties.
func (r *LegalRepository) Current(ctx context.Context, at time.Time) ([]legal.Document, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT v.kind, v.version, v.title, v.body_md, v.body_html, v.effective_at, v.updated_by, v.updated_at, v.published_at, v.content_hash
FROM legal_document_versions v
WHERE v.effective_at <= ?
  AND NOT EXISTS (
SELECT 1 FROM legal_document_versions newer
WHERE newer.kind = v.kind
  AND newer.effective_at <= ?
  AND (newer.effective_at > v.effective_at
       OR (newer.effective_at = v.effective_at AND newer.published_at > v.published_at))
  )
ORDER BY v.kind`, at.UnixMilli(), at.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	documents := make([]legal.Document, 0, 2)
	for rows.Next() {
		var doc legal.Document
		if err := rows.Scan(&doc.Kind, &doc.Version, &doc.Title, &doc.BodyMD, &doc.BodyHTML, &doc.EffectiveAt, &doc.UpdatedBy, &doc.UpdatedAt, &doc.PublishedAt, &doc.ContentHash); err != nil {
			return nil, err
		}
		documents = append(documents, doc)
	}

	return documents, rows.Err()
}

// Publish appends a version. Republishing identical content is a no-op; the
// same version with different text is refused, because the acceptance rows name
// only the version and would otherwise claim consent to words nobody saw.
func (r *LegalRepository) Publish(ctx context.Context, doc legal.Document) (legal.Document, error) {
	if doc.ContentHash == "" {
		doc.ContentHash = legal.DocumentHash(doc)
	}

	var existing legal.Document
	err := r.db.QueryRowContext(ctx, `
SELECT kind, version, title, body_md, body_html, effective_at, updated_by, updated_at, published_at, content_hash
FROM legal_document_versions
WHERE kind = ? AND version = ?`, doc.Kind, doc.Version).
		Scan(&existing.Kind, &existing.Version, &existing.Title, &existing.BodyMD, &existing.BodyHTML, &existing.EffectiveAt, &existing.UpdatedBy, &existing.UpdatedAt, &existing.PublishedAt, &existing.ContentHash)
	switch {
	case err == nil:
		if existing.Title == doc.Title && existing.BodyMD == doc.BodyMD && existing.BodyHTML == doc.BodyHTML && existing.EffectiveAt == doc.EffectiveAt {
			return existing, nil
		}

		return legal.Document{}, legal.ErrVersionExists
	case errors.Is(err, sql.ErrNoRows):
	default:
		return legal.Document{}, err
	}

	_, err = r.db.ExecContext(ctx, `
INSERT INTO legal_document_versions (kind, version, title, body_md, body_html, effective_at, updated_by, updated_at, published_at, content_hash)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		doc.Kind, doc.Version, doc.Title, doc.BodyMD, doc.BodyHTML, doc.EffectiveAt, doc.UpdatedBy, doc.UpdatedAt, doc.PublishedAt, doc.ContentHash)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") || strings.Contains(err.Error(), "unique constraint") {
			return legal.Document{}, legal.ErrVersionExists
		}

		return legal.Document{}, err
	}

	return doc, nil
}

// History returns every published version, newest effective first. An empty
// kind returns every kind.
func (r *LegalRepository) History(ctx context.Context, kind string) ([]legal.Document, error) {
	query := `
SELECT kind, version, title, body_md, body_html, effective_at, updated_by, updated_at, published_at, content_hash
FROM legal_document_versions`
	args := make([]any, 0, 1)
	if kind != "" {
		query += " WHERE kind = ?"
		args = append(args, kind)
	}
	query += " ORDER BY kind, effective_at DESC, published_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	documents := make([]legal.Document, 0, 4)
	for rows.Next() {
		var doc legal.Document
		if err := rows.Scan(&doc.Kind, &doc.Version, &doc.Title, &doc.BodyMD, &doc.BodyHTML, &doc.EffectiveAt, &doc.UpdatedBy, &doc.UpdatedAt, &doc.PublishedAt, &doc.ContentHash); err != nil {
			return nil, err
		}
		documents = append(documents, doc)
	}

	return documents, rows.Err()
}

// AcceptedVersions returns the latest accepted version per kind. Rows are read
// oldest first so a later acceptance of the same kind overwrites the earlier one.
func (r *LegalRepository) AcceptedVersions(ctx context.Context, userID string) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT kind, version
FROM user_consents
WHERE user_id = ?
ORDER BY accepted_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	accepted := make(map[string]string, 2)
	for rows.Next() {
		var kind, version string
		if err := rows.Scan(&kind, &version); err != nil {
			return nil, err
		}
		accepted[kind] = version
	}

	return accepted, rows.Err()
}

// Accept records a consent. Re-accepting the same version is a no-op.
func (r *LegalRepository) Accept(ctx context.Context, userID, kind, version, contentHash, ipAddress, userAgent string) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO user_consents (user_id, kind, version, content_hash, accepted_at, ip_address, user_agent)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(user_id, kind, version) DO NOTHING`,
		userID, kind, version, contentHash, time.Now().UTC().UnixMilli(), ipAddress, userAgent)

	return err
}

// AcceptanceStats returns the number of active accounts that accepted the
// version, and the number of active accounts in the deployment.
func (r *LegalRepository) AcceptanceStats(ctx context.Context, kind, version string) (accepted, total int64, err error) {
	err = r.db.QueryRowContext(ctx, `
SELECT
(SELECT COUNT(*) FROM user_consents WHERE kind = ? AND version = ?),
(SELECT COUNT(*) FROM users WHERE disabled_at IS NULL)`, kind, version).
		Scan(&accepted, &total)

	return accepted, total, err
}
