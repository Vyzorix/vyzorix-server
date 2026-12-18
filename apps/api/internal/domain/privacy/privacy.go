package privacy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

var ErrValidation = errors.New("privacy validation error")

const (
	PresenceEveryone = "everyone"
	PresenceAdmins   = "admins"

	// DirectoryMembers lets every member with the members.read scope see the
	// roster; DirectoryAdmins restricts other members' records to administrators.
	DirectoryMembers = "members"
	DirectoryAdmins  = "admins"
)

// DNDChannels is the set of delivery channels a quiet window may cover.
var DNDChannels = []string{"email", "push", "slack", "webhook"}

type DND struct {
	Enabled     bool   `json:"enabled"`
	StartMinute int    `json:"start_minute"`
	EndMinute   int    `json:"end_minute"`
	Days        []int  `json:"days"`
	Timezone    string `json:"timezone"`
	// Channels narrows the window to some delivery channels. Empty means every
	// channel, which is the behaviour before per-channel quiet hours existed.
	Channels []string `json:"channels"`
}

// Status is a member's self-declared presence label ("heads-down", "on leave").
// It is meant to be seen: when it is active it replaces the raw active dot.
type Status struct {
	Text  string `json:"text"`
	Emoji string `json:"emoji"`
	// Until is unix millis. Zero means the status has no expiry.
	Until int64 `json:"until"`
}

// ActiveAt reports whether the status should be shown at now.
func (s Status) ActiveAt(now time.Time) bool {
	if strings.TrimSpace(s.Text) == "" {
		return false
	}

	return s.Until == 0 || s.Until > now.UnixMilli()
}

// Contact policies. A member chooses whether anyone may send them a direct
// message or mention them. An allow-list entry always may.
const (
	ContactEveryone = "everyone"
	ContactNobody   = "nobody"
)

// Contact is the member's control over being contacted by another member.
type Contact struct {
	// DMPolicy gates a direct message from another member.
	DMPolicy string `json:"dm_policy"`
	// MentionPolicy gates a message that mentions the member.
	MentionPolicy string `json:"mention_policy"`
	// AllowList names user IDs that may always contact the member.
	AllowList []string `json:"allow_list"`
	// MuteMentionsOutsideHours holds mentions that arrive during the member's
	// do-not-disturb window.
	MuteMentionsOutsideHours bool `json:"mute_mentions_outside_hours"`
}

func (c Contact) Normalise() Contact {
	if c.DMPolicy == "" {
		c.DMPolicy = ContactEveryone
	}
	if c.MentionPolicy == "" {
		c.MentionPolicy = ContactEveryone
	}
	c.AllowList = normaliseStrings(c.AllowList)

	return c
}

func (c Contact) Validate() error {
	// An empty policy is the default, which Normalise fills in; validation only
	// rejects a value the member actually chose and the product cannot honour.
	if c.DMPolicy != "" && c.DMPolicy != ContactEveryone && c.DMPolicy != ContactNobody {
		return fmt.Errorf("%w: dm_policy must be everyone or nobody", ErrValidation)
	}
	if c.MentionPolicy != "" && c.MentionPolicy != ContactEveryone && c.MentionPolicy != ContactNobody {
		return fmt.Errorf("%w: mention_policy must be everyone or nobody", ErrValidation)
	}
	if len(c.AllowList) > 200 {
		return fmt.Errorf("%w: allow_list is limited to 200 entries", ErrValidation)
	}

	return nil
}

// Permits reports whether viewer may contact the member with this kind of
// message. An allow-list entry always may.
func (c Contact) Permits(viewerID string, mention bool) bool {
	if viewerID != "" && slices.Contains(c.AllowList, viewerID) {
		return true
	}
	policy := c.DMPolicy
	if mention {
		policy = c.MentionPolicy
	}

	return policy != ContactNobody
}

