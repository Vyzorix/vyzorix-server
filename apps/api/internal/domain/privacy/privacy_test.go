package privacy

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDNDActiveSameDayWindow(t *testing.T) {
	dnd := DND{Enabled: true, StartMinute: 9 * 60, EndMinute: 17 * 60, Timezone: "UTC"}
	cases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before", time.Date(2026, 1, 15, 8, 59, 0, 0, time.UTC), false},
		{"start", time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC), true},
		{"inside", time.Date(2026, 1, 15, 12, 30, 0, 0, time.UTC), true},
		{"end is exclusive", time.Date(2026, 1, 15, 17, 0, 0, 0, time.UTC), false},
	}
	for _, tc := range cases {
		if got := dnd.Active(tc.now); got != tc.want {
			t.Errorf("%s: Active = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDNDActiveOvernightWindow(t *testing.T) {
	dnd := DND{Enabled: true, StartMinute: 22 * 60, EndMinute: 6 * 60, Timezone: "UTC"}
	cases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before start", time.Date(2026, 1, 15, 21, 59, 0, 0, time.UTC), false},
		{"start", time.Date(2026, 1, 15, 22, 0, 0, 0, time.UTC), true},
		{"after midnight", time.Date(2026, 1, 16, 5, 59, 0, 0, time.UTC), true},
		{"end is exclusive", time.Date(2026, 1, 16, 6, 0, 0, 0, time.UTC), false},
	}
	for _, tc := range cases {
		if got := dnd.Active(tc.now); got != tc.want {
			t.Errorf("%s: Active = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDNDActiveRespectsDays(t *testing.T) {
	// 2026-01-15 is a Thursday (4).
	dnd := DND{Enabled: true, StartMinute: 0, EndMinute: 1439, Days: []int{4}, Timezone: "UTC"}
	if !dnd.Active(time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("Thursday window should be active")
	}
	if dnd.Active(time.Date(2026, 1, 16, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("Friday window should not be active")
	}
}

func TestDNDActiveRespectsTimezone(t *testing.T) {
	dnd := DND{Enabled: true, StartMinute: 9 * 60, EndMinute: 17 * 60, Timezone: "America/New_York"}
	// 14:00 UTC in January is 09:00 EST.
	if !dnd.Active(time.Date(2026, 1, 15, 14, 0, 0, 0, time.UTC)) {
		t.Fatal("09:00 New York should be active")
	}
	// 13:00 UTC is 08:00 EST.
	if dnd.Active(time.Date(2026, 1, 15, 13, 0, 0, 0, time.UTC)) {
		t.Fatal("08:00 New York should not be active")
	}
}

func TestDNDActiveDisabledOrEmpty(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	if (DND{Enabled: false, StartMinute: 0, EndMinute: 1439, Timezone: "UTC"}).Active(now) {
		t.Fatal("a disabled window must not be active")
	}
	if (DND{Enabled: true, StartMinute: 60, EndMinute: 60, Timezone: "UTC"}).Active(now) {
		t.Fatal("an empty window must not be active")
	}
}

func TestDNDEqual(t *testing.T) {
	base := DND{Enabled: true, StartMinute: 60, EndMinute: 120, Days: []int{1, 2}, Timezone: "UTC"}
	if !base.Equal(base) {
		t.Fatal("identical values must compare equal")
	}
	if base.Equal(DND{Enabled: true, StartMinute: 60, EndMinute: 120, Days: []int{1}, Timezone: "UTC"}) {
		t.Fatal("different days must not compare equal")
	}
}

func TestDNDNormalise(t *testing.T) {
	got := (DND{Days: []int{3, 1, 3}}).Normalise()
	if got.Timezone != "UTC" {
		t.Fatalf("timezone = %q, want UTC", got.Timezone)
	}
	if len(got.Days) != 2 || got.Days[0] != 1 || got.Days[1] != 3 {
		t.Fatalf("days = %v, want [1 3]", got.Days)
	}
}

func TestSettingsValidate(t *testing.T) {
	valid := Settings{DND: DND{StartMinute: 0, EndMinute: 1439, Timezone: "Europe/London"}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid settings rejected: %v", err)
	}

	cases := []struct {
		name     string
		settings Settings
	}{
		{"start below zero", Settings{DND: DND{StartMinute: -1}}},
		{"start above day", Settings{DND: DND{StartMinute: 1440}}},
		{"end below zero", Settings{DND: DND{EndMinute: -1}}},
		{"end above day", Settings{DND: DND{EndMinute: 1440}}},
		{"unknown timezone", Settings{DND: DND{Timezone: "Mars/Olympus"}}},
		{"day below range", Settings{DND: DND{Days: []int{-1}}}},
		{"day above range", Settings{DND: DND{Days: []int{7}}}},
	}
	for _, tc := range cases {
		if err := tc.settings.Validate(); err == nil {
			t.Errorf("%s: Validate accepted invalid settings", tc.name)
		}
	}
}

func TestParseQuietHours(t *testing.T) {
	start, end, ok := ParseQuietHours("22:00-06:00")
	if !ok || start != 1320 || end != 360 {
		t.Fatalf("ParseQuietHours = %d, %d, %v", start, end, ok)
	}
	for _, value := range []string{"", "22:00", "25:00-06:00", "22:60-06:00", "a-b"} {
		if _, _, ok := ParseQuietHours(value); ok {
			t.Errorf("ParseQuietHours(%q) accepted invalid input", value)
		}
	}
}

func TestPseudonymIsStableAndOpaque(t *testing.T) {
	first := Pseudonym("org-1", "user-1")
	second := Pseudonym("org-1", "user-1")
	if first != second {
		t.Fatal("pseudonym must be stable")
	}
	if !strings.HasPrefix(first, "hidden:") || len(first) != len("hidden:")+12 {
		t.Fatalf("pseudonym shape = %q", first)
	}
	if strings.Contains(first, "org-1") || strings.Contains(first, "user-1") {
		t.Fatalf("pseudonym leaked an identifier: %q", first)
	}
	if first == Pseudonym("org-2", "user-1") || first == Pseudonym("org-1", "user-2") {
		t.Fatal("pseudonym must vary by organisation and user")
	}
}

func TestPolicyLastSeenVisibility(t *testing.T) {
	hidden := Settings{HideLastSeen: true}
	policy := DefaultPolicy()
	if !policy.LastSeenVisible(true, false, hidden) {
		t.Fatal("self must see their own last seen")
	}
	if !policy.LastSeenVisible(false, true, hidden) {
		t.Fatal("admin must see last seen")
	}
	if policy.LastSeenVisible(false, false, hidden) {
		t.Fatal("a member must not see a hidden last seen")
	}

	restricted := policy
	restricted.PresenceVisibility = PresenceAdmins
	if restricted.LastSeenVisible(false, false, Settings{}) {
		t.Fatal("presence=admins must hide last seen from members")
	}

	locked := policy
	locked.AllowMemberOverrides = false
	if !locked.LastSeenVisible(false, false, hidden) {
		t.Fatal("overrides disabled must make last seen visible")
	}
}

func TestPolicyIPVisibility(t *testing.T) {
	hidden := Settings{HideIP: true}
	policy := DefaultPolicy()
	if !policy.IPVisible(true, false, hidden) || !policy.IPVisible(false, true, hidden) {
		t.Fatal("self and admin must see the IP")
	}
	if policy.IPVisible(false, false, hidden) {
		t.Fatal("a member must not see a hidden IP")
	}

	unredacted := policy
	unredacted.RedactMemberIPs = false
	if unredacted.IPVisible(false, false, hidden) {
		t.Fatal("hide_ip must still hide the IP when redaction is off")
	}
	if !unredacted.IPVisible(false, false, Settings{}) {
		t.Fatal("an unhidden IP must be visible when redaction is off")
	}

	locked := policy
	locked.AllowMemberOverrides = false
	locked.RedactMemberIPs = false
	if !locked.IPVisible(false, false, hidden) {
		t.Fatal("overrides disabled must make the IP visible when redaction is off")
	}
}

func TestPolicyActorVisibility(t *testing.T) {
	hidden := Settings{HideFromAudit: true}
	policy := DefaultPolicy()
	if !policy.ActorVisible(true, hidden) {
		t.Fatal("admin must see the actor")
	}
	if policy.ActorVisible(false, hidden) {
		t.Fatal("a member must not see a hidden actor")
	}
	if !policy.ActorVisible(false, Settings{}) {
		t.Fatal("an unhidden actor must be visible")
	}

	ignored := policy
	ignored.HonourAuditHiding = false
	if !ignored.ActorVisible(false, hidden) {
		t.Fatal("honour_audit_hiding=false must show the actor")
	}
}

func TestPolicyInQuietHours(t *testing.T) {
	policy := Policy{QuietHours: "22:00-06:00", QuietDays: []int{4}}
	// 2026-01-15 is a Thursday (4).
	if !policy.InQuietHours(time.Date(2026, 1, 15, 23, 0, 0, 0, time.UTC)) {
		t.Fatal("Thursday 23:00 should be quiet")
	}
	if policy.InQuietHours(time.Date(2026, 1, 16, 23, 0, 0, 0, time.UTC)) {
		t.Fatal("Friday 23:00 should not be quiet")
	}
	if policy.InQuietHours(time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("Thursday noon should not be quiet")
	}
}

func TestPolicyActiveVisible(t *testing.T) {
	hidden := Settings{HideActiveStatus: true}
	policy := DefaultPolicy()
	if !policy.ActiveVisible(true, false, hidden) || !policy.ActiveVisible(false, true, hidden) {
		t.Fatal("self and admin must see active status")
	}
	if policy.ActiveVisible(false, false, hidden) {
		t.Fatal("a member must not see a hidden active status")
	}

	restricted := policy
	restricted.PresenceVisibility = PresenceAdmins
	if restricted.ActiveVisible(false, false, Settings{}) {
		t.Fatal("presence=admins must hide active status from members")
	}

	locked := policy
	locked.AllowMemberOverrides = false
	if !locked.ActiveVisible(false, false, hidden) {
		t.Fatal("overrides disabled must make active status visible")
	}
}

func TestPolicyEmailVisible(t *testing.T) {
	hidden := Settings{HideEmail: true}
	policy := DefaultPolicy()
	if !policy.EmailVisible(true, false, hidden) || !policy.EmailVisible(false, true, hidden) {
		t.Fatal("self and admin must see the email")
	}
	if policy.EmailVisible(false, false, hidden) {
		t.Fatal("a member must not see a hidden email")
	}
	if policy.EmailVisible(false, false, Settings{}) {
		t.Fatal("the default redaction policy must hide emails from members")
	}

	unredacted := policy
	unredacted.RedactMemberEmails = false
	if unredacted.EmailVisible(false, false, hidden) {
		t.Fatal("hide_email must still hide the email when redaction is off")
	}
	if !unredacted.EmailVisible(false, false, Settings{}) {
		t.Fatal("an unhidden email must be visible when redaction is off")
	}

	locked := policy
	locked.AllowMemberOverrides = false
	locked.RedactMemberEmails = false
	if !locked.EmailVisible(false, false, hidden) {
		t.Fatal("overrides disabled must make the email visible when redaction is off")
	}
}

func TestPolicyProfileFieldVisibility(t *testing.T) {
	policy := DefaultPolicy()
	if !policy.ProfileFieldVisible(true, false, true) || !policy.ProfileFieldVisible(false, true, true) {
		t.Fatal("self and admin must see a hidden profile field")
	}
	if policy.ProfileFieldVisible(false, false, true) {
		t.Fatal("a member must not see a hidden profile field")
	}
	if !policy.ProfileFieldVisible(false, false, false) {
		t.Fatal("an unhidden profile field must be visible")
	}

	locked := policy
	locked.AllowMemberOverrides = false
	if !locked.ProfileFieldVisible(false, false, true) {
		t.Fatal("overrides disabled must make profile fields visible")
	}
}

func TestSettingsEqual(t *testing.T) {
	base := Settings{
		HideIP: true, HideLastSeen: true, HideActiveStatus: true,
		HideFromAudit: true, HideEmail: true, HideAvatar: true,
		HideRole: true, HideJoinedAt: true,
		DND: DND{Enabled: true, StartMinute: 60, EndMinute: 120, Days: []int{1}, Timezone: "UTC"},
	}
	if !base.Equal(base) {
		t.Fatal("identical settings must compare equal")
	}
	changed := base
	changed.HideRole = false
	if base.Equal(changed) {
		t.Fatal("different settings must not compare equal")
	}
}

func TestSettingsInvisibleAt(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	settings := Settings{InvisibleUntil: now.Add(time.Hour).UnixMilli()}
	if !settings.InvisibleAt(now) {
		t.Fatal("a future invisible_until must be active")
	}
	if (Settings{InvisibleUntil: now.UnixMilli()}).InvisibleAt(now) {
		t.Fatal("invisible_until equal to now must not be active")
	}
	if (Settings{InvisibleUntil: now.Add(-time.Hour).UnixMilli()}).InvisibleAt(now) {
		t.Fatal("a past invisible_until must not be active")
	}
}

func TestSettingsValidateRejectsNegativeInvisibleUntil(t *testing.T) {
	if err := (Settings{InvisibleUntil: -1}).Validate(); !errors.Is(err, ErrValidation) {
		t.Fatalf("err = %v, want ErrValidation", err)
	}
}

func TestPolicyPresenceAllowed(t *testing.T) {
	policy := DefaultPolicy()
	if policy.PresenceAllowed("user-1") {
		t.Fatal("an empty allow-list must not allow anyone")
	}
	policy.PresenceAllowList = []string{"user-1"}
	if !policy.PresenceAllowed("user-1") || policy.PresenceAllowed("user-2") {
		t.Fatal("PresenceAllowed must match the allow-list exactly")
	}
}

func TestPolicyLocationVisible(t *testing.T) {
	hidden := Settings{HideLocation: true}
	policy := DefaultPolicy()
	if !policy.LocationVisible(true, false, hidden) || !policy.LocationVisible(false, true, hidden) {
		t.Fatal("self and admin must see the location")
	}
	if policy.LocationVisible(false, false, hidden) {
		t.Fatal("the default redaction policy must hide locations from members")
	}
	if policy.LocationVisible(false, false, Settings{}) {
		t.Fatal("the default redaction policy must hide locations even when not explicitly hidden")
	}

	unredacted := policy
	unredacted.RedactMemberLocations = false
	if unredacted.LocationVisible(false, false, hidden) {
		t.Fatal("hide_location must still hide the location when redaction is off")
	}
	if !unredacted.LocationVisible(false, false, Settings{}) {
		t.Fatal("an unhidden location must be visible when redaction is off")
	}

	locked := policy
	locked.AllowMemberOverrides = false
	locked.RedactMemberLocations = false
	if !locked.LocationVisible(false, false, hidden) {
		t.Fatal("overrides disabled must make the location visible when redaction is off")
	}
}

func TestOrgQuietHoursAreUTC(t *testing.T) {
	policy := DefaultPolicy()
	policy.QuietHours = "22:00-23:00"

	// 22:30 UTC rendered in a +05:30 zone is 04:00 the next day. A server-local
	// reading would miss the window; the contract fixes it to UTC.
	zone := time.FixedZone("IST", 5*3600+30*60)
	now := time.Date(2026, 1, 1, 22, 30, 0, 0, time.UTC).In(zone)
	if !policy.InQuietHours(now) {
		t.Fatalf("22:30 UTC in %s must be inside the quiet window", now.Location())
	}

	outside := time.Date(2026, 1, 1, 4, 0, 0, 0, time.UTC).In(zone)
	if policy.InQuietHours(outside) {
		t.Fatal("04:00 UTC must be outside the quiet window")
	}
}

func TestValidAccessActionCoversEveryAction(t *testing.T) {
	for _, action := range []AccessAction{AccessViewProfile, AccessViewDevice, AccessViewSessions, AccessUnmaskDevice} {
		if !ValidAccessAction(string(action)) {
			t.Fatalf("%q must be a valid access action", action)
		}
	}
	if ValidAccessAction("view_everything") {
		t.Fatal("an unknown action must be rejected")
	}
}

func TestPolicyTerminalAndAppVisibility(t *testing.T) {
	hidden := Settings{HideTerminal: true, HideApps: true}
	policy := DefaultPolicy()

	if !policy.TerminalVisible(true, false, hidden) || !policy.TerminalVisible(false, true, hidden) {
		t.Fatal("self and admin must see the terminal surface")
	}
	if policy.TerminalVisible(false, false, hidden) {
		t.Fatal("the default redaction policy must hide terminal data from members")
	}
	if policy.AppsVisible(false, false, hidden) {
		t.Fatal("the default redaction policy must hide app data from members")
	}

	unredacted := policy
	unredacted.RedactMemberTerminal = false
	unredacted.RedactMemberApps = false
	if unredacted.TerminalVisible(false, false, hidden) || unredacted.AppsVisible(false, false, hidden) {
		t.Fatal("hide_terminal and hide_apps must still hide when redaction is off")
	}
	if !unredacted.TerminalVisible(false, false, Settings{}) || !unredacted.AppsVisible(false, false, Settings{}) {
		t.Fatal("an unhidden surface must be visible when redaction is off")
	}

	locked := unredacted
	locked.AllowMemberOverrides = false
	if !locked.TerminalVisible(false, false, hidden) || !locked.AppsVisible(false, false, hidden) {
		t.Fatal("overrides disabled must make the surfaces visible when redaction is off")
	}
}

func TestDNDChannelsValidationAndNormalisation(t *testing.T) {
	dnd := DND{
		Enabled: true, StartMinute: 60, EndMinute: 120, Timezone: "UTC",
		Channels: []string{"PUSH", " push ", "email", ""},
	}.Normalise()

	if !slices.Equal(dnd.Channels, []string{"email", "push"}) {
		t.Fatalf("channels = %v, want [email push]", dnd.Channels)
	}
	if err := dnd.Validate(); err != nil {
		t.Fatalf("a known channel set must validate: %v", err)
	}

	bad := DND{Channels: []string{"carrier-pigeon"}}
	if err := bad.Validate(); !errors.Is(err, ErrValidation) {
		t.Fatalf("err = %v, want ErrValidation for an unknown channel", err)
	}
}

func TestDNDAppliesTo(t *testing.T) {
	all := DND{}
	for _, channel := range []string{"email", "push", "slack", "webhook"} {
		if !all.AppliesTo(channel) {
			t.Fatalf("an empty channel list must cover %q", channel)
		}
	}

	pushOnly := DND{Channels: []string{"push"}}
	if !pushOnly.AppliesTo("push") || pushOnly.AppliesTo("email") {
		t.Fatal("a push-only window must cover push and only push")
	}
}

func TestStatusActiveAt(t *testing.T) {
	now := time.Now()
	if (Status{Text: "heads-down"}).ActiveAt(now) != true {
		t.Fatal("a status without an expiry must be active")
	}
	if (Status{}).ActiveAt(now) {
		t.Fatal("an empty status must not be active")
	}
	if (Status{Text: "on leave", Until: now.Add(-time.Hour).UnixMilli()}).ActiveAt(now) {
		t.Fatal("an expired status must not be active")
	}
	if !(Status{Text: "in a meeting", Until: now.Add(time.Hour).UnixMilli()}).ActiveAt(now) {
		t.Fatal("a future status must be active")
	}
	if err := (Settings{Status: Status{Text: strings.Repeat("x", 81)}}).Validate(); !errors.Is(err, ErrValidation) {
		t.Fatal("an over-long status must be rejected")
	}
}

// TestContactPermits pins the contact-control rule: a policy of nobody refuses,
// an allow-list entry always wins, and a mention uses the mention policy.
func TestContactPermits(t *testing.T) {
	contact := Contact{DMPolicy: ContactEveryone, MentionPolicy: ContactNobody}
	if !contact.Permits("viewer", false) {
		t.Fatal("a direct message must be allowed when dm_policy is everyone")
	}
	if contact.Permits("viewer", true) {
		t.Fatal("a mention must be refused when mention_policy is nobody")
	}
	contact.AllowList = []string{"viewer"}
	if !contact.Permits("viewer", true) {
		t.Fatal("an allow-list entry must always be allowed")
	}
	contact.AllowList = nil
	contact.DMPolicy = ContactNobody
	if contact.Permits("viewer", false) {
		t.Fatal("nobody must refuse a direct message")
	}
}
