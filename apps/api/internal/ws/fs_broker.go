package hub

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

// Filesystem broker errors.
var (
	// ErrFsDeviceOffline is returned when the device has no live socket.
	ErrFsDeviceOffline = errors.New("device is offline")
	// ErrFsTimeout is returned when the device accepted the request but did not
	// answer before the deadline.
	ErrFsTimeout = errors.New("device did not answer the filesystem request")
)

// TextSender delivers an ephemeral text frame to a device.
type TextSender interface {
	SendText(deviceID string, frame []byte) bool
}

type fsReply struct {
	err    string
	result json.RawMessage
	ok     bool
}

type pendingFsRequest struct {
	ch       chan fsReply
	deviceID string
}

// FsBroker correlates a browser's filesystem request with the device's answer.
//
// The request/response pair travels over the device WebSocket, multiplexed by
// requestId. The browser's HTTP request blocks until the matching result arrives,
// the deadline passes, or the client goes away.
type FsBroker struct {
	sender  TextSender
	pending map[string]*pendingFsRequest
	timeout time.Duration
	mu      sync.Mutex
}

// NewFsBroker creates a broker. A zero timeout takes the default.
func NewFsBroker(sender TextSender, timeout time.Duration) *FsBroker {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	return &FsBroker{
		sender:  sender,
		timeout: timeout,
		pending: make(map[string]*pendingFsRequest),
	}
}

type fsRequestFrame struct {
	Args      map[string]any `json:"args,omitempty"`
	Type      string         `json:"type"`
	RequestID string         `json:"requestId"`
	Op        string         `json:"op"`
	Path      string         `json:"path,omitempty"`
}

// Request sends one `fs_request` to a device and waits for its `fs_result`.
func (b *FsBroker) Request(
	ctx context.Context,
	deviceID, op, path string,
	args map[string]any,
) (json.RawMessage, error) {
	requestID := uuid.New()

	frame, err := json.Marshal(fsRequestFrame{
		Type:      "fs_request",
		RequestID: requestID,
		Op:        op,
		Path:      path,
		Args:      args,
	})
	if err != nil {
		return nil, err
	}

	replyCh := make(chan fsReply, 1)
	b.mu.Lock()
	b.pending[requestID] = &pendingFsRequest{deviceID: deviceID, ch: replyCh}
	b.mu.Unlock()

	defer func() {
		b.mu.Lock()
		delete(b.pending, requestID)
		b.mu.Unlock()
	}()

	if !b.sender.SendText(deviceID, frame) {
		return nil, ErrFsDeviceOffline
	}

	timer := time.NewTimer(b.timeout)
	defer timer.Stop()

	select {
	case reply := <-replyCh:
		if !reply.ok {
			return nil, errors.New(reply.err)
		}

		return reply.result, nil
	case <-timer.C:
		return nil, ErrFsTimeout
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// HandleResult resolves the pending request a device answered. It reports whether
// the frame matched a request this broker is waiting on for that device.
func (b *FsBroker) HandleResult(deviceID string, raw []byte) bool {
	var frame struct {
		RequestID string          `json:"requestId"`
		Error     string          `json:"error"`
		Result    json.RawMessage `json:"result"`
		OK        bool            `json:"ok"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil || frame.RequestID == "" {
		return false
	}

	b.mu.Lock()
	pending := b.pending[frame.RequestID]
	b.mu.Unlock()

	if pending == nil || pending.deviceID != deviceID {
		return false
	}

	select {
	case pending.ch <- fsReply{ok: frame.OK, result: frame.Result, err: frame.Error}:
	default:
	}

	return true
}
