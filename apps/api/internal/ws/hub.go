// Package hub provides WebSocket functionality.
package hub

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"log/slog"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/device"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/event"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"
)

// ErrRateLimited is returned when a client exceeds rate limits.
var ErrRateLimited = errors.New("rate limit exceeded")

// EventProcessor handles real-time event processing.
type EventProcessor interface {
	ProcessDeviceConnected(ctx context.Context, deviceID string, metadata map[string]any) error
	ProcessDeviceDisconnected(ctx context.Context, deviceID string, reason string, metadata map[string]any) error
	ProcessTelemetry(ctx context.Context, deviceID string, telemetryData map[string]any) error
}

// DashboardBroadcaster sends events to dashboard clients.
type DashboardBroadcaster interface {
	BroadcastToDashboard(deviceID string, userID string, eventType string, data []byte) error
}

// Hub manages WebSocket connections and routes messages between devices and dashboard.
type Hub struct {
	clientShards         [clientShardCount]clientShard
	deviceRepo           device.Repository
	eventProcessor       EventProcessor
	dashboardBroadcaster DashboardBroadcaster
	deviceFrameHandler   DeviceFrameHandler
	telemetryRepo        telemetry.Repository
	telemetryFilter      *TelemetryFilter
	broadcast            chan []byte
	deviceStatus         chan DeviceStatusUpdate
	rateLimiter          *RateLimiter
	telemetryBatcher     *shardedTelemetryBatcher
	appVersionCh         chan appVersionUpdate
	eventCh              chan eventWork
	statusCh             chan DeviceStatusUpdate
	orgLookupSem         chan struct{}
	register             chan *Client
	unreg                chan *Client
	deviceConnectHook    func(deviceID string)
	log                  *slog.Logger
	messageQueue         *MessageQueue
	deviceReportedHook   func(deviceID string, configVersion int)
	deviceDisconnectHook func(deviceID string)
	compression          *Compression
	latencyConfig        *LatencyConfig
	deviceLatency        map[string]*LatencyMetrics
	metrics              HubMetrics
	metricsMu            sync.RWMutex
	mu                   sync.RWMutex
	workersOnce          sync.Once
}

const clientShardCount = 64

// clientShard is one of 64 independent client maps. Sharding the map removes the
// single hub mutex as a contention point at fleet scale.
type clientShard struct {
	clients map[string]*Client
	mu      sync.RWMutex
}

func (h *Hub) shardFor(deviceID string) *clientShard {
	return &h.clientShards[crc32.ChecksumIEEE([]byte(deviceID))%clientShardCount]
}

func (h *Hub) getClient(deviceID string) *Client {
	sh := h.shardFor(deviceID)
	sh.mu.RLock()
	defer sh.mu.RUnlock()

	return sh.clients[deviceID]
}

func (h *Hub) putClientReplacing(c *Client) *Client {
	sh := h.shardFor(c.DeviceID)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if sh.clients == nil {
		sh.clients = make(map[string]*Client)
	}
	old := sh.clients[c.DeviceID]
	sh.clients[c.DeviceID] = c

	return old
}

//nolint:unused // used by the broadcast benchmark.
func (h *Hub) putClient(deviceID string, c *Client) {
	sh := h.shardFor(deviceID)
	sh.mu.Lock()
	if sh.clients == nil {
		sh.clients = make(map[string]*Client)
	}
	sh.clients[deviceID] = c
	sh.mu.Unlock()
}

func (h *Hub) deleteClientIf(deviceID string, c *Client) bool {
	sh := h.shardFor(deviceID)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if sh.clients[deviceID] == c {
		delete(sh.clients, deviceID)

		return true
	}

	return false
}

func (h *Hub) clientCount() int {
	total := 0
	for i := range h.clientShards {
		sh := &h.clientShards[i]
		sh.mu.RLock()
		total += len(sh.clients)
		sh.mu.RUnlock()
	}

	return total
}

func (h *Hub) snapshotClients() map[string]*Client {
	out := make(map[string]*Client)
	for i := range h.clientShards {
		sh := &h.clientShards[i]
		sh.mu.RLock()
		for k, v := range sh.clients {
			out[k] = v
		}
		sh.mu.RUnlock()
	}

	return out
}

func (h *Hub) forEachClient(fn func(*Client)) {
	for i := range h.clientShards {
		sh := &h.clientShards[i]
		sh.mu.RLock()
		for _, c := range sh.clients {
			fn(c)
		}
		sh.mu.RUnlock()
	}
}

