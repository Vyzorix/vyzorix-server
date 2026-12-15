package audit

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestAuditChainDetectsTampering proves the chain is real: an untouched trail
// verifies, a rewritten field breaks verification at that entry, and the
// legitimate offboarding rewrite of attribution does not break it.
func TestAuditChainDetectsTampering(t *testing.T) {
	db := auditTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if err := repo.Log(ctx, &Entry{
			ID:        fmt.Sprintf("entry-%d", i),
			OrgID:     "org-a",
			UserID:    "user-1",
			Action:    ActionAdminAction,
			Result:    ResultSuccess,
			Message:   "member role changed",
			CreatedAt: time.Now(),
		}); err != nil {
			t.Fatalf("log %d: %v", i, err)
		}
	}

	checked, brokenAt, err := repo.VerifyChain(ctx, "org-a")
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if checked != 3 || brokenAt != "" {
		t.Fatalf("chain = (%d, %q), want (3, empty)", checked, brokenAt)
	}

	// A second organisation has its own chain: verifying one tenant must not count
	// or read the other tenant's entries.
	if err := repo.Log(ctx, &Entry{
		ID: "entry-b0", OrgID: "org-b", UserID: "user-2",
		Action: ActionAdminAction, Result: ResultSuccess, Message: "other tenant", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatalf("log org-b: %v", err)
	}
	if checked, brokenAt, err = repo.VerifyChain(ctx, "org-a"); err != nil || checked != 3 || brokenAt != "" {
		t.Fatalf("org-a chain after org-b write = (%d, %q, %v)", checked, brokenAt, err)
	}
	if checked, brokenAt, err = repo.VerifyChain(ctx, "org-b"); err != nil || checked != 1 || brokenAt != "" {
		t.Fatalf("org-b chain = (%d, %q, %v)", checked, brokenAt, err)
	}

	// Offboarding pseudonymises attribution; the chain covers immutable facts, so
	// this legitimate rewrite must still verify.
	if _, err := repo.AnonymizeActor(ctx, "org-a", "user-1", "hidden:abc"); err != nil {
		t.Fatalf("AnonymizeActor: %v", err)
	}
	if checked, brokenAt, err = repo.VerifyChain(ctx, "org-a"); err != nil || checked != 3 || brokenAt != "" {
		t.Fatalf("chain after anonymisation = (%d, %q, %v)", checked, brokenAt, err)
	}

	// Rewriting an event is tampering.
	if _, err := db.ExecContext(ctx, `UPDATE audit_logs SET message = 'something else' WHERE id = 'entry-1'`); err != nil {
		t.Fatalf("tamper: %v", err)
	}
	checked, brokenAt, err = repo.VerifyChain(ctx, "org-a")
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if checked != 1 || brokenAt != "entry-1" {
		t.Fatalf("tampered chain = (%d, %q), want (1, entry-1)", checked, brokenAt)
	}
}

