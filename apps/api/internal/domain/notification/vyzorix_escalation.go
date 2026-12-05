package notification

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrEscalationPolicyNotFound is returned when a policy does not exist.
var ErrEscalationPolicyNotFound = errors.New("escalation policy not found")

// EscalationStep is one rung of an escalation chain. DelaySeconds is relative
// to the previous step (the first step is immediate).
type EscalationStep struct {
	ContactPointIDs []string
	ScheduleID      string
	DelaySeconds    int
}

// EscalationPolicy is an ordered chain of steps.
type EscalationPolicy struct {
	CreatedAt time.Time
	UpdatedAt time.Time
	Steps     []EscalationStep
	ID        string
	OrgID     string
	Name      string
	Enabled   bool
}

// Validate checks the policy is well-formed.
func (p *EscalationPolicy) Validate() error {
	if strings.TrimSpace(p.OrgID) == "" {
		return errors.New("org_id is required")
	}
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("name is required")
	}
	if len(p.Steps) == 0 {
		return errors.New("an escalation policy needs at least one step")
	}
	for _, step := range p.Steps {
		if step.DelaySeconds < 0 {
			return errors.New("step delays cannot be negative")
		}
		if len(step.ContactPointIDs) == 0 && strings.TrimSpace(step.ScheduleID) == "" {
			return errors.New("every step needs a contact point or an on-call schedule")
		}
	}
	return nil
}

// EscalationRepository persists policies.
type EscalationPolicyRepository interface {
	Save(ctx context.Context, policy *EscalationPolicy) error
	GetByID(ctx context.Context, id string) (*EscalationPolicy, error)
	ListByOrg(ctx context.Context, orgID string) ([]*EscalationPolicy, error)
	Delete(ctx context.Context, id string) (bool, error)
}

// EscalationRun is one pending step of an active escalation. The message is
// snapshotted so a later step sends the alert as it was when it fired.
type EscalationRun struct {
	DueAt      time.Time
	CreatedAt  time.Time
	Message    *Message
	ID         string
	OrgID      string
	RuleID     string
	LabelsHash string
	PolicyID   string
	Status     string
	StepIndex  int
}

// EscalationRunRepository persists pending escalation steps.
type EscalationRunRepository interface {
	Save(ctx context.Context, run *EscalationRun) error
	Due(ctx context.Context, now time.Time, limit int) ([]*EscalationRun, error)
	MarkSent(ctx context.Context, id string) error
	CancelForInstance(ctx context.Context, orgID, ruleID, labelsHash string) error
}