// DeviceStatusUpdate represents a device online/offline status change.

type DeviceStatusUpdate struct {
	DeviceID string
	Source   string
	Online   bool
}

type appVersionUpdate struct {
	deviceID string
	version  string
}

type eventWork struct {
	data     map[string]any
	metadata map[string]any
	kind     string
	deviceID string
}

// HubMetrics holds metrics for the WebSocket hub.
type HubMetrics struct {
	LatencyMetrics        LatencyMetrics `json:"latencyMetrics"`
	TotalClientsConnected int64          `json:"totalClientsConnected"`
	TotalMessagesSent     int64          `json:"totalMessagesSent"`
	TotalMessagesReceived int64          `json:"totalMessagesReceived"`
	TotalConnectAttempts  int64          `json:"totalConnectAttempts"`
	TotalConnectSuccesses int64          `json:"totalConnectSuccesses"`
	TotalConnectFailures  int64          `json:"totalConnectFailures"`
}

// HubConfig holds configuration for the Hub.
type HubConfig struct {
	MessageQueue           *MessageQueueConfig
	RateLimiter            *RateLimiterConfig
	Compression            *CompressionConfig
	Filter                 *TelemetryFilterConfig
	Latency                *LatencyConfig
	TelemetryDropPolicy    string
	TelemetryBatchRows     int
	TelemetryFlushInterval time.Duration
	TelemetryQueueCap      int
	TelemetryWriteRetryMax int
}

// LatencyConfig holds configuration for latency tracking.
type LatencyConfig struct {
	Enabled      bool
	MaxLatencyMS int     // Maximum acceptable latency in milliseconds (G6: sub-500ms).
	SampleRate   float64 // Percentage of messages to track (0.01 = 1%).
}

// New creates a new Hub instance.
func New(log *slog.Logger, deviceRepo device.Repository, telemetryRepo telemetry.Repository, db interface{}, cfg *HubConfig) *Hub {
	h := &Hub{
		log:           log,
		deviceRepo:    deviceRepo,
		telemetryRepo: telemetryRepo,
		register:      make(chan *Client, 200000),
		unreg:         make(chan *Client, 200000),
		deviceStatus:  make(chan DeviceStatusUpdate, 256),
		broadcast:     make(chan []byte, 256),
		deviceLatency: make(map[string]*LatencyMetrics),
		// Large buffers absorb a fleet-scale burst (100k devices) without dropping;
		// the workers drain them off the WebSocket read path.
		appVersionCh: make(chan appVersionUpdate, 300000),
		eventCh:      make(chan eventWork, 500000),
		statusCh:     make(chan DeviceStatusUpdate, 500000),
		orgLookupSem: make(chan struct{}, 32),
	}

	for i := range h.clientShards {
		h.clientShards[i].clients = make(map[string]*Client)
	}

	if telemetryRepo != nil {
		batchRows := cfg.TelemetryBatchRows
		if batchRows <= 0 {
			batchRows = 500
		}
		flush := cfg.TelemetryFlushInterval
		if flush <= 0 {
			flush = 100 * time.Millisecond
		}
		queueCap := cfg.TelemetryQueueCap
		if queueCap <= 0 {
			queueCap = 300000
		}
		h.telemetryBatcher = newShardedTelemetryBatcher(telemetryRepo, log, queueCap, batchRows, flush).WithDropPolicy(cfg.TelemetryDropPolicy)
		h.telemetryBatcher.SetRetryMax(cfg.TelemetryWriteRetryMax)
	}

	// Initialize with defaults if no config.
	if cfg == nil {
		cfg = &HubConfig{}
	}

	// Initialize compression.
	if cfg.Compression == nil {
		cfg.Compression = DefaultCompressionConfig()
	}

	h.compression = NewCompression(log, cfg.Compression)

	// Initialize telemetry filter.
	if cfg.Filter == nil {
		cfg.Filter = DefaultTelemetryFilterConfig()
	}

	h.telemetryFilter = NewTelemetryFilter(log, cfg.Filter)

	// Initialize latency tracking.
	if cfg.Latency == nil {
		cfg.Latency = &LatencyConfig{
			Enabled:      true,
			MaxLatencyMS: 500, // Informational target (not enforced).
			SampleRate:   0.1, // 10% sampling.
		}
	}

	h.latencyConfig = cfg.Latency

	return h
}

