package privacy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	orgapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	privacyapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	domainprivacy "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
)

type fakeRepository struct {
	settings map[string]domainprivacy.Settings
	saved    map[string]domainprivacy.Settings
	access   []domainprivacy.AccessEvent
	erasure  []*domainprivacy.ErasureRequest
	// openErasure is a scripted sequence for OpenErasure: one element per call.
	openErasure      []*domainprivacy.ErasureRequest
	createErasureErr error
	getErr           error
	getMembersErr    error
	saveErr          error
}

func (r *fakeRepository) GetMember(_ context.Context, userID string) (domainprivacy.Settings, error) {
	if r.getErr != nil {
		return domainprivacy.Settings{}, r.getErr
	}

	return r.settings[userID].Normalise(), nil
}

func (r *fakeRepository) GetMembers(_ context.Context, userIDs []string) (map[string]domainprivacy.Settings, error) {
	if r.getMembersErr != nil {
		return nil, r.getMembersErr
	}
	out := make(map[string]domainprivacy.Settings, len(userIDs))
	for _, userID := range userIDs {
		out[userID] = r.settings[userID].Normalise()
	}

	return out, nil
}

func (r *fakeRepository) RecordAccess(_ context.Context, event domainprivacy.AccessEvent) error {
	r.access = append(r.access, event)
	return nil
}

func (r *fakeRepository) ListAccess(_ context.Context, _, _ string, _ int) ([]domainprivacy.AccessEvent, error) {
	return r.access, nil
}

func (r *fakeRepository) SaveMember(_ context.Context, userID string, settings domainprivacy.Settings) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	if r.saved == nil {
		r.saved = make(map[string]domainprivacy.Settings)
	}
	r.saved[userID] = settings

	return nil
}

type fakePolicies struct {
	values map[string]orgapp.Resolved
	err    error
}

func (p *fakePolicies) Effective(_ context.Context, _ string) (map[string]orgapp.Resolved, error) {
	if p.err != nil {
		return nil, p.err
	}

	return p.values, nil
}

func newService(repo privacyapp.Repository, policies privacyapp.PolicyReader) *privacyapp.Service {
	return privacyapp.NewService(repo, policies)
}

func TestEffectiveReturnsDefaults(t *testing.T) {
	service := newService(&fakeRepository{}, &fakePolicies{})

	settings, orgPolicy, active, err := service.Effective(context.Background(), "org-1", "user-1")
	if err != nil {
		t.Fatalf("Effective returned %v", err)
	}
	if settings.DND.Timezone != "UTC" || len(settings.DND.Days) != 0 {
		t.Fatalf("settings were not normalised: %+v", settings)
	}
	if !orgPolicy.AllowMemberOverrides || orgPolicy.PresenceVisibility != domainprivacy.PresenceEveryone {
		t.Fatalf("policy defaults = %+v", orgPolicy)
	}
	if active {
		t.Fatal("DND must be inactive by default")
	}
}

func TestUpdateMemberReturnsChangedFields(t *testing.T) {
	repo := &fakeRepository{}
	service := newService(repo, &fakePolicies{})

	next := domainprivacy.Settings{
		HideIP: true,
		DND:    domainprivacy.DND{Enabled: true, StartMinute: 60, EndMinute: 120},
	}
	_, changed, err := service.UpdateMember(context.Background(), "org-1", "user-1", next)
	if err != nil {
		t.Fatalf("UpdateMember returned %v", err)
	}
	if len(changed) != 2 || changed[0] != "hide_ip" || changed[1] != "dnd" {
		t.Fatalf("changed = %v, want [hide_ip dnd]", changed)
	}
	if repo.saved["user-1"].DND.Timezone != "UTC" {
		t.Fatalf("saved settings were not normalised: %+v", repo.saved["user-1"])
	}
}

func TestUpdateMemberNoChanges(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {HideIP: true, DND: domainprivacy.DND{Timezone: "UTC", Days: []int{}}},
	}}
	service := newService(repo, &fakePolicies{})

	current, err := service.GetMember(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("GetMember returned %v", err)
	}
	_, changed, err := service.UpdateMember(context.Background(), "org-1", "user-1", current)
	if err != nil {
		t.Fatalf("UpdateMember returned %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("changed = %v, want none", changed)
	}
}

