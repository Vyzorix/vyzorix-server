package hub

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/shared"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
)

// MessageQueueConfig holds configuration for the message queue.
type MessageQueueConfig struct {
	MaxQueueSize    int           // Max messages per device (default 1000).
	GlobalCap       int           // Max messages in memory across all devices (default 500000).
	MessageTTL      time.Duration // Message TTL (default 7 days).
	MaxMessageAge   time.Duration // Max age before cleanup (default 7 days).
	CleanupInterval time.Duration // Cleanup interval (default 1 hour).
}

// DefaultMessageQueueConfig returns the default message queue configuration.
func DefaultMessageQueueConfig() *MessageQueueConfig {
	return &MessageQueueConfig{
		MaxQueueSize:    1000,
		GlobalCap:       500000,
		MessageTTL:      7 * 24 * time.Hour, // 7 days.
		MaxMessageAge:   7 * 24 * time.Hour, // 7 days.
		CleanupInterval: 1 * time.Hour,
	}
}

// QueuedMessage represents a message in the queue.
type QueuedMessage struct {
	EnqueuedAt time.Time            `json:"enqueuedAt"`
	ExpiresAt  time.Time            `json:"expiresAt"`
	ID         string               `json:"id"`
	DeviceID   string               `json:"deviceId"`
	Frame      command.CommandFrame `json:"frame"`
	Delivered  bool                 `json:"-"`
}

// ReplayResult holds the result of a replay operation.
type ReplayResult struct {
	Count     int  // Number of messages successfully replayed.
	HasMore   bool // True if there are more messages that couldn't be replayed due to full buffer.
	Remaining int  // Estimated count of messages still pending replay.
}

// QueueMetrics holds queue metrics.
type QueueMetrics struct {
	LastCleanupAt  time.Time `json:"lastCleanupAt"`
	TotalEnqueued  int64     `json:"totalEnqueued"`
	TotalDelivered int64     `json:"totalDelivered"`
	TotalExpired   int64     `json:"totalExpired"`
	TotalDropped   int64     `json:"totalDropped"`
}

// MessageQueue manages queued messages for offline devices.
// It uses a two-tier storage approach: in-memory channels for low-latency access.
// and SQLite persistence for durability across restarts.
type MessageQueue struct {
	closeChan   chan struct{}
	log         *slog.Logger
	db          *sql.DB
	queues      map[string]chan *QueuedMessage
	persistChan chan *QueuedMessage
	deleteChan  chan string
	config      *MessageQueueConfig
	order       []*QueuedMessage
	metrics     QueueMetrics
	total       int64
	orderHead   int
	mu          sync.RWMutex
	metricsMu   sync.RWMutex
	queueMu     sync.Mutex
}

// NewMessageQueue creates a new MessageQueue.
func NewMessageQueue(log *slog.Logger, db *sql.DB, cfg *MessageQueueConfig) *MessageQueue {
	if cfg == nil {
		cfg = DefaultMessageQueueConfig()
	}

	q := &MessageQueue{
		log:         log,
		config:      cfg,
		db:          db,
		queues:      make(map[string]chan *QueuedMessage),
		persistChan: make(chan *QueuedMessage, 1000), // Buffered to handle bursts.
		deleteChan:  make(chan string, 1000),
		closeChan:   make(chan struct{}),
	}

	// Start sequenced persistence worker.
	go q.persistenceWorker()

	// Lazy load: queues are created and replayed on connect (ReplayQueue
	// reads persisted messages for that device), so startup does not hold a
	// queue for every device that has ever been seen.

	return q
}

// Start starts the message queue background workers.
func (q *MessageQueue) Start(ctx context.Context) {
	// Start cleanup worker.
	go q.cleanupWorker(ctx)
}

// GetOrCreateQueue gets or creates a channel queue for a device.
func (q *MessageQueue) GetOrCreateQueue(deviceID string) chan *QueuedMessage {
	q.mu.Lock()
	defer q.mu.Unlock()

	if ch, ok := q.queues[deviceID]; ok {
		return ch
	}

	ch := make(chan *QueuedMessage, q.config.MaxQueueSize)
	q.queues[deviceID] = ch

	return ch
}

