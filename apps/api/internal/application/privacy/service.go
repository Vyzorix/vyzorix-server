package privacy

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	orgapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/google/uuid"
)

var (
	ErrRepositoryMissing    = errors.New("privacy repository is not configured")
	ErrOverridesDisabled    = errors.New("privacy overrides are disabled by organisation policy")
	ErrUserRequired         = errors.New("user id is required")
	ErrErasureStatusInvalid = errors.New("erasure resolution must be anonymised or rejected")
)

type Repository interface {
	GetMember(ctx context.Context, userID string) (privacy.Settings, error)
	GetMembers(ctx context.Context, userIDs []string) (map[string]privacy.Settings, error)
	SaveMember(ctx context.Context, userID string, settings privacy.Settings) error
	RecordAccess(ctx context.Context, event privacy.AccessEvent) error
	ListAccess(ctx context.Context, orgID, subjectUserID string, limit int) ([]privacy.AccessEvent, error)
	CreateErasure(ctx context.Context, request *privacy.ErasureRequest) error
	OpenErasure(ctx context.Context, orgID, userID string) (*privacy.ErasureRequest, error)
	ListErasureByUser(ctx context.Context, orgID, userID string, limit int) ([]*privacy.ErasureRequest, error)
	ListErasureByOrg(ctx context.Context, orgID, status string, limit int) ([]*privacy.ErasureRequest, error)
	FindErasure(ctx context.Context, id string) (*privacy.ErasureRequest, error)
	ResolveErasure(ctx context.Context, id, orgID, resolverID, status, resolution string, at time.Time) (bool, error)
	RecentUnmask(ctx context.Context, orgID, actorID, deviceID string, since time.Time) (bool, error)
	AnonymiseAccessActorEmail(ctx context.Context, orgID, userID string) error
	AnonymiseErasureReason(ctx context.Context, orgID, userID string) error
	DeleteAccessForSubject(ctx context.Context, orgID, subjectUserID string) error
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
	if value, ok := stringListPolicy(effective, policy.KeyPresenceAllowList); ok {
		out.PresenceAllowList = value
	}
	if value, ok := stringPolicy(effective, policy.KeyMemberDirectoryVisibility); ok {
		if value == privacy.DirectoryMembers || value == privacy.DirectoryAdmins {
			out.MemberDirectoryVisibility = value
		}
	}
	if value, ok := boolPolicy(effective, policy.KeyRedactMemberIPs); ok {
		out.RedactMemberIPs = value
	}
	if value, ok := boolPolicy(effective, policy.KeyRedactMemberEmails); ok {
		out.RedactMemberEmails = value
	}
	if value, ok := boolPolicy(effective, policy.KeyRedactMemberLocations); ok {
		out.RedactMemberLocations = value
	}
	if value, ok := boolPolicy(effective, policy.KeyRedactMemberTerminal); ok {
		out.RedactMemberTerminal = value
	}
	if value, ok := boolPolicy(effective, policy.KeyRedactMemberApps); ok {
		out.RedactMemberApps = value
	}
	if value, ok := boolPolicy(effective, policy.KeyHonourAuditHiding); ok {
		out.HonourAuditHiding = value
	}
	if value, ok := boolPolicy(effective, policy.KeyPrivacyUnmaskCritical); ok {
		out.UnmaskCritical = value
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

func (s *Service) UpdateMember(ctx context.Context, orgID, userID string, next privacy.Settings) (privacy.Settings, []string, error) {
	next = next.Normalise()
	if err := next.Validate(); err != nil {
		return privacy.Settings{}, nil, err
	}
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return privacy.Settings{}, nil, err
	}
	current, err := s.GetMember(ctx, userID)
	if err != nil {
		return privacy.Settings{}, nil, err
	}
	if !orgPolicy.AllowMemberOverrides &&
		(next.HideIP != current.HideIP ||
			next.HideLastSeen != current.HideLastSeen ||
			next.HideActiveStatus != current.HideActiveStatus ||
			next.HideFromAudit != current.HideFromAudit ||
			next.HideEmail != current.HideEmail ||
			next.HideAvatar != current.HideAvatar ||
			next.HideRole != current.HideRole ||
			next.HideJoinedAt != current.HideJoinedAt ||
			next.HideLocation != current.HideLocation ||
			next.HideTerminal != current.HideTerminal ||
			next.HideApps != current.HideApps ||
			next.InvisibleUntil != current.InvisibleUntil) {
		return privacy.Settings{}, nil, ErrOverridesDisabled
	}

	changed := make([]string, 0, 10)
	if next.HideIP != current.HideIP {
		changed = append(changed, "hide_ip")
	}
	if next.HideLastSeen != current.HideLastSeen {
		changed = append(changed, "hide_last_seen")
	}
	if next.HideActiveStatus != current.HideActiveStatus {
		changed = append(changed, "hide_active_status")
	}
	if next.HideFromAudit != current.HideFromAudit {
		changed = append(changed, "hide_from_audit")
	}
	if next.HideEmail != current.HideEmail {
		changed = append(changed, "hide_email")
	}
	if next.HideAvatar != current.HideAvatar {
		changed = append(changed, "hide_avatar")
	}
	if next.HideRole != current.HideRole {
		changed = append(changed, "hide_role")
	}
	if next.HideJoinedAt != current.HideJoinedAt {
		changed = append(changed, "hide_joined_at")
	}
	if next.HideLocation != current.HideLocation {
		changed = append(changed, "hide_location")
	}
	if next.HideTerminal != current.HideTerminal {
		changed = append(changed, "hide_terminal")
	}
	if next.HideApps != current.HideApps {
		changed = append(changed, "hide_apps")
	}
	if next.InvisibleUntil != current.InvisibleUntil {
		changed = append(changed, "invisible_until")
	}
	if !next.DND.Equal(current.DND) {
		changed = append(changed, "dnd")
	}
	if !next.Contact.Equal(current.Contact) {
		changed = append(changed, "contact")
	}

	if err := s.repo.SaveMember(ctx, userID, next); err != nil {
		return privacy.Settings{}, nil, err
	}

	return next, changed, nil
}

type MemberVisibility struct {
	LastSeen bool
	Active   bool
	Email    bool
	Avatar   bool
	Role     bool
	JoinedAt bool
	Location bool
	// Status is the subject's declared presence label, when one is active. It is
	// public by design; invisibility still clears it.
	Status privacy.Status
}

func (s *Service) MemberVisibility(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	subjects []string,
) (map[string]MemberVisibility, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return nil, err
	}
	settings, err := s.repo.GetMembers(ctx, subjects)
	if err != nil {
		return nil, err
	}

	out := make(map[string]MemberVisibility, len(subjects))
	now := time.Now()
	presenceAllowed := !viewerAdmin && orgPolicy.PresenceAllowed(viewerID)
	for _, subject := range subjects {
		isSelf := subject == viewerID
		// A missing row means "no settings", which is what GetMember already
		// reports for a member who never changed anything. Treating it as a failed
		// read would hide a member's own fields from themselves and hide every
		// member from admins. A real read failure is the error path above, and that
		// stays fail-closed.
		subjectSettings := settings[subject]
		if !isSelf && !viewerAdmin && subjectSettings.InvisibleAt(now) {
			out[subject] = MemberVisibility{}
			continue
		}
		visibility := MemberVisibility{
			LastSeen: orgPolicy.LastSeenVisible(isSelf, viewerAdmin, subjectSettings),
			Active:   orgPolicy.ActiveVisible(isSelf, viewerAdmin, subjectSettings),
			Email:    orgPolicy.EmailVisible(isSelf, viewerAdmin, subjectSettings),
			Avatar:   orgPolicy.AvatarVisible(isSelf, viewerAdmin, subjectSettings),
			Role:     orgPolicy.RoleVisible(isSelf, viewerAdmin, subjectSettings),
			JoinedAt: orgPolicy.JoinedAtVisible(isSelf, viewerAdmin, subjectSettings),
			Location: orgPolicy.LocationVisible(isSelf, viewerAdmin, subjectSettings),
			Status:   subjectSettings.Status,
		}
		if !isSelf && presenceAllowed {
			visibility.LastSeen = true
			visibility.Active = true
		}
		out[subject] = visibility
	}

	return out, nil
}

