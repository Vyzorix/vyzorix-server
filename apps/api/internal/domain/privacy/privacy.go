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
)

type DND struct {
	Enabled     bool   `json:"enabled"`
	StartMinute int    `json:"startMinute"`
	EndMinute   int    `json:"endMinute"`
	Days        []int  `json:"days"`
	Timezone    string `json:"timezone"`
}

type Settings struct {
	HideIP        bool `json:"hideIp"`
	HideLastSeen  bool `json:"hideLastSeen"`
	HideFromAudit bool `json:"hideFromAudit"`
	DND           DND  `json:"dnd"`
}

type Policy struct {
	AllowMemberOverrides bool
	PresenceVisibility   string
	RedactMemberIPs      bool
	HonourAuditHiding    bool
	QuietHours           string
	QuietDays            []int
}

type Redaction struct {
	HideActor bool
	HideIP    bool
}

func DefaultPolicy() Policy {
	return Policy{
		AllowMemberOverrides: true,
		PresenceVisibility:   PresenceEveryone,
		RedactMemberIPs:      true,
		HonourAuditHiding:    true,
	}
}

func (d DND) Normalise() DND {
	if d.Timezone == "" {
		d.Timezone = "UTC"
	}
	d.Days = normaliseDays(d.Days)

	return d
}

func (d DND) Validate() error {
	if d.StartMinute < 0 || d.StartMinute > 1439 {
		return fmt.Errorf("%w: startMinute must be between 0 and 1439", ErrValidation)
	}
	if d.EndMinute < 0 || d.EndMinute > 1439 {
		return fmt.Errorf("%w: endMinute must be between 0 and 1439", ErrValidation)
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

	return nil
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

func (s Settings) Normalise() Settings {
	s.DND = s.DND.Normalise()

	return s
}

func (s Settings) Validate() error {
	return s.DND.Validate()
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

func (p Policy) InQuietHours(now time.Time) bool {
	if p.QuietHours == "" {
		return false
	}
	start, end, ok := ParseQuietHours(p.QuietHours)
	if !ok || start == end {
		return false
	}
	if len(p.QuietDays) > 0 && !slices.Contains(p.QuietDays, int(now.Weekday())) {
		return false
	}
	minute := now.Hour()*60 + now.Minute()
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
