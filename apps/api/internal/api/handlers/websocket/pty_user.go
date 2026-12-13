// Package websocket provides WebSocket handler implementations.
package websocket

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appauth "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/capacity"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/crypto"
	infraorigin "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security/origin"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/terminalformat"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.TerminalSessionInfo
	_ openapi.TerminalSessionList
	_ openapi.TerminalSessionClosed
	_ openapi.TerminalLocalGrant
	_ openapi.TerminalLocalGrantRevoked
	_ openapi.ErrorResponse
)

// PTY user stream limits.
const (
	// ptyUserWriteTimeout bounds a single write to the user.
	ptyUserWriteTimeout = 10 * time.Second
	// ptyUserPongWait is how long the user may go silent before the
	// connection is considered dead.
	ptyUserPongWait = 70 * time.Second
	// ptyUserPingPeriod is the keepalive interval.
	ptyUserPingPeriod = 30 * time.Second
	// ptyUserIdleTimeout closes a session whose user has sent nothing for
	// this long. The registry TTL (2h) bounds a session's absolute life; this is
	// tighter and input-driven, so a tab left open does not hold a shell: a
	// terminal with no keystrokes is a terminal nobody is using.
	ptyUserIdleTimeout = 15 * time.Minute
	// ptyUserIdleCheck is how often the idle watchdog runs.
	ptyUserIdleCheck = time.Minute
	// ptyUserReadLimit caps an inbound frame. User input is keystrokes
	// and control messages; a paste is the realistic upper bound.
	ptyUserReadLimit = 1 << 20
	// ptyUserOutbox is the user's outbound queue depth. Output that
	// exceeds it is dropped and its credit returned, so a slow browser cannot
	// grow server memory.
	ptyUserOutbox = 256
	// ptyUserSendWait bounds how long delivery will block before dropping.
	ptyUserSendWait = 5 * time.Second
	// ptyFormatFlushInterval bounds how long a structured record may be held
	// waiting for its newline before it is flushed raw.
	ptyFormatFlushInterval = 250 * time.Millisecond
)

// PTYDeviceResolver resolves a device ID to the organization that owns it, so a
// session can be scoped to the user's org. It mirrors the check the command
// path performs before dispatch.
type PTYDeviceResolver interface {
	// DeviceOrganization returns the org ID for a device, or "" when unknown.
	DeviceOrganization(ctx context.Context, deviceID string) string
}

// PTYAudit records terminal session lifecycle events. *audit.Logger implements
// it; the interface keeps the handler independent of the concrete logger (and
// lets a no-op stand in where no audit store is configured).
type PTYAudit interface {
	PTYSession(ctx context.Context, e audit.PTYSessionEvent)
}

// PTYCapabilityResolver resolves the capability a session carries to the device:
// the API allowlist the server decided, the device's tier, and an expiry. It is
// the boundary contract's resolution, invoked at session open so the decision
// is made once rather than per call.
//
// The device's cloud WebSocket (Build 4) is what will deliver this to the device.
// Until it exists the resolved capability is recorded on the session and audited,
// so the decision is made and observable now and the delivery is the only piece
// left to add.
type PTYCapabilityResolver interface {
	ResolveForSession(ctx context.Context, userID, orgID, deviceID string) (SessionCapabilityInfo, bool)
}

// SessionCapabilityInfo is the resolved capability, kept as plain data so this
// package does not import the permission domain.
//
// It is both the decision (what the device may call) and the identity (who the
// caller is), because a terminal session needs both: the device enforces the
// allowlist, and the Vyzorix CLI shows the user who they are. They are
// resolved together, at open, so the two cannot disagree.
type SessionCapabilityInfo struct {
	// Identity — shown by the CLI's `whoami`.
	UserID   string
	UserName string
	Email    string
	OrgID    string
	OrgName  string
	// Role is the machine value (super_admin, admin, user, viewer); RoleLabel
	// is its human name ("Super admin"). Both, so a client need not map.
	Role      string
	RoleLabel string

	// Capability — enforced by the device.
	APIAllowlist []string
	// Actions are the console permission actions the caller holds
	// (devices.shell.read/write/delete). The local grant authorizes against these.
	Actions   []string
	Tier      int
	ExpiresAt int64
}

// PTYAuthRequest carries the actor context a terminal-open decision needs. It
// mirrors the command path's authorization inputs so the same risk gate applies
// to a shell as to any other critical operation.
type PTYAuthRequest struct {
	UserID            string
	OrgID             string
	DeviceID          string
	ConfirmationToken string
	MFAVerified       bool
	IsSuperAdmin      bool
}

// PTYAuthDecision is the outcome of the terminal-open gate.
type PTYAuthDecision struct {
	// Reason is the audit reason for a denial.
	Reason string
	// Message is the client-facing explanation.
	Message string
	// Allowed reports whether the session may open.
	Allowed bool
	// NeedsConfirmation is true when the block is a confirmation/MFA gate the
	// client can satisfy and retry, as opposed to a hard deny.
	NeedsConfirmation bool
}

// PTYAuthorizer gates opening a terminal. It is the PTY_SESSION_OPEN risk gate:
// a shell is the most dangerous capability on the device, so it must not be
// reachable without the same authorization the command path applies. The
// concrete implementation delegates to the shared command Authorizer, so the
// critical tier registered for PTY_SESSION_OPEN is actually consulted rather
// than being dead policy.
type PTYAuthorizer interface {
	// AuthorizePTYOpen evaluates the request against the PTY_SESSION_OPEN risk
	// profile.
	AuthorizePTYOpen(ctx context.Context, req PTYAuthRequest) PTYAuthDecision
}

// PTYStepUpPolicy reports whether the member has asked for a step-up before a
// terminal session. When they have not, the critical gate still needs a
// confirmation token but not a second factor: the choice is theirs.
type PTYStepUpPolicy interface {
	StepUpRequiredFor(ctx context.Context, userID, orgID string, actions ...string) (bool, error)
}

