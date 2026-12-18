package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
	_ "github.com/mattn/go-sqlite3"
)

func memberTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`
		CREATE TABLE users (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			email TEXT NOT NULL DEFAULT '',
			handle TEXT,
			avatar_url TEXT NOT NULL DEFAULT '',
			last_login_at INTEGER,
			mfa_enabled INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE organization_members (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL,
			invited_by TEXT,
			joined_at INTEGER NOT NULL,
			removed_at INTEGER,
			status TEXT NOT NULL,
			suspended_at INTEGER,
			last_seen_at INTEGER,
			guest INTEGER NOT NULL DEFAULT 0
		);`); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	now := time.Now().UnixMilli()
	for _, user := range []struct {
		id    string
		name  string
		email string
		mfa   int
	}{
		{"user-active", "Active User", "active@acme.io", 1},
		{"user-suspended", "Suspended User", "suspended@acme.io", 0},
		{"user-removed", "Removed User", "removed@acme.io", 1},
	} {
		if _, err := db.Exec(`INSERT INTO users (id, name, email, mfa_enabled) VALUES (?, ?, ?, ?)`,
			user.id, user.name, user.email, user.mfa); err != nil {
			t.Fatalf("insert user: %v", err)
		}
	}

	members := []struct {
		id     string
		userID string
		status string
	}{
		{"member-active", "user-active", "active"},
		{"member-suspended", "user-suspended", "suspended"},
		{"member-removed", "user-removed", "removed"},
	}
	for _, member := range members {
		if _, err := db.Exec(`
			INSERT INTO organization_members (id, organization_id, user_id, role, joined_at, status)
			VALUES (?, 'org-a', ?, 'operator', ?, ?)`,
			member.id, member.userID, now, member.status); err != nil {
			t.Fatalf("insert member: %v", err)
		}
	}

	return db
}

