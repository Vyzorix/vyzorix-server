package notifications

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

var (
	// ErrPolicyNotFound is returned when a routing policy does not exist.
	ErrPolicyNotFound = errors.New("notification policy not found")
	// ErrInvalidPolicy is returned when a policy payload fails validation.
	ErrInvalidPolicy = errors.New("invalid notification policy")
)

// PolicyInput carries the mutable fields of a policy create/update request.
type PolicyInput struct {
	OrgID              string
	Name               string
	RuleID             string
	EscalationPolicyID string
	Severities         []string
	MatchLabels        map[string]string
	ContactPointIDs    []string
	Order              int
	Enabled            bool
}

// PolicyService provides org-scoped routing policy CRUD.
type PolicyService struct {
	repo          notificationdomain.PolicyRepository
	contactPoints notificationdomain.Repository
	rules         alert.Repository
	escalations   notificationdomain.EscalationPolicyRepository
	router        *Router
}

// NewPolicyService creates a PolicyService. contactPoints and rules may be nil;
// when set, policy destinations and rule filters are checked to belong to the
// same organisation.
func NewPolicyService(repo notificationdomain.PolicyRepository, contactPoints notificationdomain.Repository, rules alert.Repository) *PolicyService {
	return &PolicyService{repo: repo, contactPoints: contactPoints, rules: rules}
}

// SetRouter wires the routing cache so policy writes take effect immediately.
func (s *PolicyService) SetRouter(router *Router) {
	s.router = router
}

// SetEscalationPolicyRepository wires escalation-policy validation.
func (s *PolicyService) SetEscalationPolicyRepository(repo notificationdomain.EscalationPolicyRepository) {
	s.escalations = repo
}

func (s *PolicyService) invalidate(orgID string) {
	if s.router != nil {
		s.router.Invalidate(orgID)
	}
}

// Create validates and persists a policy.
func (s *PolicyService) Create(ctx context.Context, in *PolicyInput) (*notificationdomain.Policy, error) {
	now := time.Now()
	policy := &notificationdomain.Policy{
		ID:                 uuid.New(),
		CreatedAt:          now,
		UpdatedAt:          now,
		OrgID:              in.OrgID,
		Name:               in.Name,
		RuleID:             in.RuleID,
		EscalationPolicyID: in.EscalationPolicyID,
		Severities:         in.Severities,
		MatchLabels:        in.MatchLabels,
		ContactPointIDs:    in.ContactPointIDs,
		Order:              in.Order,
		Enabled:            in.Enabled,
	}
	if err := s.validate(ctx, policy); err != nil {
		return nil, err
	}
	if err := s.repo.Save(ctx, policy); err != nil {
		return nil, err
	}
	s.invalidate(policy.OrgID)
	return policy, nil
}

// Update replaces the mutable fields of an existing policy.
func (s *PolicyService) Update(ctx context.Context, orgID, id string, in *PolicyInput) (*notificationdomain.Policy, error) {
	policy, err := s.getScoped(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	policy.Name = in.Name
	policy.RuleID = in.RuleID
	policy.EscalationPolicyID = in.EscalationPolicyID
	policy.Severities = in.Severities
	policy.MatchLabels = in.MatchLabels
	policy.ContactPointIDs = in.ContactPointIDs
	policy.Order = in.Order
	policy.Enabled = in.Enabled
	policy.UpdatedAt = time.Now()

	if err := s.validate(ctx, policy); err != nil {
		return nil, err
	}
	if err := s.repo.Save(ctx, policy); err != nil {
		return nil, err
	}
	s.invalidate(policy.OrgID)
	return policy, nil
}

// Delete removes a policy.
func (s *PolicyService) Delete(ctx context.Context, orgID, id string) error {
	if _, err := s.getScoped(ctx, orgID, id); err != nil {
		return err
	}
	deleted, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrPolicyNotFound
	}
	s.invalidate(orgID)
	return nil
}

// Get returns one policy.
func (s *PolicyService) Get(ctx context.Context, orgID, id string) (*notificationdomain.Policy, error) {
	return s.getScoped(ctx, orgID, id)
}

// List returns all policies of an org in routing order.
func (s *PolicyService) List(ctx context.Context, orgID string) ([]*notificationdomain.Policy, error) {
	return s.repo.ListByOrg(ctx, orgID)
}

