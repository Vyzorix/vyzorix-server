package approval

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/approval"
	"github.com/google/uuid"
)

var ErrRepositoryMissing = errors.New("approval repository is not configured")

// Repository is the persistence boundary for sensitive-action approvals.
type Repository interface {
	Create(ctx context.Context, request *approval.Request) error
	Find(ctx context.Context, id string) (*approval.Request, error)
	ListByOrg(ctx context.Context, orgID, status string, limit int) ([]*approval.Request, error)
	Approve(ctx context.Context, id, orgID, approverID string, now time.Time) (bool, error)
	Reject(ctx context.Context, id, orgID, actorID string, now time.Time) (bool, error)
	Consume(ctx context.Context, id, orgID, actorID, action, resourceID string, now time.Time) (bool, error)
}

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

func (s *Service) Request(ctx context.Context, orgID, actorID, action, resourceID, reason string) (*approval.Request, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}
	request, err := approval.NewRequest(uuid.NewString(), orgID, actorID, action, resourceID, reason, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, &request); err != nil {
		return nil, err
	}

	return &request, nil
}

func (s *Service) Approve(ctx context.Context, orgID, id, approverID string) error {
	if s.repo == nil {
		return ErrRepositoryMissing
	}
	request, err := s.repo.Find(ctx, id)
	if err != nil {
		return err
	}
	if request == nil || request.OrgID != orgID {
		return approval.ErrNotPending
	}
	if err := request.CanApprove(approverID); err != nil {
		return err
	}
	approved, err := s.repo.Approve(ctx, id, orgID, approverID, s.now())
	if err != nil {
		return err
	}
	if !approved {
		return approval.ErrNotPending
	}

	return nil
}

func (s *Service) Reject(ctx context.Context, orgID, id, actorID string) error {
	if s.repo == nil {
		return ErrRepositoryMissing
	}
	rejected, err := s.repo.Reject(ctx, id, orgID, actorID, s.now())
	if err != nil {
		return err
	}
	if !rejected {
		return approval.ErrNotPending
	}

	return nil
}

// Find returns one approval, or nil when it does not exist.
func (s *Service) Find(ctx context.Context, id string) (*approval.Request, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}

	return s.repo.Find(ctx, id)
}

func (s *Service) List(ctx context.Context, orgID, status string, limit int) ([]*approval.Request, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}

	return s.repo.ListByOrg(ctx, orgID, status, limit)
}

// Consume spends an approval on one action. It re-reads the row so the domain
// rules decide, then lets the atomic UPDATE be the second check.
func (s *Service) Consume(ctx context.Context, orgID, id, actorID, action, resourceID string) error {
	if s.repo == nil {
		return ErrRepositoryMissing
	}
	request, err := s.repo.Find(ctx, id)
	if err != nil {
		return err
	}
	if request == nil || request.OrgID != orgID {
		return approval.ErrNotApproved
	}
	now := s.now()
	if err := request.Consumable(actorID, action, resourceID, now); err != nil {
		return err
	}
	consumed, err := s.repo.Consume(ctx, id, orgID, actorID, action, resourceID, now)
	if err != nil {
		return err
	}
	if !consumed {
		return fmt.Errorf("%w: it expired or was used", approval.ErrAlreadyUsed)
	}

	return nil
}
