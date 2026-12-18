package storage

import (
	"context"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
)

// TestAuditChainSkipsUnhashedLegacyPrefix proves rows written before the chain
// existed do not make every later row look tampered. They carry no hash, so the
// verifier skips them and verifies from the first hashed entry. This is what
// lets a live Turso database deploy without a table-wide backfill rewrite.
func TestAuditChainSkipsUnhashedLegacyPrefix(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	base := time.Now().Add(-2 * time.Hour).UnixMilli()

	for i, id := range []string{"legacy-a1", "legacy-a2"} {
		if _, err := db.ExecContext(ctx, `
INSERT INTO audit_logs (id, action, created_at, org_id, message, result, chain_seq, prev_hash, entry_hash)
VALUES (?,?,?,?,?,?,0,'','')`,
			id, "admin_action", base+int64(i), "org-a", "legacy", "success"); err != nil {
			t.Fatalf("seed %s: %v", id, err)
		}
	}

	repo := audit.NewRepository(db)
	checked, brokenAt, err := repo.VerifyChain(ctx, "org-a")
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if brokenAt != "" || checked != 0 {
		t.Fatalf("legacy prefix = (%d, %q), want (0, empty)", checked, brokenAt)
	}
}
