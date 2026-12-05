package notifications

import (
	"context"
	"errors"
	"time"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

var (
	ErrContactPointNotFound = errors.New("contact point not found")
	ErrInvalidContactPoint  = errors.New("invalid contact point")
	// ErrContactPointInUse is returned when a routing policy still delivers to
	// the contact point.
	ErrContactPointInUse = errors.New("contact point is referenced by a notification policy")

	// ErrNoDelivery means delivery history is unavailable because no delivery
	// repository is wired, so there is nothing to report.
	ErrNoDelivery = errors.New("delivery history is not configured")
)

// PolicyReferenceChecker reports whether a routing policy still references a
// contact point.
type PolicyReferenceChecker interface {
	CountPoliciesReferencingContactPoint(ctx context.Context, orgID, contactPointID string) (int, error)
}

// ContactPointInput carries the mutable fields of a create/update request.
type ContactPointInput struct {
	OrgID      string
	Name       string
	Channel    notificationdomain.ChannelType
	Secret     string
	Config     map[string]string
	TemplateID string
	Enabled    bool
}

// Service provides contact point CRUD.
type Service struct {
	repo       notificationdomain.Repository
	deliveries notificationdomain.DeliveryRepository
	policyRefs PolicyReferenceChecker
}

// NewService creates a new contact point Service.
func NewService(repo notificationdomain.Repository) *Service {
	return &Service{repo: repo}
}

// SetPolicyReferenceChecker wires the routing-policy reference guard.
func (s *Service) SetPolicyReferenceChecker(checker PolicyReferenceChecker) {
	s.policyRefs = checker
}

// SetDeliveryRepository wires delivery reads for contact-point health.
func (s *Service) SetDeliveryRepository(repo notificationdomain.DeliveryRepository) {
	s.deliveries = repo
}

// LatestDelivery returns the most recent delivery for a contact point.
func (s *Service) LatestDelivery(ctx context.Context, orgID, contactPointID string) (*notificationdomain.Delivery, error) {
	if _, err := s.getScoped(ctx, orgID, contactPointID); err != nil {
		return nil, err
	}
	if s.deliveries == nil {
		return nil, ErrNoDelivery
	}
	deliveries, err := s.deliveries.ListByContactPoint(ctx, contactPointID, 1)
	if err != nil || len(deliveries) == 0 {
		return nil, err
	}
	return deliveries[0], nil
}

// ListDeliveries returns recent deliveries for a contact point.
func (s *Service) ListDeliveries(ctx context.Context, orgID, contactPointID string, limit int) ([]*notificationdomain.Delivery, error) {
	if _, err := s.getScoped(ctx, orgID, contactPointID); err != nil {
		return nil, err
	}
	if s.deliveries == nil {
		return nil, nil
	}
	return s.deliveries.ListByContactPoint(ctx, contactPointID, limit)
}

// Create validates and persists a contact point.
func (s *Service) Create(ctx context.Context, in *ContactPointInput) (*notificationdomain.ContactPoint, error) {
	now := time.Now()
	cp := &notificationdomain.ContactPoint{
		ID:         uuid.New(),
		CreatedAt:  now,
		UpdatedAt:  now,
		OrgID:      in.OrgID,
		Name:       in.Name,
		Channel:    in.Channel,
		Secret:     in.Secret,
		Config:     in.Config,
		TemplateID: in.TemplateID,
		Enabled:    in.Enabled,
	}
	if cp.Config == nil {
		cp.Config = make(map[string]string)
	}
	if err := cp.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidContactPoint, err)
	}
	if err := s.repo.Save(ctx, cp); err != nil {
		return nil, err
	}
	return cp, nil
}

// Update replaces mutable fields of an existing contact point.
func (s *Service) Update(ctx context.Context, orgID, id string, in *ContactPointInput) (*notificationdomain.ContactPoint, error) {
	cp, err := s.getScoped(ctx, orgID, id)
	if err != nil {
		return nil, err
	}

	cp.Name = in.Name
	cp.Channel = in.Channel
	// An empty secret means "keep the stored one"; the API never reads it back.
	if in.Secret != "" {
		cp.Secret = in.Secret
	}
	cp.Config = in.Config
	if cp.Config == nil {
		cp.Config = make(map[string]string)
	}
	cp.TemplateID = in.TemplateID
	cp.Enabled = in.Enabled
	cp.UpdatedAt = time.Now()

	if err := cp.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidContactPoint, err)
	}
	if err := s.repo.Save(ctx, cp); err != nil {
		return nil, err
	}
	return cp, nil
}

// Delete removes a contact point.
func (s *Service) Delete(ctx context.Context, orgID, id string) error {
	if _, err := s.getScoped(ctx, orgID, id); err != nil {
		return err
	}
	if s.policyRefs != nil {
		count, err := s.policyRefs.CountPoliciesReferencingContactPoint(ctx, orgID, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return ErrContactPointInUse
		}
	}
	deleted, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrContactPointNotFound
	}
	return nil
}

// Get returns one contact point.
func (s *Service) Get(ctx context.Context, orgID, id string) (*notificationdomain.ContactPoint, error) {
	return s.getScoped(ctx, orgID, id)
}

// List returns all contact points of an org.
func (s *Service) List(ctx context.Context, orgID string) ([]*notificationdomain.ContactPoint, error) {
	return s.repo.ListByOrg(ctx, orgID)
}

func (s *Service) getScoped(ctx context.Context, orgID, id string) (*notificationdomain.ContactPoint, error) {
	cp, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, notificationdomain.ErrNotFound) {
		return nil, ErrContactPointNotFound
	}
	if err != nil {
		return nil, err
	}
	if cp.OrgID != orgID {
		return nil, ErrContactPointNotFound
	}
	return cp, nil
}