func TestUpdateMemberRejectsVisibilityWhenOverridesDisabled(t *testing.T) {
	cases := []struct {
		name     string
		settings domainprivacy.Settings
	}{
		{"hide_ip", domainprivacy.Settings{HideIP: true}},
		{"hide_terminal", domainprivacy.Settings{HideTerminal: true}},
		{"hide_apps", domainprivacy.Settings{HideApps: true}},
		{"invisible_until", domainprivacy.Settings{InvisibleUntil: time.Now().Add(time.Hour).UnixMilli()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepository{}
			policies := &fakePolicies{values: map[string]orgapp.Resolved{
				policy.KeyMemberPrivacyOverrides: {Value: false},
			}}
			service := newService(repo, policies)

			_, _, err := service.UpdateMember(context.Background(), "org-1", "user-1", tc.settings)
			if !errors.Is(err, privacyapp.ErrOverridesDisabled) {
				t.Fatalf("err = %v, want ErrOverridesDisabled", err)
			}
			if len(repo.saved) != 0 {
				t.Fatal("a rejected update must not be saved")
			}
		})
	}
}

// TestUpdateMemberReportsSurfaceChanges pins the audit vocabulary: a change to a
// terminal or app visibility must be named, or the audit event says nothing.
func TestUpdateMemberReportsSurfaceChanges(t *testing.T) {
	repo := &fakeRepository{}
	service := newService(repo, &fakePolicies{})

	_, changed, err := service.UpdateMember(context.Background(), "org-1", "user-1",
		domainprivacy.Settings{HideTerminal: true, HideApps: true})
	if err != nil {
		t.Fatalf("UpdateMember returned %v", err)
	}
	if len(changed) != 2 || changed[0] != "hide_terminal" || changed[1] != "hide_apps" {
		t.Fatalf("changed = %v, want [hide_terminal hide_apps]", changed)
	}
}

func TestUpdateMemberAllowsDNDWhenOverridesDisabled(t *testing.T) {
	repo := &fakeRepository{}
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyMemberPrivacyOverrides: {Value: false},
	}}
	service := newService(repo, policies)

	_, changed, err := service.UpdateMember(context.Background(), "org-1", "user-1",
		domainprivacy.Settings{DND: domainprivacy.DND{Enabled: true, StartMinute: 60, EndMinute: 120}})
	if err != nil {
		t.Fatalf("UpdateMember returned %v", err)
	}
	if len(changed) != 1 || changed[0] != "dnd" {
		t.Fatalf("changed = %v, want [dnd]", changed)
	}
}

func TestUpdateMemberValidates(t *testing.T) {
	service := newService(&fakeRepository{}, &fakePolicies{})

	_, _, err := service.UpdateMember(context.Background(), "org-1", "user-1",
		domainprivacy.Settings{DND: domainprivacy.DND{StartMinute: 1440}})
	if !errors.Is(err, domainprivacy.ErrValidation) {
		t.Fatalf("err = %v, want ErrValidation", err)
	}
}

func TestMemberVisibilityMatrix(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"hidden": {
			HideLastSeen: true, HideActiveStatus: true, HideEmail: true,
			HideAvatar: true, HideRole: true, HideJoinedAt: true,
		},
	}}
	service := newService(repo, &fakePolicies{})
	ctx := context.Background()

	member, err := service.MemberVisibility(ctx, "org-1", "viewer", false, []string{"hidden"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if member["hidden"] != (privacyapp.MemberVisibility{}) {
		t.Fatalf("member visibility = %+v, want every field hidden", member["hidden"])
	}

	self, err := service.MemberVisibility(ctx, "org-1", "hidden", false, []string{"hidden"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if self["hidden"] != (privacyapp.MemberVisibility{LastSeen: true, Active: true, Email: true, Avatar: true, Role: true, JoinedAt: true, Location: true}) {
		t.Fatalf("self visibility = %+v, want every field visible", self["hidden"])
	}

	admin, err := service.MemberVisibility(ctx, "org-1", "admin", true, []string{"hidden"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if admin["hidden"] != (privacyapp.MemberVisibility{LastSeen: true, Active: true, Email: true, Avatar: true, Role: true, JoinedAt: true, Location: true}) {
		t.Fatalf("admin visibility = %+v, want every field visible", admin["hidden"])
	}
}

func TestMemberVisibilityDefaults(t *testing.T) {
	service := newService(&fakeRepository{}, &fakePolicies{})

	visibility, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	want := privacyapp.MemberVisibility{LastSeen: true, Active: true, Email: false, Avatar: true, Role: true, JoinedAt: true}
	if visibility["user-1"] != want {
		t.Fatalf("visibility = %+v, want %+v", visibility["user-1"], want)
	}
}

func TestMemberVisibilityPresenceAdmins(t *testing.T) {
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyPresenceVisibility: {Value: domainprivacy.PresenceAdmins},
		policy.KeyRedactMemberEmails: {Value: false},
	}}
	service := newService(&fakeRepository{}, policies)

	visibility, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	want := privacyapp.MemberVisibility{LastSeen: false, Active: false, Email: true, Avatar: true, Role: true, JoinedAt: true}
	if visibility["user-1"] != want {
		t.Fatalf("visibility = %+v, want %+v", visibility["user-1"], want)
	}
}

func TestMemberVisibilityEmailRedaction(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {HideEmail: true},
	}}
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyRedactMemberEmails: {Value: false},
	}}
	service := newService(repo, policies)

	member, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if member["user-1"].Email {
		t.Fatal("a member must not see a hidden email")
	}

	self, err := service.MemberVisibility(context.Background(), "org-1", "user-1", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if !self["user-1"].Email {
		t.Fatal("the subject must see their own email")
	}
}

