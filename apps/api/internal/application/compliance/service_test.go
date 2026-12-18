package compliance_test

import (
	"context"
	"testing"
	"time"

	compliancesvc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/compliance"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
)

type fakeConsentRepo struct{}

func (fakeConsentRepo) ListConsentsByOrg(context.Context, string, int) ([]legal.ConsentRecord, error) {
	return nil, nil
}

func (fakeConsentRepo) ListConsentsByUser(context.Context, string, string) ([]legal.ConsentRecord, error) {
	return nil, nil
}

type fakeRequestRepo struct {
	requests map[string]*legal.DSARRequest
}

func newFakeRequestRepo() *fakeRequestRepo {
	return &fakeRequestRepo{requests: map[string]*legal.DSARRequest{}}
}

func (r *fakeRequestRepo) Create(_ context.Context, request *legal.DSARRequest) error {
	clone := *request
	r.requests[request.ID] = &clone

	return nil
}

func (r *fakeRequestRepo) Find(_ context.Context, id string) (*legal.DSARRequest, error) {
	return r.requests[id], nil
}

func (r *fakeRequestRepo) ListByOrg(_ context.Context, orgID, status string, _ int) ([]*legal.DSARRequest, error) {
	var out []*legal.DSARRequest
	for _, request := range r.requests {
		if request.OrgID != orgID || (status != "" && request.Status != status) {
			continue
		}
		out = append(out, request)
	}

	return out, nil
}

func (r *fakeRequestRepo) ListByUser(_ context.Context, orgID, userID string, _ int) ([]*legal.DSARRequest, error) {
	var out []*legal.DSARRequest
	for _, request := range r.requests {
		if request.OrgID == orgID && request.UserID == userID {
			out = append(out, request)
		}
	}

	return out, nil
}

func (r *fakeRequestRepo) Resolve(_ context.Context, id, orgID, actorID, status, resolution string, at time.Time) (bool, error) {
	request := r.requests[id]
	if request == nil || request.OrgID != orgID || request.Status != legal.DSARPending {
		return false, nil
	}
	request.Status = status
	request.ProcessedBy = actorID
	request.Resolution = resolution
	request.ProcessedAt = &at

	return true, nil
}

func TestDSARLifecycle(t *testing.T) {
	service := compliancesvc.NewService(fakeConsentRepo{})
	requests := newFakeRequestRepo()
	service.SetRequests(requests)
	ctx := context.Background()

	request, err := service.RequestDSAR(ctx, "org-1", "admin-1", "user-9", "audit request")
	if err != nil {
		t.Fatalf("RequestDSAR: %v", err)
	}
	if request.Status != legal.DSARPending {
		t.Fatalf("status = %q", request.Status)
	}

	listed, err := service.DSARRequests(ctx, "org-1", legal.DSARPending, 10)
	if err != nil || len(listed) != 1 {
		t.Fatalf("DSARRequests = (%d, %v)", len(listed), err)
	}

	fulfilled, resolved, err := service.ResolveDSAR(ctx, "org-1", request.ID, "admin-2", legal.DSARFulfilled, "")
	if err != nil || !resolved || fulfilled == nil || fulfilled.Status != legal.DSARFulfilled {
		t.Fatalf("ResolveDSAR = (%v, %v, %v)", fulfilled, resolved, err)
	}

	// A second resolution of the same request must fail: it is no longer pending.
	if _, resolved, err := service.ResolveDSAR(ctx, "org-1", request.ID, "admin-2", legal.DSARRejected, "late"); err != nil || resolved {
		t.Fatalf("a resolved request must not resolve twice: (%v, %v)", resolved, err)
	}

	if _, _, err := service.ResolveDSAR(ctx, "org-1", request.ID, "admin-2", "nope", ""); err == nil {
		t.Fatal("an unknown status must be rejected")
	}
}

type fakeSLA struct {
	sla time.Duration
	err error
}

func (f fakeSLA) DSARSLA(context.Context, string) (time.Duration, error) { return f.sla, f.err }

// TestDSARRequestGetsADeadline proves the SLA becomes a stored due date, and that
// an unreadable policy still leaves the member with the default deadline rather
// than no deadline at all.
func TestDSARRequestGetsADeadline(t *testing.T) {
	ctx := context.Background()

	for _, test := range []struct {
		name string
		sla  fakeSLA
		want time.Duration
	}{
		{"organisation sla", fakeSLA{sla: 7 * 24 * time.Hour}, 7 * 24 * time.Hour},
		{"policy read fails", fakeSLA{err: context.DeadlineExceeded}, 30 * 24 * time.Hour},
		{"no deadline configured", fakeSLA{sla: 0}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := compliancesvc.NewService(fakeConsentRepo{})
			service.SetRequests(newFakeRequestRepo())
			service.SetPolicySource(test.sla)

			request, err := service.RequestDSAR(ctx, "org-1", "admin-1", "user-9", "")
			if err != nil {
				t.Fatalf("RequestDSAR: %v", err)
			}
			if test.want == 0 {
				if request.DueAt != nil {
					t.Fatalf("due_at = %v, want no deadline", request.DueAt)
				}

				return
			}
			if request.DueAt == nil {
				t.Fatal("a deadline is required")
			}
			if got := request.DueAt.Sub(request.RequestedAt); got != test.want {
				t.Fatalf("deadline = %s, want %s", got, test.want)
			}
		})
	}
}