// TestAuditChainUniqueIndexRefusesDuplicateSequence is the cross-process guard:
// two servers can both read the same tail, so the database must refuse the second
// claim on a sequence number rather than store a fork.
func TestAuditChainUniqueIndexRefusesDuplicateSequence(t *testing.T) {
	db := auditTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()

	if err := repo.Log(ctx, &Entry{
		ID: "first", OrgID: "org-a", Action: ActionAdminAction, Result: ResultSuccess,
		Message: "first", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatalf("log: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
INSERT INTO audit_logs (id, action, created_at, org_id, chain_seq, prev_hash, entry_hash)
VALUES ('fork', 'admin_action', ?, 'org-a', 1, '', '')`, time.Now().UnixMilli()); err == nil {
		t.Fatal("a second entry with the same organisation and chain_seq must be refused")
	}

	if !isChainConflict(fmt.Errorf("UNIQUE constraint failed: index 'idx_audit_logs_org_chain'")) {
		t.Fatal("a chain conflict must be recognised so the write can retry")
	}
	if isChainConflict(fmt.Errorf("disk I/O error")) {
		t.Fatal("an unrelated failure must not be retried as a chain conflict")
	}
}

// TestAuditChainSurvivesPIIRedaction proves the redaction sweep does not read as
// tampering. The sweep clears ip_address and user_agent, so the hash must not
// cover them; before this, an organisation with audit_redact_before_days set
// reported its first redacted entry as a break.
func TestAuditChainSurvivesPIIRedaction(t *testing.T) {
	db := auditTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if err := repo.Log(ctx, &Entry{
			ID:        fmt.Sprintf("entry-%d", i),
			OrgID:     "org-a",
			UserID:    "user-1",
			Action:    ActionLoginSuccess,
			Result:    ResultSuccess,
			Message:   "signed in",
			IPAddress: "203.0.113.10",
			UserAgent: "Mozilla/5.0",
			CreatedAt: time.Now(),
		}); err != nil {
			t.Fatalf("log %d: %v", i, err)
		}
	}

	if _, err := db.ExecContext(ctx, `UPDATE audit_logs SET ip_address = '', user_agent = '', actor_email = ''`); err != nil {
		t.Fatalf("redact: %v", err)
	}

	checked, brokenAt, err := repo.VerifyChain(ctx, "org-a")
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if brokenAt != "" || checked != 2 {
		t.Fatalf("chain after redaction = (%d, %q), want (2, empty)", checked, brokenAt)
	}
}

// TestAuditChainIncrementalCheckpoint proves the scheduled verification resumes
// from the last verified entry instead of rescanning the whole trail, and that a
// break is reported as new only once.
func TestAuditChainIncrementalCheckpoint(t *testing.T) {
	db := auditTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()

	logEntry := func(id string) {
		t.Helper()
		if err := repo.Log(ctx, &Entry{
			ID: id, OrgID: "org-a", Action: ActionAdminAction, Result: ResultSuccess,
			Message: id, CreatedAt: time.Now(),
		}); err != nil {
			t.Fatalf("log %s: %v", id, err)
		}
	}

	logEntry("first")
	logEntry("second")
	logEntry("third")

	verification, err := repo.VerifyChainIncremental(ctx, "org-a")
	if err != nil {
		t.Fatalf("incremental 1: %v", err)
	}
	if verification.Checked != 3 || verification.BrokenAt != "" || verification.FromSeq != 0 {
		t.Fatalf("incremental 1 = %+v, want 3 checked from 0", verification)
	}

	logEntry("fourth")
	logEntry("fifth")

	verification, err = repo.VerifyChainIncremental(ctx, "org-a")
	if err != nil {
		t.Fatalf("incremental 2: %v", err)
	}
	if verification.Checked != 2 || verification.FromSeq != 3 || verification.BrokenAt != "" {
		t.Fatalf("incremental 2 = %+v, want 2 checked from 3", verification)
	}

	// Incremental verification reads only entries written since the checkpoint, so
	// tamper with one of those. A rewrite behind the checkpoint is what a full scan
	// is for.
	logEntry("sixth")
	if _, err := db.ExecContext(ctx, `UPDATE audit_logs SET message = 'tampered' WHERE id = 'sixth'`); err != nil {
		t.Fatalf("tamper: %v", err)
	}

	verification, err = repo.VerifyChainIncremental(ctx, "org-a")
	if err != nil {
		t.Fatalf("incremental 3: %v", err)
	}
	if verification.BrokenAt != "sixth" || !verification.NewBreak {
		t.Fatalf("incremental 3 = %+v, want a new break at sixth", verification)
	}

	verification, err = repo.VerifyChainIncremental(ctx, "org-a")
	if err != nil {
		t.Fatalf("incremental 4: %v", err)
	}
	if verification.BrokenAt != "sixth" || verification.NewBreak {
		t.Fatalf("incremental 4 = %+v, want the same break without a second notice", verification)
	}

	// A full scan still finds a rewrite behind the checkpoint.
	if _, err := db.ExecContext(ctx, `UPDATE audit_logs SET message = 'tampered' WHERE id = 'second'`); err != nil {
		t.Fatalf("tamper behind checkpoint: %v", err)
	}
	if _, brokenAt, err := repo.VerifyChain(ctx, "org-a"); err != nil || brokenAt != "second" {
		t.Fatalf("full scan = (%q, %v), want a break at second", brokenAt, err)
	}
}

// TestAuditChainFullScanToleratesTruncatedHead proves retention can delete the
// oldest entries without the remaining trail reporting tampering: the first
// retained entry's predecessor is gone, so its stored prev_hash is the baseline.
func TestAuditChainFullScanToleratesTruncatedHead(t *testing.T) {
	db := auditTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if err := repo.Log(ctx, &Entry{
			ID: fmt.Sprintf("entry-%d", i), OrgID: "org-a", Action: ActionAdminAction,
			Result: ResultSuccess, Message: fmt.Sprintf("entry %d", i), CreatedAt: time.Now(),
		}); err != nil {
			t.Fatalf("log %d: %v", i, err)
		}
	}

	if _, err := db.ExecContext(ctx, `DELETE FROM audit_logs WHERE id = 'entry-0'`); err != nil {
		t.Fatalf("delete head: %v", err)
	}

	checked, brokenAt, err := repo.VerifyChain(ctx, "org-a")
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if brokenAt != "" || checked != 2 {
		t.Fatalf("truncated chain = (%d, %q), want (2, empty)", checked, brokenAt)
	}
}

// TestAuditChainAcceptsLegacyHashes proves a chain written before the network
// columns were removed from the hash payload still verifies. The alternative was
// a table-wide rewrite, which is unsafe on a live Turso database.
func TestAuditChainAcceptsLegacyHashes(t *testing.T) {
	db := auditTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()
	now := time.Now().Add(-time.Hour)

	entries := []*Entry{
		{ID: "legacy-1", OrgID: "org-a", Action: ActionAdminAction, Result: ResultSuccess, Message: "first", CreatedAt: now},
		{ID: "legacy-2", OrgID: "org-a", Action: ActionAdminAction, Result: ResultSuccess, Message: "second", CreatedAt: now.Add(time.Second)},
	}
	prev := ""
	for i, entry := range entries {
		entry.ChainSeq = int64(i + 1)
		entry.PrevHash = prev
		entry.EntryHash = computeLegacyEntryHash(prev, entry)
		prev = entry.EntryHash

		args, err := auditEntryArgs(entry)
		if err != nil {
			t.Fatalf("args: %v", err)
		}
		if _, err := db.ExecContext(ctx, auditInsertSQL, args...); err != nil {
			t.Fatalf("seed %s: %v", entry.ID, err)
		}
	}

	checked, brokenAt, err := repo.VerifyChain(ctx, "org-a")
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if brokenAt != "" || checked != 2 {
		t.Fatalf("legacy chain = (%d, %q), want (2, empty)", checked, brokenAt)
	}
}