func TestMemberVisibilityOverridesDisabled(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {
			HideLastSeen: true, HideActiveStatus: true, HideEmail: true,
			HideAvatar: true, HideRole: true, HideJoinedAt: true,
		},
	}}
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyMemberPrivacyOverrides: {Value: false},
		policy.KeyRedactMemberEmails:     {Value: false},
	}}
	service := newService(repo, policies)

	visibility, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	want := privacyapp.MemberVisibility{LastSeen: true, Active: true, Email: true, Avatar: true, Role: true, JoinedAt: true}
	if visibility["user-1"] != want {
		t.Fatalf("visibility = %+v, want %+v", visibility["user-1"], want)
	}
}

func TestMemberVisibilityFailsOnRepositoryError(t *testing.T) {
	service := newService(&fakeRepository{getMembersErr: errors.New("database unavailable")}, &fakePolicies{})

	if _, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"user-1"}); err == nil {
		t.Fatal("a repository error must be returned")
	}
}

func TestAuditRedactionMatrix(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"hidden": {HideFromAudit: true, HideIP: true},
	}}
	service := newService(repo, &fakePolicies{})
	ctx := context.Background()

	member, err := service.AuditRedaction(ctx, "org-1", "viewer", false, []string{"hidden"})
	if err != nil {
		t.Fatalf("AuditRedaction returned %v", err)
	}
	if !member["hidden"].HideActor || !member["hidden"].HideIP {
		t.Fatalf("member redaction = %+v, want actor and IP hidden", member["hidden"])
	}

	self, err := service.AuditRedaction(ctx, "org-1", "hidden", false, []string{"hidden"})
	if err != nil {
		t.Fatalf("AuditRedaction returned %v", err)
	}
	if self["hidden"].HideActor || self["hidden"].HideIP {
		t.Fatalf("self redaction = %+v, want nothing hidden", self["hidden"])
	}

	admin, err := service.AuditRedaction(ctx, "org-1", "admin", true, []string{"hidden"})
	if err != nil {
		t.Fatalf("AuditRedaction returned %v", err)
	}
	if admin["hidden"].HideActor || admin["hidden"].HideIP {
		t.Fatalf("admin redaction = %+v, want nothing hidden", admin["hidden"])
	}
}

func TestAuditRedactionHonoursOrganisationPolicy(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"hidden": {HideFromAudit: true},
	}}
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyHonourAuditHiding: {Value: false},
		policy.KeyRedactMemberIPs:   {Value: false},
	}}
	service := newService(repo, policies)

	redaction, err := service.AuditRedaction(context.Background(), "org-1", "viewer", false, []string{"hidden"})
	if err != nil {
		t.Fatalf("AuditRedaction returned %v", err)
	}
	if redaction["hidden"].HideActor || redaction["hidden"].HideIP {
		t.Fatalf("redaction = %+v, want nothing hidden", redaction["hidden"])
	}
}