func TestFindAllByOrganizationIncludesSuspendedNotRemoved(t *testing.T) {
	storage := NewMemberStorage(memberTestDB(t))

	members, err := storage.FindAllByOrganization(context.Background(), "org-a")
	if err != nil {
		t.Fatalf("find all: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("members = %d, want 2", len(members))
	}

	byID := make(map[string]bool, len(members))
	for _, member := range members {
		byID[member.ID] = true
	}
	if !byID["member-active"] || !byID["member-suspended"] {
		t.Fatalf("members = %+v, want active and suspended", byID)
	}
	if byID["member-removed"] {
		t.Fatal("removed member returned")
	}
}

func TestFindAllByOrganizationPopulatesMFAState(t *testing.T) {
	storage := NewMemberStorage(memberTestDB(t))

	members, err := storage.FindAllByOrganization(context.Background(), "org-a")
	if err != nil {
		t.Fatalf("find all: %v", err)
	}

	byID := make(map[string]bool, len(members))
	for _, member := range members {
		byID[member.ID] = member.MFAEnabled
	}
	if !byID["member-active"] {
		t.Error("active member should report MFA enabled")
	}
	if byID["member-suspended"] {
		t.Error("suspended member should report MFA disabled")
	}
}

func TestFindByOrganizationRemainsActiveOnly(t *testing.T) {
	storage := NewMemberStorage(memberTestDB(t))

	members, err := storage.FindByOrganization(context.Background(), "org-a")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(members) != 1 || members[0].ID != "member-active" {
		t.Fatalf("members = %+v, want only member-active", members)
	}
}

func TestTouchPresenceStampsTheMembershipNotTheLoginRecord(t *testing.T) {
	db := memberTestDB(t)
	store := NewMemberStorage(db)
	ctx := context.Background()

	now := time.Now()
	if err := store.TouchPresence(ctx, "user-active", "org-a", now); err != nil {
		t.Fatalf("TouchPresence returned %v", err)
	}

	member, err := store.FindByUserAndOrg(ctx, "user-active", "org-a")
	if err != nil {
		t.Fatalf("FindByUserAndOrg returned %v", err)
	}
	if member.LastSeenAt == nil || member.LastSeenAt.UnixMilli() != now.UnixMilli() {
		t.Fatalf("last seen = %v, want %v", member.LastSeenAt, now)
	}

	// The global sign-in record is a security timestamp, not presence.
	var login sql.NullInt64
	if err := db.QueryRow(`SELECT last_login_at FROM users WHERE id = 'user-active'`).Scan(&login); err != nil {
		t.Fatalf("read last_login_at: %v", err)
	}
	if login.Valid {
		t.Fatalf("presence wrote users.last_login_at = %d", login.Int64)
	}
}

func TestTouchPresenceSkipsAFreshValue(t *testing.T) {
	db := memberTestDB(t)
	store := NewMemberStorage(db)
	ctx := context.Background()

	// Ten seconds is inside the stamp interval, so the second call must not write.
	first := time.Now().Add(-10 * time.Second)
	if err := store.TouchPresence(ctx, "user-active", "org-a", first); err != nil {
		t.Fatalf("first TouchPresence returned %v", err)
	}
	// A second call inside the interval must not move the stored value.
	if err := store.TouchPresence(ctx, "user-active", "org-a", time.Now()); err != nil {
		t.Fatalf("second TouchPresence returned %v", err)
	}

	member, err := store.FindByUserAndOrg(ctx, "user-active", "org-a")
	if err != nil {
		t.Fatalf("FindByUserAndOrg returned %v", err)
	}
	if member.LastSeenAt == nil || member.LastSeenAt.UnixMilli() != first.UnixMilli() {
		t.Fatalf("last seen = %v, want the first stamp %v", member.LastSeenAt, first)
	}
}

func TestClearPresenceBeforeLeavesTheLoginRecord(t *testing.T) {
	db := memberTestDB(t)
	ctx := context.Background()
	store := NewMemberStorage(db)

	cutoff := time.Now().Add(-24 * time.Hour)
	if err := store.TouchPresence(ctx, "user-active", "org-a", cutoff.Add(-time.Hour)); err != nil {
		t.Fatalf("TouchPresence returned %v", err)
	}
	if _, err := db.Exec(`UPDATE users SET last_login_at = ? WHERE id = 'user-active'`, cutoff.Add(-time.Hour).UnixMilli()); err != nil {
		t.Fatalf("seed login: %v", err)
	}

	removed, err := NewRetentionRepository(db).ClearPresenceBefore(ctx, "org-a", cutoff)
	if err != nil {
		t.Fatalf("ClearPresenceBefore returned %v", err)
	}
	if removed != 1 {
		t.Fatalf("cleared %d presence rows, want 1", removed)
	}

	member, err := store.FindByUserAndOrg(ctx, "user-active", "org-a")
	if err != nil {
		t.Fatalf("FindByUserAndOrg returned %v", err)
	}
	if member.LastSeenAt != nil {
		t.Fatalf("presence was not cleared: %v", member.LastSeenAt)
	}

	var login sql.NullInt64
	if err := db.QueryRow(`SELECT last_login_at FROM users WHERE id = 'user-active'`).Scan(&login); err != nil {
		t.Fatalf("read last_login_at: %v", err)
	}
	if !login.Valid {
		t.Fatal("retention erased users.last_login_at")
	}
}

// TestUpdateKeepsLegacyGuestFlagInStepWithRole proves a promoted guest loses the
// legacy guest flag. The role is canonical, so an older reader that still checks
// the boolean must not keep treating a promoted member as a contractor.
func TestUpdateKeepsLegacyGuestFlagInStepWithRole(t *testing.T) {
	db := memberTestDB(t)
	storage := NewMemberStorage(db)
	ctx := context.Background()

	member, err := storage.FindByID(ctx, "member-active")
	if err != nil {
		t.Fatalf("find: %v", err)
	}

	member.Role = organization.RoleGuest
	if err := storage.Update(ctx, member); err != nil {
		t.Fatalf("update to guest: %v", err)
	}
	var guest int
	if err := db.QueryRow(`SELECT guest FROM organization_members WHERE id = ?`, member.ID).Scan(&guest); err != nil {
		t.Fatalf("read guest: %v", err)
	}
	if guest != 1 {
		t.Fatalf("guest = %d after guest role, want 1", guest)
	}

	member.Role = organization.RoleOperator
	if err := storage.Update(ctx, member); err != nil {
		t.Fatalf("update to operator: %v", err)
	}
	if err := db.QueryRow(`SELECT guest FROM organization_members WHERE id = ?`, member.ID).Scan(&guest); err != nil {
		t.Fatalf("read guest: %v", err)
	}
	if guest != 0 {
		t.Fatalf("guest = %d after promotion, want 0", guest)
	}
}