type Settings struct {
	HideIP           bool    `json:"hide_ip"`
	HideLastSeen     bool    `json:"hide_last_seen"`
	HideActiveStatus bool    `json:"hide_active_status"`
	HideFromAudit    bool    `json:"hide_from_audit"`
	HideEmail        bool    `json:"hide_email"`
	HideAvatar       bool    `json:"hide_avatar"`
	HideRole         bool    `json:"hide_role"`
	HideJoinedAt     bool    `json:"hide_joined_at"`
	HideLocation     bool    `json:"hide_location"`
	HideTerminal     bool    `json:"hide_terminal"`
	HideApps         bool    `json:"hide_apps"`
	InvisibleUntil   int64   `json:"invisible_until"`
	Status           Status  `json:"status"`
	DND              DND     `json:"dnd"`
	Contact          Contact `json:"contact"`
}

type Policy struct {
	AllowMemberOverrides      bool
	PresenceVisibility        string
	MemberDirectoryVisibility string
	PresenceAllowList         []string
	RedactMemberIPs           bool
	RedactMemberEmails        bool
	RedactMemberLocations     bool
	RedactMemberTerminal      bool
	RedactMemberApps          bool
	HonourAuditHiding         bool
	// UnmaskCritical keeps the personal-device unmask notice at critical severity,
	// so neither a member quiet window nor organisation quiet hours can hold it.
	UnmaskCritical bool
	QuietHours     string
	QuietDays      []int
}

type Redaction struct {
	HideActor bool
	HideIP    bool
}

func DefaultPolicy() Policy {
	return Policy{
		AllowMemberOverrides:      true,
		PresenceVisibility:        PresenceEveryone,
		MemberDirectoryVisibility: DirectoryMembers,
		RedactMemberIPs:           true,
		RedactMemberEmails:        true,
		RedactMemberLocations:     true,
		RedactMemberTerminal:      true,
		RedactMemberApps:          true,
		HonourAuditHiding:         true,
		UnmaskCritical:            true,
	}
}

func (d DND) Normalise() DND {
	if d.Timezone == "" {
		d.Timezone = "UTC"
	}
	d.Days = normaliseDays(d.Days)
	d.Channels = normaliseChannels(d.Channels)

	return d
}

func (d DND) Validate() error {
	if d.StartMinute < 0 || d.StartMinute > 1439 {
		return fmt.Errorf("%w: start_minute must be between 0 and 1439", ErrValidation)
	}
	if d.EndMinute < 0 || d.EndMinute > 1439 {
		return fmt.Errorf("%w: end_minute must be between 0 and 1439", ErrValidation)
	}
	if d.Timezone != "" {
		if _, err := time.LoadLocation(d.Timezone); err != nil {
			return fmt.Errorf("%w: unknown timezone %q", ErrValidation, d.Timezone)
		}
	}
	for _, day := range d.Days {
		if day < 0 || day > 6 {
			return fmt.Errorf("%w: days must be 0 (Sunday) through 6 (Saturday)", ErrValidation)
		}
	}
	for _, channel := range d.Channels {
		if !slices.Contains(DNDChannels, channel) {
			return fmt.Errorf("%w: unknown channel %q", ErrValidation, channel)
		}
	}

	return nil
}

func (c Contact) Equal(other Contact) bool {
	return c.DMPolicy == other.DMPolicy &&
		c.MentionPolicy == other.MentionPolicy &&
		c.MuteMentionsOutsideHours == other.MuteMentionsOutsideHours &&
		slices.Equal(c.AllowList, other.AllowList)
}

func (d DND) Equal(other DND) bool {
	return d.Enabled == other.Enabled &&
		d.StartMinute == other.StartMinute &&
		d.EndMinute == other.EndMinute &&
		d.Timezone == other.Timezone &&
		slices.Equal(d.Days, other.Days) &&
		slices.Equal(d.Channels, other.Channels)
}

func (d DND) Active(now time.Time) bool {
	if !d.Enabled || d.StartMinute == d.EndMinute {
		return false
	}
	location, err := time.LoadLocation(d.Timezone)
	if err != nil {
		return false
	}
	local := now.In(location)
	if len(d.Days) > 0 && !slices.Contains(d.Days, int(local.Weekday())) {
		return false
	}
	minute := local.Hour()*60 + local.Minute()
	if d.StartMinute < d.EndMinute {
		return minute >= d.StartMinute && minute < d.EndMinute
	}

	return minute >= d.StartMinute || minute < d.EndMinute
}

