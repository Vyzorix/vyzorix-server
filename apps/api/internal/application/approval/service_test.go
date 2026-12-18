package approval_test

import (
	"context"
	"errors"
	"testing"
	"time"

	approvalapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/approval"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/approval"
)

type fakeRepo struct {
	requests map[string]*approval.Request
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{requests: map[string]*approval.Request{}}
}

func (r *fakeRepo) Create(_ context.Context, request *approval.Request) error {
	clone := *request
	r.requests[request.ID] = &clone

	return nil
}

func (r *fakeRepo) Find(_ context.Context, id string) (*approval.Request, error) {
	return r.requests[id], nil
}

func (r *fakeRepo) ListByOrg(context.Context, string, string, int) ([]*approval.Request, error) {
	return nil, nil
}

func (r *fakeRepo) Approve(_ context.Context, id, _, approverID string, now time.Time) (bool, error) {
	request := r.requests[id]
	if request == nil || request.Status != approval.StatusPending || request.RequestedBy == approverID {
		return false, nil
	}
	request.Status = approval.StatusApproved
	request.ApprovedBy = approverID
	request.ApprovedAt = &now

	return true, nil
}

func (r *fakeRepo) Reject(_ context.Context, id, _, _ string, now time.Time) (bool, error) {
	request := r.requests[id]
	if request == nil || request.Status != approval.StatusPending {
		return false, nil
	}
	request.Status = approval.StatusRejected
	request.ApprovedAt = &now

	return true, nil
}

func (r *fakeRepo) Consume(_ context.Context, id, _, actorID, action, resourceID string, now time.Time) (bool, error) {
	request := r.requests[id]
	if request == nil || request.Status != approval.StatusApproved || request.RequestedBy != actorID ||
		request.Action != action || (request.ResourceID != "" && request.ResourceID != resourceID) ||
		request.ConsumedAt != nil || !now.Before(request.ExpiresAt) {
		return false, nil
	}
	request.Status = approval.StatusConsumed
	request.ConsumedAt = &now

	return true, nil
}

func TestRequestApproveConsume(t *testing.T) {
	repo := newFakeRepo()
	service := approvalapp.NewService(repo)
	ctx := context.Background()

	request, err := service.Request(ctx, "org-1", "actor", approval.ActionTerminal, "dev-1", "debug a failure")
	if err != nil {
		t.Fatalf("Request: %v", err)
	}
	if err := service.Approve(ctx, "org-1", request.ID, "actor"); !errors.Is(err, approval.ErrSelfApproval) {
		t.Fatalf("self-approval err = %v", err)
	}
	if err := service.Approve(ctx, "org-1", request.ID, "approver"); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if err := service.Consume(ctx, "org-1", request.ID, "actor", approval.ActionTerminal, "dev-1"); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if err := service.Consume(ctx, "org-1", request.ID, "actor", approval.ActionTerminal, "dev-1"); err == nil {
		t.Fatal("an approval must authorise exactly one use")
	}
}
