package storage

import (
	"context"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
)

// TestDeviceACLSharing drives the whole share list at the SQL level: only an
// active member can be granted, a grant makes the personal device visible in the
// list and the count, and revoking removes it again.
func TestDeviceACLSharing(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()
	ctx := context.Background()

	now := time.Now().UnixMilli()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	for _, id := range []string{"owner-1", "member-1", "outsider-1"} {
		exec(`INSERT INTO users (id, email, password_hash, name, email_verified, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?)`, id, id+"@test.local", "h", id, 1, now, now)
	}
	exec(`INSERT INTO organizations (id, name, created_by, created_at, updated_at) VALUES (?,?,?,?,?)`,
		"org-1", "Org", "owner-1", now, now)
	for _, m := range []struct{ id, user string }{
		{"m-owner", "owner-1"},
		{"m-member", "member-1"},
	} {
		exec(`INSERT INTO organization_members (id, organization_id, user_id, role, joined_at, status)
			VALUES (?,?,?,?,?,?)`, m.id, "org-1", m.user, "operator", now, "active")
	}

	repo := NewDeviceRepository(db)
	d := device.NewDevice("dev-1", "fid-1")
	d.OrganizationID = "org-1"
	d.UserID = "owner-1"
	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create device: %v", err)
	}
	if _, err := repo.SetPersonal(ctx, d.ID, "org-1", "owner-1", true); err != nil {
		t.Fatalf("mark personal: %v", err)
	}

	// Before the grant the personal device is invisible to the member.
	if _, total, err := repo.ListByOrganizationPaginatedForViewer(ctx, "org-1", "member-1", false, false, 20, 0); err != nil || total != 0 {
		t.Fatalf("pre-grant list: total=%d err=%v", total, err)
	}
	if count, err := repo.CountByOrganizationForViewer(ctx, "org-1", "member-1", false, false); err != nil || count != 0 {
		t.Fatalf("pre-grant count: count=%d err=%v", count, err)
	}

	granted, err := repo.GrantACL(ctx, d.ID, "org-1", "member-1", "owner-1")
	if err != nil || !granted {
		t.Fatalf("GrantACL: granted=%v err=%v", granted, err)
	}
	if has, err := repo.HasACL(ctx, d.ID, "member-1"); err != nil || !has {
		t.Fatalf("HasACL: has=%v err=%v", has, err)
	}

	// The grant makes it visible in the list and the count.
	if devices, total, err := repo.ListByOrganizationPaginatedForViewer(ctx, "org-1", "member-1", false, false, 20, 0); err != nil || total != 1 || len(devices) != 1 {
		t.Fatalf("post-grant list: total=%d len=%d err=%v", total, len(devices), err)
	}
	if count, err := repo.CountByOrganizationForViewer(ctx, "org-1", "member-1", false, false); err != nil || count != 1 {
		t.Fatalf("post-grant count: count=%d err=%v", count, err)
	}
	if shared, err := repo.SharedDeviceIDs(ctx, "member-1"); err != nil || !shared[d.ID] {
		t.Fatalf("SharedDeviceIDs: %v err=%v", shared, err)
	}
	if entries, err := repo.ListACL(ctx, d.ID); err != nil || len(entries) != 1 || entries[0].UserID != "member-1" {
		t.Fatalf("ListACL: %+v err=%v", entries, err)
	}

	// A non-member cannot be granted.
	if granted, err := repo.GrantACL(ctx, d.ID, "org-1", "outsider-1", "owner-1"); err != nil || granted {
		t.Fatalf("grant to a non-member: granted=%v err=%v", granted, err)
	}

	// Revoking removes the visibility.
	if removed, err := repo.RevokeACL(ctx, d.ID, "member-1"); err != nil || !removed {
		t.Fatalf("RevokeACL: removed=%v err=%v", removed, err)
	}
	if has, err := repo.HasACL(ctx, d.ID, "member-1"); err != nil || has {
		t.Fatalf("HasACL after revoke: has=%v err=%v", has, err)
	}
	if _, total, err := repo.ListByOrganizationPaginatedForViewer(ctx, "org-1", "member-1", false, false, 20, 0); err != nil || total != 0 {
		t.Fatalf("post-revoke list: total=%d err=%v", total, err)
	}
}
