package notifications

import (
	"context"
	"errors"
	"fmt"
	"time"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

var (
	// ErrOnCallNotFound is returned when a schedule does not exist.
	ErrOnCallNotFound = errors.New("on-call schedule not found")
	// ErrInvalidOnCall is returned when a schedule fails validation.
	ErrInvalidOnCall = errors.New("invalid on-call schedule")
	// ErrNoCurrentShift means the schedule exists but is disabled, so no shift
	// covers the instant. Callers skip it instead of reporting a failure.
	ErrNoCurrentShift = errors.New("no current shift: schedule is disabled")
	// ErrEscalationPolicyNotFound is returned when a policy does not exist.
	ErrEscalationPolicyNotFound = errors.New("escalation policy not found")
	// ErrInvalidEscalationPolicy is returned when a policy fails validation.
	ErrInvalidEscalationPolicy = errors.New("invalid escalation policy")
)

// OnCallScheduleInput carries schedule create/update fields.
type OnCallScheduleInput struct {
	OrgID    string
	Name     string
	Timezone string
	Shifts   []notificationdomain.OnCallShift
	Enabled  bool
}

// OnCallService provides schedule CRUD and current-shift resolution.
type OnCallService struct {
	repo notificationdomain.OnCallRepository
}

// NewOnCallService creates an OnCallService.
func NewOnCallService(repo notificationdomain.OnCallRepository) *OnCallService {
	return &OnCallService{repo: repo}
}

// Create validates and persists a schedule.
func (s *OnCallService) Create(ctx context.Context, in *OnCallScheduleInput) (*notificationdomain.OnCallSchedule, error) {
	now := time.Now()
	schedule := &notificationdomain.OnCallSchedule{
		ID: uuid.New(), CreatedAt: now, UpdatedAt: now,
		OrgID: in.OrgID, Name: in.Name, Timezone: in.Timezone,
		Shifts: in.Shifts, Enabled: in.Enabled,
	}
	if err := schedule.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidOnCall, err)
	}
	if err := s.repo.Save(ctx, schedule); err != nil {
		return nil, err
	}
	return schedule, nil
}

// Update replaces a schedule's mutable fields.
func (s *OnCallService) Update(ctx context.Context, orgID, id string, in *OnCallScheduleInput) (*notificationdomain.OnCallSchedule, error) {
	schedule, err := s.getScoped(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	schedule.Name = in.Name
	schedule.Timezone = in.Timezone
	schedule.Shifts = in.Shifts
	schedule.Enabled = in.Enabled
	schedule.UpdatedAt = time.Now()
	if err := schedule.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidOnCall, err)
	}
	if err := s.repo.Save(ctx, schedule); err != nil {
		return nil, err
	}
	return schedule, nil
}

// Delete removes a schedule.
func (s *OnCallService) Delete(ctx context.Context, orgID, id string) error {
	if _, err := s.getScoped(ctx, orgID, id); err != nil {
		return err
	}
	deleted, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrOnCallNotFound
	}
	return nil
}

// List returns the org's schedules.
func (s *OnCallService) List(ctx context.Context, orgID string) ([]*notificationdomain.OnCallSchedule, error) {
	return s.repo.ListByOrg(ctx, orgID)
}

// Get returns one schedule.
func (s *OnCallService) Get(ctx context.Context, orgID, id string) (*notificationdomain.OnCallSchedule, error) {
	return s.getScoped(ctx, orgID, id)
}

// CurrentShift resolves the shift covering the instant.
func (s *OnCallService) CurrentShift(ctx context.Context, orgID, scheduleID string, at time.Time) (*notificationdomain.OnCallShift, error) {
	schedule, err := s.getScoped(ctx, orgID, scheduleID)
	if err != nil {
		return nil, err
	}
	if !schedule.Enabled {
		return nil, ErrNoCurrentShift
	}
	return schedule.CurrentShift(at), nil
}

