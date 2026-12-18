package storage

import (
	"context"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
)

func TestDevicePersonalVisibility(t *testing.T) {
	db := newTestDeviceDB(t)
	repo := NewDeviceRepository(db)
	ctx := context.Background()

	personal := device.NewDevice("dev-personal", "fid-1")
	personal.OrganizationID = "org-1"
	personal.UserID = "owner-1"
	shared := device.NewDevice("dev-shared", "fid-2")
	shared.OrganizationID = "org-1"
	shared.UserID = "owner-2"
	for _, d := range []*device.Device{personal, shared} {
		if err := repo.Create(ctx, d); err != nil {
			t.Fatalf("create %s: %v", d.ID, err)
		}
	}

	if updated, err := repo.SetPersonal(ctx, "dev-personal", "org-1", "owner-2", true); err != nil || updated {
		t.Fatalf("another member changed the device: updated=%v err=%v", updated, err)
	}
	if updated, err := repo.SetPersonal(ctx, "dev-personal", "org-1", "owner-1", true); err != nil || !updated {
		t.Fatalf("owner could not mark personal: updated=%v err=%v", updated, err)
	}

	other, total, err := repo.ListByOrganizationPaginatedForViewer(ctx, "org-1", "owner-2", false, false, 20, 0)
	if err != nil {
		t.Fatalf("list for other member: %v", err)
	}
	if total != 1 || len(other) != 1 || other[0].ID != "dev-shared" {
		t.Fatalf("other member saw %d/%d devices: %+v", len(other), total, other)
	}

	owner, total, err := repo.ListByOrganizationPaginatedForViewer(ctx, "org-1", "owner-1", false, false, 20, 0)
	if err != nil {
		t.Fatalf("list for owner: %v", err)
	}
	if total != 2 || len(owner) != 2 {
		t.Fatalf("owner saw %d/%d devices, want 2", len(owner), total)
	}

	admin, total, err := repo.ListByOrganizationPaginatedForViewer(ctx, "org-1", "admin-1", true, false, 20, 0)
	if err != nil {
		t.Fatalf("list for admin: %v", err)
	}
	if total != 2 || len(admin) != 2 {
		t.Fatalf("admin saw %d/%d devices, want 2", len(admin), total)
	}
}

func TestDeviceOwnershipTransfer(t *testing.T) {
	db := newTestDeviceDB(t)
	repo := NewDeviceRepository(db)
	ctx := context.Background()

	for _, d := range []*device.Device{
		{ID: "dev-1", FirebaseInstallID: "fid-1", OrganizationID: "org-1", UserID: "leaver-1"},
		{ID: "dev-2", FirebaseInstallID: "fid-2", OrganizationID: "org-1", UserID: "leaver-1"},
		{ID: "dev-3", FirebaseInstallID: "fid-3", OrganizationID: "org-1", UserID: "owner-2"},
	} {
		if err := repo.Create(ctx, d); err != nil {
			t.Fatalf("create %s: %v", d.ID, err)
		}
		if _, err := repo.SetPersonal(ctx, d.ID, "org-1", d.UserID, true); err != nil {
			t.Fatalf("mark %s personal: %v", d.ID, err)
		}
	}

	n, err := repo.TransferOwnership(ctx, "org-1", "leaver-1", "admin-1")
	if err != nil {
		t.Fatalf("TransferOwnership returned %v", err)
	}
	if n != 2 {
		t.Fatalf("transferred %d devices, want 2", n)
	}

	leaver, _, err := repo.ListByOrganizationPaginatedForViewer(ctx, "org-1", "leaver-1", false, false, 20, 0)
	if err != nil {
		t.Fatalf("list for leaver: %v", err)
	}
	if len(leaver) != 0 {
		t.Fatalf("leaver still owns %d devices", len(leaver))
	}

	admin, _, err := repo.ListByOrganizationPaginatedForViewer(ctx, "org-1", "admin-1", false, false, 20, 0)
	if err != nil {
		t.Fatalf("list for admin: %v", err)
	}
	if len(admin) != 2 {
		t.Fatalf("admin owns %d devices, want 2", len(admin))
	}
}