func (s *PolicyService) validate(ctx context.Context, policy *notificationdomain.Policy) error {
	if err := policy.Validate(); err != nil {
		return errors.Join(ErrInvalidPolicy, err)
	}
	if policy.RuleID != "" && s.rules != nil {
		rule, err := s.rules.GetByID(ctx, policy.RuleID)
		if err != nil || rule == nil || rule.OrgID != policy.OrgID {
			return errors.Join(ErrInvalidPolicy, errors.New("rule "+policy.RuleID+" is not in this organisation"))
		}
	}
	if policy.EscalationPolicyID != "" && s.escalations != nil {
		escalation, err := s.escalations.GetByID(ctx, policy.EscalationPolicyID)
		if err != nil || escalation == nil || escalation.OrgID != policy.OrgID {
			return errors.Join(ErrInvalidPolicy, errors.New("escalation policy "+policy.EscalationPolicyID+" is not in this organisation"))
		}
	}
	if s.contactPoints == nil {
		return nil
	}
	for _, id := range policy.ContactPointIDs {
		cp, err := s.contactPoints.GetByID(ctx, id)
		if err != nil || cp == nil || cp.OrgID != policy.OrgID {
			return errors.Join(ErrInvalidPolicy, errors.New("contact point "+id+" is not in this organisation"))
		}
	}
	return nil
}

// CountPoliciesReferencingRule reports how many policies target a rule. It is
// the guard that stops a rule delete from stranding a policy.
func (s *PolicyService) CountPoliciesReferencingRule(ctx context.Context, orgID, ruleID string) (int, error) {
	policies, err := s.repo.ListByOrg(ctx, orgID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, policy := range policies {
		if policy.RuleID == ruleID {
			count++
		}
	}
	return count, nil
}

// CountPoliciesReferencingContactPoint reports how many policies deliver to a
// contact point. It is the guard that stops a destination delete from leaving
// an uneditable policy behind.
func (s *PolicyService) CountPoliciesReferencingContactPoint(ctx context.Context, orgID, contactPointID string) (int, error) {
	policies, err := s.repo.ListByOrg(ctx, orgID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, policy := range policies {
		for _, id := range policy.ContactPointIDs {
			if id == contactPointID {
				count++
				break
			}
		}
	}
	return count, nil
}

func (s *PolicyService) getScoped(ctx context.Context, orgID, id string) (*notificationdomain.Policy, error) {
	policy, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, notificationdomain.ErrPolicyNotFound) {
		return nil, ErrPolicyNotFound
	}
	if err != nil {
		return nil, err
	}
	if policy.OrgID != orgID {
		return nil, ErrPolicyNotFound
	}
	return policy, nil
}

// Router selects the contact points a notification should be delivered to.
// Enabled policies are cached briefly because a rule evaluation can emit
// several transitions; writes invalidate the cache immediately.
type Router struct {
	repo  notificationdomain.PolicyRepository
	mu    sync.Mutex
	cache map[string]cachedPolicies
	ttl   time.Duration
}

type cachedPolicies struct {
	policies []*notificationdomain.Policy
	expires  time.Time
}

// NewRouter creates a Router.
func NewRouter(repo notificationdomain.PolicyRepository) *Router {
	return &Router{repo: repo, cache: make(map[string]cachedPolicies), ttl: 5 * time.Second}
}

// Invalidate drops the cached policies for an org after a policy write.
func (r *Router) Invalidate(orgID string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	delete(r.cache, orgID)
	r.mu.Unlock()
}

func (r *Router) enabledPolicies(ctx context.Context, orgID string) ([]*notificationdomain.Policy, error) {
	r.mu.Lock()
	if cached, ok := r.cache[orgID]; ok && time.Now().Before(cached.expires) {
		r.mu.Unlock()
		return cached.policies, nil
	}
	r.mu.Unlock()

	policies, err := r.repo.ListEnabledByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.cache[orgID] = cachedPolicies{policies: policies, expires: time.Now().Add(r.ttl)}
	r.mu.Unlock()
	return policies, nil
}

// Match returns the first enabled policy matching a notification, or nil when
// policies exist but none match.
func (r *Router) Match(ctx context.Context, orgID, ruleID, severity string, labels map[string]string) (*notificationdomain.Policy, bool, error) {
	if r == nil || r.repo == nil {
		return nil, false, nil
	}
	policies, err := r.enabledPolicies(ctx, orgID)
	if err != nil {
		return nil, false, err
	}
	if len(policies) == 0 {
		return nil, false, nil
	}
	for _, policy := range policies {
		if policy.Matches(ruleID, severity, labels) {
			return policy, true, nil
		}
	}
	return nil, true, nil
}

// Route returns the contact point IDs for a notification and whether routing
// was governed by a policy.
//
//   - No enabled policies: matched is false, so the caller keeps the legacy
//     behaviour of sending to every enabled contact point.
//   - Policies exist: the first enabled match wins. If nothing matches,
//     matched is true with no destinations, so a scoped policy set can
//     deliberately drop noise instead of leaking it to every destination.
func (r *Router) Route(ctx context.Context, orgID, ruleID, severity string, labels map[string]string) ([]string, bool, error) {
	policy, matched, err := r.Match(ctx, orgID, ruleID, severity, labels)
	if err != nil || !matched || policy == nil {
		return nil, matched, err
	}
	return policy.DedupedContactPointIDs(), true, nil
}