func (s *OnCallService) getScoped(ctx context.Context, orgID, id string) (*notificationdomain.OnCallSchedule, error) {
	schedule, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, notificationdomain.ErrOnCallNotFound) {
		return nil, ErrOnCallNotFound
	}
	if err != nil {
		return nil, err
	}
	if schedule.OrgID != orgID {
		return nil, ErrOnCallNotFound
	}
	return schedule, nil
}

// EscalationPolicyInput carries policy create/update fields.
type EscalationPolicyInput struct {
	OrgID   string
	Name    string
	Steps   []notificationdomain.EscalationStep
	Enabled bool
}

// EscalationPolicyService provides escalation-policy CRUD.
type EscalationPolicyService struct {
	repo notificationdomain.EscalationPolicyRepository
}

// NewEscalationPolicyService creates an EscalationPolicyService.
func NewEscalationPolicyService(repo notificationdomain.EscalationPolicyRepository) *EscalationPolicyService {
	return &EscalationPolicyService{repo: repo}
}

// Create validates and persists a policy.
func (s *EscalationPolicyService) Create(ctx context.Context, in *EscalationPolicyInput) (*notificationdomain.EscalationPolicy, error) {
	now := time.Now()
	policy := &notificationdomain.EscalationPolicy{
		ID: uuid.New(), CreatedAt: now, UpdatedAt: now,
		OrgID: in.OrgID, Name: in.Name, Steps: in.Steps, Enabled: in.Enabled,
	}
	if err := policy.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidEscalationPolicy, err)
	}
	if err := s.repo.Save(ctx, policy); err != nil {
		return nil, err
	}
	return policy, nil
}

// Update replaces a policy's mutable fields.
func (s *EscalationPolicyService) Update(ctx context.Context, orgID, id string, in *EscalationPolicyInput) (*notificationdomain.EscalationPolicy, error) {
	policy, err := s.getScoped(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	policy.Name = in.Name
	policy.Steps = in.Steps
	policy.Enabled = in.Enabled
	policy.UpdatedAt = time.Now()
	if err := policy.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidEscalationPolicy, err)
	}
	if err := s.repo.Save(ctx, policy); err != nil {
		return nil, err
	}
	return policy, nil
}

// Delete removes a policy.
func (s *EscalationPolicyService) Delete(ctx context.Context, orgID, id string) error {
	if _, err := s.getScoped(ctx, orgID, id); err != nil {
		return err
	}
	deleted, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrEscalationPolicyNotFound
	}
	return nil
}

// List returns the org's policies.
func (s *EscalationPolicyService) List(ctx context.Context, orgID string) ([]*notificationdomain.EscalationPolicy, error) {
	return s.repo.ListByOrg(ctx, orgID)
}

// Get returns one policy.
func (s *EscalationPolicyService) Get(ctx context.Context, orgID, id string) (*notificationdomain.EscalationPolicy, error) {
	return s.getScoped(ctx, orgID, id)
}

func (s *EscalationPolicyService) getScoped(ctx context.Context, orgID, id string) (*notificationdomain.EscalationPolicy, error) {
	policy, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, notificationdomain.ErrEscalationPolicyNotFound) {
		return nil, ErrEscalationPolicyNotFound
	}
	if err != nil {
		return nil, err
	}
	if policy.OrgID != orgID {
		return nil, ErrEscalationPolicyNotFound
	}
	return policy, nil
}

// EscalationRunner starts and advances escalation chains. It implements the
// alert evaluator's escalation port.
type EscalationRunner struct {
	policies   notificationdomain.EscalationPolicyRepository
	runs       notificationdomain.EscalationRunRepository
	onCall     *OnCallService
	dispatcher *Dispatcher
}

