package audit

import (
	"context"
	"testing"
)

func TestAuditRepositoryFiltersByActionSet(t *testing.T) {
	repo := NewRepository(auditTestDB(t))
	ctx := context.Background()

	logAuditEntry(t, repo, Entry{UserID: "u1", Action: ActionLoginSuccess, Result: ResultSuccess})
	logAuditEntry(t, repo, Entry{UserID: "u1", Action: ActionMemberRoleChanged, Result: ResultSuccess})
	logAuditEntry(t, repo, Entry{UserID: "u2", Action: ActionLoginSuccess, Result: ResultSuccess})

	actions := []Action{ActionLoginSuccess, ActionLogout}

	entries, err := repo.List(ctx, Query{UserID: "u1", Actions: actions, Limit: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 || entries[0].Action != ActionLoginSuccess {
		t.Fatalf("entries = %+v, want only the login event", entries)
	}

	count, err := repo.Count(ctx, Query{UserID: "u1", Actions: actions})
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
}
