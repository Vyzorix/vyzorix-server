package legal

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

var (
	ErrInvalidKind     = errors.New("unknown legal document kind")
	ErrInvalidDocument = errors.New("version, title and body are required")
	ErrStaleVersion    = errors.New("that version is not the current one")
	// ErrVersionExists is a published version whose text cannot be replaced.
	ErrVersionExists = domain.ErrVersionExists
)

// pendingCacheTTL bounds how long a consent check may reuse an answer. Consent
// changes rarely, and the cache keeps the per-request check off the database.
const pendingCacheTTL = 60 * time.Second

type pendingCacheEntry struct {
	at      time.Time
	pending []domain.Document
}

// Service publishes legal documents and answers what a user still has to accept.
type Service struct {
	repo  domain.Repository
	cache map[string]pendingCacheEntry
	mu    sync.Mutex
}

// NewService creates the service.
func NewService(repo domain.Repository) *Service {
	return &Service{repo: repo, cache: make(map[string]pendingCacheEntry)}
}

// Current returns the document of each kind in effect now.
func (s *Service) Current(ctx context.Context) ([]domain.Document, error) {
	return s.repo.Current(ctx, time.Now().UTC())
}

// History returns every published version, newest effective first.
func (s *Service) History(ctx context.Context, kind string) ([]domain.Document, error) {
	return s.repo.History(ctx, strings.ToLower(strings.TrimSpace(kind)))
}

// Publish appends a version. The version is immutable: the same version with
// different text is refused, because consent rows name only the version.
func (s *Service) Publish(ctx context.Context, doc domain.Document) (domain.Document, error) {
	doc.Kind = strings.ToLower(strings.TrimSpace(doc.Kind))
	if !domain.ValidKind(doc.Kind) {
		return domain.Document{}, ErrInvalidKind
	}

	doc.Version = strings.TrimSpace(doc.Version)
	doc.Title = strings.TrimSpace(doc.Title)
	doc.BodyHTML = domain.SanitizeHTML(doc.BodyHTML)
	doc.BodyMD = strings.TrimSpace(doc.BodyMD)
	if doc.BodyMD == "" && doc.BodyHTML != "" {
		doc.BodyMD = domain.PlainTextFromHTML(doc.BodyHTML)
	}
	if doc.Version == "" || doc.Title == "" || (doc.BodyMD == "" && doc.BodyHTML == "") {
		return domain.Document{}, ErrInvalidDocument
	}

	now := time.Now().UTC().UnixMilli()
	if doc.EffectiveAt == 0 {
		doc.EffectiveAt = now
	}
	doc.UpdatedAt = now
	doc.PublishedAt = now
	doc.ContentHash = domain.DocumentHash(doc)

	published, err := s.repo.Publish(ctx, doc)
	if err != nil {
		return domain.Document{}, err
	}

	s.invalidateAll()

	return published, nil
}

// Pending returns the current documents the user has not accepted. A user who
// has accepted nothing has every published document pending.
func (s *Service) Pending(ctx context.Context, userID string) ([]domain.Document, error) {
	if userID == "" {
		return nil, nil
	}

	s.mu.Lock()
	entry, ok := s.cache[userID]
	s.mu.Unlock()

	if ok && time.Since(entry.at) < pendingCacheTTL {
		return entry.pending, nil
	}

	documents, err := s.Current(ctx)
	if err != nil {
		return nil, err
	}
	accepted, err := s.repo.AcceptedVersions(ctx, userID)
	if err != nil {
		return nil, err
	}

	pending := make([]domain.Document, 0, len(documents))
	for _, doc := range documents {
		if accepted[doc.Kind] != doc.Version {
			pending = append(pending, doc)
		}
	}

	s.mu.Lock()
	s.cache[userID] = pendingCacheEntry{at: time.Now(), pending: pending}
	s.mu.Unlock()

	return pending, nil
}

// Accept records the user's acceptance of the current version of a document.
func (s *Service) Accept(ctx context.Context, userID, kind, version, ipAddress, userAgent string) error {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if !domain.ValidKind(kind) {
		return ErrInvalidKind
	}

	documents, err := s.Current(ctx)
	if err != nil {
		return err
	}

	var current *domain.Document
	for i := range documents {
		if documents[i].Kind == kind {
			current = &documents[i]
			break
		}
	}
	if current == nil || current.Version != strings.TrimSpace(version) {
		return ErrStaleVersion
	}

	contentHash := current.ContentHash
	if contentHash == "" {
		// A version written before hashes existed. The migration backfills, but
		// compute it here as well so an acceptance is never recorded without one.
		contentHash = domain.DocumentHash(*current)
	}
	if err := s.repo.Accept(ctx, userID, kind, current.Version, contentHash, ipAddress, userAgent); err != nil {
		return err
	}

	s.mu.Lock()
	delete(s.cache, userID)
	s.mu.Unlock()

	return nil
}

// AcceptanceStats reports how many active accounts accepted a version, out of
// the active accounts in the deployment.
func (s *Service) AcceptanceStats(ctx context.Context, kind, version string) (accepted, total int64, err error) {
	return s.repo.AcceptanceStats(ctx, kind, version)
}

func (s *Service) invalidateAll() {
	s.mu.Lock()
	s.cache = make(map[string]pendingCacheEntry)
	s.mu.Unlock()
}
