package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/chat"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/transaction"
)

// Ensure ChatRepository implements chat.Repository.
var _ chat.Repository = (*ChatRepository)(nil)

// ChatRepository persists organisation chat over SQLite/libSQL.
type ChatRepository struct {
	db *sql.DB
}

// NewChatRepository creates a new ChatRepository.
func NewChatRepository(db *sql.DB) *ChatRepository {
	return &ChatRepository{db: db}
}

func (r *ChatRepository) getQuerier(ctx context.Context) Querier {
	if tx, ok := transaction.TxFromContext(ctx); ok {
		return tx
	}
	return instrumentQuerier(r.db)
}

const chatConversationColumns = `id, org_id, kind, subject_id, dm_pair_key, title, created_by, created_at, archived_at, last_message_at, message_count`
const chatMessageColumns = `id, conversation_id, sender_id, client_message_id, kind, body, card_json, reply_to_id, created_at, edited_at, deleted_at, deleted_by`
const chatParticipantColumns = `conversation_id, user_id, role, joined_at, last_read_message_id, last_read_at, muted, typing_enabled`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanConversation(s rowScanner) (*chat.Conversation, error) {
	var (
		c        chat.Conversation
		kind     string
		dmPair   sql.NullString
		archived sql.NullInt64
	)
	if err := s.Scan(&c.ID, &c.OrgID, &kind, &c.SubjectID, &dmPair, &c.Title, &c.CreatedBy,
		&c.CreatedAt, &archived, &c.LastMessageAt, &c.MessageCount); err != nil {
		return nil, err
	}
	c.Kind = chat.Kind(kind)
	c.DMPairKey = dmPair.String
	if archived.Valid {
		v := archived.Int64
		c.ArchivedAt = &v
	}
	return &c, nil
}

func scanMessage(s rowScanner) (*chat.Message, error) {
	var (
		m        chat.Message
		kind     string
		clientID sql.NullString
		card     sql.NullString
		reply    sql.NullString
		edited   sql.NullInt64
		deleted  sql.NullInt64
		deletedB sql.NullString
	)
	if err := s.Scan(&m.ID, &m.ConversationID, &m.SenderID, &clientID, &kind, &m.Body, &card, &reply,
		&m.CreatedAt, &edited, &deleted, &deletedB); err != nil {
		return nil, err
	}
	m.Kind = chat.MessageKind(kind)
	if clientID.Valid {
		v := clientID.String
		m.ClientMessageID = &v
	}
	if card.Valid {
		v := card.String
		m.CardJSON = &v
	}
	if reply.Valid {
		v := reply.String
		m.ReplyToID = &v
	}
	if edited.Valid {
		v := edited.Int64
		m.EditedAt = &v
	}
	if deleted.Valid {
		v := deleted.Int64
		m.DeletedAt = &v
	}
	if deletedB.Valid {
		v := deletedB.String
		m.DeletedBy = &v
	}
	return &m, nil
}

func scanParticipant(s rowScanner) (*chat.Participant, error) {
	var (
		p       chat.Participant
		role    string
		lastMsg sql.NullString
		lastAt  sql.NullInt64
		muted   int
		typing  int
	)
	if err := s.Scan(&p.ConversationID, &p.UserID, &role, &p.JoinedAt, &lastMsg, &lastAt, &muted, &typing); err != nil {
		return nil, err
	}
	p.Role = chat.Role(role)
	p.Muted = muted != 0
	p.TypingEnabled = typing != 0
	if lastMsg.Valid {
		v := lastMsg.String
		p.LastReadMessageID = &v
	}
	if lastAt.Valid {
		v := lastAt.Int64
		p.LastReadAt = &v
	}
	return &p, nil
}

