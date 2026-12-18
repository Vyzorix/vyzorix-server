package audit

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func newExportRequestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE TABLE audit_export_requests (
id TEXT PRIMARY KEY,
org_id TEXT NOT NULL,
requested_by TEXT NOT NULL,
reason TEXT NOT NULL DEFAULT '',
status TEXT NOT NULL DEFAULT 'pending',
approved_by TEXT NOT NULL DEFAULT '',
approved_at INTEGER,
created_at INTEGER NOT NULL,
expires_at INTEGER NOT NULL,
consumed_at INTEGER
)`); err != nil {
		t.Fatalf("schema: %v", err)
	}

	return db
}

// TestExportRequestDualControl drives the whole approval: the requester cannot
// approve their own request, a second administrator can, the approval authorises
// exactly one export by the requester, and it expires.
func TestExportRequestDualControl(t *testing.T) {
	db := newExportRequestDB(t)
	repo := NewExportRequestRepository(db)
	ctx := context.Background()
	now := time.Now()

	request := &ExportRequest{
		ID: "req-1", OrgID: "org-a", RequestedBy: "reader-1", Reason: "audit review",
		Status: ExportPending, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	if err := repo.Create(ctx, request); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if approved, err := repo.Approve(ctx, "req-1", "org-a", "reader-1", now); err != nil || approved {
		t.Fatalf("self-approval: approved=%v err=%v", approved, err)
	}
	if approved, err := repo.Approve(ctx, "req-1", "org-a", "admin-1", now); err != nil || !approved {
		t.Fatalf("approve: approved=%v err=%v", approved, err)
	}

	loaded, err := repo.Find(ctx, "req-1")
	if err != nil || loaded == nil {
		t.Fatalf("Find: %+v err=%v", loaded, err)
	}
	if !ApprovalSatisfied(loaded, "reader-1", now) {
		t.Fatal("the requester must be able to use the approval")
	}
	if ApprovalSatisfied(loaded, "someone-else", now) {
		t.Fatal("the approval must not authorise another user's export")
	}
	if ApprovalSatisfied(loaded, "reader-1", now.Add(2*time.Hour)) {
		t.Fatal("an expired approval must not authorise an export")
	}

	if consumed, err := repo.Consume(ctx, "req-1", "org-a", now); err != nil || !consumed {
		t.Fatalf("consume: consumed=%v err=%v", consumed, err)
	}
	if consumed, err := repo.Consume(ctx, "req-1", "org-a", now); err != nil || consumed {
		t.Fatalf("second consume: consumed=%v err=%v", consumed, err)
	}
	loaded, err = repo.Find(ctx, "req-1")
	if err != nil {
		t.Fatalf("Find after consume: %v", err)
	}
	if ApprovalSatisfied(loaded, "reader-1", now) {
		t.Fatal("a consumed approval must not authorise another export")
	}
}
