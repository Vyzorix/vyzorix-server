// Package compliance exposes the records a compliance workflow needs: the
// organisation's consent ledger and a member's data bundle for a DSAR.
package compliance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
	"github.com/google/uuid"
)

var ErrRepositoryMissing = errors.New("compliance repository is not configured")

// Repository reads the consent ledger.
type Repository interface {
	ListConsentsByOrg(ctx context.Context, orgID string, limit int) ([]legal.ConsentRecord, error)
	ListConsentsByUser(ctx context.Context, orgID, userID string) ([]legal.ConsentRecord, error)
}

// RequestRepository stores data-subject access requests.
type RequestRepository interface {
	Create(ctx context.Context, request *legal.DSARRequest) error
	Find(ctx context.Context, id string) (*legal.DSARRequest, error)
	ListByOrg(ctx context.Context, orgID, status string, limit int) ([]*legal.DSARRequest, error)
	ListByUser(ctx context.Context, orgID, userID string, limit int) ([]*legal.DSARRequest, error)
	Resolve(ctx context.Context, id, orgID, actorID, status, resolution string, at time.Time) (bool, error)
}

// PolicySource supplies the organisation's data-subject SLA. It is optional: a
// deployment without it uses the 30-day default.
type PolicySource interface {
	DSARSLA(ctx context.Context, orgID string) (time.Duration, error)
}

// defaultDSARSLA is the deadline used when the organisation has not set one. A
// request without a deadline is a request nobody can be late for.
const defaultDSARSLA = 30 * 24 * time.Hour

type Service struct {
	repo     Repository
	requests RequestRepository
	policies PolicySource
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// SetRequests wires the DSAR workflow store.
func (s *Service) SetRequests(requests RequestRepository) { s.requests = requests }

// SetPolicySource wires the organisation's DSAR SLA.
func (s *Service) SetPolicySource(policies PolicySource) { s.policies = policies }

// slaFor returns the organisation's answer deadline, or the default when the
// policy cannot be read. A deadline is member-facing, so an unreadable policy
// must not remove it.
func (s *Service) slaFor(ctx context.Context, orgID string) time.Duration {
	if s.policies == nil {
		return defaultDSARSLA
	}
	sla, err := s.policies.DSARSLA(ctx, orgID)
	if err != nil {
		return defaultDSARSLA
	}

	return sla
}

// RequestDSAR records one data-subject access request.
func (s *Service) RequestDSAR(ctx context.Context, orgID, actorID, userID, reason string) (*legal.DSARRequest, error) {
	if s.requests == nil {
		return nil, ErrRepositoryMissing
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, ErrUserRequired
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 500 {
		reason = reason[:500]
	}
	requestedAt := time.Now()
	request := &legal.DSARRequest{
		ID: uuid.NewString(), OrgID: orgID, UserID: userID, Reason: reason,
		Status: legal.DSARPending, RequestedBy: actorID, RequestedAt: requestedAt,
	}
	if sla := s.slaFor(ctx, orgID); sla > 0 {
		dueAt := requestedAt.Add(sla)
		request.DueAt = &dueAt
	}
	if err := s.requests.Create(ctx, request); err != nil {
		return nil, err
	}

	return request, nil
}

// DSARRequests lists the organisation's requests, optionally by status.
func (s *Service) DSARRequests(ctx context.Context, orgID, status string, limit int) ([]*legal.DSARRequest, error) {
	if s.requests == nil {
		return nil, ErrRepositoryMissing
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	return s.requests.ListByOrg(ctx, orgID, status, limit)
}

// MyDSARRequests lists the member's own requests.
func (s *Service) MyDSARRequests(ctx context.Context, orgID, userID string, limit int) ([]*legal.DSARRequest, error) {
	if s.requests == nil {
		return nil, ErrRepositoryMissing
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	return s.requests.ListByUser(ctx, orgID, userID, limit)
}

// ResolveDSAR closes a pending request and returns it, so a fulfilment can build
// the bundle for the member it names.
func (s *Service) ResolveDSAR(ctx context.Context, orgID, id, actorID, status, resolution string) (*legal.DSARRequest, bool, error) {
	if s.requests == nil {
		return nil, false, ErrRepositoryMissing
	}
	if status != legal.DSARFulfilled && status != legal.DSARRejected {
		return nil, false, ErrStatusInvalid
	}
	resolved, err := s.requests.Resolve(ctx, id, orgID, actorID, status, strings.TrimSpace(resolution), time.Now())
	if err != nil || !resolved {
		return nil, resolved, err
	}
	request, err := s.requests.Find(ctx, id)
	if err != nil {
		return nil, true, err
	}

	return request, true, nil
}

// Consents lists the organisation's accepted document versions, newest first.
func (s *Service) Consents(ctx context.Context, orgID string, limit int) ([]legal.ConsentRecord, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}

	return s.repo.ListConsentsByOrg(ctx, orgID, limit)
}

// ConsentsForUser is the consent part of a DSAR bundle.
func (s *Service) ConsentsForUser(ctx context.Context, orgID, userID string) ([]legal.ConsentRecord, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}

	return s.repo.ListConsentsByUser(ctx, orgID, userID)
}

// ErrUserRequired means a DSAR named no member.
var ErrUserRequired = errors.New("user id is required")

// ErrStatusInvalid means a resolution was neither fulfilled nor rejected.
var ErrStatusInvalid = errors.New("resolution must be fulfilled or rejected")
