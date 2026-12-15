package permission

import (
	"reflect"
	"sort"
	"testing"
)

func catalogActions() map[Action]struct{} {
	out := make(map[Action]struct{}, len(AllActions()))
	for _, action := range AllActions() {
		out[action] = struct{}{}
	}
	return out
}

// TestAllActionsMatchesResourceSpecs is the completeness guard: every org-level
// action declared by a resource appears in the catalog exactly once, and no
// instance/personal action leaks into it.
func TestAllActionsMatchesResourceSpecs(t *testing.T) {
	want := make([]string, 0, 48)
	for _, spec := range ResourceSpecs() {
		if spec.Scope == ScopeInstance || spec.Scope == ScopePersonal {
			continue
		}
		for _, level := range spec.Levels {
			want = append(want, string(spec.Resource)+"."+string(level))
		}
	}
	sort.Strings(want)

	got := make([]string, 0, len(AllActions()))
	for _, action := range AllActions() {
		got = append(got, string(action))
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("AllActions() = %v, want %v", got, want)
	}
}

func TestEveryCatalogActionIsClassified(t *testing.T) {
	for _, action := range AllActions() {
		if _, ok := LevelForAction(action); !ok {
			t.Errorf("%s is not a resource action", action)
		}
		if RequiredScope(action) == "" {
			t.Errorf("%s has no scope", action)
		}
		if !ValidScope(WildcardScope(RequiredScope(action))) {
			t.Errorf("%s produces an invalid wildcard scope", action)
		}
	}
}

func TestRoleDefaultsReferenceCatalogActions(t *testing.T) {
	actions := catalogActions()

	for _, defaults := range BuildCatalog().RoleDefaults {
		for _, grant := range defaults.Grants {
			if _, ok := actions[grant.Action]; !ok {
				t.Errorf("role %s grants %s, which is not an org-scoped catalog action", defaults.Role, grant.Action)
			}
			if !ValidScope(grant.Scope) {
				t.Errorf("role %s grants %s on invalid scope %q", defaults.Role, grant.Action, grant.Scope)
			}
			if grant.Scope != WildcardScope(RequiredScope(grant.Action)) {
				t.Errorf("role %s grants %s on %q, want wildcard %q",
					defaults.Role, grant.Action, grant.Scope, WildcardScope(RequiredScope(grant.Action)))
			}
		}
	}
}

func TestActionSetsReferenceCatalogActions(t *testing.T) {
	actions := catalogActions()

	for _, set := range BuildCatalog().ActionSets {
		if len(set.Members) == 0 {
			t.Errorf("resource %s has no levels", set.Action)
		}
		for _, member := range set.Members {
			if _, ok := actions[member]; !ok {
				t.Errorf("resource %s contains %s, which is not a catalog action", set.Action, member)
			}
		}
	}
}

// TestActionSetsAreDisjoint is the "no duplicate logic" guard: an action may
// belong to only one resource row.
func TestActionSetsAreDisjoint(t *testing.T) {
	owner := map[Action]Action{}
	for _, set := range BuildCatalog().ActionSets {
		for _, member := range set.Members {
			if previous, ok := owner[member]; ok {
				t.Errorf("%s appears in both %s and %s", member, previous, set.Action)
			}
			owner[member] = set.Action
		}
	}
}

// TestRoleDefaultsHaveNoDuplicateGrants keeps every role's default set free of
// repeated (action, scope) rows.
func TestRoleDefaultsHaveNoDuplicateGrants(t *testing.T) {
	for _, role := range RoleLadder() {
		seen := map[ScopedPermission]struct{}{}
		for _, grant := range DefaultScopesForRole(role) {
			if _, ok := seen[grant]; ok {
				t.Errorf("%s grants %s@%s more than once", role, grant.Action, grant.Scope)
			}
			seen[grant] = struct{}{}
		}
	}
}

func TestActionSetCoverage(t *testing.T) {
	cases := map[Action][]string{
		Action(ResourceDevices):              {"super_admin"},
		Action(ResourceDevicesAssignment):    {"super_admin"},
		Action(ResourceDevicesCommands):      {"super_admin"},
		Action(ResourceDevicesShell):         {"super_admin"},
		Action(ResourceDevicesUSB):           {"super_admin"},
		Action(ResourceDevicesTelemetry):     {"super_admin"},
		Action(ResourceDevicesDiagnostics):   {"super_admin"},
		Action(ResourceDevicesLogs):          {"super_admin"},
		Action(ResourceDevicesNotifications): {"super_admin"},
		Action(ResourceDevicesSettings):      {"super_admin"},
		Action(ResourceHostedApps):           {"admin", "super_admin"},
		Action(ResourceAlerts):               {"super_admin"},
		Action(ResourceServiceAccounts):      {"super_admin"},
		Action(ResourceAnnotations):          {"super_admin"},
		Action(ResourceProvisioning):         {"super_admin"},
		Action(ResourceUpdates):              {"super_admin"},
		Action(ResourceMembers):              {"super_admin"},
		Action(ResourceAudit):                {"operator", "admin", "super_admin"},
		Action(ResourceSettings):             {"super_admin"},
	}

	got := make(map[Action][]string, len(cases))
	for _, set := range BuildCatalog().ActionSets {
		got[set.Action] = set.Roles
	}

	for action, want := range cases {
		if !reflect.DeepEqual(got[action], want) {
			t.Errorf("%s covered by %v, want %v", action, got[action], want)
		}
	}
}

// TestRoleLadderIsCumulative proves each role includes the one below it. Guest is
// excluded: it is a separate axis (a contractor's own-device surface), not a rung,
// so it holds device telemetry that the viewer role deliberately does not.
func TestRoleLadderIsCumulative(t *testing.T) {
	for i := 2; i < len(roleLadder); i++ {
		higher := NewEvaluator(roleLadder[i], nil)
		for _, grant := range DefaultScopesForRole(roleLadder[i-1]) {
			if !higher.Grants(grant.Action, grant.Scope) {
				t.Errorf("%s does not include %s granted by %s",
					roleLadder[i], string(grant.Action)+"@"+grant.Scope, roleLadder[i-1])
			}
		}
	}
}

// TestGuestDefaultsAreLimited pins the guest role: it can read its own devices and
// telemetry but not the member directory, the audit trail or any write surface.
func TestGuestDefaultsAreLimited(t *testing.T) {
	eval := NewEvaluator("guest", nil)
	for _, action := range []Action{ActionDevicesRead, ActionDevicesTelemetryRead, ActionSettingsRead} {
		if !eval.Grants(action, WildcardScope(RequiredScope(action))) {
			t.Errorf("guest must hold %s", action)
		}
	}
	for _, action := range []Action{ActionMembersRead, ActionAuditRead, ActionDevicesShellWrite, ActionDevicesWrite} {
		if eval.Grants(action, WildcardScope(RequiredScope(action))) {
			t.Errorf("guest must not hold %s", action)
		}
	}
	if roleRank := roleLadderIndex("guest"); roleRank != 0 {
		t.Fatalf("guest must sit below viewer, index = %d", roleRank)
	}
}

func roleLadderIndex(role string) int {
	for i, candidate := range RoleLadder() {
		if candidate == role {
			return i
		}
	}

	return -1
}
