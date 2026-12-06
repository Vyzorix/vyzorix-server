package permission

import (
	"context"
	"sort"
	"time"
)

// Evaluator resolves a user's effective scoped permissions within an
// organization: the member's role defaults unioned with custom
// ResourcePermissions (user-direct and team grants), with action sets
// expanded into base actions. Authorization layers evaluate (action, scope)
// against it instead of checking role tier.
type Evaluator struct {
	scopes ScopedPermissions
	// instanceWide records that the caller holds authority beyond the organization
	// (an instance administrator). Only such a caller can attach the "all" breadth
	// to a token grant: that breadth is what survives acting in another organization.
	instanceWide bool
}

// UnionScopes merges the role's default scopes with custom grants and expands
// action sets into base actions.
func UnionScopes(role string, custom []*ResourcePermission) ScopedPermissions {
	scopes := DefaultScopesForRole(role)
	now := time.Now().UnixMilli()
	for _, g := range custom {
		// A lapsed elevation never grants authority, even if it is still in the
		// slice (a stale cache or a hand-built set must not outlive the deadline).
		if g.ExpiresAt != 0 && g.ExpiresAt <= now {
			continue
		}
		for _, a := range g.Actions {
			scopes = append(scopes, ScopedPermission{Action: a, Scope: g.Scope})
		}
	}
	return ExpandActionSets(scopes)
}

// NewEvaluator builds an Evaluator from a role name and custom grants. The
// grants are unioned with role defaults and action sets are expanded.
func NewEvaluator(role string, custom []*ResourcePermission) *Evaluator {
	return &Evaluator{scopes: UnionScopes(role, custom)}
}

// WithInstanceAuthority marks the caller as holding instance-wide authority. It
// returns the receiver so it can be chained at construction.
func (e *Evaluator) WithInstanceAuthority(instanceWide bool) *Evaluator {
	e.instanceWide = instanceWide

	return e
}

// HeldScopes returns the caller's own grants, sorted and deduplicated. It is what
// the service-account picker reports as "what you hold": nothing is added to it and
// nothing is inferred from a role name.
func (e *Evaluator) HeldScopes() ScopedPermissions {
	out := make(ScopedPermissions, 0, len(e.scopes))
	seen := make(map[string]struct{}, len(e.scopes))
	for _, p := range e.scopes {
		key := string(p.Action) + "\x00" + p.Scope
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, p)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Action != out[j].Action {
			return out[i].Action < out[j].Action
		}

		return out[i].Scope < out[j].Scope
	})

	return out
}

// NewEvaluatorWithScopes builds an Evaluator from a pre-assembled scope set.
// The caller is responsible for action-set expansion (used by tests that build
// scopes directly).
func NewEvaluatorWithScopes(scopes ScopedPermissions) *Evaluator {
	return &Evaluator{scopes: scopes}
}

// Grants reports whether the evaluator grants `action` on `scope`. Because
// action sets are expanded at construction, an aggregate grant (e.g.
// devices) satisfies a check for any of its base actions.
func (e *Evaluator) Grants(action Action, scope string) bool {
	return e.scopes.Grants(action, scope)
}

// GrantsResolved reports whether the evaluator grants `action` on `scope`,
// resolving the scope through registered scope-attribute resolvers first. This
// is the entry point that should be used at access time — it expands a runtime
// scope (e.g. devices:imei:X) into the concrete scopes a user might hold,
// including inherited/group scopes, and checks each.
func (e *Evaluator) GrantsResolved(ctx context.Context, action Action, scope string) bool {
	return e.scopes.GrantsResolved(ctx, action, scope)
}
