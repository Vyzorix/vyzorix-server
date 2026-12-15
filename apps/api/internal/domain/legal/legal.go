// Package legal owns the terms and privacy documents and the record of who
// accepted which version. It is deliberately separate from the analytics
// consent banner, which is a browser preference, not a legal agreement.
package legal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"
)

// Document kinds. The set is exhaustive: a new kind is a deliberate addition,
// not a free-form string.
const (
	KindTerms    = "terms"
	KindPrivacy  = "privacy"
	KindCookies  = "cookies"
	KindSecurity = "security"
)

// ErrVersionExists means the version is already published with different text.
// Versions are immutable: changing the text under an old version would let
// accounts that already accepted that version keep their acceptance for words
// they never saw.
var ErrVersionExists = errors.New("that version is already published with different text; publish a new version")

// ValidKind reports whether kind is a document this deployment stores.
func ValidKind(kind string) bool {
	switch kind {
	case KindTerms, KindPrivacy, KindCookies, KindSecurity:
		return true
	default:
		return false
	}
}

// Document is one published version of a legal document. The table is
// append-only; a kind's current document is the latest version whose
// EffectiveAt has passed.
type Document struct {
	Kind        string
	Version     string
	Title       string
	BodyMD      string
	BodyHTML    string
	UpdatedBy   string
	ContentHash string
	EffectiveAt int64
	UpdatedAt   int64
	PublishedAt int64
}

// DocumentHash returns the content hash for a document version. The parts are
// length-prefixed so ("ab","c") and ("a","bc") cannot collide.
func DocumentHash(doc Document) string {
	h := sha256.New()
	for _, part := range []string{doc.Kind, doc.Version, doc.Title, doc.BodyMD} {
		prefix := strconv.Itoa(len(part)) + ":"
		_, _ = h.Write([]byte(prefix))
		_, _ = h.Write([]byte(part))
	}

	return hex.EncodeToString(h.Sum(nil))
}

// Repository is the persistence boundary for legal documents and consents.
type Repository interface {
	// Current returns the document of each kind in effect at at.
	Current(ctx context.Context, at time.Time) ([]Document, error)
	// Publish appends a version. It returns ErrVersionExists when the same
	// version already exists with different content, and is a no-op when the
	// content is identical.
	Publish(ctx context.Context, doc Document) (Document, error)
	// History returns every version, newest effective first. An empty kind
	// returns every kind.
	History(ctx context.Context, kind string) ([]Document, error)
	// AcceptedVersions returns the latest accepted version per kind for a user.
	AcceptedVersions(ctx context.Context, userID string) (map[string]string, error)
	// Accept records that a user accepted a version, with the hash of the exact
	// text they saw.
	Accept(ctx context.Context, userID, kind, version, contentHash, ipAddress, userAgent string) error
	// AcceptanceStats returns how many active accounts accepted the version and
	// how many active accounts exist.
	AcceptanceStats(ctx context.Context, kind, version string) (accepted, total int64, err error)
}

// ConsentRecord is one accepted document version, for a compliance read. It is a
// projection of user_consents joined to the membership that scopes it.
type ConsentRecord struct {
	AcceptedAt  time.Time
	UserID      string
	Kind        string
	Version     string
	ContentHash string
}

// DSAR statuses. A request is pending until an administrator fulfils or rejects
// it; the bundle is produced at fulfilment, so a pending request holds no data.
const (
	DSARPending   = "pending"
	DSARFulfilled = "fulfilled"
	DSARRejected  = "rejected"
)

// DSARRequest is one data-subject access request.
type DSARRequest struct {
	RequestedAt time.Time
	ProcessedAt *time.Time
	DueAt       *time.Time
	ID          string
	OrgID       string
	UserID      string
	Reason      string
	Status      string
	RequestedBy string
	ProcessedBy string
	Resolution  string
}