// MemberDirectoryAdminsOnly reports whether the organisation restricts other
// members' records to administrators. A policy read failure denies non-admins:
// the directory is a read of other people's data, so it fails closed.
func (s *Service) MemberDirectoryAdminsOnly(ctx context.Context, orgID string) bool {
	if s == nil {
		return false
	}
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return true
	}

	return orgPolicy.MemberDirectoryVisibility == privacy.DirectoryAdmins
}

func (s *Service) LocationVisible(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	subjectID string,
) (bool, error) {
	return s.surfaceVisible(ctx, orgID, viewerID, viewerAdmin, subjectID,
		func(p privacy.Policy, isSelf, isAdmin bool, settings privacy.Settings) bool {
			return p.LocationVisible(isSelf, isAdmin, settings)
		})
}

// TerminalVisible reports whether the viewer may read the subject's command
// history, terminal sessions and recordings.
func (s *Service) TerminalVisible(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	subjectID string,
) (bool, error) {
	return s.surfaceVisible(ctx, orgID, viewerID, viewerAdmin, subjectID,
		func(p privacy.Policy, isSelf, isAdmin bool, settings privacy.Settings) bool {
			return p.TerminalVisible(isSelf, isAdmin, settings)
		})
}

// AppsVisible reports whether the viewer may read the subject's installed-app
// inventory, app logs and per-app activity.
func (s *Service) AppsVisible(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	subjectID string,
) (bool, error) {
	return s.surfaceVisible(ctx, orgID, viewerID, viewerAdmin, subjectID,
		func(p privacy.Policy, isSelf, isAdmin bool, settings privacy.Settings) bool {
			return p.AppsVisible(isSelf, isAdmin, settings)
		})
}