func TestAuditRedactionHidesAnonymousIP(t *testing.T) {
	service := newService(&fakeRepository{}, &fakePolicies{})

	redaction, err := service.AuditRedaction(context.Background(), "org-1", "viewer", false, []string{""})
	if err != nil {
		t.Fatalf("AuditRedaction returned %v", err)
	}
	if !redaction[""].HideIP {
		t.Fatal("an anonymous actor's IP must be hidden from a member")
	}
}

func TestInDND(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {DND: domainprivacy.DND{Enabled: true, StartMinute: 60, EndMinute: 120, Timezone: "UTC"}},
	}}
	service := newService(repo, &fakePolicies{})

	active, channels, err := service.DNDState(context.Background(), "org-1", "user-1", time.Date(2026, 1, 15, 1, 30, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("DNDState returned %v", err)
	}
	if !active {
		t.Fatal("01:30 must be inside the 01:00-02:00 window")
	}
	if len(channels) != 0 {
		t.Fatalf("a window without a channel list must cover every channel, got %v", channels)
	}
}

func TestDNDStateReturnsTheMemberChannels(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {DND: domainprivacy.DND{
			Enabled: true, StartMinute: 60, EndMinute: 120, Timezone: "UTC",
			Channels: []string{"push"},
		}},
	}}
	service := newService(repo, &fakePolicies{})

	active, channels, err := service.DNDState(context.Background(), "org-1", "user-1", time.Date(2026, 1, 15, 1, 30, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("DNDState returned %v", err)
	}
	if !active || len(channels) != 1 || channels[0] != "push" {
		t.Fatalf("DNDState = (%v, %v), want the push-only window", active, channels)
	}
}

func TestInDNDIncludesOrganisationQuietHours(t *testing.T) {
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyOrgQuietHours: {Value: "22:00-06:00"},
	}}
	service := newService(&fakeRepository{}, policies)

	active, channels, err := service.DNDState(context.Background(), "org-1", "user-1", time.Date(2026, 1, 15, 23, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("DNDState returned %v", err)
	}
	if !active {
		t.Fatal("23:00 must be inside the organisation quiet window")
	}
	if len(channels) != 0 {
		t.Fatalf("organisation quiet hours must cover every channel, got %v", channels)
	}
}

func TestServiceWithoutRepository(t *testing.T) {
	service := newService(nil, &fakePolicies{})

	if _, err := service.GetMember(context.Background(), "user-1"); !errors.Is(err, privacyapp.ErrRepositoryMissing) {
		t.Fatalf("GetMember err = %v, want ErrRepositoryMissing", err)
	}
	if _, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"user-1"}); !errors.Is(err, privacyapp.ErrRepositoryMissing) {
		t.Fatalf("MemberVisibility err = %v, want ErrRepositoryMissing", err)
	}
	if _, err := service.AuditRedaction(context.Background(), "org-1", "viewer", false, []string{"user-1"}); !errors.Is(err, privacyapp.ErrRepositoryMissing) {
		t.Fatalf("AuditRedaction err = %v, want ErrRepositoryMissing", err)
	}
}

func TestUpdateMemberRejectsEveryVisibilityFieldWhenOverridesDisabled(t *testing.T) {
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyMemberPrivacyOverrides: {Value: false},
	}}
	service := newService(&fakeRepository{}, policies)

	changes := []domainprivacy.Settings{
		{HideIP: true},
		{HideLastSeen: true},
		{HideActiveStatus: true},
		{HideFromAudit: true},
		{HideEmail: true},
		{HideAvatar: true},
		{HideRole: true},
		{HideJoinedAt: true},
		{InvisibleUntil: time.Now().Add(time.Hour).UnixMilli()},
	}
	for _, next := range changes {
		if _, _, err := service.UpdateMember(context.Background(), "org-1", "user-1", next); !errors.Is(err, privacyapp.ErrOverridesDisabled) {
			t.Fatalf("UpdateMember(%+v) err = %v, want ErrOverridesDisabled", next, err)
		}
	}
}

