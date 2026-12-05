package notification

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrOnCallNotFound is returned when a schedule does not exist.
var ErrOnCallNotFound = errors.New("on-call schedule not found")

// OnCallShift is one person's window on an on-call schedule.
type OnCallShift struct {
	StartsAt  time.Time
	EndsAt    time.Time
	UserID    string
	UserName  string
	UserEmail string
}

// OnCallSchedule is an org-scoped rotation of named shifts. A schedule is
// resolved at notification time, so an escalation step can target whoever is
// on call right now.
type OnCallSchedule struct {
	CreatedAt time.Time
	UpdatedAt time.Time
	ID        string
	OrgID     string
	Name      string
	Timezone  string
	Shifts    []OnCallShift
	Enabled   bool
}

// Validate checks the schedule is well-formed.
func (s *OnCallSchedule) Validate() error {
	if strings.TrimSpace(s.OrgID) == "" {
		return errors.New("org_id is required")
	}
	if strings.TrimSpace(s.Name) == "" {
		return errors.New("name is required")
	}
	for _, shift := range s.Shifts {
		if strings.TrimSpace(shift.UserID) == "" {
			return errors.New("every shift needs a user")
		}
		if shift.EndsAt.IsZero() || !shift.EndsAt.After(shift.StartsAt) {
			return errors.New("every shift needs an end after its start")
		}
	}
	return nil
}

// CurrentShift returns the shift covering the instant, or nil.
func (s *OnCallSchedule) CurrentShift(at time.Time) *OnCallShift {
	for i := range s.Shifts {
		shift := &s.Shifts[i]
		if !at.Before(shift.StartsAt) && at.Before(shift.EndsAt) {
			return shift
		}
	}
	return nil
}

// OnCallRepository persists schedules.
type OnCallRepository interface {
	Save(ctx context.Context, schedule *OnCallSchedule) error
	GetByID(ctx context.Context, id string) (*OnCallSchedule, error)
	ListByOrg(ctx context.Context, orgID string) ([]*OnCallSchedule, error)
	Delete(ctx context.Context, id string) (bool, error)
}