// surfaceVisible applies one visibility rule with the two rules that outrank
// every surface: self/admin, and time-boxed invisibility.
func (s *Service) surfaceVisible(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	subjectID string,
	allowed func(privacy.Policy, bool, bool, privacy.Settings) bool,
) (bool, error) {
	if s.repo == nil {
		return false, ErrRepositoryMissing
	}
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return false, err
	}
	settings, err := s.GetMember(ctx, subjectID)
	if err != nil {
		return false, err
	}
	isSelf := subjectID == viewerID
	// Invisibility outranks every other visibility rule.
	if !isSelf && !viewerAdmin && settings.InvisibleAt(time.Now()) {
		return false, nil
	}

	return allowed(orgPolicy, isSelf, viewerAdmin, settings), nil
}

func (s *Service) AuditRedaction(
	ctx context.Context,
	orgID, viewerID string,
	viewerAdmin bool,
	actors []string,
) (map[string]privacy.Redaction, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}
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
		isSelf := actor == viewerID
		actorSettings := settings[actor]
		out[actor] = privacy.Redaction{
			HideActor: !isSelf && !orgPolicy.ActorVisible(viewerAdmin, actorSettings),
			HideIP:    !orgPolicy.IPVisible(isSelf, viewerAdmin, actorSettings),
		}
	}

	return out, nil
}

