package chat

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/chat"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

type fakeAccess struct {
	handles map[string]string
	canDM   bool
	canSee  bool
}

func (f *fakeAccess) CanSeeDevice(context.Context, Actor, string) (bool, error) {
	return f.canSee, nil
}
func (f *fakeAccess) CanSeeIncident(context.Context, Actor, string) (bool, error) {
	return f.canSee, nil
}
func (f *fakeAccess) CanDirectMessage(context.Context, Actor, string) (bool, error) {
	return f.canDM, nil
}
func (f *fakeAccess) CanMention(context.Context, Actor, string) (bool, error) {
	return true, nil
}
func (f *fakeAccess) SubjectOwner(context.Context, Actor, domain.Kind, string) (bool, error) {
	return true, nil
}
func (f *fakeAccess) ResolveHandle(_ context.Context, _, handle string) (string, bool, error) {
	id, ok := f.handles[handle]
	return id, ok, nil
}

type fakeNotifier struct{ count int }

func (f *fakeNotifier) NewChatMessage(context.Context, MessageNotice) { f.count++ }

type fakeRealtime struct{ count int }

func (f *fakeRealtime) ChatEvent(context.Context, string, []string, string, any) { f.count++ }

type fakeAuditor struct{ actions []string }

func (f *fakeAuditor) Record(_ context.Context, action, _, _, _ string, _ map[string]string) {
	f.actions = append(f.actions, action)
}

type fakeLimits struct{ max int }

func (f fakeLimits) MaxBodyLength(context.Context, string) (int, error) { return f.max, nil }

type harness struct {
	svc      *Service
	repo     *storage.ChatRepository
	sqlite   *storage.SQLite
	access   *fakeAccess
	notifier *fakeNotifier
	realtime *fakeRealtime
	auditor  *fakeAuditor
	clock    int64
}

func newHarness(t *testing.T, opt Options) *harness {
	t.Helper()
	sqlite, err := storage.Open(storage.DefaultConfig(filepath.Join(t.TempDir(), "chat.db")))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlite.Close() })
	h := &harness{
		repo:     storage.NewChatRepository(sqlite.DB()),
		sqlite:   sqlite,
		access:   &fakeAccess{canDM: true, canSee: true, handles: map[string]string{}},
		notifier: &fakeNotifier{},
		realtime: &fakeRealtime{},
		auditor:  &fakeAuditor{},
		clock:    1_000,
	}
	h.svc = NewService(h.repo, h.access, nil, h.notifier, h.realtime, h.auditor, opt,
		func() int64 { return h.clock }, func() string { h.clock++; return "id-" + itoa(h.clock) })
	return h
}

