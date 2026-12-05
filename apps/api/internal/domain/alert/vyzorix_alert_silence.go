package alert

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrSilenceNotFound is returned when an alert silence does not exist.
var ErrSilenceNotFound = errors.New("alert silence not found")

// Silence suppresses delivery for a rule or one labeled instance until EndsAt.
// It never changes state: the instance keeps firing and stays visible.
type Silence struct {
	StartsAt   time.Time
	EndsAt     time.Time
	CreatedAt  time.Time
	ID         string
	OrgID      string
	RuleID     string
	LabelsHash string
	Reason     string
	CreatedBy  string
}

// Validate checks the silence is well-formed and still useful.
func (s *Silence) Validate(now time.Time) error {
	if strings.TrimSpace(s.OrgID) == "" {
		return errors.New("org_id is required")
	}
	if strings.TrimSpace(s.RuleID) == "" {
		return errors.New("rule_id is required")
	}
	if strings.TrimSpace(s.Reason) == "" {
		return errors.New("reason is required")
	}
	if s.EndsAt.IsZero() {
		return errors.New("ends_at is required")
	}
	if !s.EndsAt.After(now) {
		return errors.New("ends_at must be in the future")
	}
	start := s.StartsAt
	if start.IsZero() {
		start = now
	}
	if !s.EndsAt.After(start) {
		return errors.New("ends_at must be after starts_at")
	}
	return nil
}

// Active reports whether the silence covers the instant.
func (s *Silence) Active(at time.Time) bool {
	start := s.StartsAt
	if start.IsZero() {
		start = s.CreatedAt
	}
	return !at.Before(start) && at.Before(s.EndsAt)
}

// Matches reports whether the silence covers a rule/instance pair. An empty
// LabelsHash is a rule-wide silence.
func (s *Silence) Matches(ruleID, labelsHash string) bool {
	if s.RuleID != ruleID {
		return false
	}
	return s.LabelsHash == "" || s.LabelsHash == labelsHash
}

// SilenceRepository persists silences and answers dispatch suppression.
type SilenceRepository interface {
	Save(ctx context.Context, silence *Silence) error
	GetByID(ctx context.Context, id string) (*Silence, error)
	ListActiveByOrg(ctx context.Context, orgID string, at time.Time) ([]*Silence, error)
	ListByOrg(ctx context.Context, orgID string, at time.Time) ([]*Silence, error)
	IsSilenced(ctx context.Context, orgID, ruleID, labelsHash string, at time.Time) (bool, error)
	Delete(ctx context.Context, id string) (bool, error)
}
