package privacy

import (
	"context"
	"errors"
	"strconv"
	"time"

	orgapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
)

var (
	ErrRepositoryMissing = errors.New("privacy repository is not configured")
	ErrOverridesDisabled = errors.New("privacy overrides are disabled by organisation policy")
	ErrUserRequired      = errors.New("user id is required")
)

type Repository interface {
	GetMember(ctx context.Context, userID string) (privacy.Settings, error)
	GetMembers(ctx context.Context, userIDs []string) (map[string]privacy.Settings, error)
	SaveMember(ctx context.Context, userID string, settings privacy.Settings) error
}

type PolicyReader interface {
	Effective(ctx context.Context, orgID string) (map[string]orgapp.Resolved, error)
}

type Service struct {
	repo     Repository
	policies PolicyReader
}

func NewService(repo Repository, policies PolicyReader) *Service {
	return &Service{repo: repo, policies: policies}
}

func (s *Service) GetMember(ctx context.Context, userID string) (privacy.Settings, error) {
	if userID == "" {
		return privacy.Settings{}, ErrUserRequired
	}
	if s.repo == nil {
		return privacy.Settings{}, ErrRepositoryMissing
	}

	settings, err := s.repo.GetMember(ctx, userID)
	if err != nil {
		return privacy.Settings{}, err
	}

	return settings.Normalise(), nil
}

func (s *Service) Policy(ctx context.Context, orgID string) (privacy.Policy, error) {
	out := privacy.DefaultPolicy()
	if s.policies == nil || orgID == "" {
		return out, nil
	}

	effective, err := s.policies.Effective(ctx, orgID)
	if err != nil {
		return privacy.Policy{}, err
	}

	if value, ok := boolPolicy(effective, policy.KeyMemberPrivacyOverrides); ok {
		out.AllowMemberOverrides = value
	}
	if value, ok := stringPolicy(effective, policy.KeyPresenceVisibility); ok {
		if value == privacy.PresenceEveryone || value == privacy.PresenceAdmins {
			out.PresenceVisibility = value
		}
	}
	if value, ok := boolPolicy(effective, policy.KeyRedactMemberIPs); ok {
		out.RedactMemberIPs = value
	}
	if value, ok := boolPolicy(effective, policy.KeyHonourAuditHiding); ok {
		out.HonourAuditHiding = value
	}
	if value, ok := stringPolicy(effective, policy.KeyOrgQuietHours); ok {
		out.QuietHours = value
	}
	if value, ok := stringListPolicy(effective, policy.KeyOrgQuietDays); ok {
		out.QuietDays = parseDays(value)
	}

	return out, nil
}

func (s *Service) Effective(ctx context.Context, orgID, userID string) (privacy.Settings, privacy.Policy, bool, error) {
	settings, err := s.GetMember(ctx, userID)
	if err != nil {
		return privacy.Settings{}, privacy.Policy{}, false, err
	}
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return privacy.Settings{}, privacy.Policy{}, false, err
	}

	return settings, orgPolicy, orgPolicy.DND(time.Now(), settings), nil
}

func (s *Service) UpdateMember(ctx context.Context, orgID, userID string, next privacy.Settings) (privacy.Settings, error) {
	next = next.Normalise()
	if err := next.Validate(); err != nil {
		return privacy.Settings{}, err
	}

	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return privacy.Settings{}, err
	}
	current, err := s.GetMember(ctx, userID)
	if err != nil {
		return privacy.Settings{}, err
	}

	if !orgPolicy.AllowMemberOverrides &&
		(next.HideIP != current.HideIP ||
			next.HideLastSeen != current.HideLastSeen ||
			next.HideFromAudit != current.HideFromAudit) {
		return privacy.Settings{}, ErrOverridesDisabled
	}

	if err := s.repo.SaveMember(ctx, userID, next); err != nil {
		return privacy.Settings{}, err
	}

	return next, nil
}

func (s *Service) LastSeenVisibility(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	subjects []string,
) (map[string]bool, error) {
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return nil, err
	}
	settings, err := s.repo.GetMembers(ctx, subjects)
	if err != nil {
		return nil, err
	}

	out := make(map[string]bool, len(subjects))
	for _, subject := range subjects {
		out[subject] = orgPolicy.LastSeenVisible(subject == viewerID, viewerAdmin, settings[subject])
	}

	return out, nil
}

func (s *Service) AuditRedaction(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	actors []string,
) (map[string]privacy.Redaction, error) {
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return nil, err
	}
	settings, err := s.repo.GetMembers(ctx, actors)
	if err != nil {
		return nil, err
	}

	out := make(map[string]privacy.Redaction, len(actors))
	for _, actor := range actors {
		if actor == "" {
			continue
		}
		isSelf := actor == viewerID
		actorSettings := settings[actor]
		out[actor] = privacy.Redaction{
			HideActor: !isSelf && !orgPolicy.ActorVisible(viewerAdmin, actorSettings),
			HideIP:    !orgPolicy.IPVisible(isSelf, viewerAdmin, actorSettings),
		}
	}

	return out, nil
}

func (s *Service) InDND(ctx context.Context, orgID, userID string, now time.Time) (bool, error) {
	settings, err := s.GetMember(ctx, userID)
	if err != nil {
		return false, err
	}
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return false, err
	}

	return orgPolicy.DND(now, settings), nil
}

func boolPolicy(effective map[string]orgapp.Resolved, key string) (bool, bool) {
	resolved, ok := effective[key]
	if !ok {
		return false, false
	}
	value, ok := resolved.Value.(bool)

	return value, ok
}

func stringPolicy(effective map[string]orgapp.Resolved, key string) (string, bool) {
	resolved, ok := effective[key]
	if !ok {
		return "", false
	}
	value, ok := resolved.Value.(string)

	return value, ok
}

func stringListPolicy(effective map[string]orgapp.Resolved, key string) ([]string, bool) {
	resolved, ok := effective[key]
	if !ok {
		return nil, false
	}

	return policy.ToStringSlice(resolved.Value)
}

func parseDays(values []string) []int {
	out := make([]int, 0, len(values))
	for _, value := range values {
		day, err := strconv.Atoi(value)
		if err == nil && day >= 0 && day <= 6 {
			out = append(out, day)
		}
	}

	return out
}
