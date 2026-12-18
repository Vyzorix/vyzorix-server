package chat

import "context"

// Repository persists conversations, participants, messages and receipts.
// Implementations are organisation-scoped: every method that reads or writes a
// conversation is given the caller's organisation and must not cross it.
type Repository interface {
	// CreateConversation inserts a conversation and its participants atomically.
	CreateConversation(ctx context.Context, c *Conversation, participants []*Participant) error
	GetConversation(ctx context.Context, id string) (*Conversation, error)
	FindBySubject(ctx context.Context, orgID string, kind Kind, subjectID string) (*Conversation, error)
	FindByDMPair(ctx context.Context, orgID, pairKey string) (*Conversation, error)
	// ListSummaries returns the caller's conversations, newest activity first,
	// each with the caller's unread count and the latest message preview.
	ListSummaries(ctx context.Context, orgID, userID string, limit int) ([]*ConversationSummary, error)
	ArchiveConversation(ctx context.Context, id string, at int64) error

	GetParticipant(ctx context.Context, conversationID, userID string) (*Participant, error)
	ListParticipants(ctx context.Context, conversationID string) ([]*Participant, error)
	AddParticipant(ctx context.Context, p *Participant) error
	SetReadCursor(ctx context.Context, conversationID, userID, messageID string, at int64) error
	SetMuted(ctx context.Context, conversationID, userID string, muted bool) error

	// CreateMessage inserts a message, a receipt row per recipient, and bumps the
	// conversation counters atomically.
	CreateMessage(ctx context.Context, m *Message, receiptUserIDs []string) error
	GetMessage(ctx context.Context, id string) (*Message, error)
	FindMessageByClientID(ctx context.Context, conversationID, senderID, clientMessageID string) (*Message, error)
	ListMessages(ctx context.Context, conversationID, beforeID string, limit int) ([]*Message, error)
	EditMessage(ctx context.Context, id, body string, editedAt int64) error
	SoftDeleteMessage(ctx context.Context, id string, deletedAt int64, deletedBy string) error

	MarkDelivered(ctx context.Context, conversationID, userID string, at int64) error
	UnreadCount(ctx context.Context, conversationID, userID string) (int, error)
}
