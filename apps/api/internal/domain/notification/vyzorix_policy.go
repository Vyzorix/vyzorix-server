package notification

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrPolicyNotFound is returned when a notification policy is not found.
var ErrPolicyNotFound = errors.New("notification policy not found")

// Severity values a policy can match. They mirror the alert severities but stay
// strings so the notification domain does not depend on the alert domain.
const (
	PolicySeverityInfo     = "info"
	PolicySeverityWarning  = "warning"
	PolicySeverityCritical = "critical"
)

func validPolicySeverity(severity string) bool {
	switch severity {
	case PolicySeverityInfo, PolicySeverityWarning, PolicySeverityCritical:
		return true
	}
	return false
}

// Policy is an ordered, org-scoped routing rule. A notification is matched
// against enabled policies in order; the first match selects the contact
// points that receive it.
//
// An empty matcher field means "any": no RuleID matches every rule, no
// Severities matches every severity, and no MatchLabels matches every label
// set. A policy with no matchers is an explicit catch-all.
type Policy struct {
	CreatedAt          time.Time
	UpdatedAt          time.Time
	MatchLabels        map[string]string
	ID                 string
	OrgID              string
	Name               string
	RuleID             string
	EscalationPolicyID string
	Severities         []string
	ContactPointIDs    []string
	Order              int
	Enabled            bool
}

// Validate checks the policy is well-formed.
func (p *Policy) Validate() error {
	if strings.TrimSpace(p.OrgID) == "" {
		return errors.New("org_id is required")
	}
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("name is required")
	}
	if p.Order < 0 {
		return errors.New("order cannot be negative")
	}
	for _, severity := range p.Severities {
		if !validPolicySeverity(severity) {
			return fmt.Errorf("invalid severity %q", severity)
		}
	}
	for key, value := range p.MatchLabels {
		if strings.TrimSpace(key) == "" {
			return errors.New("match label keys cannot be empty")
		}
		// An absent label reads as "" in Matches, so an empty matcher value
		// would match every notification that lacks the key.
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("match label %q needs a value", key)
		}
	}
	seen := make(map[string]struct{}, len(p.ContactPointIDs))
	for _, id := range p.ContactPointIDs {
		if strings.TrimSpace(id) == "" {
			return errors.New("contact point ids cannot be empty")
		}
		seen[id] = struct{}{}
	}
	if p.Enabled && len(seen) == 0 {
		return errors.New("an enabled policy needs at least one contact point")
	}
	return nil
}

// Matches reports whether this policy routes a notification for ruleID at the
// given severity with the merged labels. It does not consider Enabled; callers
// route only through enabled policies.
func (p *Policy) Matches(ruleID, severity string, labels map[string]string) bool {
	if p.RuleID != "" && p.RuleID != ruleID {
		return false
	}
	if len(p.Severities) > 0 {
		matched := false
		for _, candidate := range p.Severities {
			if candidate == severity {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	for key, want := range p.MatchLabels {
		if labels[key] != want {
			return false
		}
	}
	return true
}

// DedupedContactPointIDs returns the policy's destinations without duplicates.
func (p *Policy) DedupedContactPointIDs() []string {
	out := make([]string, 0, len(p.ContactPointIDs))
	seen := make(map[string]struct{}, len(p.ContactPointIDs))
	for _, id := range p.ContactPointIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// PolicyRepository persists notification policies.
type PolicyRepository interface {
	Save(ctx context.Context, policy *Policy) error
	GetByID(ctx context.Context, id string) (*Policy, error)
	ListByOrg(ctx context.Context, orgID string) ([]*Policy, error)
	ListEnabledByOrg(ctx context.Context, orgID string) ([]*Policy, error)
	Delete(ctx context.Context, id string) (bool, error)
}
