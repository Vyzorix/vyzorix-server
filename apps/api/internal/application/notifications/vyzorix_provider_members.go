package notifications

import (
	"encoding/json"
	"strings"
)

// providerMembers parses the contact point's member list. An empty or invalid
// list returns no members, which lets the caller fall back to a legacy key.
func providerMembers(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var members []string
	if err := json.Unmarshal([]byte(raw), &members); err != nil {
		return nil
	}
	out := make([]string, 0, len(members))
	for _, member := range members {
		if strings.TrimSpace(member) != "" {
			out = append(out, member)
		}
	}
	return out
}
