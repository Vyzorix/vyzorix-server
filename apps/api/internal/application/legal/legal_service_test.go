package legal

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

type fakeRepo struct {
	versions []domain.Document
	accepted map[string]map[string]string
	accepts  []string
}

func (r *fakeRepo) Current(_ context.Context, at time.Time) ([]domain.Document, error) {
	latest := map[string]domain.Document{}
	for _, doc := range r.versions {
		if doc.EffectiveAt > at.UnixMilli() {
			continue
		}
		current, ok := latest[doc.Kind]
		if !ok || doc.EffectiveAt >= current.EffectiveAt {
			latest[doc.Kind] = doc
		}
	}

	kinds := make([]string, 0, len(latest))
	for kind := range latest {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)

	out := make([]domain.Document, 0, len(kinds))
	for _, kind := range kinds {
		out = append(out, latest[kind])
	}

	return out, nil
}

func (r *fakeRepo) Publish(_ context.Context, doc domain.Document) (domain.Document, error) {
	for _, existing := range r.versions {
		if existing.Kind != doc.Kind || existing.Version != doc.Version {
			continue
		}
		if existing.Title == doc.Title && existing.BodyMD == doc.BodyMD && existing.EffectiveAt == doc.EffectiveAt {
			return existing, nil
		}

		return domain.Document{}, domain.ErrVersionExists
	}
	r.versions = append(r.versions, doc)

	return doc, nil
}

func (r *fakeRepo) History(_ context.Context, kind string) ([]domain.Document, error) {
	out := make([]domain.Document, 0, len(r.versions))
	for _, doc := range r.versions {
		if kind == "" || doc.Kind == kind {
			out = append(out, doc)
		}
	}

	return out, nil
}

func (r *fakeRepo) AcceptedVersions(_ context.Context, userID string) (map[string]string, error) {
	if r.accepted == nil {
		return map[string]string{}, nil
	}

	return r.accepted[userID], nil
}

func (r *fakeRepo) Accept(_ context.Context, userID, kind, version, contentHash, _, _ string) error {
	if r.accepted == nil {
		r.accepted = map[string]map[string]string{}
	}
	if r.accepted[userID] == nil {
		r.accepted[userID] = map[string]string{}
	}
	r.accepted[userID][kind] = version
	r.accepts = append(r.accepts, kind+"@"+version+"@"+contentHash)

	return nil
}

func (r *fakeRepo) AcceptanceStats(_ context.Context, kind, version string) (int64, int64, error) {
	var accepted int64
	for _, value := range r.accepted {
		if value[kind] == version {
			accepted++
		}
	}

	return accepted, int64(len(r.accepted)), nil
}