// NewEscalationRunner creates an EscalationRunner.
func NewEscalationRunner(policies notificationdomain.EscalationPolicyRepository, runs notificationdomain.EscalationRunRepository, onCall *OnCallService, dispatcher *Dispatcher) *EscalationRunner {
	return &EscalationRunner{policies: policies, runs: runs, onCall: onCall, dispatcher: dispatcher}
}

// Start sends the first step immediately and queues the rest.
func (r *EscalationRunner) Start(ctx context.Context, orgID, ruleID, labelsHash, policyID string, msg *notificationdomain.Message, now time.Time) error {
	if r == nil || policyID == "" {
		return nil
	}
	policy, err := r.policies.GetByID(ctx, policyID)
	if errors.Is(err, notificationdomain.ErrEscalationPolicyNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !policy.Enabled || policy.OrgID != orgID {
		return nil
	}
	if len(policy.Steps) == 0 {
		return nil
	}

	if err := r.sendStep(ctx, orgID, policy.Steps[0], msg, now); err != nil {
		return err
	}

	cumulative := 0
	for index := 1; index < len(policy.Steps); index++ {
		cumulative += policy.Steps[index].DelaySeconds
		run := &notificationdomain.EscalationRun{
			ID:         uuid.New(),
			OrgID:      orgID,
			RuleID:     ruleID,
			LabelsHash: labelsHash,
			PolicyID:   policyID,
			StepIndex:  index,
			DueAt:      now.Add(time.Duration(cumulative) * time.Second),
			Status:     "pending",
			Message:    msg,
			CreatedAt:  now,
		}
		if err := r.runs.Save(ctx, run); err != nil {
			return err
		}
	}
	return nil
}

// RunDue sends every pending step whose time has arrived.
func (r *EscalationRunner) RunDue(ctx context.Context, now time.Time) error {
	if r == nil {
		return nil
	}
	runs, err := r.runs.Due(ctx, now, 100)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if run.Message == nil {
			_ = r.runs.MarkSent(ctx, run.ID)
			continue
		}
		policy, err := r.policies.GetByID(ctx, run.PolicyID)
		if err != nil || run.StepIndex < 0 || run.StepIndex >= len(policy.Steps) {
			_ = r.runs.MarkSent(ctx, run.ID)
			continue
		}
		if err := r.sendStep(ctx, run.OrgID, policy.Steps[run.StepIndex], run.Message, now); err != nil {
			// Leave the step pending so the next tick retries; the message is
			// preserved and the step is idempotent enough for a paging target.
			continue
		}
		_ = r.runs.MarkSent(ctx, run.ID)
	}
	return nil
}

// Cancel cancels pending steps for an instance.
func (r *EscalationRunner) Cancel(ctx context.Context, orgID, ruleID, labelsHash string) error {
	if r == nil {
		return nil
	}
	return r.runs.CancelForInstance(ctx, orgID, ruleID, labelsHash)
}

func (r *EscalationRunner) sendStep(ctx context.Context, orgID string, step notificationdomain.EscalationStep, msg *notificationdomain.Message, at time.Time) error {
	var errs []error
	if len(step.ContactPointIDs) > 0 && r.dispatcher != nil {
		if _, err := r.dispatcher.SendToPointIDs(ctx, orgID, step.ContactPointIDs, msg); err != nil {
			errs = append(errs, err)
		}
	}
	if step.ScheduleID != "" && r.onCall != nil && r.dispatcher != nil {
		shift, err := r.onCall.CurrentShift(ctx, orgID, step.ScheduleID, at)
		if errors.Is(err, ErrNoCurrentShift) {
			// Disabled schedule: nothing to page, but not a delivery failure.
		} else if err != nil {
			errs = append(errs, err)
		} else if shift != nil && shift.UserEmail != "" {
			if err := r.dispatcher.SendToEmail(ctx, shift.UserEmail, msg); err != nil {
				errs = append(errs, fmt.Errorf("on-call email to %s: %w", shift.UserEmail, err))
			}
		}
	}
	return errors.Join(errs...)
}