func (r *ChatRepository) CreateConversation(ctx context.Context, c *chat.Conversation, participants []*chat.Participant) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	var dmPair any
	if c.DMPairKey != "" {
		dmPair = c.DMPairKey
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO chat_conversations (id, org_id, kind, subject_id, dm_pair_key, title, created_by, created_at, last_message_at, message_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		c.ID, c.OrgID, string(c.Kind), c.SubjectID, dmPair, c.Title, c.CreatedBy, c.CreatedAt, c.CreatedAt); err != nil {
		return err
	}
	for _, p := range participants {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chat_participants (conversation_id, user_id, role, joined_at, muted, typing_enabled)
			VALUES (?, ?, ?, ?, ?, ?)`,
			p.ConversationID, p.UserID, string(p.Role), p.JoinedAt, boolToInt(p.Muted), boolToInt(p.TypingEnabled)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *ChatRepository) GetConversation(ctx context.Context, id string) (*chat.Conversation, error) {
	c, err := scanConversation(r.getQuerier(ctx).QueryRowContext(ctx,
		`SELECT `+chatConversationColumns+` FROM chat_conversations WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, chat.ErrNotFound
	}
	return c, err
}

func (r *ChatRepository) FindBySubject(ctx context.Context, orgID string, kind chat.Kind, subjectID string) (*chat.Conversation, error) {
	c, err := scanConversation(r.getQuerier(ctx).QueryRowContext(ctx,
		`SELECT `+chatConversationColumns+` FROM chat_conversations WHERE org_id = ? AND kind = ? AND subject_id = ?`,
		orgID, string(kind), subjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, chat.ErrNotFound
	}
	return c, err
}

func (r *ChatRepository) FindByDMPair(ctx context.Context, orgID, pairKey string) (*chat.Conversation, error) {
	c, err := scanConversation(r.getQuerier(ctx).QueryRowContext(ctx,
		`SELECT `+chatConversationColumns+` FROM chat_conversations WHERE org_id = ? AND kind = 'dm' AND dm_pair_key = ?`,
		orgID, pairKey))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, chat.ErrNotFound
	}
	return c, err
}