// AppliesTo reports whether the window covers a delivery channel. An empty
// channel list covers every channel.
func (d DND) AppliesTo(channel string) bool {
	if len(d.Channels) == 0 {
		return true
	}

	return slices.Contains(d.Channels, channel)
}

func (s Settings) Normalise() Settings {
	s.Status.Text = strings.TrimSpace(s.Status.Text)
	s.Status.Emoji = strings.TrimSpace(s.Status.Emoji)
	s.DND = s.DND.Normalise()
	s.Contact = s.Contact.Normalise()

	return s
}

func (s Settings) Validate() error {
	if s.InvisibleUntil < 0 {
		return fmt.Errorf("%w: invisible_until must not be negative", ErrValidation)
	}
	if s.Status.Until < 0 {
		return fmt.Errorf("%w: status.until must not be negative", ErrValidation)
	}
	if len([]rune(s.Status.Text)) > 80 {
		return fmt.Errorf("%w: status text must be at most 80 characters", ErrValidation)
	}
	if len([]rune(s.Status.Emoji)) > 8 {
		return fmt.Errorf("%w: status emoji must be at most 8 characters", ErrValidation)
	}

	if err := s.Contact.Validate(); err != nil {
		return err
	}

	return s.DND.Validate()
}

func (s Settings) InvisibleAt(now time.Time) bool {
	return s.InvisibleUntil > now.UnixMilli()
}

func (s Settings) Equal(other Settings) bool {
	return s.HideIP == other.HideIP &&
		s.HideLastSeen == other.HideLastSeen &&
		s.HideActiveStatus == other.HideActiveStatus &&
		s.HideFromAudit == other.HideFromAudit &&
		s.HideEmail == other.HideEmail &&
		s.HideAvatar == other.HideAvatar &&
		s.HideRole == other.HideRole &&
		s.HideJoinedAt == other.HideJoinedAt &&
		s.HideLocation == other.HideLocation &&
		s.HideTerminal == other.HideTerminal &&
		s.HideApps == other.HideApps &&
		s.InvisibleUntil == other.InvisibleUntil &&
		s.Status == other.Status &&
		s.DND.Equal(other.DND) &&
		s.Contact.Equal(other.Contact)
}

func (p Policy) LastSeenVisible(isSelf, isAdmin bool, settings Settings) bool {
	if isSelf || isAdmin {
		return true
	}
	if p.PresenceVisibility == PresenceAdmins {
		return false
	}
	if !p.AllowMemberOverrides {
		return true
	}

	return !settings.HideLastSeen
}

func (p Policy) ActiveVisible(isSelf, isAdmin bool, settings Settings) bool {
	if isSelf || isAdmin {
		return true
	}
	if p.PresenceVisibility == PresenceAdmins {
		return false
	}
	if !p.AllowMemberOverrides {
		return true
	}

	return !settings.HideActiveStatus
}

func (p Policy) EmailVisible(isSelf, isAdmin bool, settings Settings) bool {
	if isSelf || isAdmin {
		return true
	}
	if p.RedactMemberEmails {
		return false
	}
	if !p.AllowMemberOverrides {
		return true
	}

	return !settings.HideEmail
}

func (p Policy) ProfileFieldVisible(isSelf, isAdmin, hidden bool) bool {
	if isSelf || isAdmin {
		return true
	}
	if !p.AllowMemberOverrides {
		return true
	}

	return !hidden
}

func (p Policy) AvatarVisible(isSelf, isAdmin bool, settings Settings) bool {
	return p.ProfileFieldVisible(isSelf, isAdmin, settings.HideAvatar)
}

func (p Policy) RoleVisible(isSelf, isAdmin bool, settings Settings) bool {
	return p.ProfileFieldVisible(isSelf, isAdmin, settings.HideRole)
}

func (p Policy) JoinedAtVisible(isSelf, isAdmin bool, settings Settings) bool {
	return p.ProfileFieldVisible(isSelf, isAdmin, settings.HideJoinedAt)
}