// QueueCount returns the number of in-memory device queues currently held. Used
// by tests and diagnostics to confirm queues are released on disconnect.
func (q *MessageQueue) QueueCount() int {
	q.mu.Lock()
	defer q.mu.Unlock()

	return len(q.queues)
}

// RemoveQueue drops the in-memory queue for a device.
//
// The channel is deliberately NOT closed: Enqueue and evictOldest send/receive on
// it without holding q.mu (channel ops are atomic), so closing it here would race
// with those operations and panic on "send on closed channel". Dropping the map
// entry is enough - the buffer becomes unreachable and is collected, and any
// message still buffered is recoverable from the database (messages are persisted
// on enqueue and reloaded by ReplayQueue).
func (q *MessageQueue) RemoveQueue(deviceID string) {
	q.queueMu.Lock()
	defer q.queueMu.Unlock()

	q.mu.Lock()
	ch, ok := q.queues[deviceID]
	if ok {
		n := len(ch)
		for i := 0; i < n; i++ {
			select {
			case <-ch:
			default:
				i = n
			}
		}
		atomic.AddInt64(&q.total, -int64(n))
		delete(q.queues, deviceID)
	}
	q.mu.Unlock()
}

// Enqueue adds a message to the device's queue.
func (q *MessageQueue) Enqueue(deviceID string, frame command.CommandFrame) bool {
	return q.enqueue(deviceID, frame, false)
}

// EnqueueWithConfirmation adds a message and persists it before returning.
func (q *MessageQueue) EnqueueWithConfirmation(deviceID string, frame command.CommandFrame) bool {
	return q.enqueue(deviceID, frame, true)
}

func (q *MessageQueue) enqueue(deviceID string, frame command.CommandFrame, confirm bool) bool {
	msg := &QueuedMessage{
		ID:         generateQueueID(),
		DeviceID:   deviceID,
		Frame:      frame,
		EnqueuedAt: time.Now(),
		ExpiresAt:  time.Now().Add(q.config.MessageTTL),
	}

	q.queueMu.Lock()
	defer q.queueMu.Unlock()

	for q.config.GlobalCap > 0 && atomic.LoadInt64(&q.total) >= int64(q.config.GlobalCap) {
		if !q.evictOldestGlobalLocked() {
			break
		}
	}
	if q.config.GlobalCap > 0 && atomic.LoadInt64(&q.total) >= int64(q.config.GlobalCap) {
		q.incrementDropped()
		return false
	}

	ch := q.getOrCreateQueueLocked(deviceID)
	select {
	case ch <- msg:
	default:
		q.evictOldestLocked(deviceID)
		select {
		case ch <- msg:
		default:
			q.incrementDropped()
			return false
		}
	}

	atomic.AddInt64(&q.total, 1)
	q.order = append(q.order, msg)
	q.incrementEnqueued()

	if confirm {
		if err := q.persistMessageSync(msg); err != nil {
			q.incrementDropped()
			return false
		}
		return true
	}

	select {
	case q.persistChan <- msg:
	default:
		if err := q.persistMessageSync(msg); err != nil {
			q.log.Warn("failed to persist message synchronously", "messageId", msg.ID, "err", err)
		}
	}

	return true
}

func (q *MessageQueue) getOrCreateQueueLocked(deviceID string) chan *QueuedMessage {
	q.mu.Lock()
	defer q.mu.Unlock()

	if ch, ok := q.queues[deviceID]; ok {
		return ch
	}
	ch := make(chan *QueuedMessage, q.config.MaxQueueSize)
	q.queues[deviceID] = ch
	return ch
}

func (q *MessageQueue) evictOldestLocked(deviceID string) {
	ch, ok := q.queues[deviceID]
	if !ok {
		return
	}
	select {
	case <-ch:
		atomic.AddInt64(&q.total, -1)
		q.incrementDropped()
	default:
	}
}

