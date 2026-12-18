package privacy

import "time"

type AccessAction string

const (
	AccessViewProfile  AccessAction = "view_profile"
	AccessViewDevice   AccessAction = "view_device"
	AccessViewSessions AccessAction = "view_sessions"
	AccessImpersonate  AccessAction = "impersonate"
	AccessUnmaskDevice AccessAction = "unmask_device"
)

func ValidAccessAction(action string) bool {
	switch AccessAction(action) {
	case AccessViewProfile, AccessViewDevice, AccessViewSessions, AccessImpersonate, AccessUnmaskDevice:
		return true
	default:
		return false
	}
}

type AccessEvent struct {
	CreatedAt     time.Time
	ID            string
	OrgID         string
	SubjectUserID string
	ActorUserID   string
	ActorEmail    string
	Action        AccessAction
	ResourceType  string
	ResourceID    string
}

// ErasureStatus is where a member's erasure request stands.
type ErasureStatus string

const (
	ErasurePending    ErasureStatus = "pending"
	ErasureAnonymised ErasureStatus = "anonymised"
	ErasureRejected   ErasureStatus = "rejected"
)

// ValidErasureStatus reports whether raw is a status a resolver may set.
func ValidErasureStatus(raw string) bool {
	return ErasureStatus(raw) == ErasureAnonymised || ErasureStatus(raw) == ErasureRejected
}

// ErasureRequest is one member's request to erase their personal identifiers in
// an organisation. It is a record of the request and its outcome; the erasure
// itself is performed by an administrator and audited.
type ErasureRequest struct {
	ProcessedAt *time.Time
	RequestedAt time.Time
	ID          string
	OrgID       string
	UserID      string
	Reason      string
	Status      ErasureStatus
	Resolution  string
	ProcessedBy string
}