// LatencyMetrics holds latency tracking metrics.
type LatencyMetrics struct {
	LastExceededID     string  `json:"lastExceededId"`
	TotalMessages      int64   `json:"totalMessages"`
	SuccessfulMessages int64   `json:"successfulMessages"`
	FailedMessages     int64   `json:"failedMessages"`
	TotalLatencyMS     int64   `json:"totalLatencyMs"`
	MinLatencyMS       int64   `json:"minLatencyMs"`
	MaxLatencyMS       int64   `json:"maxLatencyMs"`
	ExceededCount      int64   `json:"exceededCount"`
	LastExceededAt     int64   `json:"lastExceededAt"`
	AverageLatencyMS   float64 `json:"averageLatencyMs"`
	P95LatencyMS       float64 `json:"p95LatencyMs"`
	P99LatencyMS       float64 `json:"p99LatencyMs"`
}

// SetMessageQueue sets the message queue on the hub.
func (h *Hub) SetMessageQueue(mq *MessageQueue) {
	h.messageQueue = mq
}

// SetRateLimiter sets the rate limiter on the hub.
func (h *Hub) SetRateLimiter(rl *RateLimiter) {
	h.rateLimiter = rl
}

// SetEventProcessor sets the event processor on the hub.
func (h *Hub) SetEventProcessor(ep EventProcessor) {
	h.eventProcessor = ep
}

// EventProcessor returns the wired event processor, or nil when none is set.
func (h *Hub) EventProcessor() EventProcessor { return h.eventProcessor }

// SetDashboardBroadcaster sets the dashboard broadcaster on the hub.
func (h *Hub) SetDashboardBroadcaster(db DashboardBroadcaster) {
	h.dashboardBroadcaster = db
}

// Compression returns the hub's compression handler.
func (h *Hub) Compression() *Compression {
	return h.compression
}

// TelemetryFilter returns the hub's telemetry filter.
func (h *Hub) TelemetryFilter() *TelemetryFilter {
	return h.telemetryFilter
}

// RateLimiter returns the hub's rate limiter.
func (h *Hub) RateLimiter() *RateLimiter {
	return h.rateLimiter
}

// Run starts the hub's event loop in a background goroutine.
// It handles client registration, unregistration, and telemetry broadcasting.
func (h *Hub) Run(ctx context.Context) {
	h.startWorkers(ctx)

	defer func() {
		if r := recover(); r != nil {
			h.log.Error("hub panic recovered, restarting run loop", "panic", r)
			go h.Run(ctx)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case c := <-h.register:
			h.handleClientRegistration(ctx, c)
		case c := <-h.unreg:
			h.handleClientUnregistration(ctx, c)
		case raw := <-h.broadcast:
			h.handleBroadcast(raw)
		case status := <-h.deviceStatus:
			h.handleDeviceStatus(ctx, status)
		}
	}
}

// handleClientRegistration handles new client registration.
func (h *Hub) handleClientRegistration(ctx context.Context, c *Client) {
	// Resolve the device's organization off the hub's single event loop. A DB
	// lookup here serialised every registration behind DB RTT, which stalls a
	// reconnect storm; the ingest path already resolves lazily if this is slow.
	if c.OrgID() == "" {
		go func(deviceID string) {
			select {
			case h.orgLookupSem <- struct{}{}:
				defer func() { <-h.orgLookupSem }()
			default:
				// Saturated: leave it to the ingest path to resolve lazily.
				return
			}
			if org := h.OrganizationForDevice(context.Background(), deviceID); org != "" {
				c.SetOrgID(org)
			}
		}(c.DeviceID)
	}
	if old := h.putClientReplacing(c); old != nil {
		close(old.Send)
		if old.Conn != nil {
			if err := old.Conn.Close(); err != nil {
				h.log.Warn("old conn close failed", "deviceId", c.DeviceID, "err", err)
			}
		}
	}

	h.enqueueStatus(DeviceStatusUpdate{DeviceID: c.DeviceID, Online: true, Source: "websocket"})
	if h.messageQueue != nil {
		h.replayQueuedMessages(c)
	}
	h.emitDeviceConnected(ctx, c)
	h.log.Debug("device websocket online", "deviceId", c.DeviceID)

	if hook := h.deviceConnectHookFor(); hook != nil {
		hook(c.DeviceID)
	}
}

// replayQueuedMessages replays queued messages to a newly connected device.
func (h *Hub) replayQueuedMessages(c *Client) {
	if h.messageQueue == nil {
		return
	}
	result := h.messageQueue.ReplayQueue(c.DeviceID, c.Send)
	if result.Count > 0 {
		h.log.Debug("replayed queued messages to device", "deviceId", c.DeviceID, "count", result.Count)
	}
	if result.HasMore {
		h.schedulePartialReplay(c.DeviceID, result.Remaining)
	}
}