func (q *MessageQueue) evictOldestGlobalLocked() bool {
	for q.orderHead < len(q.order) {
		msg := q.order[q.orderHead]
		q.orderHead++
		if msg == nil || msg.Delivered {
			continue
		}
		if !q.removeFromChannelLocked(msg.DeviceID, msg.ID) {
			continue
		}
		msg.Delivered = true
		atomic.AddInt64(&q.total, -1)
		q.incrementDropped()
		select {
		case q.deleteChan <- msg.ID:
		default:
			q.deleteMessage(msg.ID)
		}
		return true
	}
	return false
}

func (q *MessageQueue) removeFromChannelLocked(deviceID, id string) bool {
	ch, ok := q.queues[deviceID]
	if !ok {
		return false
	}
	n := len(ch)
	if n == 0 {
		return false
	}
	msgs := make([]*QueuedMessage, 0, n)
	for i := 0; i < n; i++ {
		select {
		case m := <-ch:
			msgs = append(msgs, m)
		default:
			i = n
		}
	}
	found := false
	for _, m := range msgs {
		if !found && m.ID == id {
			found = true
			continue
		}
		select {
		case ch <- m:
		default:
		}
	}
	return found
}

// This ensures messages are persisted before they can be replayed, preventing race conditions.
func (q *MessageQueue) persistenceWorker() {
	batch := make([]*QueuedMessage, 0, 100)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := q.persistBatch(batch); err != nil {
			q.log.Warn("failed to persist message batch", "count", len(batch), "err", err)
		}
		batch = batch[:0]
	}

	for {
		select {
		case <-q.closeChan:
			flush()
			return
		case msg := <-q.persistChan:
			batch = append(batch, msg)
			if len(batch) >= 100 {
				flush()
			}
		case id := <-q.deleteChan:
			flush()
			if err := q.deleteMessageSync(id); err != nil {
				q.log.Warn("failed to delete message in worker", "messageId", id, "err", err)
			}
		case <-ticker.C:
			flush()
		}
	}
}

// persistBatch writes a batch of messages in one transaction.
func (q *MessageQueue) persistBatch(msgs []*QueuedMessage) error {
	if q.db == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx,
		`INSERT OR IGNORE INTO message_queue (id, device_id, frame_json, enqueued_at, expires_at)
		 VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()

	for _, msg := range msgs {
		frameJSON, marshalErr := json.Marshal(msg.Frame)
		if marshalErr != nil {
			continue
		}
		if _, execErr := stmt.ExecContext(ctx, msg.ID, msg.DeviceID, string(frameJSON),
			msg.EnqueuedAt.UnixMilli(), msg.ExpiresAt.UnixMilli()); execErr != nil {
			return execErr
		}
	}

	return tx.Commit()
}

// Close gracefully shuts down the persistence worker.
func (q *MessageQueue) Close() {
	close(q.closeChan)
}

// persistMessageSync persists a message synchronously for 100% delivery guarantee.
func (q *MessageQueue) persistMessageSync(msg *QueuedMessage) error {
	if q.db == nil {
		return nil // No DB configured, but message is in memory.
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	frameJSON, err := json.Marshal(msg.Frame)
	if err != nil {
		return err
	}

	_, err = q.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO message_queue (id, device_id, frame_json, enqueued_at, expires_at)
		 VALUES (?, ?, ?, ?, ?)`,
		msg.ID, msg.DeviceID, string(frameJSON),
		msg.EnqueuedAt.UnixMilli(), msg.ExpiresAt.UnixMilli(),
	)

	return err
}

// LoadPersistedMessages loads persisted messages from database for a device.
func (q *MessageQueue) LoadPersistedMessages(deviceID string) []*QueuedMessage {
	if q.db == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rows, err := q.db.QueryContext(ctx,
		`SELECT id, device_id, frame_json, enqueued_at, expires_at
		 FROM message_queue
		 WHERE device_id = ? AND expires_at > ?
		 ORDER BY enqueued_at ASC`,
		deviceID, time.Now().UnixMilli(),
	)
	if err != nil {
		q.log.Warn("failed to load persisted messages", "err", err, "deviceId", deviceID)
		return nil
	}

	defer func() { _ = rows.Close() }()

	var messages []*QueuedMessage

	for rows.Next() {
		var msg QueuedMessage

		var frameJSON string

		var enqueuedAt, expiresAt int64

		if err := rows.Scan(&msg.ID, &msg.DeviceID, &frameJSON, &enqueuedAt, &expiresAt); err != nil {
			continue
		}

		if err := json.Unmarshal([]byte(frameJSON), &msg.Frame); err != nil {
			continue
		}

		msg.EnqueuedAt = time.UnixMilli(enqueuedAt)
		msg.ExpiresAt = time.UnixMilli(expiresAt)
		messages = append(messages, &msg)
	}

	if err := rows.Err(); err != nil {
		q.log.Warn("error loading persisted messages", "err", err, "deviceId", deviceID)
	}

	return messages
}