func (r *ChatRepository) ListSummaries(ctx context.Context, orgID, userID string, limit int) ([]*chat.ConversationSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.getQuerier(ctx).QueryContext(ctx, `
		SELECT `+chatConversationColumns+`,
			(SELECT COUNT(*) FROM chat_messages m
				WHERE m.conversation_id = c.id AND m.deleted_at IS NULL AND m.sender_id <> ?
					AND (p.last_read_at IS NULL OR m.created_at > p.last_read_at)) AS unread,
			(SELECT lm.id FROM chat_messages lm WHERE lm.conversation_id = c.id ORDER BY lm.created_at DESC, lm.id DESC LIMIT 1) AS last_id
		FROM chat_conversations c
		JOIN chat_participants p ON p.conversation_id = c.id AND p.user_id = ?
		WHERE c.org_id = ? AND c.archived_at IS NULL
		ORDER BY c.last_message_at DESC
		LIMIT ?`, userID, userID, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	summaries := make([]*chat.ConversationSummary, 0, limit)
	lastIDs := make([]string, 0, limit)
	for rows.Next() {
		var (
			c        chat.Conversation
			kind     string
			dmPair   sql.NullString
			archived sql.NullInt64
			unread   int
			lastID   sql.NullString
		)
		if err := rows.Scan(&c.ID, &c.OrgID, &kind, &c.SubjectID, &dmPair, &c.Title, &c.CreatedBy,
			&c.CreatedAt, &archived, &c.LastMessageAt, &c.MessageCount, &unread, &lastID); err != nil {
			return nil, err
		}
		c.Kind = chat.Kind(kind)
		c.DMPairKey = dmPair.String
		if archived.Valid {
			v := archived.Int64
			c.ArchivedAt = &v
		}
		summaries = append(summaries, &chat.ConversationSummary{Conversation: c, UnreadCount: unread})
		if lastID.Valid {
			lastIDs = append(lastIDs, lastID.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(lastIDs) == 0 {
		return summaries, nil
	}
	msgs, err := r.messagesByIDs(ctx, lastIDs)
	if err != nil {
		return nil, err
	}
	for _, s := range summaries {
		for _, m := range msgs {
			if m.ConversationID == s.ID {
				s.LastMessage = m
				break
			}
		}
	}
	return summaries, nil
}

func (r *ChatRepository) messagesByIDs(ctx context.Context, ids []string) ([]*chat.Message, error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := r.getQuerier(ctx).QueryContext(ctx,
		`SELECT `+chatMessageColumns+` FROM chat_messages WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*chat.Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *ChatRepository) ArchiveConversation(ctx context.Context, id string, at int64) error {
	_, err := r.getQuerier(ctx).ExecContext(ctx,
		`UPDATE chat_conversations SET archived_at = ? WHERE id = ? AND archived_at IS NULL`, at, id)
	return err
}

func (r *ChatRepository) GetParticipant(ctx context.Context, conversationID, userID string) (*chat.Participant, error) {
	p, err := scanParticipant(r.getQuerier(ctx).QueryRowContext(ctx,
		`SELECT `+chatParticipantColumns+` FROM chat_participants WHERE conversation_id = ? AND user_id = ?`,
		conversationID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, chat.ErrNotParticipant
	}
	return p, err
}

func (r *ChatRepository) ListParticipants(ctx context.Context, conversationID string) ([]*chat.Participant, error) {
	rows, err := r.getQuerier(ctx).QueryContext(ctx,
		`SELECT `+chatParticipantColumns+` FROM chat_participants WHERE conversation_id = ? ORDER BY joined_at`, conversationID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*chat.Participant
	for rows.Next() {
		p, err := scanParticipant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *ChatRepository) AddParticipant(ctx context.Context, p *chat.Participant) error {
	_, err := r.getQuerier(ctx).ExecContext(ctx, `
		INSERT INTO chat_participants (conversation_id, user_id, role, joined_at, muted, typing_enabled)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(conversation_id, user_id) DO NOTHING`,
		p.ConversationID, p.UserID, string(p.Role), p.JoinedAt, boolToInt(p.Muted), boolToInt(p.TypingEnabled))
	return err
}

func (r *ChatRepository) SetReadCursor(ctx context.Context, conversationID, userID, messageID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	// The cursor timestamp is the message's own time, so unread stays correct when
	// the caller marks an older message rather than the newest.
	var readAt int64
	if err := tx.QueryRowContext(ctx,
		`SELECT created_at FROM chat_messages WHERE id = ? AND conversation_id = ?`,
		messageID, conversationID).Scan(&readAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return chat.ErrMessageNotFound
		}
		return err
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE chat_participants SET last_read_message_id = ?, last_read_at = ? WHERE conversation_id = ? AND user_id = ?`,
		messageID, readAt, conversationID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return chat.ErrNotParticipant
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE chat_receipts SET read_at = ?
		WHERE user_id = ? AND read_at IS NULL AND message_id IN (
			SELECT m.id FROM chat_messages m
			WHERE m.conversation_id = ?
			  AND (m.created_at, m.id) <= (SELECT created_at, id FROM chat_messages WHERE id = ?)
		)`, readAt, userID, conversationID, messageID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *ChatRepository) SetMuted(ctx context.Context, conversationID, userID string, muted bool) error {
	res, err := r.getQuerier(ctx).ExecContext(ctx,
		`UPDATE chat_participants SET muted = ? WHERE conversation_id = ? AND user_id = ?`,
		boolToInt(muted), conversationID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return chat.ErrNotParticipant
	}
	return nil
}

func (r *ChatRepository) CreateMessage(ctx context.Context, m *chat.Message, receiptUserIDs []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	var clientID, card, reply any
	if m.ClientMessageID != nil {
		clientID = *m.ClientMessageID
	}
	if m.CardJSON != nil {
		card = *m.CardJSON
	}
	if m.ReplyToID != nil {
		reply = *m.ReplyToID
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO chat_messages (id, conversation_id, sender_id, client_message_id, kind, body, card_json, reply_to_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ConversationID, m.SenderID, clientID, string(m.Kind), m.Body, card, reply, m.CreatedAt); err != nil {
		return err
	}
	for _, uid := range receiptUserIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO chat_receipts (message_id, user_id) VALUES (?, ?) ON CONFLICT(message_id, user_id) DO NOTHING`,
			m.ID, uid); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE chat_conversations SET last_message_at = ?, message_count = message_count + 1 WHERE id = ?`,
		m.CreatedAt, m.ConversationID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *ChatRepository) GetMessage(ctx context.Context, id string) (*chat.Message, error) {
	m, err := scanMessage(r.getQuerier(ctx).QueryRowContext(ctx,
		`SELECT `+chatMessageColumns+` FROM chat_messages WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, chat.ErrMessageNotFound
	}
	return m, err
}

func (r *ChatRepository) FindMessageByClientID(ctx context.Context, conversationID, senderID, clientMessageID string) (*chat.Message, error) {
	m, err := scanMessage(r.getQuerier(ctx).QueryRowContext(ctx,
		`SELECT `+chatMessageColumns+` FROM chat_messages WHERE conversation_id = ? AND sender_id = ? AND client_message_id = ?`,
		conversationID, senderID, clientMessageID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, chat.ErrMessageNotFound
	}
	return m, err
}

func (r *ChatRepository) ListMessages(ctx context.Context, conversationID, beforeID string, limit int) ([]*chat.Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := r.getQuerier(ctx)
	if beforeID == "" {
		rows, err := q.QueryContext(ctx,
			`SELECT `+chatMessageColumns+` FROM chat_messages WHERE conversation_id = ?
			 ORDER BY created_at DESC, id DESC LIMIT ?`, conversationID, limit)
		if err != nil {
			return nil, err
		}
		return collectMessages(rows)
	}
	rows, err := q.QueryContext(ctx, `
		SELECT `+chatMessageColumns+` FROM chat_messages
		WHERE conversation_id = ? AND (created_at, id) < (
			SELECT created_at, id FROM chat_messages WHERE id = ?
		)
		ORDER BY created_at DESC, id DESC LIMIT ?`, conversationID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	return collectMessages(rows)
}

func collectMessages(rows *sql.Rows) ([]*chat.Message, error) {
	defer func() { _ = rows.Close() }()
	var out []*chat.Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *ChatRepository) EditMessage(ctx context.Context, id, body string, editedAt int64) error {
	res, err := r.getQuerier(ctx).ExecContext(ctx,
		`UPDATE chat_messages SET body = ?, edited_at = ? WHERE id = ? AND deleted_at IS NULL`, body, editedAt, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return chat.ErrMessageNotFound
	}
	return nil
}

func (r *ChatRepository) SoftDeleteMessage(ctx context.Context, id string, deletedAt int64, deletedBy string) error {
	res, err := r.getQuerier(ctx).ExecContext(ctx,
		`UPDATE chat_messages SET deleted_at = ?, deleted_by = ?, body = '' WHERE id = ? AND deleted_at IS NULL`,
		deletedAt, deletedBy, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return chat.ErrMessageNotFound
	}
	return nil
}

func (r *ChatRepository) MarkDelivered(ctx context.Context, conversationID, userID string, at int64) error {
	_, err := r.getQuerier(ctx).ExecContext(ctx, `
		UPDATE chat_receipts SET delivered_at = ?
		WHERE user_id = ? AND delivered_at IS NULL AND message_id IN (
			SELECT id FROM chat_messages WHERE conversation_id = ?
		)`, at, userID, conversationID)
	return err
}

func (r *ChatRepository) UnreadCount(ctx context.Context, conversationID, userID string) (int, error) {
	var count int
	err := r.getQuerier(ctx).QueryRowContext(ctx, `
		SELECT COUNT(*) FROM chat_messages m
		JOIN chat_participants p ON p.conversation_id = m.conversation_id AND p.user_id = ?
		WHERE m.conversation_id = ? AND m.deleted_at IS NULL AND m.sender_id <> ?
			AND (p.last_read_at IS NULL OR m.created_at > p.last_read_at)`,
		userID, conversationID, userID).Scan(&count)
	return count, err
}

func rollback(tx *sql.Tx) {
	_ = tx.Rollback()
}