// emitDeviceConnected emits the device connected event.
func (h *Hub) emitDeviceConnected(_ context.Context, c *Client) {
	if h.eventProcessor == nil {
		return
	}
	metadata := map[string]any{
		"clientIP":  c.Conn.RemoteAddr().String(),
		"timestamp": time.Now().UnixMilli(),
	}

	// Fan out to GraphQL deviceUpdated subscribers in the device's organization.
	if c.OrgID() != "" {
		h.PublishDeviceUpdate(c.OrgID(), c.DeviceID, map[string]any{
			"deviceId":  c.DeviceID,
			"online":    true,
			"timestamp": metadata["timestamp"],
		})
	}

	if h.eventProcessor != nil {
		h.enqueueEvent(eventWork{kind: "connected", deviceID: c.DeviceID, metadata: metadata})
	}
}

// handleClientUnregistration handles client disconnection.
func (h *Hub) handleClientUnregistration(ctx context.Context, c *Client) {
	if h.deleteClientIf(c.DeviceID, c) {
		close(c.Send)
		h.emitDeviceDisconnected(ctx, c)
	}

	// Release per-device state so a long-lived server does not accumulate an entry
	// for every device ID it has ever seen (device IDs are client-supplied, so the
	// maps are attacker-influenceable).
	h.metricsMu.Lock()
	delete(h.deviceLatency, c.DeviceID)
	h.metricsMu.Unlock()

	if h.messageQueue != nil {
		h.messageQueue.RemoveQueue(c.DeviceID)
	}

	if hook := h.deviceDisconnectHookFor(); hook != nil {
		hook(c.DeviceID)
	}

	h.enqueueStatus(DeviceStatusUpdate{DeviceID: c.DeviceID, Online: false, Source: "websocket"})
	h.log.Debug("device websocket offline", "deviceId", c.DeviceID)
}

// emitDeviceDisconnected emits the device disconnected event.
func (h *Hub) emitDeviceDisconnected(_ context.Context, c *Client) {
	if h.eventProcessor == nil {
		return
	}
	metadata := map[string]any{
		"timestamp": time.Now().UnixMilli(),
	}

	// Fan out to GraphQL deviceUpdated subscribers in the device's organization.
	if c.OrgID() != "" {
		h.PublishDeviceUpdate(c.OrgID(), c.DeviceID, map[string]any{
			"deviceId":  c.DeviceID,
			"online":    false,
			"timestamp": metadata["timestamp"],
		})
	}

	h.enqueueEvent(eventWork{kind: "disconnected", deviceID: c.DeviceID, metadata: metadata})
}

// handleBroadcast sends a broadcast message to all connected clients.
func (h *Hub) handleBroadcast(raw []byte) {
	h.forEachClient(func(c *Client) {
		select {
		case c.Send <- command.CommandFrame{Type: "broadcast", Args: raw}:
		default:
		}
	})
	_ = raw // prevent unused variable warning.
}

// handleDeviceStatus hands online/offline updates to the status worker. Writing
// to the database on the hub event loop serialises every registration behind a
// disk write, which stalls at fleet scale, so the event loop only enqueues.
func (h *Hub) handleDeviceStatus(_ context.Context, status DeviceStatusUpdate) {
	h.enqueueStatus(status)
}

func (h *Hub) enqueueStatus(status DeviceStatusUpdate) {
	select {
	case h.statusCh <- status:
	default:
		// Buffer exhausted: never block the hub event loop.
	}
}

func (h *Hub) enqueueAppVersion(deviceID, version string) {
	select {
	case h.appVersionCh <- appVersionUpdate{deviceID: deviceID, version: version}:
	default:
	}
}

func (h *Hub) enqueueEvent(w eventWork) {
	select {
	case h.eventCh <- w:
	default:
	}
}

func (h *Hub) startWorkers(ctx context.Context) {
	h.workersOnce.Do(func() {
		if h.telemetryBatcher != nil {
			h.telemetryBatcher.Start(ctx)
		}
		go h.runAppVersionWorker(ctx)
		go h.runEventWorker(ctx)
		go h.runStatusWorker(ctx)
	})
}