func TestMemberVisibilityInvisibleHidesEverything(t *testing.T) {
	now := time.Now()
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"hidden": {InvisibleUntil: now.Add(time.Hour).UnixMilli()},
	}}
	service := newService(repo, &fakePolicies{})

	member, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"hidden"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if member["hidden"] != (privacyapp.MemberVisibility{}) {
		t.Fatalf("member visibility = %+v, want everything hidden", member["hidden"])
	}

	self, err := service.MemberVisibility(context.Background(), "org-1", "hidden", false, []string{"hidden"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if self["hidden"] != (privacyapp.MemberVisibility{LastSeen: true, Active: true, Email: true, Avatar: true, Role: true, JoinedAt: true, Location: true}) {
		t.Fatalf("self visibility = %+v, want everything visible", self["hidden"])
	}

	admin, err := service.MemberVisibility(context.Background(), "org-1", "admin", true, []string{"hidden"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if admin["hidden"] != (privacyapp.MemberVisibility{LastSeen: true, Active: true, Email: true, Avatar: true, Role: true, JoinedAt: true, Location: true}) {
		t.Fatalf("admin visibility = %+v, want everything visible", admin["hidden"])
	}
}

func TestMemberVisibilityInvisibleExpired(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {InvisibleUntil: time.Now().Add(-time.Hour).UnixMilli()},
	}}
	service := newService(repo, &fakePolicies{})

	visibility, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	want := privacyapp.MemberVisibility{LastSeen: true, Active: true, Email: false, Avatar: true, Role: true, JoinedAt: true}
	if visibility["user-1"] != want {
		t.Fatalf("visibility = %+v, want %+v", visibility["user-1"], want)
	}
}

func TestMemberVisibilityPresenceAllowList(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {HideLastSeen: true, HideActiveStatus: true},
	}}
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyPresenceVisibility: {Value: domainprivacy.PresenceAdmins},
		policy.KeyPresenceAllowList:  {Value: []string{"viewer-1"}},
		policy.KeyRedactMemberEmails: {Value: false},
	}}
	service := newService(repo, policies)

	allowed, err := service.MemberVisibility(context.Background(), "org-1", "viewer-1", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if !allowed["user-1"].LastSeen || !allowed["user-1"].Active {
		t.Fatalf("allow-listed viewer visibility = %+v, want presence visible", allowed["user-1"])
	}

	other, err := service.MemberVisibility(context.Background(), "org-1", "viewer-2", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if other["user-1"].LastSeen || other["user-1"].Active {
		t.Fatalf("other viewer visibility = %+v, want presence hidden", other["user-1"])
	}
}

func TestMemberVisibilityPresenceAllowListDoesNotOverrideInvisibility(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {InvisibleUntil: time.Now().Add(time.Hour).UnixMilli()},
	}}
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyPresenceAllowList: {Value: []string{"viewer-1"}},
	}}
	service := newService(repo, policies)

	visibility, err := service.MemberVisibility(context.Background(), "org-1", "viewer-1", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if visibility["user-1"] != (privacyapp.MemberVisibility{}) {
		t.Fatalf("visibility = %+v, want everything hidden", visibility["user-1"])
	}
}

func TestUpdateMemberInvisibleUntilChanged(t *testing.T) {
	service := newService(&fakeRepository{}, &fakePolicies{})
	next := domainprivacy.Settings{InvisibleUntil: time.Now().Add(time.Hour).UnixMilli()}

	_, changed, err := service.UpdateMember(context.Background(), "org-1", "user-1", next)
	if err != nil {
		t.Fatalf("UpdateMember returned %v", err)
	}
	if len(changed) != 1 || changed[0] != "invisible_until" {
		t.Fatalf("changed = %v, want [invisible_until]", changed)
	}
}

func TestMemberVisibilityLocation(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {HideLocation: true},
	}}
	service := newService(repo, &fakePolicies{})

	member, err := service.MemberVisibility(context.Background(), "org-1", "viewer", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if member["user-1"].Location {
		t.Fatal("a member must not see a hidden location")
	}

	self, err := service.MemberVisibility(context.Background(), "org-1", "user-1", false, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if !self["user-1"].Location {
		t.Fatal("the subject must see their own location")
	}

	admin, err := service.MemberVisibility(context.Background(), "org-1", "admin", true, []string{"user-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if !admin["user-1"].Location {
		t.Fatal("an admin must see the location")
	}
}

func TestLocationVisibleSingleDevice(t *testing.T) {
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"user-1": {HideLocation: true},
	}}
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyRedactMemberLocations: {Value: false},
	}}
	service := newService(repo, policies)

	visible, err := service.LocationVisible(context.Background(), "org-1", "viewer", false, "user-1")
	if err != nil {
		t.Fatalf("LocationVisible returned %v", err)
	}
	if visible {
		t.Fatal("hide_location must hide the location from a member")
	}

	self, err := service.LocationVisible(context.Background(), "org-1", "user-1", false, "user-1")
	if err != nil {
		t.Fatalf("LocationVisible returned %v", err)
	}
	if !self {
		t.Fatal("the subject must see their own location")
	}
}

