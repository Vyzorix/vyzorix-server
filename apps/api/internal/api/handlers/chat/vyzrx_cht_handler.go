// Package chat exposes the organisation chat HTTP surface.
package chat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appchat "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/chat"
	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/chat"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
)

// Capabilities resolves a member's org-chat scopes from their role and effective
// grants. It is injected so the handler reflects per-member grants, not only the
// role defaults.
type Capabilities func(ctx context.Context, orgID, userID, role string) (canOrgRead, canOrgWrite, admin bool)

// Handler serves the chat REST endpoints.
type Handler struct {
	svc  *appchat.Service
	caps Capabilities
}

// NewHandler creates a chat Handler.
func NewHandler(svc *appchat.Service, caps Capabilities) *Handler {
	return &Handler{svc: svc, caps: caps}
}

type conversationDTO struct {
	LastMessage   *messageDTO `json:"last_message,omitempty"`
	ID            string      `json:"id"`
	Kind          string      `json:"kind"`
	SubjectID     string      `json:"subject_id"`
	Title         string      `json:"title"`
	LastMessageAt int64       `json:"last_message_at"`
	MessageCount  int         `json:"message_count"`
	UnreadCount   int         `json:"unread_count"`
	Archived      bool        `json:"archived"`
}

type messageDTO struct {
	ReplyToID       *string `json:"reply_to_id,omitempty"`
	CardJSON        *string `json:"card_json,omitempty"`
	EditedAt        *int64  `json:"edited_at,omitempty"`
	DeletedAt       *int64  `json:"deleted_at,omitempty"`
	ClientMessageID *string `json:"client_message_id,omitempty"`
	ID              string  `json:"id"`
	ConversationID  string  `json:"conversation_id"`
	SenderID        string  `json:"sender_id"`
	Kind            string  `json:"kind"`
	Body            string  `json:"body"`
	CreatedAt       int64   `json:"created_at"`
}

type participantDTO struct {
	LastReadMessageID *string `json:"last_read_message_id,omitempty"`
	UserID            string  `json:"user_id"`
	Role              string  `json:"role"`
	Muted             bool    `json:"muted"`
	TypingEnabled     bool    `json:"typing_enabled"`
}

func toConversationDTO(c *domain.Conversation, unread int) conversationDTO {
	return conversationDTO{
		ID:            c.ID,
		Kind:          string(c.Kind),
		SubjectID:     c.SubjectID,
		Title:         c.Title,
		LastMessageAt: c.LastMessageAt,
		MessageCount:  c.MessageCount,
		UnreadCount:   unread,
		Archived:      c.ArchivedAt != nil,
	}
}

func toMessageDTO(m *domain.Message) *messageDTO {
	if m == nil {
		return nil
	}
	return &messageDTO{
		ID:              m.ID,
		ConversationID:  m.ConversationID,
		SenderID:        m.SenderID,
		Kind:            string(m.Kind),
		Body:            m.Body,
		ReplyToID:       m.ReplyToID,
		CardJSON:        m.CardJSON,
		CreatedAt:       m.CreatedAt,
		EditedAt:        m.EditedAt,
		DeletedAt:       m.DeletedAt,
		ClientMessageID: m.ClientMessageID,
	}
}

func toParticipantDTO(p *domain.Participant) participantDTO {
	return participantDTO{
		UserID:            p.UserID,
		Role:              string(p.Role),
		Muted:             p.Muted,
		TypingEnabled:     p.TypingEnabled,
		LastReadMessageID: p.LastReadMessageID,
	}
}

func writeErr(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	message := "chat request failed"
	switch {
	case errors.Is(err, domain.ErrNotFound),
		errors.Is(err, domain.ErrMessageNotFound),
		errors.Is(err, domain.ErrNotParticipant),
		errors.Is(err, domain.ErrSubjectNotVisible):
		status, message = http.StatusNotFound, "conversation not found"
	case errors.Is(err, domain.ErrForbidden),
		errors.Is(err, domain.ErrNotAuthor),
		errors.Is(err, domain.ErrDMPolicy),
		errors.Is(err, domain.ErrGuest):
		status, message = http.StatusForbidden, err.Error()
	case errors.Is(err, domain.ErrRateLimited), errors.Is(err, domain.ErrMentionLimit):
		status, message = http.StatusTooManyRequests, err.Error()
	case errors.Is(err, domain.ErrEmptyBody),
		errors.Is(err, domain.ErrBodyTooLong),
		errors.Is(err, domain.ErrInvalidKind),
		errors.Is(err, domain.ErrSelfDM):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrArchived):
		status, message = http.StatusConflict, err.Error()
	}
	_ = c.Error(apperrors.NewServerErrorFromStatus(status, message))
}

// actor resolves the caller and the org-chat capabilities their role grants.
// Direct messages need only membership; the CanOrg* flags gate device/incident
// threads, and a guest is refused.
func (h *Handler) actor(c *gin.Context) (appchat.Actor, bool) {
	u := middleware.GetUserFromContext(c)
	if u == nil {
		_ = c.Error(apperrors.NewServerErrorFromStatus(http.StatusUnauthorized, "authentication required"))
		return appchat.Actor{}, false
	}
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerErrorFromStatus(http.StatusBadRequest, "organization context required"))
		return appchat.Actor{}, false
	}
	role := ""
	if m := u.GetMembership(orgID); m != nil {
		role = string(m.Role)
	}
	canRead, canWrite, admin := h.caps(c.Request.Context(), orgID, u.ID, role)
	return appchat.Actor{
		OrgID:       orgID,
		UserID:      u.ID,
		Guest:       role == "guest",
		Admin:       admin,
		CanOrgRead:  canRead,
		CanOrgWrite: canWrite,
	}, true
}