// DNDState reports whether a quiet window is active for the member and which
// delivery channels it covers. A nil channel list means every channel: the
// organisation's quiet hours are organisation-wide, so they always cover all of
// them.
func (s *Service) DNDState(ctx context.Context, orgID, userID string, now time.Time) (bool, []string, error) {
	settings, err := s.GetMember(ctx, userID)
	if err != nil {
		return false, nil, err
	}
	orgPolicy, err := s.Policy(ctx, orgID)
	if err != nil {
		return false, nil, err
	}
	if orgPolicy.InQuietHours(now) {
		return true, nil, nil
	}
	if settings.DND.Active(now) {
		return true, settings.DND.Channels, nil
	}

	return false, nil, nil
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

func (s *Service) RecordAccess(ctx context.Context, event privacy.AccessEvent) error {
	if s.repo == nil {
		return ErrRepositoryMissing
	}
	if event.ActorUserID == "" || event.SubjectUserID == "" || event.ActorUserID == event.SubjectUserID {
		return nil
	}
	if !privacy.ValidAccessAction(string(event.Action)) {
		return fmt.Errorf("unknown privacy access action %q", event.Action)
	}

	return s.repo.RecordAccess(ctx, event)
}

// RecentUnmask reports whether this administrator already produced an unmask
// event for this device since the cutoff. It is the durable form of the notice
// throttle, so two API instances agree about what was already recorded.
func (s *Service) RecentUnmask(ctx context.Context, orgID, actorID, deviceID string, since time.Time) (bool, error) {
	if s.repo == nil {
		return false, ErrRepositoryMissing
	}

	return s.repo.RecentUnmask(ctx, orgID, actorID, deviceID, since)
}

func (s *Service) AccessLog(ctx context.Context, orgID, subjectUserID string, limit int) ([]privacy.AccessEvent, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	return s.repo.ListAccess(ctx, orgID, subjectUserID, limit)
}

// RequestErasure records a member's erasure request. An open request is returned
// as-is: asking twice must not create a second queue item.
func (s *Service) RequestErasure(ctx context.Context, orgID, userID, reason string) (*privacy.ErasureRequest, bool, error) {
	if s.repo == nil {
		return nil, false, ErrRepositoryMissing
	}
	if userID == "" {
		return nil, false, ErrUserRequired
	}
	open, err := s.repo.OpenErasure(ctx, orgID, userID)
	if err != nil {
		return nil, false, err
	}
	if open != nil {
		return open, false, nil
	}

	request := &privacy.ErasureRequest{
		ID:          uuid.NewString(),
		OrgID:       orgID,
		UserID:      userID,
		Reason:      reason,
		Status:      privacy.ErasurePending,
		RequestedAt: time.Now(),
	}
	if err := s.repo.CreateErasure(ctx, request); err != nil {
		// Two concurrent requests can both find no open request; the unique index
		// refuses the second insert. Return the winner rather than a failure.
		if existing, findErr := s.repo.OpenErasure(ctx, orgID, userID); findErr == nil && existing != nil {
			return existing, false, nil
		}

		return nil, false, err
	}

	return request, true, nil
}

// ErasureRequests returns a member's own requests.
func (s *Service) ErasureRequests(ctx context.Context, orgID, userID string, limit int) ([]*privacy.ErasureRequest, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}

	return s.repo.ListErasureByUser(ctx, orgID, userID, clampErasureLimit(limit))
}

// OrgErasureRequests returns an organisation's requests for an administrator.
func (s *Service) OrgErasureRequests(ctx context.Context, orgID, status string, limit int) ([]*privacy.ErasureRequest, error) {
	if s.repo == nil {
		return nil, ErrRepositoryMissing
	}

	return s.repo.ListErasureByOrg(ctx, orgID, status, clampErasureLimit(limit))
}

// ResolveErasure closes a pending request. An "anonymised" resolution performs
// the organisation-scoped erasure: the member's access-log actor email is
// cleared, their own transparency log is removed, and the caller is expected to
// anonymise audit attribution through the member service.
func (s *Service) ResolveErasure(ctx context.Context, orgID, requestID, resolverID, status, resolution string) (bool, error) {
	if s.repo == nil {
		return false, ErrRepositoryMissing
	}
	if !privacy.ValidErasureStatus(status) {
		return false, ErrErasureStatusInvalid
	}

	resolved, err := s.repo.ResolveErasure(ctx, requestID, orgID, resolverID, status, resolution, time.Now())
	if err != nil || !resolved {
		return resolved, err
	}

	if privacy.ErasureStatus(status) == privacy.ErasureAnonymised {
		request, findErr := s.repo.FindErasure(ctx, requestID)
		if findErr != nil {
			return true, findErr
		}
		if request != nil {
			if err := s.repo.AnonymiseAccessActorEmail(ctx, orgID, request.UserID); err != nil {
				return true, err
			}
			// The request's own free text is personal data too: an erasure that
			// left the member's reason behind would be a partial erase.
			if err := s.repo.AnonymiseErasureReason(ctx, orgID, request.UserID); err != nil {
				return true, err
			}
			if err := s.repo.DeleteAccessForSubject(ctx, orgID, request.UserID); err != nil {
				return true, err
			}
		}
	}

	return true, nil
}

func clampErasureLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 50
	}

	return limit
}