// ReplayQueue replays all queued messages for a device to the channel.
// Called when a device reconnects. Returns ReplayResult with count and whether more messages remain.
func (q *MessageQueue) ReplayQueue(deviceID string, dest chan<- command.CommandFrame) ReplayResult {
	persisted := q.LoadPersistedMessages(deviceID)
	ch := q.GetOrCreateQueue(deviceID)

	count := 0

	var remaining int

	// Enqueue writes each message to BOTH the in-memory channel and the database,
	// so the two sources hold the same messages. Track what has been delivered so a
	// message present in both is not delivered twice.
	delivered := make(map[string]struct{}, len(persisted))

	// First, replay persisted messages in FIFO order.
	persistedIdx := 0
	for _, msg := range persisted {
		// DeliveryConfirmation cannot be fulfilled after replay - clear it.
		msg.Frame.DeliveryConfirmation = nil
		select {
		case dest <- msg.Frame:
			count++
			persistedIdx++
			delivered[msg.ID] = struct{}{}
			q.incrementDelivered()

			select {
			case q.deleteChan <- msg.ID:
			default:
				// Channel full, delete synchronously as fallback.
				q.deleteMessage(msg.ID)
			}
		default:
			// Buffer full - remaining persisted messages need to be replayed later.
			remaining = len(persisted) - persistedIdx
			q.log.Warn("destination buffer full during replay",
				"deviceId", deviceID,
				"replayedCount", count,
				"remaining", remaining,
			)
			return ReplayResult{
				Count:     count,
				HasMore:   true,
				Remaining: remaining,
			}
		}
	}

	// Then drain the in-memory channel, skipping messages already replayed from the
	// database above.
	q.queueMu.Lock()
	defer q.queueMu.Unlock()
	for {
		select {
		case msg := <-ch:
			if _, already := delivered[msg.ID]; already {
				// Same message as a persisted one; already delivered, so drop the
				// in-memory copy rather than sending it again.
				msg.Delivered = true
				atomic.AddInt64(&q.total, -1)
				continue
			}
			delivered[msg.ID] = struct{}{}

			// DeliveryConfirmation cannot be fulfilled after replay - clear it.
			msg.Frame.DeliveryConfirmation = nil
			select {
			case dest <- msg.Frame:
				count++
				q.incrementDelivered()

				select {
				case q.deleteChan <- msg.ID:
				default:
					// Channel full, delete synchronously as fallback.
					q.deleteMessage(msg.ID)
				}
			default:
				// Put it back and stop - this message stays in the in-memory queue.
				select {
				case ch <- msg:
				default:
				}
				// We don't know exact remaining in channel, estimate based on queue depth.
				q.mu.RLock()
				chLen := len(ch)
				q.mu.RUnlock()
				remaining = chLen + 1 // +1 for the message we just put back.

				q.log.Warn("destination buffer full during in-memory replay",
					"deviceId", deviceID,
					"replayedCount", count,
					"remaining", remaining,
				)
				return ReplayResult{
					Count:     count,
					HasMore:   true,
					Remaining: remaining,
				}
			}
		default:
			return ReplayResult{
				Count:     count,
				HasMore:   false,
				Remaining: 0,
			}
		}
	}
}

// deleteMessage removes a message from the database.
func (q *MessageQueue) deleteMessage(id string) {
	if q.db == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, _ = q.db.ExecContext(ctx, `DELETE FROM message_queue WHERE id = ?`, id)
}

