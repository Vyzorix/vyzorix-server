package chat

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/chat"
)

// Actor is the caller of a chat operation, with the org-chat capabilities the
// permission layer resolved for them. Direct messages need only membership; the
// CanOrg* flags gate device/incident threads, and Guest is refused everywhere.
type Actor struct {
	OrgID       string
	UserID      string
	Guest       bool
	Admin       bool
	CanOrgRead  bool
	CanOrgWrite bool
}

// Access answers the subject and contact questions the chat service must not
// reimplement.
type Access interface {
	CanSeeDevice(ctx context.Context, actor Actor, deviceID string) (bool, error)
	CanSeeIncident(ctx context.Context, actor Actor, incidentID string) (bool, error)
	CanDirectMessage(ctx context.Context, actor Actor, toUserID string) (bool, error)
	CanMention(ctx context.Context, actor Actor, toUserID string) (bool, error)
	SubjectOwner(ctx context.Context, actor Actor, kind domain.Kind, subjectID string) (bool, error)
	ResolveHandle(ctx context.Context, orgID, handle string) (userID string, ok bool, err error)
}

// Limits resolves the organisation's chat limits (a per-org body cap).
type Limits interface {
	MaxBodyLength(ctx context.Context, orgID string) (int, error)
}

// Notifier records the in-app notification and dispatches interrupting channels
// subject to DND and per-conversation mute.
type Notifier interface {
	NewChatMessage(ctx context.Context, n MessageNotice)
}

// MessageNotice describes a delivered message for notification fan-out.
type MessageNotice struct {
	OrgID          string
	ConversationID string
	MessageID      string
	SenderID       string
	RecipientIDs   []string
	MentionedIDs   []string
	MutedIDs       []string
	Body           string
	Direct         bool
}

// Realtime publishes advisory chat events to the given participants.
type Realtime interface {
	ChatEvent(ctx context.Context, orgID string, recipientIDs []string, event string, payload any)
}

// Auditor records a chat audit event. Message bodies are never passed here.
type Auditor interface {
	Record(ctx context.Context, action, resourceType, resourceID, message string, metadata map[string]string)
}

// Options are the per-organisation tunables the service applies. Zero values
// fall back to the contract defaults.
type Options struct {
	MaxBodyLength      int
	SendLimitPerMinute int
	MentionLimit       int
}

func (o Options) withDefaults() Options {
	if o.MaxBodyLength <= 0 {
		o.MaxBodyLength = 4000
	}
	if o.SendLimitPerMinute <= 0 {
		o.SendLimitPerMinute = 60
	}
	if o.MentionLimit <= 0 {
		o.MentionLimit = 10
	}
	return o
}

// SendInput is a request to send a message.
type SendInput struct {
	ClientMessageID *string
	ReplyToID       *string
	CardJSON        *string
	Body            string
}

// Service implements the organisation chat use-cases.
type Service struct {
	repo     domain.Repository
	access   Access
	limits   Limits
	notifier Notifier
	realtime Realtime
	auditor  Auditor
	now      func() int64
	newID    func() string
	opt      Options
	limiter  *rateLimiter
}

// NewService builds a chat service. now and newID are injectable for tests.
func NewService(repo domain.Repository, access Access, limits Limits, notifier Notifier, realtime Realtime, auditor Auditor, opt Options, now func() int64, newID func() string) *Service {
	return &Service{
		repo:     repo,
		access:   access,
		limits:   limits,
		notifier: notifier,
		realtime: realtime,
		auditor:  auditor,
		opt:      opt.withDefaults(),
		now:      now,
		newID:    newID,
		limiter:  newRateLimiter(),
	}
}

// maxBodyLength returns the organisation's body cap, falling back to the
// default when the policy cannot be read.
func (s *Service) maxBodyLength(ctx context.Context, orgID string) int {
	max := s.opt.MaxBodyLength
	if s.limits != nil {
		if v, err := s.limits.MaxBodyLength(ctx, orgID); err == nil && v > 0 {
			max = v
		}
	}
	return max
}