// ptyUserClient is one browser terminal connection.
//
//nolint:govet // fieldalignment: grouping by role reads better than packing.
type ptyUserClient struct {
	lastInput     time.Time
	sealer        PTYChannel
	formatters    map[string]*terminalformat.PTYFormatter
	registry      *hub.PTYRegistry
	conn          *websocket.Conn
	outbox        chan []byte
	closed        chan struct{}
	log           *slog.Logger
	sessions      map[string]bool
	orgID         string
	user          string
	debugFrames   int
	closeOnce     sync.Once
	mu            sync.Mutex
	fmtMu         sync.Mutex
	wantRecording bool
}

// UserTerminalHandler serves the browser terminal endpoint.
//
// Unlike the device stream, this endpoint speaks the same binary PTY framing as
// the device side, with JSON only for control messages (open, resize, close).
type UserTerminalHandler struct {
	audit        PTYAudit
	textSender   PTYTextSender
	e2e          PTYChannelResolver
	capabilities PTYCapabilityResolver
	devices      PTYDeviceResolver
	authorizer   PTYAuthorizer
	stepUpPolicy PTYStepUpPolicy
	grantSigner  GrantSigner
	revocations  *hub.LocalGrantRevocations
	deviceKeys   DevicePublicKeyProvider
	log          *slog.Logger
	clients      map[string]*ptyUserClient
	relay        *hub.PTYRelay
	upgrader     websocket.Upgrader
	recordingDir string
	maxClients   int
	mu           sync.RWMutex
}

// PTYTextSender pushes a JSON control frame to a device. *hub.Hub implements it;
// the interface keeps the handler free of the hub's concrete type.
type PTYTextSender interface {
	SendText(deviceID string, frame []byte) bool
}

// PTYChannel is the console's sealed transport for one socket: the same envelope
// the HTTP bodies use, so the terminal's bytes are as protected as the API's.
type PTYChannel interface {
	Seal(plaintext []byte) ([]byte, error)
	Open(envelope []byte) ([]byte, error)
}

// PTYChannelResolver resolves the channel id a console names on the upgrade query.
type PTYChannelResolver interface {
	WSChannel(channelID string) (PTYChannel, bool)
}

// GrantSigner signs the local-mode lease with the server key the device pins.
type GrantSigner interface {
	SignCanonical(canonical string) (string, error)
}

// SetGrantSigner attaches the signer used by the local-grant route.
func (h *UserTerminalHandler) SetGrantSigner(signer GrantSigner) {
	h.grantSigner = signer
}

// SetDeviceKeys attaches the resolver for a device's registered signing key. The
// lease names that key's fingerprint, so the console can pin the device it must
// talk to before any local data is exchanged.
func (h *UserTerminalHandler) SetDeviceKeys(keys DevicePublicKeyProvider) {
	h.deviceKeys = keys
}

// SetE2E attaches the sealed-channel resolver, so a console that names a channel
// gets a socket whose frames are sealed.
func (h *UserTerminalHandler) SetE2E(resolver PTYChannelResolver) {
	h.e2e = resolver
}

// SetStepUpPolicy attaches the member's step-up preferences. When terminal
// step-up is off, the critical gate does not demand a second factor; the
// confirmation token is still required.
func (h *UserTerminalHandler) SetStepUpPolicy(policy PTYStepUpPolicy) {
	h.stepUpPolicy = policy
}

// SetRevocations attaches the revoked-lease store. Without it a lease cannot be
// revoked, and the revoke route answers "not available" rather than pretending.
func (h *UserTerminalHandler) SetRevocations(revocations *hub.LocalGrantRevocations) {
	h.revocations = revocations
}

// SetTextSender attaches the device control channel, used to push a revocation
// to a device that is online. Revocation still works without it (the device
// learns on reconnect), but not immediately.
func (h *UserTerminalHandler) SetTextSender(sender PTYTextSender) {
	h.textSender = sender
}

// NewUserTerminalHandler creates the user terminal handler.
func NewUserTerminalHandler(
	relay *hub.PTYRelay,
	devices PTYDeviceResolver,
	authorizer PTYAuthorizer,
	capabilities PTYCapabilityResolver,
	auditLogger PTYAudit,
	recordingDir string,
	allowedOrigins []string,
	log *slog.Logger,
	maxClients ...int,
) *UserTerminalHandler {
	if log == nil {
		log = slog.Default()
	}
	limit := 0
	if len(maxClients) > 0 {
		limit = maxClients[0]
	}
	if limit <= 0 {
		limit = capacity.MaxPTYSessions()
	}

	checkOrigin := func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		if infraorigin.SameOrigin(r, origin) {
			return true
		}
		for _, allowed := range allowedOrigins {
			if allowed == "*" || allowed == origin {
				return true
			}
		}

		return false
	}

	return &UserTerminalHandler{
		relay:        relay,
		devices:      devices,
		authorizer:   authorizer,
		capabilities: capabilities,
		audit:        auditLogger,
		recordingDir: recordingDir,
		log:          log,
		upgrader:     websocket.Upgrader{CheckOrigin: checkOrigin, HandshakeTimeout: 10 * time.Second},
		clients:      make(map[string]*ptyUserClient),
		maxClients:   limit,
	}
}

// Handle handles GET /v1/device/:imei/terminal.
//
// The session cookie is validated by the normal middleware chain before this
// runs, so the user is already in the context.
func (h *UserTerminalHandler) Handle(c *gin.Context) {
	deviceID, orgID, account, resumed, ok := h.validateConnection(c)
	if !ok {
		return
	}

	if !h.authorizePTYOpen(c, deviceID, orgID, account, resumed) {
		return
	}

	sealer, ok := h.resolveSealer(c)
	if !ok {
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Warn("pty terminal upgrade failed", "userId", account.ID, "deviceId", deviceID, "err", err)

		return
	}

	client := &ptyUserClient{
		conn:       conn,
		log:        h.log,
		registry:   h.relay.Registry(),
		user:       account.ID,
		orgID:      orgID,
		sessions:   make(map[string]bool),
		formatters: make(map[string]*terminalformat.PTYFormatter),
		outbox:     make(chan []byte, ptyUserOutbox),
		lastInput:  time.Now(),
		closed:     make(chan struct{}),
		sealer:     sealer,
	}

	h.registerClient(client)

	go client.writePump()
	go client.idleWatchdog(h)

	client.readPump(h, deviceID)
}