// deleteMessageSync removes a message from the database and returns any error.
func (q *MessageQueue) deleteMessageSync(id string) error {
	if q.db == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := q.db.ExecContext(ctx, `DELETE FROM message_queue WHERE id = ?`, id)
	return err
}

// QueueSize returns the current size of a device's queue (in-memory only).
func (q *MessageQueue) QueueSize(deviceID string) int {
	q.mu.RLock()
	defer q.mu.RUnlock()

	if ch, ok := q.queues[deviceID]; ok {
		return len(ch)
	}

	return 0
}

// TotalQueuedMessages returns the total number of queued messages in memory.
func (q *MessageQueue) TotalQueuedMessages() int {
	return int(atomic.LoadInt64(&q.total))
}

// GetMetrics returns a copy of the current metrics.
func (q *MessageQueue) GetMetrics() QueueMetrics {
	q.metricsMu.RLock()
	defer q.metricsMu.RUnlock()

	return q.metrics
}

func (q *MessageQueue) incrementEnqueued() {
	q.metricsMu.Lock()
	q.metrics.TotalEnqueued++
	q.metricsMu.Unlock()
}

func (q *MessageQueue) incrementDelivered() {
	q.metricsMu.Lock()
	q.metrics.TotalDelivered++
	q.metricsMu.Unlock()
}

func (q *MessageQueue) incrementDropped() {
	q.metricsMu.Lock()
	q.metrics.TotalDropped++
	q.metricsMu.Unlock()
}

// cleanupWorker periodically cleans up expired messages.
func (q *MessageQueue) cleanupWorker(ctx context.Context) {
	ticker := time.NewTicker(q.config.CleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			q.cleanupExpired()
		}
	}
}

// cleanupExpired removes expired messages from the database.
func (q *MessageQueue) cleanupExpired() {
	if q.db == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	now := time.Now().UnixMilli()

	result, err := q.db.ExecContext(ctx, `DELETE FROM message_queue WHERE expires_at < ?`, now)
	if err != nil {
		q.log.Warn("failed to cleanup expired messages", "err", err)
		return
	}
	rows, _ := result.RowsAffected()

	// Drop expired in-memory messages.
	q.queueMu.Lock()
	q.mu.RLock()
	queues := make(map[string]chan *QueuedMessage, len(q.queues))
	for id, ch := range q.queues {
		queues[id] = ch
	}
	q.mu.RUnlock()

	var expired int64
	for _, ch := range queues {
		n := len(ch)
		msgs := make([]*QueuedMessage, 0, n)
		for i := 0; i < n; i++ {
			select {
			case m := <-ch:
				msgs = append(msgs, m)
			default:
				i = n
			}
		}
		for _, m := range msgs {
			if m.ExpiresAt.UnixMilli() < now {
				atomic.AddInt64(&q.total, -1)
				expired++
				continue
			}
			select {
			case ch <- m:
			default:
			}
		}
	}
	q.queueMu.Unlock()

	// Retained-row caps: global, then per device.
	if q.config.GlobalCap > 0 {
		_, _ = q.db.ExecContext(ctx,
			`DELETE FROM message_queue WHERE id NOT IN (SELECT id FROM message_queue ORDER BY enqueued_at DESC LIMIT ?)`,
			q.config.GlobalCap)
	}
	_, _ = q.db.ExecContext(ctx,
		`DELETE FROM message_queue WHERE id NOT IN (
			SELECT id FROM (
				SELECT id, ROW_NUMBER() OVER (PARTITION BY device_id ORDER BY enqueued_at DESC) AS rn
				FROM message_queue
			) WHERE rn <= ?
		)`, q.config.MaxQueueSize)

	total := rows + expired
	if total > 0 {
		q.metricsMu.Lock()
		q.metrics.TotalExpired += total
		q.metrics.LastCleanupAt = time.Now()
		q.metricsMu.Unlock()
		q.log.Info("cleaned up expired messages", "count", total)
	}
}

// generateQueueID generates a unique ID for a queued message using the shared UUID generator.
func generateQueueID() string {
	return "mq-" + shared.GenerateID()
}
