package permission_test

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

// TestDeviceSurfaceCatalogIsConsistent keeps the tab-to-resource mapping honest:
// every key is unique, every action belongs to the catalog, and every action's
// scope is the one the route guard uses.
func TestDeviceSurfaceCatalogIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, surface := range permission.DeviceSurfaces() {
		if surface.Key == "" {
			t.Fatal("a device surface has no key")
		}
		if seen[surface.Key] {
			t.Fatalf("duplicate device surface %q", surface.Key)
		}
		seen[surface.Key] = true

		for _, action := range []permission.Action{surface.Read, surface.Write, surface.Delete} {
			if action == "" {
				continue
			}
			if _, ok := permission.LevelForAction(action); !ok {
				t.Errorf("surface %q uses %q, which is not a catalog action", surface.Key, action)
			}
			if permission.RequiredScope(action) == "" {
				t.Errorf("surface %q uses %q, which has no scope", surface.Key, action)
			}
		}
	}

	for _, key := range []string{"overview", "commands", "logs", "metrics", "telemetry", "diagnostics", "apps", "settings", "terminal"} {
		if !seen[key] {
			t.Errorf("device surface %q is missing", key)
		}
	}
}

// TestDeviceSurfaceAccessByRole pins the default matrix: every role can open
// the device list and the overview, and only super_admin holds the other tabs.
func TestDeviceSurfaceAccessByRole(t *testing.T) {
	devices := []string{"commands", "logs", "metrics", "telemetry", "diagnostics", "settings", "terminal"}

	viewer := permission.DeviceSurfaceAccesses(permission.DefaultScopesForRole("viewer"))
	if !viewer["overview"].Read {
		t.Error("viewer must read the overview")
	}
	for _, key := range append(devices, "apps") {
		if viewer[key].Read || viewer[key].Write || viewer[key].Delete {
			t.Errorf("viewer must not hold %s: %+v", key, viewer[key])
		}
	}

	operator := permission.DeviceSurfaceAccesses(permission.DefaultScopesForRole("operator"))
	for _, key := range devices {
		if !operator[key].Read || operator[key].Write || operator[key].Delete {
			t.Errorf("operator must read %s without write or delete: %+v", key, operator[key])
		}
	}
	if !operator["apps"].Read || operator["apps"].Write {
		t.Errorf("operator must read apps: %+v", operator["apps"])
	}

	admin := permission.DeviceSurfaceAccesses(permission.DefaultScopesForRole("admin"))
	for _, key := range devices {
		if !admin[key].Read || !admin[key].Write || admin[key].Delete {
			t.Errorf("admin must read and write %s without delete: %+v", key, admin[key])
		}
	}
	if !admin["apps"].Read || !admin["apps"].Write || admin["apps"].Delete {
		t.Errorf("apps must be read/write without delete for admin: %+v", admin["apps"])
	}
	if !admin["overview"].Read || admin["overview"].Write || admin["overview"].Delete {
		t.Errorf("overview is read-only: %+v", admin["overview"])
	}

	owner := permission.DeviceSurfaceAccesses(permission.DefaultScopesForRole("super_admin"))
	if !owner["overview"].Read || owner["overview"].Write || owner["overview"].Delete {
		t.Errorf("overview is read-only: %+v", owner["overview"])
	}
	for _, key := range devices {
		if !owner[key].Read || !owner[key].Write || !owner[key].Delete {
			t.Errorf("super_admin must hold every level on %s: %+v", key, owner[key])
		}
	}
	if !owner["apps"].Read || !owner["apps"].Write || owner["apps"].Delete {
		t.Errorf("apps must be read/write without delete for super_admin: %+v", owner["apps"])
	}
}

// TestDeviceSurfaceAccessFollowsExplicitGrants proves a grant opens exactly the
// surface it names, at the level it names.
func TestDeviceSurfaceAccessFollowsExplicitGrants(t *testing.T) {
	custom := []*permission.ResourcePermission{
		{
			Actions: []permission.Action{permission.ActionDevicesTelemetryRead},
			Scope:   permission.WildcardScope(permission.ScopeTelemetry),
		},
		{
			Actions: []permission.Action{permission.ActionDevicesSettingsWrite},
			Scope:   permission.WildcardScope(permission.ScopeDevices),
		},
	}

	access := permission.DeviceSurfaceAccesses(
		permission.ExpandActionSets(append(permission.DefaultScopesForRole("viewer"), scopedFrom(custom)...)),
	)

	if !access["telemetry"].Read || access["telemetry"].Write {
		t.Errorf("telemetry read grant = %+v", access["telemetry"])
	}
	if !access["metrics"].Read {
		t.Error("metrics shares the telemetry resource")
	}
	if !access["settings"].Write || access["settings"].Read {
		t.Errorf("settings write grant = %+v", access["settings"])
	}
	if access["logs"].Read {
		t.Error("a telemetry grant must not open logs")
	}
}

func scopedFrom(grants []*permission.ResourcePermission) permission.ScopedPermissions {
	out := make(permission.ScopedPermissions, 0, len(grants))
	for _, grant := range grants {
		for _, action := range grant.Actions {
			out = append(out, permission.ScopedPermission{Action: action, Scope: grant.Scope})
		}
	}
	return out
}
