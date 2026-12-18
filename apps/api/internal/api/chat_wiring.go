package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers/chat"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appchat "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/chat"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	domainchat "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/chat"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
)

// handleResolver maps an @handle to a user id.
type handleResolver interface {
	ResolveHandle(ctx context.Context, handle string) (string, bool, error)
}

// chatAccess answers chat's subject/contact questions from the device, privacy
// and membership services.
type chatAccess struct {
	srv     *Server
	devices device.Repository
	users   handleResolver
}

func (a *chatAccess) CanSeeDevice(ctx context.Context, actor appchat.Actor, deviceID string) (bool, error) {
	if a.devices == nil {
		return false, nil
	}
	dev, err := a.devices.FindByID(ctx, deviceID)
	if err != nil || dev == nil || dev.OrganizationID != actor.OrgID {
		return false, nil
	}
	if !dev.Personal {
		return true, nil
	}
	if dev.UserID == actor.UserID || actor.Admin {
		return true, nil
	}
	shared, err := a.devices.SharedDeviceIDs(ctx, actor.UserID)
	if err != nil {
		return false, err
	}
	return shared[deviceID], nil
}

// CanSeeIncident treats incident visibility as organisation-wide; the chat
// scope already gates who may take part in an incident thread.
func (a *chatAccess) CanSeeIncident(_ context.Context, actor appchat.Actor, _ string) (bool, error) {
	return !actor.Guest, nil
}

func (a *chatAccess) CanDirectMessage(ctx context.Context, actor appchat.Actor, toUserID string) (bool, error) {
	if a.srv == nil || a.srv.Privacy == nil {
		return true, nil
	}
	settings, _, _, err := a.srv.Privacy.Effective(ctx, actor.OrgID, toUserID)
	if err != nil {
		// A privacy read failure must not bypass the recipient's contact policy.
		return false, err
	}
	for _, id := range settings.Contact.AllowList {
		if id == actor.UserID {
			return true, nil
		}
	}
	return settings.Contact.DMPolicy != privacy.ContactNobody, nil
}

// CanMention reports whether the recipient accepts mentions from the actor.
func (a *chatAccess) CanMention(ctx context.Context, actor appchat.Actor, toUserID string) (bool, error) {
	if a.srv == nil || a.srv.Privacy == nil {
		return true, nil
	}
	settings, _, _, err := a.srv.Privacy.Effective(ctx, actor.OrgID, toUserID)
	if err != nil {
		return false, err
	}
	for _, id := range settings.Contact.AllowList {
		if id == actor.UserID {
			return true, nil
		}
	}
	return settings.Contact.MentionPolicy != privacy.ContactNobody, nil
}

// SubjectOwner reports whether the actor owns the conversation's subject.
func (a *chatAccess) SubjectOwner(ctx context.Context, actor appchat.Actor, kind domainchat.Kind, subjectID string) (bool, error) {
	if kind != domainchat.KindDevice {
		return true, nil
	}
	if a.devices == nil {
		return false, nil
	}
	dev, err := a.devices.FindByID(ctx, subjectID)
	if err != nil || dev == nil {
		return false, nil
	}
	return dev.UserID == actor.UserID, nil
}

// ResolveHandle maps an @handle to a member id via the user handle registry.
func (a *chatAccess) ResolveHandle(ctx context.Context, _ string, handle string) (string, bool, error) {
	if a.users == nil {
		return "", false, nil
	}
	return a.users.ResolveHandle(ctx, handle)
}

// chatNotifier records the in-app notification and dispatches interrupting
// channels subject to DND and conversation mute.
type chatNotifier struct {
	svc *notification.Service
}

func (n *chatNotifier) NewChatMessage(ctx context.Context, notice appchat.MessageNotice) {
	if n.svc == nil {
		return
	}
	muted := make(map[string]bool, len(notice.MutedIDs))
	for _, id := range notice.MutedIDs {
		muted[id] = true
	}
	payload, _ := json.Marshal(map[string]any{
		"conversation_id": notice.ConversationID,
		"message_id":      notice.MessageID,
		"sender_id":       notice.SenderID,
		"mentioned":       notice.MentionedIDs,
	})
	for _, recipient := range notice.RecipientIDs {
		data := notification.EventData{
			UserID:         recipient,
			ActorUserID:    notice.SenderID,
			OrganizationID: notice.OrgID,
			EventType:      notification.EventTypeMemberMessage,
			Payload:        string(payload),
			Timestamp:      time.Now(),
		}
		n.svc.RecordInApp(ctx, data)
		if !muted[recipient] {
			_ = n.svc.SendNotification(ctx, data)
		}
	}
}

