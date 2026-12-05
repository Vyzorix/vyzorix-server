package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/idempotency"
)

// TestIdempotencyCreateAcceptsEmptyBody is the regression guard for a 204/304
// response: the body is a nil slice, which database/sql would bind as NULL and
// the NOT NULL response_body column would reject.
func TestIdempotencyCreateAcceptsEmptyBody(t *testing.T) {
	s, err := Open(DefaultConfig(filepath.Join(t.TempDir(), "idem.db")))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()

	repo := NewIdempotencyRepository(s.DB())
	now := time.Now()
	record := &idempotency.IdempotencyRecord{
		ID:           "idem-1",
		Method:       "POST",
		Path:         "/v1/devices",
		Hash:         "hash-1",
		StatusCode:   204,
		ResponseBody: nil,
		CreatedAt:    now,
		ExpiresAt:    now.Add(time.Hour),
		ContentType:  "",
	}

	if err := repo.Create(context.Background(), record); err != nil {
		t.Fatalf("Create with nil body: %v", err)
	}

	got, err := repo.Get(context.Background(), "idem-1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.ResponseBody) != 0 {
		t.Fatalf("response body = %q, want empty", got.ResponseBody)
	}
}