func (p Policy) LocationVisible(isSelf, isAdmin bool, settings Settings) bool {
	if isSelf || isAdmin {
		return true
	}
	if p.RedactMemberLocations {
		return false
	}
	if !p.AllowMemberOverrides {
		return true
	}

	return !settings.HideLocation
}

// TerminalVisible reports whether the viewer may read the subject's command
// history, terminal sessions and recordings.
func (p Policy) TerminalVisible(isSelf, isAdmin bool, settings Settings) bool {
	return p.surfaceVisible(isSelf, isAdmin, settings.HideTerminal, p.RedactMemberTerminal)
}

// AppsVisible reports whether the viewer may read the subject's installed-app
// inventory, app logs and per-app activity.
func (p Policy) AppsVisible(isSelf, isAdmin bool, settings Settings) bool {
	return p.surfaceVisible(isSelf, isAdmin, settings.HideApps, p.RedactMemberApps)
}

func (p Policy) surfaceVisible(isSelf, isAdmin, hidden, redacted bool) bool {
	if isSelf || isAdmin {
		return true
	}
	if redacted {
		return false
	}
	if !p.AllowMemberOverrides {
		return true
	}

	return !hidden
}

func (p Policy) PresenceAllowed(viewerID string) bool {
	return slices.Contains(p.PresenceAllowList, viewerID)
}

func (p Policy) IPVisible(isSelf, isAdmin bool, settings Settings) bool {
	if isSelf || isAdmin {
		return true
	}
	if p.RedactMemberIPs {
		return false
	}
	if !p.AllowMemberOverrides {
		return true
	}

	return !settings.HideIP
}

func (p Policy) ActorVisible(isAdmin bool, settings Settings) bool {
	if isAdmin {
		return true
	}
	if !p.HonourAuditHiding || !p.AllowMemberOverrides {
		return true
	}

	return !settings.HideFromAudit
}

// InQuietHours reports whether now falls in the organisation's quiet window.
// The window is wall-clock UTC: it is one organisation-wide setting, so a
// server-local reading would move the window with the deployment host.
func (p Policy) InQuietHours(now time.Time) bool {
	if p.QuietHours == "" {
		return false
	}
	start, end, ok := ParseQuietHours(p.QuietHours)
	if !ok || start == end {
		return false
	}
	local := now.UTC()
	if len(p.QuietDays) > 0 && !slices.Contains(p.QuietDays, int(local.Weekday())) {
		return false
	}
	minute := local.Hour()*60 + local.Minute()
	if start < end {
		return minute >= start && minute < end
	}

	return minute >= start || minute < end
}

func (p Policy) DND(now time.Time, settings Settings) bool {
	return settings.DND.Active(now) || p.InQuietHours(now)
}

func ParseQuietHours(value string) (int, int, bool) {
	parts := strings.Split(value, "-")
	if len(parts) != 2 {
		return 0, 0, false
	}
	start, ok := parseClock(parts[0])
	if !ok {
		return 0, 0, false
	}
	end, ok := parseClock(parts[1])
	if !ok {
		return 0, 0, false
	}

	return start, end, true
}

func parseClock(value string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, false
	}

	return hour*60 + minute, true
}

func Pseudonym(orgID, userID string) string {
	sum := sha256.Sum256([]byte(orgID + ":" + userID))

	return "hidden:" + hex.EncodeToString(sum[:])[:12]
}

func normaliseStrings(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || slices.Contains(out, value) {
			continue
		}
		out = append(out, value)
	}
	slices.Sort(out)

	return out
}

func normaliseChannels(channels []string) []string {
	if len(channels) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(channels))
	for _, channel := range channels {
		channel = strings.ToLower(strings.TrimSpace(channel))
		if channel == "" || slices.Contains(out, channel) {
			continue
		}
		out = append(out, channel)
	}
	slices.Sort(out)

	return out
}

func normaliseDays(days []int) []int {
	if len(days) == 0 {
		return []int{}
	}
	out := make([]int, 0, len(days))
	for _, day := range days {
		if !slices.Contains(out, day) {
			out = append(out, day)
		}
	}
	slices.Sort(out)

	return out
}