// validateConnection enforces the connection cap and resolves the device, the
// user and the organization. It writes the HTTP error and returns false when
// the request cannot proceed.
func (h *UserTerminalHandler) validateConnection(c *gin.Context) (deviceID, orgID string, account *userdomain.User, resumed bool, ok bool) {
	if h.maxClients > 0 && h.clientCount() >= h.maxClients {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeRateLimitExceeded, "server is at its terminal connection limit"))

		return "", "", nil, false, false
	}

	deviceID = c.Param("imei")
	if deviceID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "device imei required"))

		return "", "", nil, false, false
	}

	account = middleware.GetUserFromContext(c)
	if account == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthTokenInvalid, "authentication required"))

		return "", "", nil, false, false
	}

	orgID = middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return "", "", nil, false, false
	}

	// Verify the device belongs to the user's organization before upgrading,
	// so a user cannot open a shell on another org's device.
	if h.devices != nil && h.devices.DeviceOrganization(c.Request.Context(), deviceID) != orgID {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		return "", "", nil, false, false
	}

	return deviceID, orgID, account, h.isResumedSession(c, deviceID, account), true
}

// isResumedSession reports whether session_id names a live session that was
// already authorized for this user and device. A reconnect reuses that
// authorization instead of demanding a fresh step-up on every socket drop.
func (h *UserTerminalHandler) isResumedSession(c *gin.Context, deviceID string, account *userdomain.User) bool {
	id := c.Query("session_id")
	if id == "" || h.relay == nil {
		return false
	}

	existing, err := h.relay.Registry().Get(id)
	if err != nil || existing == nil {
		return false
	}

	return existing.DeviceID == deviceID &&
		existing.UserID == account.ID &&
		(existing.ExpiresAt.IsZero() || time.Now().Before(existing.ExpiresAt))
}

// authorizePTYOpen applies the PTY_SESSION_OPEN risk gate before the upgrade,
// so the client gets a normal HTTP error rather than a socket that closes on
// connect. It returns false when the gate denies the request.
func (h *UserTerminalHandler) authorizePTYOpen(c *gin.Context, deviceID, orgID string, account *userdomain.User, resumed bool) bool {
	if h.authorizer == nil || resumed {
		return true
	}

	mfaVerified := sessionMFAVerified(c)
	if !mfaVerified && h.stepUpPolicy != nil {
		// The terminal step-up is the member's choice, not a fixed rule. When
		// they have not asked for one, the gate still wants the confirmation
		// token but not a second factor.
		if required, err := h.stepUpPolicy.StepUpRequiredFor(
			c.Request.Context(), account.ID, orgID, appauth.StepUpTerminal,
		); err == nil && !required {
			mfaVerified = true
		}
	}

	decision := h.authorizer.AuthorizePTYOpen(c.Request.Context(), PTYAuthRequest{
		UserID:            account.ID,
		OrgID:             orgID,
		DeviceID:          deviceID,
		ConfirmationToken: c.Query("confirmation_token"),
		MFAVerified:       mfaVerified,
		IsSuperAdmin:      account.IsSuperAdmin(),
	})
	if decision.Allowed {
		return true
	}

	h.log.Warn("pty open denied",
		"userId", account.ID, "deviceId", deviceID, "reason", decision.Reason)
	h.auditSession(c.Request.Context(), audit.PTYSessionEvent{
		DeviceID:  deviceID,
		UserID:    account.ID,
		Reason:    decision.Reason,
		IPAddress: c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		Result:    audit.ResultBlocked,
		Opened:    true,
	})

	// A confirmation gate is satisfiable: report it as such so the client
	// knows to obtain a token and retry, rather than treating it as a
	// permanent denial.
	if decision.NeedsConfirmation {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeSecurityRiskUnconfirmed, decision.Message))

		return false
	}

	_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzScopeForbidden, decision.Message))

	return false
}

// resolveSealer resolves the optional e2e channel before the upgrade, so an
// unknown id is a normal HTTP error the console can show rather than a socket
// that closes on connect.
func (h *UserTerminalHandler) resolveSealer(c *gin.Context) (PTYChannel, bool) {
	channelID := c.Query("e2e")
	if channelID == "" || h.e2e == nil {
		return nil, true
	}

	resolved, ok := h.e2e.WSChannel(channelID)
	if !ok {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "the sealed channel is not established"))

		return nil, false
	}

	return resolved, true
}

// idleWatchdog closes this user's sessions once no input has arrived for
// ptyUserIdleTimeout. The socket itself is left alone: a client may still
// send pty_open to start a fresh session. Without this a forgotten tab holds a
// shell open until the registry's much longer absolute TTL.
func (c *ptyUserClient) idleWatchdog(h *UserTerminalHandler) {
	ticker := time.NewTicker(ptyUserIdleCheck)
	defer ticker.Stop()

	for {
		select {
		case <-c.done():
			return
		case <-ticker.C:
			c.closeIdleSessions(h)
		}
	}
}

// closeIdleSessions ends sessions the user has not typed into for too long.
func (c *ptyUserClient) closeIdleSessions(h *UserTerminalHandler) {
	c.mu.Lock()
	idleFor := time.Since(c.lastInput)
	owned := make([]string, 0, len(c.sessions))
	for id := range c.sessions {
		owned = append(owned, id)
	}
	c.mu.Unlock()

	if idleFor < ptyUserIdleTimeout {
		return
	}

	for _, id := range owned {
		h.log.Info("closing idle terminal session",
			"sessionId", id, "userId", c.user, "idleFor", idleFor.String())
		h.relay.CloseSession(id, "idle_timeout", c)

		c.mu.Lock()
		delete(c.sessions, id)
		c.mu.Unlock()
	}
}

// done reports whether the client's connection has been torn down.
func (c *ptyUserClient) done() <-chan struct{} {
	return c.closed
}

// touchInput records user activity, deferring the idle timeout.
func (c *ptyUserClient) touchInput() {
	c.mu.Lock()
	c.lastInput = time.Now()
	c.mu.Unlock()
}

