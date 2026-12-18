// Package chat models organisation-scoped conversations: direct messages,
// device threads and incident threads. The subject owns a conversation and
// membership is derived from it; see DOCUMENTATION/CHAT_CONTRACT.md.
package chat

import "errors"

// Kind is a conversation kind. A conversation always has a subject.
type Kind string

const (
	KindDM       Kind = "dm"
	KindDevice   Kind = "device"
	KindIncident Kind = "incident"
)

// Valid reports whether k is a supported conversation kind.
func (k Kind) Valid() bool {
	return k == KindDM || k == KindDevice || k == KindIncident
}

// MessageKind is how a message renders.
type MessageKind string

const (
	MessageText   MessageKind = "text"
	MessageSystem MessageKind = "system"
	MessageCard   MessageKind = "card"
)

// Role is a participant's role in a conversation.
type Role string

const (
	RoleMember Role = "member"
	RoleSystem Role = "system"
)

// Domain errors. Handlers map these to HTTP codes; the service never returns a
// driver error to a caller.
var (
	ErrNotFound          = errors.New("chat conversation not found")
	ErrMessageNotFound   = errors.New("chat message not found")
	ErrNotParticipant    = errors.New("not a participant in this conversation")
	ErrArchived          = errors.New("conversation is archived")
	ErrEmptyBody         = errors.New("message body is empty")
	ErrBodyTooLong       = errors.New("message body too long")
	ErrNotAuthor         = errors.New("only the author may change this message")
	ErrRateLimited       = errors.New("rate limited")
	ErrDMPolicy          = errors.New("recipient does not accept direct messages")
	ErrSelfDM            = errors.New("cannot open a direct message with yourself")
	ErrMentionOutside    = errors.New("mentioned member is not in this conversation")
	ErrMentionLimit      = errors.New("too many mentions in one message")
	ErrInvalidKind       = errors.New("invalid conversation kind")
	ErrForbidden         = errors.New("you do not have permission for this action")
	ErrSubjectNotVisible = errors.New("subject not found")
	ErrGuest             = errors.New("guests cannot use chat")
)

// Conversation is a DM, device thread or incident thread.
type Conversation struct {
	ArchivedAt    *int64
	ID            string
	OrgID         string
	Kind          Kind
	SubjectID     string
	DMPairKey     string
	Title         string
	CreatedBy     string
	CreatedAt     int64
	LastMessageAt int64
	MessageCount  int
}

// Participant is a member of a conversation with their read cursor.
type Participant struct {
	LastReadMessageID *string
	LastReadAt        *int64
	ConversationID    string
	UserID            string
	Role              Role
	JoinedAt          int64
	Muted             bool
	TypingEnabled     bool
}

// Message is one message in a conversation.
type Message struct {
	ClientMessageID *string
	CardJSON        *string
	ReplyToID       *string
	EditedAt        *int64
	DeletedAt       *int64
	DeletedBy       *string
	ID              string
	ConversationID  string
	SenderID        string
	Kind            MessageKind
	Body            string
	CreatedAt       int64
}

// Deleted reports whether the message has been soft-deleted.
func (m *Message) Deleted() bool { return m != nil && m.DeletedAt != nil }

// ConversationSummary is a conversation plus the caller's unread count and the
// latest message preview for the list view.
type ConversationSummary struct {
	LastMessage *Message
	Conversation
	UnreadCount int
}

// Receipt records delivery/read state for a non-sender participant.
type Receipt struct {
	DeliveredAt *int64
	ReadAt      *int64
	MessageID   string
	UserID      string
}