func TestLocationVisibleHonoursInvisibility(t *testing.T) {
	now := time.Now()
	// Policy allows location for members, so only invisibility can hide it.
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyRedactMemberLocations: {Value: false},
	}}
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"hidden":  {InvisibleUntil: now.Add(time.Hour).UnixMilli()},
		"visible": {},
		"expired": {InvisibleUntil: now.Add(-time.Hour).UnixMilli()},
	}}
	service := newService(repo, policies)
	ctx := context.Background()

	cases := []struct {
		name    string
		viewer  string
		subject string
		admin   bool
		want    bool
	}{
		{"invisible hides from other members", "viewer", "hidden", false, false},
		{"invisible never hides from the subject", "hidden", "hidden", false, true},
		{"invisible never hides from admins", "admin", "hidden", true, true},
		{"visible member is shown", "viewer", "visible", false, true},
		{"expired invisibility is ignored", "viewer", "expired", false, true},
	}
	for _, tc := range cases {
		got, err := service.LocationVisible(ctx, "org-1", tc.viewer, tc.admin, tc.subject)
		if err != nil {
			t.Fatalf("%s: LocationVisible returned %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// sparseRepository returns only the settings rows that exist, like the SQL
// repository does when a member has never written a privacy setting.
type sparseRepository struct {
	fakeRepository
	present map[string]bool
}

func (r *sparseRepository) GetMembers(_ context.Context, userIDs []string) (map[string]domainprivacy.Settings, error) {
	out := make(map[string]domainprivacy.Settings, len(userIDs))
	for _, userID := range userIDs {
		if r.present[userID] {
			out[userID] = r.settings[userID].Normalise()
		}
	}

	return out, nil
}

func TestMemberVisibilityTreatsAMissingSettingsRowAsDefaults(t *testing.T) {
	service := newService(&sparseRepository{present: map[string]bool{}}, &fakePolicies{})
	ctx := context.Background()

	// A member with no settings row still sees their own fields.
	self, err := service.MemberVisibility(ctx, "org-1", "subject-1", false, []string{"subject-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if !self["subject-1"].LastSeen || !self["subject-1"].Active || !self["subject-1"].Avatar {
		t.Fatalf("a member lost sight of their own profile: %+v", self["subject-1"])
	}

	// An admin still sees the member.
	admin, err := service.MemberVisibility(ctx, "org-1", "admin-1", true, []string{"subject-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if !admin["subject-1"].LastSeen || !admin["subject-1"].Email {
		t.Fatalf("an admin lost sight of a member with no settings row: %+v", admin["subject-1"])
	}

	// Another member sees the defaults, which hide nothing about presence.
	other, err := service.MemberVisibility(ctx, "org-1", "viewer-1", false, []string{"subject-1"})
	if err != nil {
		t.Fatalf("MemberVisibility returned %v", err)
	}
	if !other["subject-1"].LastSeen {
		t.Fatalf("default settings must not hide presence: %+v", other["subject-1"])
	}
}

func TestTerminalAndAppVisibilityHonourSettingsAndInvisibility(t *testing.T) {
	now := time.Now()
	policies := &fakePolicies{values: map[string]orgapp.Resolved{
		policy.KeyRedactMemberTerminal: {Value: false},
		policy.KeyRedactMemberApps:     {Value: false},
	}}
	repo := &fakeRepository{settings: map[string]domainprivacy.Settings{
		"hider":     {HideTerminal: true, HideApps: true},
		"invisible": {InvisibleUntil: now.Add(time.Hour).UnixMilli()},
		"open":      {},
	}}
	service := newService(repo, policies)
	ctx := context.Background()

	cases := []struct {
		name    string
		surface string
		viewer  string
		subject string
		admin   bool
		want    bool
	}{
		{"terminal hidden by the owner", "terminal", "viewer", "hider", false, false},
		{"apps hidden by the owner", "apps", "viewer", "hider", false, false},
		{"terminal never hidden from the subject", "terminal", "hider", "hider", false, true},
		{"apps never hidden from an admin", "apps", "admin", "hider", true, true},
		{"invisibility hides the terminal", "terminal", "viewer", "invisible", false, false},
		{"invisibility hides the apps", "apps", "viewer", "invisible", false, false},
		{"open surfaces are visible", "terminal", "viewer", "open", false, true},
	}
	for _, tc := range cases {
		var (
			got bool
			err error
		)
		if tc.surface == "terminal" {
			got, err = service.TerminalVisible(ctx, "org-1", tc.viewer, tc.admin, tc.subject)
		} else {
			got, err = service.AppsVisible(ctx, "org-1", tc.viewer, tc.admin, tc.subject)
		}
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func (r *fakeRepository) CreateErasure(_ context.Context, request *domainprivacy.ErasureRequest) error {
	if r.createErasureErr != nil {
		return r.createErasureErr
	}
	r.erasure = append(r.erasure, request)

	return nil
}

func (r *fakeRepository) OpenErasure(context.Context, string, string) (*domainprivacy.ErasureRequest, error) {
	if len(r.openErasure) == 0 {
		return nil, nil
	}
	next := r.openErasure[0]
	r.openErasure = r.openErasure[1:]

	return next, nil
}

func (r *fakeRepository) ListErasureByUser(context.Context, string, string, int) ([]*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *fakeRepository) ListErasureByOrg(context.Context, string, string, int) ([]*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *fakeRepository) FindErasure(context.Context, string) (*domainprivacy.ErasureRequest, error) {
	return nil, nil
}

func (r *fakeRepository) ResolveErasure(context.Context, string, string, string, string, string, time.Time) (bool, error) {
	return false, nil
}

func (r *fakeRepository) RecentUnmask(context.Context, string, string, string, time.Time) (bool, error) {
	return false, nil
}

func (r *fakeRepository) AnonymiseAccessActorEmail(context.Context, string, string) error {
	return nil
}

func (r *fakeRepository) AnonymiseErasureReason(context.Context, string, string) error {
	return nil
}

func (r *fakeRepository) DeleteAccessForSubject(context.Context, string, string) error {
	return nil
}

func TestRequestErasureCreatesOneRequest(t *testing.T) {
	repo := &fakeRepository{}
	service := newService(repo, &fakePolicies{})

	request, created, err := service.RequestErasure(context.Background(), "org-1", "user-1", "please erase")
	if err != nil {
		t.Fatalf("RequestErasure returned %v", err)
	}
	if !created || request == nil {
		t.Fatalf("created = %v, request = %v", created, request)
	}
	if len(repo.erasure) != 1 {
		t.Fatalf("stored %d requests, want 1", len(repo.erasure))
	}
}

func TestRequestErasureReturnsTheOpenRequest(t *testing.T) {
	existing := &domainprivacy.ErasureRequest{ID: "open-1", Status: domainprivacy.ErasurePending}
	repo := &fakeRepository{openErasure: []*domainprivacy.ErasureRequest{existing}}
	service := newService(repo, &fakePolicies{})

	request, created, err := service.RequestErasure(context.Background(), "org-1", "user-1", "again")
	if err != nil {
		t.Fatalf("RequestErasure returned %v", err)
	}
	if created || request == nil || request.ID != "open-1" {
		t.Fatalf("created = %v, request = %v, want the open request", created, request)
	}
	if len(repo.erasure) != 0 {
		t.Fatal("a second request must not be stored while one is open")
	}
}

// TestRequestErasureRaceReturnsTheWinner covers the concurrent case: both callers
// see no open request, the unique index refuses the second insert, and the loser
// must get the winner's request rather than an error.
func TestRequestErasureRaceReturnsTheWinner(t *testing.T) {
	winner := &domainprivacy.ErasureRequest{ID: "winner-1", Status: domainprivacy.ErasurePending}
	repo := &fakeRepository{
		createErasureErr: errors.New("UNIQUE constraint failed: privacy_erasure_requests.org_id, privacy_erasure_requests.user_id"),
		openErasure:      []*domainprivacy.ErasureRequest{nil, winner},
	}
	service := newService(repo, &fakePolicies{})

	request, created, err := service.RequestErasure(context.Background(), "org-1", "user-1", "race")
	if err != nil {
		t.Fatalf("RequestErasure returned %v", err)
	}
	if created || request == nil || request.ID != "winner-1" {
		t.Fatalf("created = %v, request = %v, want the winner", created, request)
	}
}
