// Code in this file owns the organisation chat schema.
//
// Adding a table or column to chat means appending a step to groupChat below.

package migrations

import (
	"context"
	"database/sql"
)

func migrateChatConversations(tx *sql.Tx) error {
	ctx := context.Background()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS chat_conversations (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			subject_id TEXT NOT NULL,
			dm_pair_key TEXT,
			title TEXT NOT NULL DEFAULT '',
			created_by TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			archived_at INTEGER,
			last_message_at INTEGER NOT NULL DEFAULT 0,
			message_count INTEGER NOT NULL DEFAULT 0
		)
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE UNIQUE INDEX IF NOT EXISTS ux_chat_conversations_subject
			ON chat_conversations(org_id, kind, subject_id)
			WHERE kind IN ('device', 'incident')
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE UNIQUE INDEX IF NOT EXISTS ux_chat_conversations_dm
			ON chat_conversations(org_id, dm_pair_key)
			WHERE kind = 'dm'
	`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_chat_conversations_org
			ON chat_conversations(org_id, last_message_at DESC)
	`)
	return err
}

func migrateChatParticipants(tx *sql.Tx) error {
	ctx := context.Background()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS chat_participants (
			conversation_id TEXT NOT NULL REFERENCES chat_conversations(id) ON DELETE CASCADE,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'member',
			joined_at INTEGER NOT NULL,
			last_read_message_id TEXT,
			last_read_at INTEGER,
			muted INTEGER NOT NULL DEFAULT 0,
			typing_enabled INTEGER NOT NULL DEFAULT 1,
			PRIMARY KEY (conversation_id, user_id)
		)
	`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_chat_participants_user
			ON chat_participants(user_id, conversation_id)
	`)
	return err
}

func migrateChatMessages(tx *sql.Tx) error {
	ctx := context.Background()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS chat_messages (
			id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL REFERENCES chat_conversations(id) ON DELETE CASCADE,
			sender_id TEXT NOT NULL DEFAULT '',
			client_message_id TEXT,
			kind TEXT NOT NULL DEFAULT 'text',
			body TEXT NOT NULL DEFAULT '',
			card_json TEXT,
			reply_to_id TEXT,
			created_at INTEGER NOT NULL,
			edited_at INTEGER,
			deleted_at INTEGER,
			deleted_by TEXT
		)
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE UNIQUE INDEX IF NOT EXISTS ux_chat_messages_client_id
			ON chat_messages(conversation_id, sender_id, client_message_id)
			WHERE client_message_id IS NOT NULL
	`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_chat_messages_conversation
			ON chat_messages(conversation_id, created_at DESC, id DESC)
	`)
	return err
}

func migrateChatReceipts(tx *sql.Tx) error {
	ctx := context.Background()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS chat_receipts (
			message_id TEXT NOT NULL REFERENCES chat_messages(id) ON DELETE CASCADE,
			user_id TEXT NOT NULL,
			delivered_at INTEGER,
			read_at INTEGER,
			PRIMARY KEY (message_id, user_id)
		)
	`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_chat_receipts_user
			ON chat_receipts(user_id, message_id)
	`)
	return err
}

// groupChat is the organisation chat schema.
var groupChat = Group{
	Name: "chat",
	Steps: []Step{
		{ID: "create_chat_conversations", Apply: migrateChatConversations},
		{ID: "create_chat_participants", Apply: migrateChatParticipants},
		{ID: "create_chat_messages", Apply: migrateChatMessages},
		{ID: "create_chat_receipts", Apply: migrateChatReceipts},
	},
}