// OpenConversation returns the existing conversation for the subject, or opens
// one. The caller is added as a participant; a DM also adds the other member.
func (s *Service) OpenConversation(ctx context.Context, actor Actor, kind domain.Kind, subjectID, title string) (*domain.Conversation, error) {
	if actor.Guest {
		return nil, domain.ErrGuest
	}
	if !kind.Valid() {
		return nil, domain.ErrInvalidKind
	}
	now := s.now()

	switch kind {
	case domain.KindDM:
		if subjectID == actor.UserID {
			return nil, domain.ErrSelfDM
		}
		ok, err := s.access.CanDirectMessage(ctx, actor, subjectID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, domain.ErrDMPolicy
		}
		pair := dmPairKey(actor.UserID, subjectID)
		if existing, err := s.repo.FindByDMPair(ctx, actor.OrgID, pair); err == nil {
			return existing, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
		conv := &domain.Conversation{ID: s.newID(), OrgID: actor.OrgID, Kind: kind, SubjectID: subjectID, DMPairKey: pair, CreatedBy: actor.UserID, CreatedAt: now}
		parts := []*domain.Participant{newParticipant(conv.ID, actor.UserID, now), newParticipant(conv.ID, subjectID, now)}
		if err := s.repo.CreateConversation(ctx, conv, parts); err != nil {
			if existing, e := s.repo.FindByDMPair(ctx, actor.OrgID, pair); e == nil {
				return existing, nil
			}
			return nil, err
		}
		s.audit(ctx, "chat_conversation_created", conv.ID, "Opened a direct message", map[string]string{"kind": "dm"})
		return conv, nil

	case domain.KindDevice:
		ok, err := s.access.CanSeeDevice(ctx, actor, subjectID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, domain.ErrSubjectNotVisible
		}
	case domain.KindIncident:
		ok, err := s.access.CanSeeIncident(ctx, actor, subjectID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, domain.ErrSubjectNotVisible
		}
	}
	if !actor.CanOrgWrite {
		return nil, domain.ErrForbidden
	}

	if existing, err := s.repo.FindBySubject(ctx, actor.OrgID, kind, subjectID); err == nil {
		if _, perr := s.repo.GetParticipant(ctx, existing.ID, actor.UserID); errors.Is(perr, domain.ErrNotParticipant) {
			if aerr := s.repo.AddParticipant(ctx, newParticipant(existing.ID, actor.UserID, now)); aerr == nil {
				s.audit(ctx, "chat_member_added", existing.ID, "Joined a "+string(kind)+" thread", map[string]string{"kind": string(kind), "user_id": actor.UserID})
			}
		}
		return existing, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	conv := &domain.Conversation{ID: s.newID(), OrgID: actor.OrgID, Kind: kind, SubjectID: subjectID, Title: title, CreatedBy: actor.UserID, CreatedAt: now}
	if err := s.repo.CreateConversation(ctx, conv, []*domain.Participant{newParticipant(conv.ID, actor.UserID, now)}); err != nil {
		if existing, e := s.repo.FindBySubject(ctx, actor.OrgID, kind, subjectID); e == nil {
			return existing, nil
		}
		return nil, err
	}
	s.audit(ctx, "chat_conversation_created", conv.ID, "Opened a "+string(kind)+" thread", map[string]string{"kind": string(kind)})
	return conv, nil
}

// ListConversations returns the caller's conversations with unread counts.
func (s *Service) ListConversations(ctx context.Context, actor Actor, limit int) ([]*domain.ConversationSummary, error) {
	if actor.Guest {
		return nil, domain.ErrGuest
	}
	return s.repo.ListSummaries(ctx, actor.OrgID, actor.UserID, limit)
}

// GetConversation returns the conversation, its participants and the caller's
// membership. A non-participant or an invisible subject is ErrNotFound so the
// existence of a thread is not confirmed.
func (s *Service) GetConversation(ctx context.Context, actor Actor, conversationID string) (*domain.Conversation, []*domain.Participant, *domain.Participant, int, error) {
	conv, me, err := s.authorize(ctx, actor, conversationID, false)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	parts, err := s.repo.ListParticipants(ctx, conversationID)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	unread, err := s.repo.UnreadCount(ctx, conversationID, actor.UserID)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	return conv, parts, me, unread, nil
}

// ListMessages returns a page of history, newest first, and marks the caller
// delivered.
func (s *Service) ListMessages(ctx context.Context, actor Actor, conversationID, beforeID string, limit int) ([]*domain.Message, error) {
	if _, _, err := s.authorize(ctx, actor, conversationID, false); err != nil {
		return nil, err
	}
	msgs, err := s.repo.ListMessages(ctx, conversationID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	_ = s.repo.MarkDelivered(ctx, conversationID, actor.UserID, s.now())
	return msgs, nil
}

// SendMessage validates, deduplicates and stores a message, then fans out
// receipts, realtime events and notifications.
func (s *Service) SendMessage(ctx context.Context, actor Actor, conversationID string, in SendInput) (*domain.Message, []string, error) {
	conv, _, err := s.authorize(ctx, actor, conversationID, true)
	if err != nil {
		return nil, nil, err
	}
	if conv.ArchivedAt != nil {
		return nil, nil, domain.ErrArchived
	}
	body := strings.TrimSpace(in.Body)
	if body == "" && in.CardJSON == nil {
		return nil, nil, domain.ErrEmptyBody
	}
	if len([]rune(body)) > s.maxBodyLength(ctx, actor.OrgID) {
		return nil, nil, domain.ErrBodyTooLong
	}

	if in.ClientMessageID != nil && *in.ClientMessageID != "" {
		if existing, err := s.repo.FindMessageByClientID(ctx, conversationID, actor.UserID, *in.ClientMessageID); err == nil {
			return existing, nil, nil
		} else if !errors.Is(err, domain.ErrMessageNotFound) {
			return nil, nil, err
		}
	}

	if !s.limiter.allow(actor.UserID, s.opt.SendLimitPerMinute, s.now()) {
		return nil, nil, domain.ErrRateLimited
	}

	participants, err := s.repo.ListParticipants(ctx, conversationID)
	if err != nil {
		return nil, nil, err
	}
	handles := extractMentions(body)
	if len(handles) > s.opt.MentionLimit {
		return nil, nil, domain.ErrMentionLimit
	}

	kind := domain.MessageText
	if in.CardJSON != nil {
		kind = domain.MessageCard
	}
	msg := &domain.Message{
		ID:              s.newID(),
		ConversationID:  conversationID,
		SenderID:        actor.UserID,
		ClientMessageID: in.ClientMessageID,
		Kind:            kind,
		Body:            body,
		CardJSON:        in.CardJSON,
		ReplyToID:       in.ReplyToID,
		CreatedAt:       s.now(),
	}

	recipients := make([]string, 0, len(participants))
	memberSet := make(map[string]bool, len(participants))
	muted := make([]string, 0, len(participants))
	for _, p := range participants {
		memberSet[p.UserID] = true
		if p.UserID != actor.UserID {
			recipients = append(recipients, p.UserID)
			if p.Muted {
				muted = append(muted, p.UserID)
			}
		}
	}

	mentioned, ignored := s.resolveMentions(ctx, actor, handles, memberSet)

	if err := s.repo.CreateMessage(ctx, msg, recipients); err != nil {
		// A concurrent retry can lose the pre-insert check and hit the unique
		// (conversation, sender, client_message_id) constraint; return the stored
		// message rather than an error.
		if in.ClientMessageID != nil && *in.ClientMessageID != "" {
			if existing, e := s.repo.FindMessageByClientID(ctx, conversationID, actor.UserID, *in.ClientMessageID); e == nil {
				return existing, nil, nil
			}
		}
		return nil, nil, err
	}

	if s.realtime != nil {
		s.realtime.ChatEvent(ctx, actor.OrgID, allRecipients(participants), "chat.message_created", msg)
	}
	if s.notifier != nil && len(recipients) > 0 {
		s.notifier.NewChatMessage(ctx, MessageNotice{
			OrgID:          actor.OrgID,
			ConversationID: conversationID,
			MessageID:      msg.ID,
			SenderID:       actor.UserID,
			RecipientIDs:   recipients,
			MentionedIDs:   mentioned,
			MutedIDs:       muted,
			Body:           body,
			Direct:         conv.Kind == domain.KindDM,
		})
	}
	return msg, ignored, nil
}

// EditMessage changes the caller's own message body.
func (s *Service) EditMessage(ctx context.Context, actor Actor, messageID, body string) (*domain.Message, error) {
	msg, conv, err := s.messageFor(ctx, actor, messageID)
	if err != nil {
		return nil, err
	}
	if msg.SenderID != actor.UserID {
		return nil, domain.ErrNotAuthor
	}
	if msg.Deleted() {
		return nil, domain.ErrMessageNotFound
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, domain.ErrEmptyBody
	}
	if len([]rune(body)) > s.maxBodyLength(ctx, actor.OrgID) {
		return nil, domain.ErrBodyTooLong
	}
	now := s.now()
	if err := s.repo.EditMessage(ctx, messageID, body, now); err != nil {
		return nil, err
	}
	msg.Body = body
	msg.EditedAt = &now
	if s.realtime != nil {
		s.realtime.ChatEvent(ctx, actor.OrgID, conversationRecipients(ctx, conv.ID, s.repo), "chat.message_edited", msg)
	}
	return msg, nil
}

// DeleteMessage soft-deletes the caller's own message, leaving a tombstone.
func (s *Service) DeleteMessage(ctx context.Context, actor Actor, messageID string) error {
	msg, conv, err := s.messageFor(ctx, actor, messageID)
	if err != nil {
		return err
	}
	if msg.SenderID != actor.UserID {
		return domain.ErrNotAuthor
	}
	now := s.now()
	if err := s.repo.SoftDeleteMessage(ctx, messageID, now, actor.UserID); err != nil {
		return err
	}
	if s.realtime != nil {
		s.realtime.ChatEvent(ctx, actor.OrgID, conversationRecipients(ctx, conv.ID, s.repo), "chat.message_deleted",
			map[string]any{"message_id": messageID, "conversation_id": conv.ID, "deleted_at": now})
	}
	return nil
}

// MarkRead advances the caller's read cursor to messageID.
func (s *Service) MarkRead(ctx context.Context, actor Actor, conversationID, messageID string) error {
	if _, _, err := s.authorize(ctx, actor, conversationID, false); err != nil {
		return err
	}
	if err := s.repo.SetReadCursor(ctx, conversationID, actor.UserID, messageID); err != nil {
		return err
	}
	if s.realtime != nil {
		s.realtime.ChatEvent(ctx, actor.OrgID, conversationRecipients(ctx, conversationID, s.repo), "chat.receipt_updated",
			map[string]any{"conversation_id": conversationID, "user_id": actor.UserID, "message_id": messageID, "read_at": s.now()})
	}
	return nil
}

// SetMuted mutes or unmutes a conversation for the caller.
func (s *Service) SetMuted(ctx context.Context, actor Actor, conversationID string, muted bool) error {
	if _, _, err := s.authorize(ctx, actor, conversationID, false); err != nil {
		return err
	}
	return s.repo.SetMuted(ctx, conversationID, actor.UserID, muted)
}

// Archive archives a conversation. Only the subject owner or an admin may.
func (s *Service) Archive(ctx context.Context, actor Actor, conversationID string) error {
	conv, _, err := s.authorize(ctx, actor, conversationID, true)
	if err != nil {
		return err
	}
	if !actor.Admin && conv.CreatedBy != actor.UserID {
		owner, err := s.access.SubjectOwner(ctx, actor, conv.Kind, conv.SubjectID)
		if err != nil {
			return err
		}
		if !owner {
			return domain.ErrForbidden
		}
	}
	if err := s.repo.ArchiveConversation(ctx, conversationID, s.now()); err != nil {
		return err
	}
	s.audit(ctx, "chat_conversation_archived", conversationID, "Archived a conversation", nil)
	return nil
}

// authorize loads the conversation and checks the caller is a participant, can
// still see the subject, and (for a device/incident thread) holds the org-chat
// scope for the requested direction. DMs need only membership. It returns
// ErrNotFound when the caller may not see the conversation.
func (s *Service) authorize(ctx context.Context, actor Actor, conversationID string, write bool) (*domain.Conversation, *domain.Participant, error) {
	if actor.Guest {
		return nil, nil, domain.ErrGuest
	}
	conv, err := s.repo.GetConversation(ctx, conversationID)
	if err != nil || conv.OrgID != actor.OrgID {
		return nil, nil, domain.ErrNotFound
	}
	me, err := s.repo.GetParticipant(ctx, conversationID, actor.UserID)
	if err != nil {
		return nil, nil, domain.ErrNotFound
	}
	if !s.subjectVisible(ctx, conv, actor) {
		return nil, nil, domain.ErrNotFound
	}
	if conv.Kind != domain.KindDM {
		allowed := actor.CanOrgRead
		if write {
			allowed = actor.CanOrgWrite
		}
		if !allowed {
			return nil, nil, domain.ErrForbidden
		}
	}
	return conv, me, nil
}

func (s *Service) subjectVisible(ctx context.Context, conv *domain.Conversation, actor Actor) bool {
	switch conv.Kind {
	case domain.KindDevice:
		ok, err := s.access.CanSeeDevice(ctx, actor, conv.SubjectID)
		return err == nil && ok
	case domain.KindIncident:
		ok, err := s.access.CanSeeIncident(ctx, actor, conv.SubjectID)
		return err == nil && ok
	default:
		return true
	}
}

func (s *Service) messageFor(ctx context.Context, actor Actor, messageID string) (*domain.Message, *domain.Conversation, error) {
	msg, err := s.repo.GetMessage(ctx, messageID)
	if err != nil {
		return nil, nil, domain.ErrMessageNotFound
	}
	conv, _, err := s.authorize(ctx, actor, msg.ConversationID, true)
	if err != nil {
		return nil, nil, err
	}
	return msg, conv, nil
}

// resolveMentions maps @handles to participant ids that accept mentions, and
// returns the handles that name a member who is not in the conversation so the
// sender can be told. Unresolved handles (no such member) are silently dropped.
func (s *Service) resolveMentions(ctx context.Context, actor Actor, handles []string, members map[string]bool) (mentioned, ignored []string) {
	if s.access == nil || len(handles) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	ignoredSeen := map[string]bool{}
	for _, h := range handles {
		uid, ok, err := s.access.ResolveHandle(ctx, actor.OrgID, h)
		if err != nil || !ok || uid == actor.UserID {
			continue
		}
		if !members[uid] {
			if !ignoredSeen[h] {
				ignoredSeen[h] = true
				ignored = append(ignored, h)
			}
			continue
		}
		canMention, err := s.access.CanMention(ctx, actor, uid)
		if err != nil || !canMention || seen[uid] {
			continue
		}
		seen[uid] = true
		mentioned = append(mentioned, uid)
	}
	return mentioned, ignored
}

func (s *Service) audit(ctx context.Context, action, resourceID, message string, meta map[string]string) {
	if s.auditor != nil {
		s.auditor.Record(ctx, action, "chat_conversation", resourceID, message, meta)
	}
}

func newParticipant(conversationID, userID string, now int64) *domain.Participant {
	return &domain.Participant{ConversationID: conversationID, UserID: userID, Role: domain.RoleMember, JoinedAt: now, TypingEnabled: true}
}

func dmPairKey(a, b string) string {
	pair := []string{a, b}
	sort.Strings(pair)
	return pair[0] + "|" + pair[1]
}

func allRecipients(participants []*domain.Participant) []string {
	out := make([]string, 0, len(participants))
	for _, p := range participants {
		out = append(out, p.UserID)
	}
	return out
}

func conversationRecipients(ctx context.Context, conversationID string, repo domain.Repository) []string {
	parts, err := repo.ListParticipants(ctx, conversationID)
	if err != nil {
		return nil
	}
	return allRecipients(parts)
}

var mentionPattern = regexp.MustCompile(`(?:^|[^\w@])@([a-zA-Z0-9_.-]{1,64})`)

func extractMentions(body string) []string {
	matches := mentionPattern.FindAllStringSubmatch(body, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

// rateLimiter is a per-member sliding window over the last minute.
type rateLimiter struct {
	mu   sync.Mutex
	hits map[string][]int64
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{hits: map[string][]int64{}}
}

func (r *rateLimiter) allow(userID string, perMinute int, now int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cutoff := now - int64(time.Minute/time.Millisecond)
	prev := r.hits[userID]
	kept := prev[:0]
	for _, t := range prev {
		if t > cutoff {
			kept = append(kept, t)
		}
	}
	if len(kept) >= perMinute {
		r.hits[userID] = kept
		return false
	}
	r.hits[userID] = append(kept, now)
	return true
}