func TestPublishAppendsVersions(t *testing.T) {
	repo := &fakeRepo{}
	service := NewService(repo)

	published, err := service.Publish(context.Background(), domain.Document{
		Kind: " TERMS ", Version: " 1 ", Title: "Terms", BodyMD: "Body",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if published.Kind != domain.KindTerms || published.Version != "1" {
		t.Fatalf("expected normalized document, got %+v", published)
	}
	if published.EffectiveAt == 0 || published.UpdatedAt == 0 || published.PublishedAt == 0 {
		t.Fatal("expected timestamps to be filled in")
	}
	if published.ContentHash == "" || published.ContentHash != domain.DocumentHash(published) {
		t.Fatalf("expected a content hash for the published text, got %q", published.ContentHash)
	}

	if _, err := service.Publish(context.Background(), domain.Document{
		Kind: domain.KindTerms, Version: "2", Title: "Terms v2", BodyMD: "Body 2",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	current, err := service.Current(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(current) != 1 || current[0].Version != "2" {
		t.Fatalf("expected one current document at version 2, got %+v", current)
	}

	history, err := service.History(context.Background(), domain.KindTerms)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("expected both versions retained, got %+v", history)
	}
}

func TestPublishRefusesChangedTextUnderTheSameVersion(t *testing.T) {
	service := NewService(&fakeRepo{})

	if _, err := service.Publish(context.Background(), domain.Document{
		Kind: domain.KindTerms, Version: "1", Title: "Terms", BodyMD: "First text",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := service.Publish(context.Background(), domain.Document{
		Kind: domain.KindTerms, Version: "1", Title: "Terms", BodyMD: "Different text",
	}); !errors.Is(err, ErrVersionExists) {
		t.Fatalf("expected ErrVersionExists, got %v", err)
	}

	// Identical content is an idempotent no-op.
	if _, err := service.Publish(context.Background(), domain.Document{
		Kind: domain.KindTerms, Version: "1", Title: "Terms", BodyMD: "First text",
	}); err != nil {
		t.Fatalf("replaying identical content must succeed: %v", err)
	}
}

func TestCurrentHonoursEffectiveAt(t *testing.T) {
	future := time.Now().Add(24 * time.Hour).UTC().UnixMilli()
	repo := &fakeRepo{
		versions: []domain.Document{
			{Kind: domain.KindTerms, Version: "1", Title: "Terms", BodyMD: "old", EffectiveAt: 1},
			{Kind: domain.KindTerms, Version: "2", Title: "Terms", BodyMD: "new", EffectiveAt: future},
		},
	}
	service := NewService(repo)

	current, err := service.Current(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(current) != 1 || current[0].Version != "1" {
		t.Fatalf("a scheduled version must not be current yet, got %+v", current)
	}

	pending, err := service.Pending(context.Background(), "u1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pending) != 1 || pending[0].Version != "1" {
		t.Fatalf("pending must use the version in effect, got %+v", pending)
	}
}

func TestPublishRejectsBadInput(t *testing.T) {
	service := NewService(&fakeRepo{})

	if _, err := service.Publish(context.Background(), domain.Document{
		Kind: "cookie", Version: "1", Title: "x", BodyMD: "y",
	}); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("expected ErrInvalidKind, got %v", err)
	}

	if _, err := service.Publish(context.Background(), domain.Document{
		Kind: domain.KindPrivacy, Version: "", Title: "x", BodyMD: "y",
	}); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
}

func TestPendingExcludesAcceptedVersions(t *testing.T) {
	repo := &fakeRepo{
		versions: []domain.Document{
			{Kind: domain.KindTerms, Version: "2", Title: "Terms", BodyMD: "...", EffectiveAt: 1},
			{Kind: domain.KindPrivacy, Version: "1", Title: "Privacy", BodyMD: "...", EffectiveAt: 1},
		},
		accepted: map[string]map[string]string{
			"u1": {domain.KindTerms: "2"},
		},
	}
	service := NewService(repo)

	pending, err := service.Pending(context.Background(), "u1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pending) != 1 || pending[0].Kind != domain.KindPrivacy {
		t.Fatalf("expected only privacy pending, got %+v", pending)
	}

	none, err := service.Pending(context.Background(), "u2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(none) != 2 {
		t.Fatalf("a user with no consents must have every document pending, got %+v", none)
	}
}

func TestAcceptRejectsStaleVersion(t *testing.T) {
	repo := &fakeRepo{
		versions: []domain.Document{
			{Kind: domain.KindTerms, Version: "2", Title: "Terms", BodyMD: "...", EffectiveAt: 1},
		},
	}
	service := NewService(repo)

	if err := service.Accept(context.Background(), "u1", domain.KindTerms, "1", "", ""); !errors.Is(err, ErrStaleVersion) {
		t.Fatalf("expected ErrStaleVersion, got %v", err)
	}
	if len(repo.accepts) != 0 {
		t.Fatal("a stale acceptance must not be recorded")
	}
}

func TestAcceptRecordsAndClearsCache(t *testing.T) {
	repo := &fakeRepo{
		versions: []domain.Document{
			{Kind: domain.KindTerms, Version: "2", Title: "Terms", BodyMD: "...", EffectiveAt: 1},
		},
	}
	service := NewService(repo)

	pending, err := service.Pending(context.Background(), "u1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("expected one pending document, got %+v", pending)
	}

	if err := service.Accept(context.Background(), "u1", domain.KindTerms, "2", "127.0.0.1", "test"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expectedHash := domain.DocumentHash(domain.Document{
		Kind: domain.KindTerms, Version: "2", Title: "Terms", BodyMD: "...",
	})
	if len(repo.accepts) != 1 || !strings.HasSuffix(repo.accepts[0], "@"+expectedHash) {
		t.Fatalf("expected the acceptance to record the content hash, got %v", repo.accepts)
	}

	pending, err = service.Pending(context.Background(), "u1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("expected no pending documents after accepting, got %+v", pending)
	}
}
