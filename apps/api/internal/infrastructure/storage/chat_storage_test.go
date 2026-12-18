package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/chat"
)

func newChatRepo(t *testing.T) (*ChatRepository, func() int) {
	t.Helper()
	s, err := Open(DefaultConfig(filepath.Join(t.TempDir(), "chat.db")))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	count := func() int {
		var n int
		if err := s.DB().QueryRow(`SELECT COUNT(*) FROM chat_messages`).Scan(&n); err != nil {
			t.Fatalf("count messages: %v", err)
		}
		return n
	}
	return NewChatRepository(s.DB()), count
}

func strptr(s string) *string { return &s }

func TestChatConversationMessageLifecycle(t *testing.T) {
	r, _ := newChatRepo(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	conv := &chat.Conversation{ID: "c1", OrgID: "o1", Kind: chat.KindDevice, SubjectID: "d1", Title: "Device 1", CreatedBy: "u1", CreatedAt: now}
	participants := []*chat.Participant{
		{ConversationID: "c1", UserID: "u1", Role: chat.RoleMember, JoinedAt: now, TypingEnabled: true},
		{ConversationID: "c1", UserID: "u2", Role: chat.RoleMember, JoinedAt: now, TypingEnabled: true},
	}
	if err := r.CreateConversation(ctx, conv, participants); err != nil {
		t.Fatalf("CreateConversation: %v", err)
	}

	got, err := r.FindBySubject(ctx, "o1", chat.KindDevice, "d1")
	if err != nil || got.ID != "c1" {
		t.Fatalf("FindBySubject = %+v, %v", got, err)
	}

	msg := &chat.Message{ID: "m1", ConversationID: "c1", SenderID: "u1", ClientMessageID: strptr("k1"), Kind: chat.MessageText, Body: "hello", CreatedAt: now}
	if err := r.CreateMessage(ctx, msg, []string{"u2"}); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	if dup, err := r.FindMessageByClientID(ctx, "c1", "u1", "k1"); err != nil || dup.ID != "m1" {
		t.Fatalf("FindMessageByClientID = %+v, %v", dup, err)
	}

	if n, err := r.UnreadCount(ctx, "c1", "u2"); err != nil || n != 1 {
		t.Fatalf("UnreadCount u2 = %d, %v, want 1", n, err)
	}
	if n, _ := r.UnreadCount(ctx, "c1", "u1"); n != 0 {
		t.Fatalf("UnreadCount sender = %d, want 0", n)
	}

	sums, err := r.ListSummaries(ctx, "o1", "u2", 50)
	if err != nil || len(sums) != 1 || sums[0].UnreadCount != 1 || sums[0].LastMessage == nil || sums[0].LastMessage.ID != "m1" {
		t.Fatalf("ListSummaries = %+v, %v", sums, err)
	}

	if err := r.SetReadCursor(ctx, "c1", "u2", "m1"); err != nil {
		t.Fatalf("SetReadCursor: %v", err)
	}
	if n, _ := r.UnreadCount(ctx, "c1", "u2"); n != 0 {
		t.Fatalf("UnreadCount after read = %d, want 0", n)
	}

	if err := r.EditMessage(ctx, "m1", "edited", now+1); err != nil {
		t.Fatalf("EditMessage: %v", err)
	}
	if m, _ := r.GetMessage(ctx, "m1"); m.Body != "edited" || m.EditedAt == nil {
		t.Fatalf("edited message = %+v", m)
	}

	if err := r.SoftDeleteMessage(ctx, "m1", now+2, "u1"); err != nil {
		t.Fatalf("SoftDeleteMessage: %v", err)
	}
	if m, _ := r.GetMessage(ctx, "m1"); !m.Deleted() || m.Body != "" {
		t.Fatalf("deleted message = %+v", m)
	}
}

func TestChatReadCursorMarksOnlyUpToMessage(t *testing.T) {
	r, _ := newChatRepo(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	conv := &chat.Conversation{ID: "c2", OrgID: "o1", Kind: chat.KindDM, SubjectID: "u2", DMPairKey: "u1|u2", CreatedBy: "u1", CreatedAt: now}
	parts := []*chat.Participant{
		{ConversationID: "c2", UserID: "u1", Role: chat.RoleMember, JoinedAt: now, TypingEnabled: true},
		{ConversationID: "c2", UserID: "u2", Role: chat.RoleMember, JoinedAt: now, TypingEnabled: true},
	}
	if err := r.CreateConversation(ctx, conv, parts); err != nil {
		t.Fatalf("conversation: %v", err)
	}
	if err := r.CreateMessage(ctx, &chat.Message{ID: "m1", ConversationID: "c2", SenderID: "u1", Kind: chat.MessageText, Body: "a", CreatedAt: now}, []string{"u2"}); err != nil {
		t.Fatalf("m1: %v", err)
	}
	if err := r.CreateMessage(ctx, &chat.Message{ID: "m2", ConversationID: "c2", SenderID: "u1", Kind: chat.MessageText, Body: "b", CreatedAt: now + 1000}, []string{"u2"}); err != nil {
		t.Fatalf("m2: %v", err)
	}
	if n, _ := r.UnreadCount(ctx, "c2", "u2"); n != 2 {
		t.Fatalf("unread before read = %d, want 2", n)
	}
	if err := r.SetReadCursor(ctx, "c2", "u2", "m1"); err != nil {
		t.Fatalf("SetReadCursor: %v", err)
	}
	if n, _ := r.UnreadCount(ctx, "c2", "u2"); n != 1 {
		t.Fatalf("unread after reading m1 = %d, want 1", n)
	}
	var read int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM chat_receipts WHERE user_id = 'u2' AND read_at IS NOT NULL`).Scan(&read); err != nil {
		t.Fatalf("count receipts: %v", err)
	}
	if read != 1 {
		t.Fatalf("read receipts = %d, want 1 (only up to the cursor)", read)
	}
}

func TestChatDMUniquePair(t *testing.T) {
	r, _ := newChatRepo(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	mk := func(id string) *chat.Conversation {
		return &chat.Conversation{ID: id, OrgID: "o1", Kind: chat.KindDM, SubjectID: "u2", DMPairKey: "u1|u2", CreatedBy: "u1", CreatedAt: now}
	}
	parts := func(id string) []*chat.Participant {
		return []*chat.Participant{
			{ConversationID: id, UserID: "u1", Role: chat.RoleMember, JoinedAt: now, TypingEnabled: true},
			{ConversationID: id, UserID: "u2", Role: chat.RoleMember, JoinedAt: now, TypingEnabled: true},
		}
	}
	if err := r.CreateConversation(ctx, mk("dm1"), parts("dm1")); err != nil {
		t.Fatalf("first DM: %v", err)
	}
	if err := r.CreateConversation(ctx, mk("dm2"), parts("dm2")); err == nil {
		t.Fatal("expected unique violation for a second DM with the same pair")
	}
	if got, err := r.FindByDMPair(ctx, "o1", "u1|u2"); err != nil || got.ID != "dm1" {
		t.Fatalf("FindByDMPair = %+v, %v", got, err)
	}
}
