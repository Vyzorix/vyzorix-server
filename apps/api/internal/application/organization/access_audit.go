package organization

import (
	"context"
	"encoding/json"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

// writeAccessEvent records an access change against the organisation's audit log.
// Nil-safe: a service wired without an audit logger still works.
func writeAccessEvent(ctx context.Context, logger *audit.Logger, event audit.AccessEvent) {
	if logger == nil {
		return
	}
	event.ActorType = "user"
	logger.Access(ctx, event)
}

func memberAuditMetadata(member *organization.OrganizationMember) map[string]string {
	// IDs, not the email: the access audit is readable by non-admin members, and a
	// writer that stores the address makes every reader rely on the scrub.
	return map[string]string{
		"target_user_id": member.UserID,
		"target_name":    member.UserName,
	}
}

// auditJSON renders a single-key audit payload. Marshalling a map of strings
// cannot fail, so the fallback only exists to keep the encoder error checked.
func auditJSON(key, value string) string {
	encoded, err := json.Marshal(map[string]string{key: value})
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func roleJSON(role organization.OrganizationRole) string {
	return auditJSON("role", string(role))
}

func statusJSON(status organization.MemberLifecycle) string {
	return auditJSON("status", string(status))
}

func invitationStatusJSON(status organization.InvitationStatus) string {
	return auditJSON("status", string(status))
}
