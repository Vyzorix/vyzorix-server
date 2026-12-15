package approval

import (
	"errors"
	"testing"
	"time"
)

func TestNewRequestValidates(t *testing.T) {
	now := time.Now()
	if _, err := NewRequest("id", "org", "actor", "nope", "dev", "a long enough reason", now); !errors.Is(err, ErrActionInvalid) {
		t.Fatalf("err = %v, want ErrActionInvalid", err)
	}
	if _, err := NewRequest("id", "org", "actor", ActionTerminal, "dev", "short", now); !errors.Is(err, ErrReasonShort) {
		t.Fatalf("err = %v, want ErrReasonShort", err)
	}
	request, err := NewRequest("id", "org", "actor", ActionTerminal, "dev", "a long enough reason", now)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if request.Status != StatusPending || !request.ExpiresAt.Equal(now.Add(DefaultTTL)) {
		t.Fatalf("request = %+v", request)
	}
}

func TestCanApproveRefusesSelfAndNonPending(t *testing.T) {
	request := Request{Status: StatusPending, RequestedBy: "actor"}
	if err := request.CanApprove("actor"); !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("err = %v, want ErrSelfApproval", err)
	}
	if err := request.CanApprove("other"); err != nil {
		t.Fatalf("another administrator must be allowed: %v", err)
	}
	request.Status = StatusConsumed
	if err := request.CanApprove("other"); !errors.Is(err, ErrNotPending) {
		t.Fatalf("err = %v, want ErrNotPending", err)
	}
}

func TestConsumableRules(t *testing.T) {
	now := time.Now()
	request := Request{
		Status: StatusApproved, ApprovedBy: "approver", RequestedBy: "actor",
		Action: ActionTerminal, ResourceID: "dev-1", ExpiresAt: now.Add(time.Minute),
	}
	if err := request.Consumable("actor", ActionTerminal, "dev-1", now); err != nil {
		t.Fatalf("a fresh approval must be consumable: %v", err)
	}
	if err := request.Consumable("someone-else", ActionTerminal, "dev-1", now); !errors.Is(err, ErrNotYours) {
		t.Fatalf("err = %v, want ErrNotYours", err)
	}
	if err := request.Consumable("actor", ActionSecrets, "dev-1", now); !errors.Is(err, ErrActionInvalid) {
		t.Fatalf("err = %v, want ErrActionInvalid", err)
	}
	if err := request.Consumable("actor", ActionTerminal, "dev-2", now); !errors.Is(err, ErrNotYours) {
		t.Fatalf("err = %v, want ErrNotYours for another device", err)
	}
	used := now
	request.ConsumedAt = &used
	if err := request.Consumable("actor", ActionTerminal, "dev-1", now); !errors.Is(err, ErrAlreadyUsed) {
		t.Fatalf("err = %v, want ErrAlreadyUsed", err)
	}
}