// ListConversations handles GET /v1/chat/conversations.
func (h *Handler) ListConversations(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	limit := 50
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	sums, err := h.svc.ListConversations(c.Request.Context(), actor, limit)
	if err != nil {
		writeErr(c, err)
		return
	}
	out := make([]conversationDTO, 0, len(sums))
	for _, s := range sums {
		dto := toConversationDTO(&s.Conversation, s.UnreadCount)
		dto.LastMessage = toMessageDTO(s.LastMessage)
		out = append(out, dto)
	}
	c.JSON(http.StatusOK, gin.H{"conversations": out})
}

type openRequest struct {
	Kind      string `json:"kind"`
	SubjectID string `json:"subject_id"`
	Title     string `json:"title"`
}

// OpenConversation handles POST /v1/chat/conversations.
func (h *Handler) OpenConversation(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var req openRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerErrorFromStatus(http.StatusBadRequest, "invalid request body"))
		return
	}
	conv, err := h.svc.OpenConversation(c.Request.Context(), actor, domain.Kind(req.Kind), req.SubjectID, req.Title)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toConversationDTO(conv, 0))
}

// GetConversation handles GET /v1/chat/conversations/:id.
func (h *Handler) GetConversation(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	conv, parts, me, unread, err := h.svc.GetConversation(c.Request.Context(), actor, c.Param("id"))
	if err != nil {
		writeErr(c, err)
		return
	}
	out := participantsDTO(parts)
	c.JSON(http.StatusOK, gin.H{
		"conversation": toConversationDTO(conv, unread),
		"participants": out,
		"me":           toParticipantDTO(me),
	})
}

func participantsDTO(parts []*domain.Participant) []participantDTO {
	out := make([]participantDTO, 0, len(parts))
	for _, p := range parts {
		out = append(out, toParticipantDTO(p))
	}
	return out
}

// ListMessages handles GET /v1/chat/conversations/:id/messages.
func (h *Handler) ListMessages(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	limit := 50
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	msgs, err := h.svc.ListMessages(c.Request.Context(), actor, c.Param("id"), c.Query("before"), limit)
	if err != nil {
		writeErr(c, err)
		return
	}
	out := make([]*messageDTO, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toMessageDTO(m))
	}
	c.JSON(http.StatusOK, gin.H{"messages": out})
}

type sendRequest struct {
	ClientMessageID *string         `json:"client_message_id"`
	Body            string          `json:"body"`
	ReplyToID       *string         `json:"reply_to_id"`
	Card            json.RawMessage `json:"card"`
}

// SendMessage handles POST /v1/chat/conversations/:id/messages.
func (h *Handler) SendMessage(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var req sendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerErrorFromStatus(http.StatusBadRequest, "invalid request body"))
		return
	}
	in := appchat.SendInput{ClientMessageID: req.ClientMessageID, ReplyToID: req.ReplyToID, Body: req.Body}
	if len(req.Card) > 0 {
		card := string(req.Card)
		in.CardJSON = &card
	}
	msg, ignored, err := h.svc.SendMessage(c.Request.Context(), actor, c.Param("id"), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"message":          toMessageDTO(msg),
		"ignored_mentions": ignored,
	})
}

type editRequest struct {
	Body string `json:"body"`
}

// EditMessage handles PATCH /v1/chat/messages/:messageId.
func (h *Handler) EditMessage(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var req editRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerErrorFromStatus(http.StatusBadRequest, "invalid request body"))
		return
	}
	msg, err := h.svc.EditMessage(c.Request.Context(), actor, c.Param("messageId"), req.Body)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toMessageDTO(msg))
}

// DeleteMessage handles DELETE /v1/chat/messages/:messageId.
func (h *Handler) DeleteMessage(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteMessage(c.Request.Context(), actor, c.Param("messageId")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type readRequest struct {
	MessageID string `json:"message_id"`
}

// MarkRead handles POST /v1/chat/conversations/:id/read.
func (h *Handler) MarkRead(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var req readRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.MessageID == "" {
		_ = c.Error(apperrors.NewServerErrorFromStatus(http.StatusBadRequest, "message_id is required"))
		return
	}
	if err := h.svc.MarkRead(c.Request.Context(), actor, c.Param("id"), req.MessageID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type muteRequest struct {
	Muted bool `json:"muted"`
}

// SetMuted handles POST /v1/chat/conversations/:id/mute.
func (h *Handler) SetMuted(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var req muteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerErrorFromStatus(http.StatusBadRequest, "invalid request body"))
		return
	}
	if err := h.svc.SetMuted(c.Request.Context(), actor, c.Param("id"), req.Muted); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Archive handles POST /v1/chat/conversations/:id/archive.
func (h *Handler) Archive(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	if err := h.svc.Archive(c.Request.Context(), actor, c.Param("id")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