// UserFor returns the user endpoint for a session, or nil when the
// user has disconnected. It implements PTYUserLookup.
func (h *UserTerminalHandler) UserFor(sessionID string) hub.PTYUser {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, c := range h.clients {
		c.mu.Lock()
		owned := c.sessions[sessionID]
		c.mu.Unlock()

		if owned {
			return c
		}
	}

	return nil
}

// DeliverOutput implements hub.PTYUser for the client that owns a session.
//
// The device's raw output is shaped here, on the server, before it is framed:
// logcat records are colourised, JSON is pretty-printed, key/value runs are
// aligned and plain lines are token-coloured. The browser then writes the bytes
// straight to xterm instead of running the same work on its main thread, which
// is what froze the UI on a large burst.
func (c *ptyUserClient) DeliverOutput(sessionID string, payload []byte) bool {
	formatted := c.formatOutput(sessionID, payload)
	if c.log != nil {
		c.mu.Lock()
		if c.debugFrames < 8 {
			c.debugFrames++
			n := len(formatted)
			if n > 200 {
				n = 200
			}
			c.log.Info("pty frame", "sessionId", sessionID, "in", len(payload), "out", len(formatted), "sample", fmt.Sprintf("%q", string(formatted[:n])))
		}
		c.mu.Unlock()
	}
	if len(formatted) == 0 {
		// The payload was buffered (a structured record awaiting its newline) or
		// dropped (the tail of a truncated line). Return the flow-control credit
		// RelayOutput consumed, or the window would leak a unit the user never
		// acknowledged. Returning true still lets the relay record the raw bytes.
		if len(payload) > 0 && c.registry != nil {
			c.registry.GrantCredit(sessionID, 1)
		}

		return true
	}

	// Frame the output for the browser: same binary format as the device side,
	// so the front end has one decoder.
	frame := hub.EncodePTYFrame(hub.ChannelPTY, hub.PTYTypeData, hub.EncodeSessionData(sessionID, formatted))

	select {
	case c.outbox <- frame:
		return true
	case <-time.After(ptyUserSendWait):
		c.log.Debug("pty output dropped (operator too slow)", "sessionId", sessionID)

		return false
	}
}

// formatOutput shapes one payload with the session's formatter. A nil formatter
// delivers raw output rather than dropping it.
func (c *ptyUserClient) formatOutput(sessionID string, payload []byte) []byte {
	c.fmtMu.Lock()
	formatter := c.formatters[sessionID]
	c.fmtMu.Unlock()

	if formatter == nil {
		c.log.Warn("pty formatter missing", "sessionId", sessionID)

		return payload
	}

	return formatter.Format(payload)
}

// formatterFor returns the session's formatter, creating it with the given
// highlight preference on first use.
func (c *ptyUserClient) formatterFor(sessionID string, highlight bool) *terminalformat.PTYFormatter {
	c.fmtMu.Lock()
	defer c.fmtMu.Unlock()

	formatter := c.formatters[sessionID]
	if formatter == nil {
		formatter = terminalformat.NewPTYFormatter(highlight)
		c.formatters[sessionID] = formatter
	}

	return formatter
}

// dropFormatter releases a session's formatter state.
func (c *ptyUserClient) dropFormatter(sessionID string) {
	c.fmtMu.Lock()
	delete(c.formatters, sessionID)
	c.fmtMu.Unlock()
}

// NotifyClosed implements hub.PTYUser.
func (c *ptyUserClient) NotifyClosed(sessionID, reason string) {
	c.dropFormatter(sessionID)

	msg, err := json.Marshal(map[string]string{
		"type":      "pty_closed",
		"sessionId": sessionID,
		"reason":    reason,
	})
	if err != nil {
		return
	}

	select {
	case c.outbox <- msg:
	default:
	}
}

// NotifyError implements hub.PTYUser. The browser turns this into a visible error
// instead of staying on a terminal that will never print anything.
func (c *ptyUserClient) NotifyError(sessionID, message string) {
	c.sendJSON(map[string]string{
		"type":      "pty_error",
		"sessionId": sessionID,
		"error":     message,
	})
}

// readPump handles user input: control messages (JSON) and keystrokes
// (binary). It returns when the connection closes.
func (c *ptyUserClient) readPump(h *UserTerminalHandler, deviceID string) {
	defer func() {
		h.removeClient(c)
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(ptyUserReadLimit)
	_ = c.conn.SetReadDeadline(time.Now().Add(ptyUserPongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(ptyUserPongWait))

		return nil
	})

	for {
		msgType, raw, err := c.conn.ReadMessage()
		if err != nil {
			return
		}

		// Any traffic counts as activity, so the idle watchdog only fires on a
		// genuinely forgotten tab.
		c.touchInput()

		if c.sealer != nil {
			// A sealed socket carries envelopes only. One that does not open ends the
			// connection: falling back to plaintext is the downgrade this prevents.
			if msgType != websocket.BinaryMessage {
				return
			}
			opened, openErr := c.sealer.Open(raw)
			if openErr != nil {
				return
			}
			if len(opened) > 0 && opened[0] == '{' {
				c.handleControl(h, deviceID, opened)
			} else {
				c.handleBinaryInput(h, opened)
			}

			continue
		}

		switch msgType {
		case websocket.BinaryMessage:
			c.handleBinaryInput(h, raw)
		case websocket.TextMessage:
			c.handleControl(h, deviceID, raw)
		}
	}
}

// handleBinaryInput forwards keystrokes to the device.
func (c *ptyUserClient) handleBinaryInput(h *UserTerminalHandler, raw []byte) {
	_, _, payload, err := hub.DecodePTYFrame(raw)
	if err != nil {
		return
	}

	sessionID, data, err := hub.DecodeSessionData(payload)
	if err != nil {
		return
	}

	if !c.ownsSession(sessionID) {
		return
	}

	// While a line is being typed the shell echoes it; hold shaping off until
	// Enter so a command that looks like JSON is not pretty-printed on the way
	// back.
	c.formatterFor(sessionID, true).Typed(data)

	h.relay.RelayInput(sessionID, data)
}