// chatRealtime publishes advisory chat events to the given participants.
type chatRealtime struct {
	hub *hub.Hub
}

func (r *chatRealtime) ChatEvent(ctx context.Context, _ string, recipientIDs []string, event string, payload any) {
	if r.hub == nil {
		return
	}
	data := map[string]any{"payload": payload}
	for _, uid := range recipientIDs {
		_ = r.hub.PublishUserEvent(uid, event, data)
	}
}

// chatAuditor writes chat audit events. Message bodies are never passed here.
type chatAuditor struct {
	log *audit.Logger
}

func (a *chatAuditor) Record(ctx context.Context, action, resourceType, resourceID, message string, meta map[string]string) {
	if a.log == nil {
		return
	}
	a.log.Record(ctx, audit.Action(action), resourceType, resourceID, message, meta)
}

// chatCapabilities resolves org-chat scopes from the member's role plus their
// effective grants, and reports whether they are an admin.
func (s *Server) chatCapabilities(ctx context.Context, orgID, userID, role string) (bool, bool, bool) {
	var grants []*permission.Grant
	if s.grantRepo != nil {
		grants, _ = s.grantRepo.ListEffective(ctx, userID, orgID)
	}
	eval := permission.NewEvaluator(role, grants)
	return eval.Grants(permission.ActionChatRead, permission.WildcardScope(permission.ScopeOrg)),
		eval.Grants(permission.ActionChatWrite, permission.WildcardScope(permission.ScopeOrg)),
		role == "admin" || role == "super_admin"
}

// chatLimits reads the organisation's chat limits from the policy service,
// resolved lazily because the policy service is wired after the chat handler.
type chatLimits struct {
	srv *Server
}

func (l *chatLimits) MaxBodyLength(ctx context.Context, orgID string) (int, error) {
	policies := l.srv.PolicyService()
	if policies == nil {
		return 0, nil
	}
	return policies.ChatMaxMessageLength(ctx, orgID)
}

// wireChat builds the chat repository, service and handler.
func (s *Server) wireChat(cfg *ServerConfig) {
	if cfg.DB == nil {
		return
	}
	var devices device.Repository
	if cfg.DeviceService != nil {
		devices = cfg.DeviceService.DeviceRepo()
	}
	svc := appchat.NewService(
		storage.NewChatRepository(cfg.DB.DB()),
		&chatAccess{srv: s, devices: devices, users: storage.NewUserRepository(cfg.DB.DB())},
		&chatLimits{srv: s},
		&chatNotifier{svc: cfg.NotificationService},
		&chatRealtime{hub: cfg.Hub},
		&chatAuditor{log: cfg.AuditLogger},
		appchat.Options{},
		func() int64 { return time.Now().UnixMilli() },
		uuid.New,
	)
	s.ChatHandler = chat.NewHandler(svc, s.chatCapabilities)
}

// setupChatRoutes registers the chat surface. Access is organisation membership
// only; the service enforces the per-kind DM/org-chat rules.
func (s *Server) setupChatRoutes(r *gin.RouterGroup) {
	if s.ChatHandler == nil {
		return
	}
	g := r.Group("/chat")
	g.Use(middleware.NewOrganizationContext(nil).Middleware())
	g.Use(middleware.NewOrganizationMembership(s.memberHandler.MembershipChecker()).Middleware())
	{
		g.GET("/conversations", s.ChatHandler.ListConversations)
		g.POST("/conversations", s.ChatHandler.OpenConversation)
		g.GET("/conversations/:id", s.ChatHandler.GetConversation)
		g.GET("/conversations/:id/messages", s.ChatHandler.ListMessages)
		g.POST("/conversations/:id/messages", s.ChatHandler.SendMessage)
		g.POST("/conversations/:id/read", s.ChatHandler.MarkRead)
		g.POST("/conversations/:id/archive", s.ChatHandler.Archive)
		g.POST("/conversations/:id/mute", s.ChatHandler.SetMuted)
		g.PATCH("/messages/:messageId", s.ChatHandler.EditMessage)
		g.DELETE("/messages/:messageId", s.ChatHandler.DeleteMessage)
	}
}