func (h *Hub) runAppVersionWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case u := <-h.appVersionCh:
			if h.deviceRepo == nil {
				continue
			}
			opCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := h.deviceRepo.UpdateAppVersion(opCtx, u.deviceID, u.version); err != nil && h.log != nil {
				h.log.Warn("device app version update failed", "deviceId", u.deviceID, "err", err)
			}
			cancel()
		}
	}
}

func (h *Hub) runEventWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case w := <-h.eventCh:
			if h.eventProcessor == nil {
				continue
			}
			opCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			switch w.kind {
			case "connected":
				_ = h.eventProcessor.ProcessDeviceConnected(opCtx, w.deviceID, w.metadata)
			case "disconnected":
				_ = h.eventProcessor.ProcessDeviceDisconnected(opCtx, w.deviceID, "client_disconnect", w.metadata)
			default:
				_ = h.eventProcessor.ProcessTelemetry(opCtx, w.deviceID, w.data)
			}
			cancel()
			// Best-effort: cap event writes so they cannot starve telemetry.
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func (h *Hub) runStatusWorker(ctx context.Context) {
	batch := make([]device.OnlineUpdate, 0, 5000)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if h.deviceRepo != nil {
			opCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			if bs, ok := h.deviceRepo.(interface {
				SetOnlineBatch(context.Context, []device.OnlineUpdate) error
			}); ok {
				if err := bs.SetOnlineBatch(opCtx, batch); err != nil && h.log != nil {
					h.log.Warn("device status batch update failed", "count", len(batch), "err", err)
				}
			} else {
				for _, u := range batch {
					if err := h.deviceRepo.SetOnline(opCtx, u.DeviceID, u.Online); err != nil && h.log != nil {
						h.log.Warn("device status update failed", "deviceId", u.DeviceID, "err", err)
					}
				}
			}
			cancel()
		}
		batch = batch[:0]
	}

	for {
		select {
		case <-ctx.Done():
			flush()
			return
		case s := <-h.statusCh:
			batch = append(batch, device.OnlineUpdate{DeviceID: s.DeviceID, Online: s.Online})
			if len(batch) >= 5000 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

// Register adds a client to the hub. The logger is attached synchronously here,
// before the registration is queued: ReadPump starts as soon as Handle returns
// and logs on its very first frame, so a logger assigned only in the async
// registration goroutine could still be nil when the first frame (or the first
// read error) arrives.
func (h *Hub) Register(c *Client) {
	if c.log == nil {
		c.log = h.log
	}

	h.register <- c
}

// Unregister removes a client from the hub.
func (h *Hub) Unregister(c *Client) { h.unreg <- c }

// Online checks if a device is currently connected.
func (h *Hub) Online(deviceID string) bool {
	return h.getClient(deviceID) != nil
}

// SetDeviceOnline updates device online status via hub's event loop.

// channel, ensuring all status changes (from WS and REST) are serialized.
func (h *Hub) SetDeviceOnline(deviceID string, online bool) {
	update := DeviceStatusUpdate{DeviceID: deviceID, Online: online, Source: "rest"}
	select {
	case h.deviceStatus <- update:
	default:
		h.enqueueStatus(update)
	}
}

// Clients returns a copy of the current clients map.
func (h *Hub) Clients() map[string]*Client {
	return h.snapshotClients()
}

// GetClient retrieves a specific client by device ID.
func (h *Hub) GetClient(deviceID string) *Client {
	return h.getClient(deviceID)
}

// ClientCount returns the number of currently connected device clients.
func (h *Hub) ClientCount() int {
	return h.clientCount()
}

// BroadcastTelemetry sends telemetry data to connected clients with filtering.
func (h *Hub) BroadcastTelemetry(raw []byte) {
	select {
	case h.broadcast <- raw:
	default:
	}
}

// BroadcastTelemetryToFiltered sends telemetry only to subscribed clients.
func (h *Hub) BroadcastTelemetryToFiltered(senderDeviceID string, raw []byte) {
	if h.telemetryFilter == nil {
		return
	}

	subscribers := h.telemetryFilter.SubscribersFor(senderDeviceID)
	if len(subscribers) == 0 {
		// A device fleet has no subscribers: this is the common case and must be
		// O(1), not a scan of every connected client on every telemetry frame.
		return
	}

	for _, clientID := range subscribers {
		if clientID == senderDeviceID {
			continue
		}

		c := h.getClient(clientID)
		if c == nil {
			continue
		}

		select {
		case c.Send <- command.CommandFrame{Type: "telemetry", Args: raw}:
		default:
		}
	}
}

// Subscribe subscribes a client to a device's telemetry.
func (h *Hub) Subscribe(clientID, deviceID string) bool {
	if h.telemetryFilter == nil {
		return false
	}

	return h.telemetryFilter.Subscribe(clientID, deviceID)
}

// Unsubscribe unsubscribes a client from a device's telemetry.
func (h *Hub) Unsubscribe(clientID, deviceID string) bool {
	if h.telemetryFilter == nil {
		return false
	}

	return h.telemetryFilter.Unsubscribe(clientID, deviceID)
}

// GetSubscriptions returns the subscriptions for a client.
func (h *Hub) GetSubscriptions(clientID string) []string {
	if h.telemetryFilter == nil {
		return nil
	}

	return h.telemetryFilter.GetSubscriptions(clientID)
}

// Send delivers a command frame to a specific device.
// If the device is connected, it sends directly.
// If the device is offline and message queue is configured, it queues the message.
// Returns true if the message was either sent or queued.
func (h *Hub) Send(deviceID string, frame command.CommandFrame) bool {
	startTime := time.Now()

	c := h.getClient(deviceID)

	if c == nil {
		// Device offline - try to queue if message queue is available.
		if h.messageQueue != nil {
			// Use synchronous DB write for 100% delivery guarantee (G1).
			success := h.messageQueue.EnqueueWithConfirmation(deviceID, frame)
			if h.latencyConfig != nil && h.latencyConfig.Enabled {
				h.trackLatency(deviceID, frame.DispatchID, startTime, success)
			}

			return success
		}

		return false
	}

	select {
	case c.Send <- frame:
		if h.latencyConfig != nil && h.latencyConfig.Enabled {
			h.trackLatency(deviceID, frame.DispatchID, startTime, true)
		}

		return true
	default:
		// Client buffer full - try queue if available.
		if h.messageQueue != nil {
			// Use synchronous DB write for 100% delivery guarantee (G1).
			success := h.messageQueue.EnqueueWithConfirmation(deviceID, frame)
			if h.latencyConfig != nil && h.latencyConfig.Enabled {
				h.trackLatency(deviceID, frame.DispatchID, startTime, success)
			}

			return success
		}

		return false
	}
}

// SendEphemeral delivers a binary frame to a device without ever persisting it.
//
// Unlike Send, this must not fall back to the message queue: Send calls
// EnqueueWithConfirmation, which performs a synchronous database write for every
// queued frame. PTY traffic (keystrokes at tens per second, terminal output) is
// both high-frequency and worthless once the session is gone, so persisting it
// would hammer the database and replay stale bytes into a later session.
//
// It returns false when the device is offline or its PTY buffer is full; the
// caller drops the frame. Dropping is correct for terminal traffic — the credit
// window is the flow control, not the queue.
func (h *Hub) SendEphemeral(deviceID string, frame []byte) bool {
	if len(frame) == 0 {
		return false
	}

	c := h.getClient(deviceID)

	if c == nil || c.PtySend == nil {
		return false
	}

	select {
	case c.PtySend <- frame:
		return true
	default:
		// Buffer full: drop rather than block or persist. The credit window will
		// make the device slow down.
		return false
	}
}

// trackLatency tracks message latency for G6 compliance.
func (h *Hub) trackLatency(deviceID, dispatchID string, startTime time.Time, success bool) {
	if h.latencyConfig == nil || !h.latencyConfig.Enabled {
		return
	}

	latencyMS := time.Since(startTime).Milliseconds()

	// Sample based on configuration.
	if rand.Float64() > h.latencyConfig.SampleRate {
		return
	}

	h.metricsMu.Lock()
	defer h.metricsMu.Unlock()

	// Update global metrics.
	h.updateLatencyMetrics(&h.metrics.LatencyMetrics, deviceID, dispatchID, latencyMS, success)

	// Update per-device metrics.
	dm, ok := h.deviceLatency[deviceID]
	if !ok {
		dm = &LatencyMetrics{}
		h.deviceLatency[deviceID] = dm
	}
	h.updateLatencyMetrics(dm, deviceID, dispatchID, latencyMS, success)
}

// updateLatencyMetrics updates a LatencyMetrics struct with a new sample.
func (h *Hub) updateLatencyMetrics(m *LatencyMetrics, deviceID, dispatchID string, latencyMS int64, success bool) {
	m.TotalMessages++
	if success {
		m.SuccessfulMessages++
	} else {
		m.FailedMessages++
	}
	m.TotalLatencyMS += latencyMS
	// Update min/max.
	if m.MinLatencyMS == 0 || latencyMS < m.MinLatencyMS {
		m.MinLatencyMS = latencyMS
	}

	if latencyMS > m.MaxLatencyMS {
		m.MaxLatencyMS = latencyMS
	}

	// Check if exceeds target (threshold is informational only).
	if latencyMS > int64(h.latencyConfig.MaxLatencyMS) {
		m.ExceededCount++
		m.LastExceededAt = time.Now().Unix()
		m.LastExceededID = dispatchID
		h.log.Warn("latency exceeded target",
			"deviceId", deviceID,
			"dispatchId", dispatchID,
			"latencyMs", latencyMS,
			"targetMs", h.latencyConfig.MaxLatencyMS,
		)
	}

	// Update average.
	m.AverageLatencyMS = float64(m.TotalLatencyMS) / float64(m.TotalMessages)
}

// SendText delivers an ephemeral text frame to a device without persisting it.
//
// Filesystem requests are request/response over the device socket: persisting one
// would replay a stale browse into a later connection, and the browser is waiting
// on this connection's answer. A full buffer is a drop, like PTY traffic.
func (h *Hub) SendText(deviceID string, frame []byte) bool {
	if len(frame) == 0 {
		return false
	}

	c := h.getClient(deviceID)

	if c == nil || c.TextSend == nil {
		return false
	}

	select {
	case c.TextSend <- frame:
		return true
	default:
		return false
	}
}

// SendWithDeliveryConfirmation sends a message and waits for delivery confirmation.
// This ensures 100% message delivery by waiting for WebSocket write confirmation.
func (h *Hub) SendWithDeliveryConfirmation(deviceID string, frame command.CommandFrame, timeout time.Duration) (bool, error) {
	c := h.getClient(deviceID)

	if c == nil {
		// Device offline - queue with synchronous DB write.
		if h.messageQueue != nil {
			return h.messageQueue.EnqueueWithConfirmation(deviceID, frame), nil
		}

		return false, nil
	}

	// Create a channel for delivery confirmation.
	confirmation := make(chan bool, 1)
	frame.DeliveryConfirmation = confirmation

	select {
	case c.Send <- frame:
		// Wait for confirmation or timeout using timer that can be stopped.
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case confirmed := <-confirmation:
			return confirmed, nil
		case <-timer.C:
			// Timeout - try to queue if available.
			if h.messageQueue != nil {
				return h.messageQueue.EnqueueWithConfirmation(deviceID, frame), nil
			}

			return false, fmt.Errorf("delivery confirmation timeout")
		}
	default:
		// Client buffer full - queue with synchronous write.
		if h.messageQueue != nil {
			return h.messageQueue.EnqueueWithConfirmation(deviceID, frame), nil
		}

		return false, nil
	}
}

// QueueMetrics returns the current queue metrics if a message queue is configured.
func (h *Hub) QueueMetrics() (QueueMetrics, bool) {
	if h.messageQueue == nil {
		return QueueMetrics{}, false
	}

	return h.messageQueue.GetMetrics(), true
}

// QueueSize returns the number of queued messages for a device.
func (h *Hub) QueueSize(deviceID string) int {
	if h.messageQueue == nil {
		return 0
	}

	return h.messageQueue.QueueSize(deviceID)
}

// TotalQueuedMessages returns the total number of queued messages across all devices.
func (h *Hub) TotalQueuedMessages() int {
	if h.messageQueue == nil {
		return 0
	}

	return h.messageQueue.TotalQueuedMessages()
}

// schedulePartialReplay schedules a retry for partially replayed messages.
// Uses exponential backoff with a maximum of 3 retries.
func (h *Hub) schedulePartialReplay(deviceID string, remaining int) {
	client := h.getClient(deviceID)
	exists := client != nil

	if !exists {
		return
	}

	// Schedule retry with exponential backoff (100ms, 200ms, 400ms).
	go func() {
		for attempt := 0; attempt < 3; attempt++ {
			backoff := time.Duration(100<<attempt) * time.Millisecond
			time.Sleep(backoff)

			// Check if client still exists.
			client = h.getClient(deviceID)
			exists = client != nil

			if !exists || client == nil {
				return
			}

			// Try to replay remaining messages.
			result := h.messageQueue.ReplayQueue(deviceID, client.Send)
			if result.Count > 0 {
				h.log.Debug("retry replayed queued messages to device",
					"deviceId", deviceID,
					"count", result.Count,
					"attempt", attempt+1,
				)
			}

			if !result.HasMore {
				return
			}
		}

		h.log.Warn("partial replay exhausted retries",
			"deviceId", deviceID,
			"remaining", remaining,
		)
	}()
}

// BroadcastEvent emits an event to all subscribed dashboard clients.
func (h *Hub) BroadcastEvent(evtType string, data []byte) error {
	if h.dashboardBroadcaster == nil {
		return nil
	}

	// Broadcast to all connected dashboards.
	return h.dashboardBroadcaster.BroadcastToDashboard("", "", evtType, data)
}

// PublishUserEvent delivers an event to one user's dashboard clients. It is a
// no-op when the broadcaster does not support per-user delivery.
func (h *Hub) PublishUserEvent(userID, eventType string, data map[string]any) error {
	if h.dashboardBroadcaster == nil {
		return nil
	}
	perUser, ok := h.dashboardBroadcaster.(interface {
		BroadcastToUser(userID, eventType string, evt *event.Event) error
	})
	if !ok {
		return nil
	}
	return perUser.BroadcastToUser(userID, eventType, &event.Event{
		Type:      event.EventType(eventType),
		Timestamp: time.Now(),
		Source:    "server",
		Data:      data,
	})
}

// EmitDeviceConnected emits a device connected event.
func (h *Hub) EmitDeviceConnected(deviceID string) error {
	if h.eventProcessor == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return h.eventProcessor.ProcessDeviceConnected(ctx, deviceID, nil)
}

// EmitDeviceDisconnected emits a device disconnected event.
func (h *Hub) EmitDeviceDisconnected(deviceID string) error {
	if h.eventProcessor == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return h.eventProcessor.ProcessDeviceDisconnected(ctx, deviceID, "ws_disconnect", nil)
}

// EmitThresholdBreach emits a threshold breach event.
func (h *Hub) EmitThresholdBreach(deviceID string, metric string, value float64) error {
	if h.eventProcessor == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	metadata := map[string]any{
		"metric": metric,
		"value":  value,
	}

	return h.eventProcessor.ProcessTelemetry(ctx, deviceID, metadata)
}

// ConnectionInfo holds WebSocket connection information for a device.
type ConnectionInfo struct {
	ConnectedAt time.Time
	ClientIP    string
	Connected   bool
}

// GetConnectionInfo retrieves WebSocket connection information for a device.
func (h *Hub) GetConnectionInfo(deviceID string) *ConnectionInfo {
	c := h.getClient(deviceID)
	if c == nil {
		return nil
	}

	// Check actual connection state, not just presence in map.
	isConnected := c.IsConnected()
	if !isConnected {
		return nil
	}

	info := &ConnectionInfo{
		Connected:   true,
		ConnectedAt: time.Unix(c.connectedAt, 0),
	}

	if c.Conn != nil {
		info.ClientIP = c.Conn.RemoteAddr().String()
		if idx := strings.LastIndex(info.ClientIP, ":"); idx > 0 {
			info.ClientIP = info.ClientIP[:idx]
		}
	}

	return info
}

// GetAverageLatency returns the average latency in milliseconds for a device.
// Falls back to the global average only when no per-device samples exist.
func (h *Hub) GetAverageLatency(deviceID string) int {
	h.metricsMu.RLock()
	defer h.metricsMu.RUnlock()

	if dm, ok := h.deviceLatency[deviceID]; ok && dm.TotalMessages > 0 {
		return int(dm.AverageLatencyMS)
	}

	if h.metrics.LatencyMetrics.TotalMessages == 0 {
		return 0
	}

	return int(h.metrics.LatencyMetrics.AverageLatencyMS)
}

// TelemetryBatcherStats exposes the ingest writers for metrics.
func (h *Hub) TelemetryBatcherStats() []BatcherShardStats {
	if h.telemetryBatcher == nil {
		return nil
	}
	return h.telemetryBatcher.Stats()
}

// MessageQueueStats returns the in-memory message depth and total drops.
func (h *Hub) MessageQueueStats() (int, int64) {
	if h.messageQueue == nil {
		return 0, 0
	}
	return h.messageQueue.TotalQueuedMessages(), h.messageQueue.GetMetrics().TotalDropped
}

// ClientSendQueueDepth is the sum of per-client outbound queue depths.
func (h *Hub) ClientSendQueueDepth() int {
	total := 0
	h.forEachClient(func(c *Client) {
		if c.Send != nil {
			total += len(c.Send)
		}
	})
	return total
}