// handleControl processes a JSON control message. A malformed or unknown
// message is logged and ignored rather than closing the connection: a bad
// control frame must not tear down a working terminal.
func (c *ptyUserClient) handleControl(h *UserTerminalHandler, deviceID string, raw []byte) {
	// Field order groups the three strings, then the scalars, then the bool, to
	// avoid padding.
	var msg struct {
		Highlight  *bool  `json:"highlight"`
		Type       string `json:"type"`
		SessionID  string `json:"sessionId"`
		Reason     string `json:"reason"`
		Credits    int    `json:"credits"`
		TTLSeconds int64  `json:"ttlSeconds"`
		Rows       uint16 `json:"rows"`
		Cols       uint16 `json:"cols"`
		Record     bool   `json:"record"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		c.log.Warn("bad pty control frame", "userId", c.user, "err", err)

		return
	}

	switch msg.Type {
	case "pty_open":
		c.wantRecording = msg.Record
		highlight := true
		if msg.Highlight != nil {
			highlight = *msg.Highlight
		}
		c.handleOpen(h, deviceID, msg.SessionID, msg.TTLSeconds, highlight)
	case "pty_options":
		if c.ownsSession(msg.SessionID) && msg.Highlight != nil {
			c.formatterFor(msg.SessionID, *msg.Highlight).SetHighlight(*msg.Highlight)
		}
	case "pty_resize":
		c.handleResize(h, msg.SessionID, msg.Rows, msg.Cols)
	case "pty_ack":
		if c.ownsSession(msg.SessionID) {
			h.relay.AckCredit(msg.SessionID, msg.Credits)
		}
	case "pty_close":
		if c.ownsSession(msg.SessionID) {
			h.relay.CloseSession(msg.SessionID, "user_closed", c)
		}
	default:
		c.log.Debug("unknown pty control type", "userId", c.user, "type", msg.Type)
	}
}

const (
	minPTYSessionTTL = time.Minute
	maxPTYSessionTTL = 24 * time.Hour
)

// handleOpen registers a new session and tells the device to start a shell.
func (c *ptyUserClient) handleOpen(h *UserTerminalHandler, deviceID, sessionID string, ttlSeconds int64, highlight bool) {
	if sessionID == "" {
		c.sendError("", "session id required")

		return
	}

	// Recording is opt-in per session and only available when a directory is
	// configured. The user's request is honoured only if both hold.
	record := c.wantRecording && h.recordingDir != ""
	ttl := time.Duration(ttlSeconds) * time.Second
	if ttl < 0 {
		ttl = 0
	}
	if ttl > 0 && ttl < minPTYSessionTTL {
		ttl = minPTYSessionTTL
	}
	if ttl > maxPTYSessionTTL {
		ttl = maxPTYSessionTTL
	}
	session, err := h.relay.Registry().OpenWithTTL(sessionID, deviceID, c.user, c.orgID, record, ttl)
	// Open returns a nil session on every error path (too many sessions, a duplicate
	// id, a bad id). Dereferencing it before this check panicked the handler — a
	// client retrying an open with the same session id crashed the request instead of
	// being told the id was taken.
	if err != nil {
		c.sendError(sessionID, err.Error())

		return
	}

	// Resolve the session's capability before the device is told to open a
	// shell. This is the boundary contract's decision — role tags intersected
	// with the device tier and the scoped grant — made once, here, rather than
	// re-derived per call. A resolution that yields an empty allowlist is a
	// refusal: the session would be able to call nothing, so it is not opened.
	identity := hub.SessionIdentity{}
	if h.capabilities != nil {
		capability, ok := h.capabilities.ResolveForSession(
			context.Background(), c.user, c.orgID, session.DeviceID)
		if !ok || len(capability.APIAllowlist) == 0 {
			_, _ = h.relay.Registry().Close(sessionID)
			h.auditSession(context.Background(), audit.PTYSessionEvent{
				SessionID: sessionID,
				DeviceID:  session.DeviceID,
				UserID:    c.user,
				Reason:    "no capability resolved for session",
				Result:    audit.ResultBlocked,
				Opened:    true,
			})
			c.sendError(sessionID, "no capability resolved for this session")

			return
		}

		session.SetCapability(capability.APIAllowlist, capability.Tier, capability.ExpiresAt)
		identity = hub.SessionIdentity{
			User:      capability.UserID,
			Name:      capability.UserName,
			Email:     capability.Email,
			Org:       capability.OrgID,
			OrgName:   capability.OrgName,
			Role:      capability.Role,
			RoleLabel: capability.RoleLabel,
			Tier:      capability.Tier,
			ExpiresAt: capability.ExpiresAt,
			Allowlist: capability.APIAllowlist,
		}
		if identity.User != "" {
			// Keep it on the session so a device reconnect's reattach OPEN carries it.
			session.SetIdentity(identity)
			if recorder := session.Recorder(); recorder != nil {
				_ = recorder.SetOperator(identity.Name, identity.Email)
			}
		}
	}

	// Prepare the session's output formatter before the device can send
	// anything: a reattach starts from a clean line boundary and carries the
	// viewer's current highlight preference.
	formatter := c.formatterFor(sessionID, highlight)
	formatter.Reset()
	formatter.SetHighlight(highlight)
	c.log.Info("pty open", "sessionId", sessionID, "highlight", highlight, "record", record)

	// Ask the device to allocate the PTY. The open frame carries the session ID
	// and window size so the device can size the pty from the first moment.
	openPayload := hub.EncodeSessionOpen(sessionID, 24, 80, identity)
	if !h.relay.SendToDevice(session.DeviceID, hub.PTYTypeOpen, openPayload) {
		// Device offline: roll the session back so the ID is not left dangling.
		_, _ = h.relay.Registry().Close(sessionID)
		c.dropFormatter(sessionID)
		c.sendError(sessionID, "device is offline")

		return
	}

	c.mu.Lock()
	c.sessions[sessionID] = true
	c.mu.Unlock()

	h.auditSession(context.Background(), audit.PTYSessionEvent{
		SessionID: sessionID,
		DeviceID:  session.DeviceID,
		UserID:    c.user,
		Result:    audit.ResultSuccess,
		Opened:    true,
		Recording: session.Recording,
	})

	c.sendJSON(map[string]any{"type": "pty_opened", "sessionId": sessionID, "expiresAt": session.ExpiresAt.UnixMilli()})
}

// localGrantPort is the loopback port the device's local data plane binds.
const localGrantPort = 8765

// localGrantTTL bounds a lease. The default is one hour; the cap is one day.
const (
	defaultLocalGrantTTL = time.Hour
	maxLocalGrantTTL     = 24 * time.Hour
)

// MintLocalGrant handles POST /v1/dashboard/device/:imei/terminal/local-grant.
//
// It is the control-plane half of local mode: the same PTY_SESSION_OPEN gate and
// capability resolution as a shell, minted into a signed, time-boxed lease the
// device verifies. The browser then talks to the device's loopback port; the
// lease, not the network path, is the authority.
// @Summary      Mint a local terminal grant
// @Description  Issues a signed lease for the device-local data plane
// @Tags         terminal
// @Accept       json
// @Produce      json
// @Param        imei  path  string  true  "Device IMEI"
// @Param        confirmation_token  query  string  false  "Single-use confirmation token"
// @Param        body  body  openapi.TerminalLocalGrantRequest  false  "lease options"
// @Success      200  {object}  openapi.TerminalLocalGrant  "signed lease"
// @Failure      403  {object}  openapi.ErrorResponse  "not permitted"
// @Router       /dashboard/device/{imei}/terminal/local-grant [post]
//
//nolint:gocyclo,funlen // every branch is a distinct authorization refusal.
func (h *UserTerminalHandler) MintLocalGrant(c *gin.Context) {
	deviceID := c.Param("imei")
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthTokenInvalid, "authentication required"))

		return
	}
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return
	}
	if h.devices != nil && h.devices.DeviceOrganization(c.Request.Context(), deviceID) != orgID {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		return
	}
	if h.authorizer != nil {
		decision := h.authorizer.AuthorizePTYOpen(c.Request.Context(), PTYAuthRequest{
			UserID:            user.ID,
			OrgID:             orgID,
			DeviceID:          deviceID,
			ConfirmationToken: c.Query("confirmation_token"),
			MFAVerified:       sessionMFAVerified(c),
			IsSuperAdmin:      user.IsSuperAdmin(),
		})
		if !decision.Allowed {
			h.auditSession(c.Request.Context(), audit.PTYSessionEvent{
				DeviceID:  deviceID,
				UserID:    user.ID,
				Reason:    decision.Reason,
				IPAddress: c.ClientIP(),
				UserAgent: c.Request.UserAgent(),
				Result:    audit.ResultBlocked,
				Opened:    true,
			})
			if decision.NeedsConfirmation {
				_ = c.Error(apperrors.NewServerError(apperrors.CodeSecurityRiskUnconfirmed, decision.Message))

				return
			}
			_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzScopeForbidden, decision.Message))

			return
		}
	}
	if h.capabilities == nil || h.grantSigner == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "local mode is not available"))

		return
	}
	capability, ok := h.capabilities.ResolveForSession(c.Request.Context(), user.ID, orgID, deviceID)
	if !ok || len(capability.Actions) == 0 {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzScopeForbidden, "no capability resolved for this device"))

		return
	}

	var body openapi.TerminalLocalGrantRequest
	_ = c.ShouldBindJSON(&body)
	ttl := defaultLocalGrantTTL
	if body.TtlSeconds != nil && *body.TtlSeconds > 0 {
		ttl = time.Duration(*body.TtlSeconds) * time.Second
	}
	if ttl > maxLocalGrantTTL {
		ttl = maxLocalGrantTTL
	}
	if ttl < time.Minute {
		ttl = time.Minute
	}

	// The lease names the device key the loopback session must prove. Without a
	// registered key there is nothing to pin, and an unauthenticated local channel
	// is exactly what this binding exists to prevent, so the mint fails closed
	// rather than issuing a weaker lease.
	if h.deviceKeys == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "device keys are not available"))

		return
	}
	deviceKeyFingerprint, err := crypto.DeviceKeyFingerprint(h.deviceKeys(deviceID))
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeDeviceNotRegistered, "the device has no usable signing key for local mode"))

		return
	}

	now := time.Now().UnixMilli()
	expiresAt := now + ttl.Milliseconds()
	idleWindow := int64(15 * 60 * 1000)
	if ttl.Milliseconds() < idleWindow {
		idleWindow = ttl.Milliseconds()
	}
	idleExpiresAt := now + idleWindow
	grantID := uuid.New()
	nonce := uuid.New()
	canonical := crypto.LocalGrantCanonical(
		grantID,
		user.ID,
		orgID,
		deviceID,
		capability.Actions,
		capability.APIAllowlist,
		capability.Tier,
		now,
		expiresAt,
		idleExpiresAt,
		nonce,
		deviceKeyFingerprint,
	)
	signature, err := h.grantSigner.SignCanonical(canonical)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "could not sign the local grant"))

		return
	}
	signatureDER, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "could not encode the local grant"))

		return
	}

	payload, err := json.Marshal(struct {
		DeviceID             string   `json:"deviceId"`
		Nonce                string   `json:"nonce"`
		UserName             string   `json:"userName"`
		Email                string   `json:"email"`
		OrgID                string   `json:"orgId"`
		OrgName              string   `json:"orgName"`
		Role                 string   `json:"role"`
		RoleLabel            string   `json:"roleLabel"`
		UserID               string   `json:"userId"`
		DeviceKeyFingerprint string   `json:"deviceKeyFingerprint"`
		GrantID              string   `json:"grantId"`
		Allowlist            []string `json:"allowlist"`
		APIAllowlist         []string `json:"apiAllowlist"`
		IssuedAt             int64    `json:"issuedAt"`
		ExpiresAt            int64    `json:"expiresAt"`
		IdleExpiresAt        int64    `json:"idleExpiresAt"`
		Tier                 int      `json:"tier"`
	}{
		GrantID:              grantID,
		UserID:               user.ID,
		UserName:             capability.UserName,
		Email:                capability.Email,
		OrgID:                orgID,
		OrgName:              capability.OrgName,
		Role:                 capability.Role,
		RoleLabel:            capability.RoleLabel,
		DeviceID:             deviceID,
		Allowlist:            capability.Actions,
		APIAllowlist:         capability.APIAllowlist,
		Tier:                 capability.Tier,
		IssuedAt:             now,
		ExpiresAt:            expiresAt,
		IdleExpiresAt:        idleExpiresAt,
		Nonce:                nonce,
		DeviceKeyFingerprint: deviceKeyFingerprint,
	})
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "could not encode the local grant"))

		return
	}
	token := base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(signatureDER)

	h.auditSession(c.Request.Context(), audit.PTYSessionEvent{
		DeviceID:   deviceID,
		UserID:     user.ID,
		Reason:     "local grant minted",
		IPAddress:  c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		Result:     audit.ResultSuccess,
		Opened:     true,
		Mode:       "local",
		TTLSeconds: int(ttl.Seconds()),
		GrantID:    grantID,
	})

	c.JSON(http.StatusOK, openapi.TerminalLocalGrant{
		Token:                token,
		GrantID:              grantID,
		DeviceID:             deviceID,
		ExpiresAt:            expiresAt,
		IdleExpiresAt:        idleExpiresAt,
		Port:                 localGrantPort,
		DeviceKeyFingerprint: deviceKeyFingerprint,
	})
}

// localRevokeFrame is the device control frame that ends a lease.
//
// It is a text frame rather than a PTY frame because it names no session: one
// revocation can close every local session the lease opened, and the device is
// the only side that knows which those are.
type localRevokeFrame struct {
	Type    string `json:"type"`
	GrantID string `json:"grantId"`
	Reason  string `json:"reason,omitempty"`
}

// RevokeLocalGrant handles DELETE /v1/dashboard/device/:imei/terminal/local-grant/:grantId.
//
// A lease is verified on the device, so the server cannot delete it; it records
// the revocation, tells the device now if it is online, and answers the same list
// on the device's next reconnect (see LocalDeviceHandler.ListRevocations). The
// device drops the lease and closes the sessions it opened (R-L-5).
// @Summary      Revoke a local terminal grant
// @Description  Revokes a device-local lease; the device drops it on the next control round-trip
// @Tags         terminal
// @Produce      json
// @Param        imei     path  string  true  "Device IMEI"
// @Param        grantId  path  string  true  "Grant ID"
// @Success      200  {object}  openapi.TerminalLocalGrantRevoked  "revoked"
// @Failure      403  {object}  openapi.ErrorResponse  "not permitted"
// @Router       /dashboard/device/{imei}/terminal/local-grant/{grantId} [delete]
func (h *UserTerminalHandler) RevokeLocalGrant(c *gin.Context) {
	deviceID := c.Param("imei")
	grantID := c.Param("grantId")
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthTokenInvalid, "authentication required"))

		return
	}
	orgID := middleware.GetOrganizationID(c)
	if orgID == "" {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "organization context required"))

		return
	}
	if h.devices != nil && h.devices.DeviceOrganization(c.Request.Context(), deviceID) != orgID {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, "device not found in organization"))

		return
	}
	if h.revocations == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "local mode revocation is not available"))

		return
	}

	h.revocations.Revoke(grantID, deviceID, user.ID)

	// Best-effort push: a device that is offline learns on reconnect, and one that
	// is online drops the lease now. The revocation is already recorded, so a
	// failed push does not lose it.
	pushed := false
	if h.textSender != nil {
		if frame, err := json.Marshal(localRevokeFrame{Type: "local_revoke", GrantID: grantID, Reason: "revoked by operator"}); err == nil {
			pushed = h.textSender.SendText(deviceID, frame)
		}
	}

	h.auditSession(c.Request.Context(), audit.PTYSessionEvent{
		DeviceID:  deviceID,
		UserID:    user.ID,
		Reason:    "local grant revoked",
		IPAddress: c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		Result:    audit.ResultSuccess,
		Opened:    false,
		Mode:      "local",
		GrantID:   grantID,
	})

	c.JSON(http.StatusOK, openapi.TerminalLocalGrantRevoked{GrantID: grantID, Revoked: true, Pushed: pushed})
}

// ListSessions handles GET /v1/dashboard/device/:imei/terminal/sessions.
// It lists the caller's live sessions on the device so the console can reattach
// or close a shell that outlived its browser tab.
// @Summary      List terminal sessions
// @Description  Lists the caller's live terminal sessions on one device
// @Tags         terminal
// @Produce      json
// @Param        imei  path  string  true  "Device IMEI"
// @Success      200  {object}  openapi.TerminalSessionList  "live sessions"
// @Failure      400  {object}  openapi.ErrorResponse  "device imei required"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Router       /dashboard/device/{imei}/terminal/sessions [get]
func (h *UserTerminalHandler) ListSessions(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})

		return
	}

	deviceID := c.Param("imei")
	if deviceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "device imei required"})

		return
	}

	infos := h.relay.Registry().ListForDevice(deviceID, user.ID, middleware.GetOrganizationID(c))
	sessions := make([]openapi.TerminalSessionInfo, 0, len(infos))
	for _, info := range infos {
		sessions = append(sessions, openapi.TerminalSessionInfo{
			SessionID:  info.SessionID,
			DeviceID:   info.DeviceID,
			UserID:     info.UserID,
			OpenedAt:   info.OpenedAt,
			ExpiresAt:  info.ExpiresAt,
			LastSeenAt: info.LastSeenAt,
			Recording:  info.Recording,
		})
	}

	c.JSON(http.StatusOK, openapi.TerminalSessionList{Sessions: sessions})
}

// CloseSession handles DELETE /v1/dashboard/device/:imei/terminal/sessions/:sessionId.
// It reaps one of the caller's own sessions, telling the device to release the PTY.
// @Summary      Close a terminal session
// @Description  Reaps one of the caller's live terminal sessions on the device
// @Tags         terminal
// @Produce      json
// @Param        imei       path  string  true  "Device IMEI"
// @Param        sessionId  path  string  true  "Session ID"
// @Success      200  {object}  openapi.TerminalSessionClosed  "session closed"
// @Failure      401  {object}  openapi.ErrorResponse  "authentication required"
// @Failure      404  {object}  openapi.ErrorResponse  "session not found"
// @Router       /dashboard/device/{imei}/terminal/sessions/{sessionId} [delete]
func (h *UserTerminalHandler) CloseSession(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})

		return
	}

	sessionID := c.Param("sessionId")
	session, err := h.relay.Registry().Get(sessionID)
	if err != nil ||
		session.DeviceID != c.Param("imei") ||
		session.UserID != user.ID ||
		session.OrgID != middleware.GetOrganizationID(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})

		return
	}

	h.relay.CloseSession(sessionID, "user_closed", nil)

	c.JSON(http.StatusOK, openapi.TerminalSessionClosed{SessionID: sessionID, Closed: true})
}

// auditSession records a terminal session event when an audit logger is wired.
func (h *UserTerminalHandler) auditSession(ctx context.Context, e audit.PTYSessionEvent) {
	if h.audit != nil {
		h.audit.PTYSession(ctx, e)
	}
}

// handleResize forwards a window size change to the device.
func (c *ptyUserClient) handleResize(h *UserTerminalHandler, sessionID string, rows, cols uint16) {
	if !c.ownsSession(sessionID) {
		return
	}

	payload := hub.EncodeSessionData(sessionID, hub.EncodePTYResize(rows, cols))
	h.relay.SendToDevice("", hub.PTYTypeResize, payload) // device resolved by session
}

// ownsSession reports whether this client owns a session.
func (c *ptyUserClient) ownsSession(sessionID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.sessions[sessionID]
}

func (c *ptyUserClient) sendError(sessionID, message string) {
	c.sendJSON(map[string]string{"type": "pty_error", "sessionId": sessionID, "error": message})
}

func (c *ptyUserClient) sendJSON(v interface{}) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}

	select {
	case c.outbox <- raw:
	default:
	}
}

// writePump drains the outbox to the browser.
func (c *ptyUserClient) writePump() {
	ticker := time.NewTicker(ptyUserPingPeriod)
	flushTicker := time.NewTicker(ptyFormatFlushInterval)
	defer func() {
		ticker.Stop()
		flushTicker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case frame, ok := <-c.outbox:
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})

				return
			}

			_ = c.conn.SetWriteDeadline(time.Now().Add(ptyUserWriteTimeout))

			// Control messages are JSON text; PTY data is binary. The browser
			// distinguishes them by the WebSocket opcode.
			msgType := websocket.BinaryMessage
			if len(frame) > 0 && frame[0] == '{' {
				msgType = websocket.TextMessage
			}

			if c.sealer != nil {
				sealed, sealErr := c.sealer.Seal(frame)
				if sealErr != nil {
					return
				}
				// Sealed frames are always binary; the plaintext's own first byte tells
				// the console which kind it is.
				msgType = websocket.BinaryMessage
				frame = sealed
			}

			if err := c.conn.WriteMessage(msgType, frame); err != nil {
				return
			}
		case <-flushTicker.C:
			c.flushPendingOutput()
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(ptyUserWriteTimeout))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// flushPendingOutput emits structured records held waiting for a newline that
// has not arrived. Without it a truncated record would stay invisible until
// more output happened to arrive.
func (c *ptyUserClient) flushPendingOutput() {
	c.fmtMu.Lock()
	formatters := make(map[string]*terminalformat.PTYFormatter, len(c.formatters))
	for sessionID, formatter := range c.formatters {
		formatters[sessionID] = formatter
	}
	c.fmtMu.Unlock()

	for sessionID, formatter := range formatters {
		pending := formatter.Flush()
		if len(pending) == 0 {
			continue
		}
		frame := hub.EncodePTYFrame(hub.ChannelPTY, hub.PTYTypeData, hub.EncodeSessionData(sessionID, pending))
		select {
		case c.outbox <- frame:
		default:
			// The outbox is full; the next tick will try again.
		}
	}
}

// registerClient tracks a client so UserFor can find it.
func (h *UserTerminalHandler) registerClient(c *ptyUserClient) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.clients[c.user+"#"+c.conn.RemoteAddr().String()] = c
}

func (h *UserTerminalHandler) clientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clients)
}

// removeClient unregisters a client.
//
// It deliberately does **not** close the user's sessions. A session now
// outlives the user's connection: the browser reconnects and re-opens the
// same session id, and the device re-binds the shell it kept running. Ending the
// session here would defeat that — every network blip would kill the shell the
// reattach exists to preserve.
//
// A session whose user never returns is not leaked: the registry's idle TTL
// reaps it (the expiry worker), and the device independently reaps a detached
// shell after its own shorter TTL. This is the deliberate trade — a transient
// disconnect must not end the session, so only time (or an explicit pty_close)
// does.
func (h *UserTerminalHandler) removeClient(c *ptyUserClient) {
	h.mu.Lock()
	delete(h.clients, c.user+"#"+c.conn.RemoteAddr().String())
	h.mu.Unlock()

	// Drop this connection's ownership set. The sessions themselves stay in the
	// registry; a reconnect re-populates ownership as the browser re-opens them.
	c.mu.Lock()
	c.sessions = make(map[string]bool)
	c.mu.Unlock()

	c.fmtMu.Lock()
	c.formatters = make(map[string]*terminalformat.PTYFormatter)
	c.fmtMu.Unlock()

	c.closeOnce.Do(func() {
		close(c.closed)
		close(c.outbox)
	})
}

// Compile-time assertions.
var (
	_ hub.PTYUser   = (*ptyUserClient)(nil)
	_ PTYUserLookup = (*UserTerminalHandler)(nil)
)

// sessionMFAVerified reports whether the authenticated session has cleared MFA.
// A critical-tier operation requires it, matching the command path. A passkey or
// code step-up counts: it is the same possession proof, and checking only the
// login flag left the shell gate closed after the member had just verified.
func sessionMFAVerified(c *gin.Context) bool {
	return appauth.SessionMFAVerified(middleware.GetSession(c))
}
