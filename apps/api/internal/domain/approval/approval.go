// Package approval holds the dual-control rules for sensitive actions: a second
// administrator must approve the action, the approval expires, and it authorises
// exactly one use.
package approval

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrActionInvalid = errors.New("approval action is not a sensitive action")
	ErrReasonShort   = errors.New("approval requires a reason of at least 8 characters")
	ErrSelfApproval  = errors.New("an approval must be given by a different administrator")
	ErrNotPending    = errors.New("the approval is not pending")
	ErrExpired       = errors.New("the approval has expired")
	ErrNotYours      = errors.New("the approval belongs to another requester")
	ErrNotApproved   = errors.New("the approval has not been approved")
	ErrAlreadyUsed   = errors.New("the approval has already been used")
)

// Sensitive actions a policy may require approval for.
const (
	ActionTerminal = "terminal"
	ActionSecrets  = "secrets"
)

// Statuses an approval moves through.
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"
	StatusConsumed = "consumed"
)

// DefaultTTL is how long an approval stays usable after it is given.
const DefaultTTL = 30 * time.Minute

// MinReasonLength keeps "x" from passing as justification.
const MinReasonLength = 8

// ValidAction reports whether action is one the approval workflow understands.
func ValidAction(action string) bool {
	return action == ActionTerminal || action == ActionSecrets
}

// Request is one dual-control approval.
type Request struct {
	ApprovedAt   *time.Time
	ConsumedAt   *time.Time
	CreatedAt    time.Time
	ExpiresAt    time.Time
	ID           string
	OrgID        string
	Action       string
	ResourceType string
	ResourceID   string
	Reason       string
	Status       string
	RequestedBy  string
	ApprovedBy   string
}

// NewRequest validates a request from an administrator.
func NewRequest(id, orgID, actorID, action, resourceID, reason string, now time.Time) (Request, error) {
	action = strings.TrimSpace(action)
	if !ValidAction(action) {
		return Request{}, ErrActionInvalid
	}
	reason = strings.TrimSpace(reason)
	if len(reason) < MinReasonLength {
		return Request{}, ErrReasonShort
	}

	return Request{
		ID: id, OrgID: orgID, Action: action, ResourceType: "device",
		ResourceID: strings.TrimSpace(resourceID), Reason: reason, Status: StatusPending,
		RequestedBy: actorID, CreatedAt: now, ExpiresAt: now.Add(DefaultTTL),
	}, nil
}

// CanApprove reports whether approver may approve this request. Self-approval is
// the thing dual control exists to prevent.
func (r Request) CanApprove(approverID string) error {
	if r.Status != StatusPending {
		return ErrNotPending
	}
	if approverID == "" || approverID == r.RequestedBy {
		return ErrSelfApproval
	}

	return nil
}

// Consumable reports whether actor may use this approval for this action and
// resource. An approval authorises one action on one resource, once.
func (r Request) Consumable(actorID, action, resourceID string, now time.Time) error {
	if r.Status != StatusApproved || r.ApprovedBy == "" {
		return ErrNotApproved
	}
	if r.RequestedBy != actorID {
		return ErrNotYours
	}
	if r.Action != action {
		return fmt.Errorf("%w: this approval is for %s", ErrActionInvalid, r.Action)
	}
	if resourceID != "" && r.ResourceID != "" && r.ResourceID != resourceID {
		return ErrNotYours
	}
	if r.ConsumedAt != nil {
		return ErrAlreadyUsed
	}
	if !now.Before(r.ExpiresAt) {
		return ErrExpired
	}

	return nil
}