// member is a full-capability actor; viewer holds read but not write on org chat.
func (h *harness) member(userID string) Actor {
	return Actor{OrgID: "o1", UserID: userID, CanOrgRead: true, CanOrgWrite: true}
}
func (h *harness) viewer(userID string) Actor {
	return Actor{OrgID: "o1", UserID: userID, CanOrgRead: true}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func (h *harness) messageCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := h.sqlite.DB().QueryRow(`SELECT COUNT(*) FROM chat_messages`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestOpenDMRefusedByPolicy(t *testing.T) {
	h := newHarness(t, Options{})
	h.access.canDM = false
	if _, err := h.svc.OpenConversation(context.Background(), h.member("u1"), domain.KindDM, "u2", ""); !errors.Is(err, domain.ErrDMPolicy) {
		t.Fatalf("err = %v, want ErrDMPolicy", err)
	}
}

func TestDeviceThreadHiddenWhenSubjectInvisible(t *testing.T) {
	h := newHarness(t, Options{})
	h.access.canSee = false
	if _, err := h.svc.OpenConversation(context.Background(), h.member("u1"), domain.KindDevice, "d1", "Device"); !errors.Is(err, domain.ErrSubjectNotVisible) {
		t.Fatalf("err = %v, want ErrSubjectNotVisible", err)
	}
}

func TestSendIsIdempotentByClientID(t *testing.T) {
	h := newHarness(t, Options{})
	ctx := context.Background()
	actor := h.member("u1")
	conv, err := h.svc.OpenConversation(ctx, actor, domain.KindDevice, "d1", "Device")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	cid := "k1"
	first, _, err := h.svc.SendMessage(ctx, actor, conv.ID, SendInput{ClientMessageID: &cid, Body: "hello"})
	if err != nil {
		t.Fatalf("send1: %v", err)
	}
	second, _, err := h.svc.SendMessage(ctx, actor, conv.ID, SendInput{ClientMessageID: &cid, Body: "hello"})
	if err != nil {
		t.Fatalf("send2: %v", err)
	}
	if first.ID != second.ID || h.messageCount(t) != 1 {
		t.Fatalf("idempotency broken: first=%s second=%s count=%d", first.ID, second.ID, h.messageCount(t))
	}
}

func TestSendRejectsBodyTooLongAndTooManyMentions(t *testing.T) {
	h := newHarness(t, Options{MaxBodyLength: 20, MentionLimit: 2})
	ctx := context.Background()
	actor := h.member("u1")
	conv, _ := h.svc.OpenConversation(ctx, actor, domain.KindDevice, "d1", "D")
	if _, _, err := h.svc.SendMessage(ctx, actor, conv.ID, SendInput{Body: strings.Repeat("x", 21)}); !errors.Is(err, domain.ErrBodyTooLong) {
		t.Fatalf("body: err = %v, want ErrBodyTooLong", err)
	}
	if _, _, err := h.svc.SendMessage(ctx, actor, conv.ID, SendInput{Body: "@a @b @c"}); !errors.Is(err, domain.ErrMentionLimit) {
		t.Fatalf("mentions: err = %v, want ErrMentionLimit", err)
	}
}

func TestSendRateLimited(t *testing.T) {
	h := newHarness(t, Options{SendLimitPerMinute: 2})
	ctx := context.Background()
	actor := h.member("u1")
	conv, _ := h.svc.OpenConversation(ctx, actor, domain.KindDevice, "d1", "D")
	for i := 0; i < 2; i++ {
		if _, _, err := h.svc.SendMessage(ctx, actor, conv.ID, SendInput{Body: "hi"}); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	if _, _, err := h.svc.SendMessage(ctx, actor, conv.ID, SendInput{Body: "hi"}); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
}

func TestEditAndDeleteRequireAuthor(t *testing.T) {
	h := newHarness(t, Options{})
	ctx := context.Background()
	conv, _ := h.svc.OpenConversation(ctx, h.member("u1"), domain.KindDM, "u2", "")
	msg, _, err := h.svc.SendMessage(ctx, h.member("u1"), conv.ID, SendInput{Body: "hi"})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if _, err := h.svc.EditMessage(ctx, h.member("u2"), msg.ID, "nope"); !errors.Is(err, domain.ErrNotAuthor) {
		t.Fatalf("edit: err = %v, want ErrNotAuthor", err)
	}
	if err := h.svc.DeleteMessage(ctx, h.member("u2"), msg.ID); !errors.Is(err, domain.ErrNotAuthor) {
		t.Fatalf("delete: err = %v, want ErrNotAuthor", err)
	}
}

func TestArchiveBlocksSendsAndCrossTenantIsNotFound(t *testing.T) {
	h := newHarness(t, Options{})
	ctx := context.Background()
	actor := h.member("u1")
	conv, _ := h.svc.OpenConversation(ctx, actor, domain.KindDevice, "d1", "D")
	if err := h.svc.Archive(ctx, actor, conv.ID); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if _, _, err := h.svc.SendMessage(ctx, actor, conv.ID, SendInput{Body: "hi"}); !errors.Is(err, domain.ErrArchived) {
		t.Fatalf("err = %v, want ErrArchived", err)
	}
	other := Actor{OrgID: "other-org", UserID: "u1", CanOrgRead: true, CanOrgWrite: true}
	if _, _, _, _, err := h.svc.GetConversation(ctx, other, conv.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-tenant err = %v, want ErrNotFound", err)
	}
}

func TestMentionOfNonParticipantIsIgnored(t *testing.T) {
	h := newHarness(t, Options{})
	h.access.handles["stranger"] = "u9"
	ctx := context.Background()
	actor := h.member("u1")
	conv, _ := h.svc.OpenConversation(ctx, actor, domain.KindDevice, "d1", "D")
	msg, ignored, err := h.svc.SendMessage(ctx, actor, conv.ID, SendInput{Body: "hi @stranger"})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if msg == nil || !strings.Contains(msg.Body, "stranger") {
		t.Fatal("message body should be preserved")
	}
	if len(ignored) != 1 || ignored[0] != "stranger" {
		t.Fatalf("ignored mentions = %v, want [stranger]", ignored)
	}
	if _, err := h.repo.GetParticipant(ctx, conv.ID, "u9"); !errors.Is(err, domain.ErrNotParticipant) {
		t.Fatalf("non-participant must not be added: err = %v", err)
	}
}

// The organisation's chat_max_message_length policy overrides the default cap.
func TestPerOrgBodyLimit(t *testing.T) {
	h := newHarness(t, Options{})
	actor := h.member("u1")
	ctx := context.Background()
	conv, _ := h.svc.OpenConversation(ctx, actor, domain.KindDevice, "d1", "D")
	svc := NewService(h.repo, h.access, fakeLimits{max: 10}, h.notifier, h.realtime, h.auditor, Options{},
		func() int64 { return h.clock }, func() string { h.clock++; return "x" + itoa(h.clock) })
	if _, _, err := svc.SendMessage(ctx, actor, conv.ID, SendInput{Body: strings.Repeat("x", 11)}); !errors.Is(err, domain.ErrBodyTooLong) {
		t.Fatalf("org cap 10: err = %v, want ErrBodyTooLong", err)
	}
	if _, _, err := svc.SendMessage(ctx, actor, conv.ID, SendInput{Body: "short"}); err != nil {
		t.Fatalf("within cap: %v", err)
	}
}

// A viewer (no org-chat write) still gets full access to their own DM.
func TestDMAllowedWithoutOrgChatScopes(t *testing.T) {
	h := newHarness(t, Options{})
	ctx := context.Background()
	viewer := h.viewer("u1")
	conv, err := h.svc.OpenConversation(ctx, viewer, domain.KindDM, "u2", "")
	if err != nil {
		t.Fatalf("open DM as viewer: %v", err)
	}
	if _, _, err := h.svc.SendMessage(ctx, viewer, conv.ID, SendInput{Body: "hi"}); err != nil {
		t.Fatalf("send DM as viewer: %v", err)
	}
}

// A device/incident thread is gated by the org-chat scope: reading needs
// chat.read, sending needs chat.write.
func TestOrgChatScopeGating(t *testing.T) {
	h := newHarness(t, Options{})
	ctx := context.Background()
	member := h.member("u1")
	conv, err := h.svc.OpenConversation(ctx, member, domain.KindDevice, "d1", "D")
	if err != nil {
		t.Fatalf("open device thread: %v", err)
	}
	if _, err := h.svc.OpenConversation(ctx, h.viewer("u3"), domain.KindDevice, "d1", "D"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("viewer opening device thread: err = %v, want ErrForbidden", err)
	}
	// u3 is not a participant yet; add through a member send path by reading is
	// not possible, so assert a non-scope write is refused on the member's thread
	// for a participant without write: make u3 a participant via the repository.
	if err := h.repo.AddParticipant(ctx, &domain.Participant{ConversationID: conv.ID, UserID: "u3", Role: domain.RoleMember, JoinedAt: h.clock, TypingEnabled: true}); err != nil {
		t.Fatalf("add participant: %v", err)
	}
	if _, _, err := h.svc.SendMessage(ctx, h.viewer("u3"), conv.ID, SendInput{Body: "hi"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("viewer send: err = %v, want ErrForbidden", err)
	}
	if _, err := h.svc.ListMessages(ctx, h.viewer("u3"), conv.ID, "", 10); err != nil {
		t.Fatalf("viewer read should be allowed: %v", err)
	}
}

func TestGuestRefused(t *testing.T) {
	h := newHarness(t, Options{})
	guest := Actor{OrgID: "o1", UserID: "g1", Guest: true}
	if _, err := h.svc.OpenConversation(context.Background(), guest, domain.KindDM, "u2", ""); !errors.Is(err, domain.ErrGuest) {
		t.Fatalf("err = %v, want ErrGuest", err)
	}
	if _, err := h.svc.ListConversations(context.Background(), guest, 10); !errors.Is(err, domain.ErrGuest) {
		t.Fatalf("list err = %v, want ErrGuest", err)
	}
}
