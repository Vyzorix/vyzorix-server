package websocket_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	websockethandlers "github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/handlers/websocket"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/command"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
	hub "github.com/VinnsEdesigner/vyzorix/apps/api/internal/ws"
)

// End-to-end test for the terminal feature. Every server component is real -
// the hub, the device frame handler, the PTY device handler, the relay and the
// user handler - talking over two real WebSocket servers. Only the device's
// shell is simulated, and it simulates it by echoing.
//
// Topology, identical to production:
//
//	user browser --WS--> UserTerminalHandler --> PTYRelay --> Hub --> device WS
//	device WS --> Hub.ReadPump --> DeviceFrameHandler --> PTYDeviceHandler --> PTYRelay --> user
//
// The server owns the device socket's read loop (ReadPump dispatches into the
// frame handler); the fake device is the dialer, reading what the server sends
// and writing what it wants to send.

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// fakeDevice is the Android agent's stand-in: the dialer side of the device
// socket. It reads frames the server sends and echoes DATA back as output.
type fakeDevice struct {
	conn      *websocket.Conn
	received  chan string
	sessionID string
	writeMu   sync.Mutex
}

// write sends a frame to the server, which its ReadPump will dispatch.
func (d *fakeDevice) write(t *testing.T, frameType byte, sessionID string, data []byte) {
	t.Helper()

	frame := hub.EncodePTYFrame(hub.ChannelPTY, frameType, hub.EncodeSessionData(sessionID, data))

	d.writeMu.Lock()
	defer d.writeMu.Unlock()

	if err := d.conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
		t.Fatalf("device write: %v", err)
	}
}

// run reads server-to-device frames and answers DATA with an echo.
func (d *fakeDevice) run(t *testing.T) {
	t.Helper()

	for {
		msgType, raw, err := d.conn.ReadMessage()
		if err != nil {
			return
		}
		if msgType != websocket.BinaryMessage {
			continue
		}

		channel, frameType, payload, err := hub.DecodePTYFrame(raw)
		if err != nil || channel != hub.ChannelPTY {
			continue
		}

		sessionID, data, err := hub.DecodeSessionData(payload)
		if err != nil {
			continue
		}

		switch frameType {
		case hub.PTYTypeOpen:
			d.sessionID = sessionID
		case hub.PTYTypeData:
			d.received <- string(data)
			// A shell echoes its input back to the user.
			d.write(t, hub.PTYTypeData, sessionID, append([]byte("echo:"), data...))
		}
	}
}

type e2eRig struct {
	userConn *websocket.Conn
	device   *fakeDevice
	relay    *hub.PTYRelay
	hub      *hub.Hub
}

func newE2ERig(t *testing.T, recordingDir string) *e2eRig {
	t.Helper()
	gin.SetMode(gin.TestMode)

	hubInstance := hub.New(discardLogger(), nil, nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	go hubInstance.Run(ctx)
	time.Sleep(20 * time.Millisecond)

	// The relay sends device-bound frames through the hub, exactly as
	// wire_handlers.go wires it.
	relay := hub.NewPTYRelay(hub.NewPTYRegistry(hub.PTYRegistryConfig{
		NewRecorder: func(sessionID string) (*hub.PTYRecorder, error) {
			return hub.NewPTYRecorder(recordingDir, sessionID, 80, 24, 0)
		},
	}), hubInstance, discardLogger())

	userHandler := websockethandlers.NewUserTerminalHandler(
		relay,
		stubResolver{orgID: "org-1"},
		nil,
		stubCapabilityResolver{},
		audit.NewNoOpLogger(),
		recordingDir,
		[]string{"*"},
		discardLogger(),
	)

	// The hub routes frames it reads off the device socket to this handler,
	// which sends binary PTY frames to the PTY sink.
	ptySink := websockethandlers.NewPTYDeviceHandler(relay, userHandler, discardLogger())
	hubInstance.SetDeviceFrameHandler(websockethandlers.NewDeviceFrameHandler(nil, ptySink, discardLogger()))

	rig := &e2eRig{relay: relay, hub: hubInstance}

	// Device endpoint: the server owns the read loop.
	deviceMux := http.NewServeMux()
	deviceMux.HandleFunc("/v1/device/dev-1/stream", func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		client := &hub.Client{
			DeviceID: "dev-1",
			Conn:     conn,
			Send:     make(chan command.CommandFrame, 8),
			PtySend:  make(chan []byte, 32),
			Hub:      hubInstance,
			Done:     make(chan struct{}),
		}
		hubInstance.Register(client)
		go client.WritePump()

		// ReadPump blocks and dispatches each frame into the installed handler.
		client.ReadPump()
	})
	deviceSrv := httptest.NewServer(deviceMux)
	t.Cleanup(deviceSrv.Close)

	// User endpoint.
	userMux := http.NewServeMux()
	userMux.HandleFunc("/v1/device/dev-1/terminal", func(w http.ResponseWriter, r *http.Request) {
		c, _ := gin.CreateTestContext(w)
		c.Request = r
		c.Params = gin.Params{{Key: "imei", Value: "dev-1"}}
		c.Set(middleware.ContextKeyUser, &user.User{ID: "op-1"})
		c.Set(middleware.ContextKeyOrganizationID, "org-1")
		userHandler.Handle(c)
	})
	userSrv := httptest.NewServer(userMux)
	t.Cleanup(userSrv.Close)

	// Connect the device (the fake agent) first, so the hub knows it.
	deviceConn, _, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(deviceSrv.URL, "http")+"/v1/device/dev-1/stream", nil)
	if err != nil {
		t.Fatalf("dial device: %v", err)
	}
	t.Cleanup(func() { _ = deviceConn.Close() })

	d := &fakeDevice{conn: deviceConn, received: make(chan string, 32)}
	rig.device = d
	go d.run(t)

	time.Sleep(80 * time.Millisecond)

	// Then the user.
	userConn, _, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(userSrv.URL, "http")+"/v1/device/dev-1/terminal", nil)
	if err != nil {
		t.Fatalf("dial user: %v", err)
	}
	t.Cleanup(func() { _ = userConn.Close() })
	rig.userConn = userConn

	return rig
}

type stubResolver struct{ orgID string }

func (s stubResolver) DeviceOrganization(context.Context, string) string { return s.orgID }

// stubCapabilityResolver stands in for the real resolver. It returns a non-empty
// allowlist, because the open path treats an empty one as a refusal (the boundary
// contract's deny-by-default rule), and this test is about the terminal round
// trip, not about capability denial.
type stubCapabilityResolver struct{}

func (stubCapabilityResolver) ResolveForSession(
	context.Context, string, string, string,
) (websockethandlers.SessionCapabilityInfo, bool) {
	return websockethandlers.SessionCapabilityInfo{
		APIAllowlist: []string{"session", "battery"},
		Tier:         1,
	}, true
}

// TestE2ETerminalRoundTrip drives the whole path over real WebSockets: the
// user opens a session, the device receives OPEN, keystrokes reach the
// device, and the device's echoed output reaches the user.
func TestE2ETerminalRoundTrip(t *testing.T) {
	rig := newE2ERig(t, t.TempDir())

	// 1. Open a session.
	openMsg, _ := json.Marshal(map[string]any{"type": "pty_open", "sessionId": "aaaaaaaa-1111-4111-8111-111111111111"})
	if err := rig.userConn.WriteMessage(websocket.TextMessage, openMsg); err != nil {
		t.Fatalf("user open: %v", err)
	}

	if !awaitUserType(t, rig.userConn, "pty_opened", 3*time.Second) {
		t.Fatal("user never received pty_opened")
	}

	// 2. User input must reach the device.
	input := hub.EncodePTYFrame(hub.ChannelPTY, hub.PTYTypeData, hub.EncodeSessionData("aaaaaaaa-1111-4111-8111-111111111111", []byte("ls\n")))
	if err := rig.userConn.WriteMessage(websocket.BinaryMessage, input); err != nil {
		t.Fatalf("user input: %v", err)
	}

	select {
	case got := <-rig.device.received:
		if got != "ls\n" {
			t.Fatalf("device received %q, want ls\\n", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("device never received user input")
	}

	// 3. The device echoed it; that output must reach the user.
	if !awaitUserBinary(t, rig.userConn, "echo:ls\n", 3*time.Second) {
		t.Fatal("user never received device output")
	}
}

// TestE2EShapesSplitLogcatRecord proves the server holds the start of a
// structured record until its newline arrives, then sends the whole line shaped
// (coloured) rather than two raw halves.
func TestE2EShapesSplitLogcatRecord(t *testing.T) {
	const sessionID = "aaaaaaaa-1111-4111-8111-111111111111"

	rig := newE2ERig(t, t.TempDir())

	openMsg, _ := json.Marshal(map[string]any{"type": "pty_open", "sessionId": sessionID})
	if err := rig.userConn.WriteMessage(websocket.TextMessage, openMsg); err != nil {
		t.Fatalf("user open: %v", err)
	}
	if !awaitUserType(t, rig.userConn, "pty_opened", 3*time.Second) {
		t.Fatal("user never received pty_opened")
	}

	rig.device.write(t, hub.PTYTypeData, sessionID,
		[]byte("12-06 13:20:01.123  1234  5678 I ActivityManager: Star"))
	rig.device.write(t, hub.PTYTypeData, sessionID, []byte("t proc 4242\n"))

	if !awaitShapedLogcat(t, rig.userConn, "Start proc 4242", 3*time.Second) {
		t.Fatal("user never received the shaped logcat record")
	}
}

// awaitShapedLogcat waits for a binary PTY frame carrying both the message text
// and the info-level colour, proving the record was shaped as one line.
func awaitShapedLogcat(t *testing.T, conn *websocket.Conn, message string, timeout time.Duration) bool {
	t.Helper()

	const infoLevel = "\x1b[38;2;115;191;105mI\x1b[0m"

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))

		msgType, raw, err := conn.ReadMessage()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}

			return false
		}
		if msgType != websocket.BinaryMessage {
			continue
		}

		channel, frameType, payload, err := hub.DecodePTYFrame(raw)
		if err != nil || channel != hub.ChannelPTY || frameType != hub.PTYTypeData {
			continue
		}

		_, data, err := hub.DecodeSessionData(payload)
		if err != nil {
			continue
		}
		text := string(data)
		if strings.Contains(text, message) && strings.Contains(text, infoLevel) {
			return true
		}
	}

	return false
}

// TestE2EShapesLogcatJSON proves the CLI's {"lines":[...]} wrapper is buffered
// across device frames and delivered as coloured logcat rows, not raw JSON.
func TestE2EShapesLogcatJSON(t *testing.T) {
	const sessionID = "aaaaaaaa-1111-4111-8111-111111111111"

	rig := newE2ERig(t, t.TempDir())

	openMsg, _ := json.Marshal(map[string]any{"type": "pty_open", "sessionId": sessionID})
	if err := rig.userConn.WriteMessage(websocket.TextMessage, openMsg); err != nil {
		t.Fatalf("user open: %v", err)
	}
	if !awaitUserType(t, rig.userConn, "pty_opened", 3*time.Second) {
		t.Fatal("user never received pty_opened")
	}

	rig.device.write(t, hub.PTYTypeData, sessionID,
		[]byte(`{"lines":["12-07 05:00:01.123  1  2 I Tag: hel`))
	rig.device.write(t, hub.PTYTypeData, sessionID,
		[]byte("lo\"],\"truncated\":false}"+"\n"))

	if !awaitUserBinary(t, rig.userConn, "Tag(1/2) hello", 3*time.Second) {
		t.Fatal("user never received the unwrapped logcat")
	}
}

// TestE2EShapesOutputAfterPromptCarriageReturn reproduces the real interactive
// sequence: a shell ends the echoed command with a bare CR (bracketed-paste off),
// then streams a logcat wrapper over several device frames. The wrapper must be
// shaped, not replayed raw because the previous read ended without a newline.
func TestE2EShapesOutputAfterPromptCarriageReturn(t *testing.T) {
	const sessionID = "aaaaaaaa-1111-4111-8111-111111111111"

	rig := newE2ERig(t, t.TempDir())

	openMsg, _ := json.Marshal(map[string]any{"type": "pty_open", "sessionId": sessionID})
	if err := rig.userConn.WriteMessage(websocket.TextMessage, openMsg); err != nil {
		t.Fatalf("user open: %v", err)
	}
	if !awaitUserType(t, rig.userConn, "pty_opened", 3*time.Second) {
		t.Fatal("user never received pty_opened")
	}

	// The shell finishes the echoed command line with CR, not LF.
	rig.device.write(t, hub.PTYTypeData, sessionID, []byte("\r\n\x1b[?2004l\r"))
	rig.device.write(t, hub.PTYTypeData, sessionID,
		[]byte(`{"lines":["12-07 05:00:01.123  1  2 I Tag: hel`))
	rig.device.write(t, hub.PTYTypeData, sessionID,
		[]byte("lo\"],\"truncated\":false}"+"\n"))

	// Read with one deadline for the whole wait. Resetting the per-read deadline
	// after gorilla reports a timeout is not supported: the first timeout is
	// permanent for that connection.
	_ = rig.userConn.SetReadDeadline(time.Now().Add(3 * time.Second))

	const infoLevel = "\x1b[38;2;115;191;105mI\x1b[0m"

	var got strings.Builder
	for {
		msgType, raw, err := rig.userConn.ReadMessage()
		if err != nil {
			break
		}
		if msgType != websocket.BinaryMessage {
			continue
		}
		_, frameType, payload, err := hub.DecodePTYFrame(raw)
		if err != nil || frameType != hub.PTYTypeData {
			continue
		}
		_, data, err := hub.DecodeSessionData(payload)
		if err != nil {
			continue
		}
		got.Write(data)
		if strings.Contains(displayText([]byte(got.String())), "Tag(1/2) hello") {
			break
		}
	}

	text := got.String()
	if !strings.Contains(displayText([]byte(got.String())), "Tag(1/2) hello") {
		t.Fatalf("user never received the shaped logcat row: %q", text)
	}
	if !strings.Contains(text, infoLevel) {
		t.Fatalf("output after a prompt CR was not coloured: %q", text)
	}
	if strings.Contains(text, `"lines"`) {
		t.Fatalf("logcat wrapper was replayed raw: %q", text)
	}
}

// TestE2ESessionSurvivesUserDisconnect proves a session now outlives the
// user's connection, so a browser reconnect can reattach to the same shell.
//
// The session is instead ended by an explicit pty_close or by the registry's idle
// TTL (the expiry worker) — not by the transient socket drop a reconnect would
// ride out.
func TestE2ESessionSurvivesUserDisconnect(t *testing.T) {
	rig := newE2ERig(t, t.TempDir())

	openMsg, _ := json.Marshal(map[string]any{"type": "pty_open", "sessionId": "aaaaaaaa-1111-4111-8111-111111111111"})
	if err := rig.userConn.WriteMessage(websocket.TextMessage, openMsg); err != nil {
		t.Fatalf("user open: %v", err)
	}
	if !awaitUserType(t, rig.userConn, "pty_opened", 3*time.Second) {
		t.Fatal("user never received pty_opened")
	}

	if rig.relay.Registry().Count() != 1 {
		t.Fatalf("sessions = %d, want 1", rig.relay.Registry().Count())
	}

	_ = rig.userConn.Close()

	// Give the disconnect handler time to run, then assert the session is still
	// there: the whole point of the reattach model is that a dropped user
	// socket does not kill the shell.
	time.Sleep(300 * time.Millisecond)
	if rig.relay.Registry().Count() != 1 {
		t.Fatalf("sessions = %d, want 1 (a session must outlive the user socket)",
			rig.relay.Registry().Count())
	}
}

// TestE2ERecordingProducesCast proves an opted-in session writes a cast file
// containing what the user saw.
func TestE2ERecordingProducesCast(t *testing.T) {
	dir := t.TempDir()
	rig := newE2ERig(t, dir)

	openMsg, _ := json.Marshal(map[string]any{"type": "pty_open", "sessionId": "bbbbbbbb-1111-4111-8111-111111111111", "record": true})
	if err := rig.userConn.WriteMessage(websocket.TextMessage, openMsg); err != nil {
		t.Fatalf("user open: %v", err)
	}
	if !awaitUserType(t, rig.userConn, "pty_opened", 3*time.Second) {
		t.Fatal("user never received pty_opened")
	}

	input := hub.EncodePTYFrame(hub.ChannelPTY, hub.PTYTypeData, hub.EncodeSessionData("bbbbbbbb-1111-4111-8111-111111111111", []byte("whoami\n")))
	if err := rig.userConn.WriteMessage(websocket.BinaryMessage, input); err != nil {
		t.Fatalf("user input: %v", err)
	}

	if !awaitUserBinary(t, rig.userConn, "echo:whoami", 3*time.Second) {
		t.Fatal("user never received the echoed output")
	}

	// Closing the session flushes the recorder.
	closeMsg, _ := json.Marshal(map[string]any{"type": "pty_close", "sessionId": "bbbbbbbb-1111-4111-8111-111111111111"})
	_ = rig.userConn.WriteMessage(websocket.TextMessage, closeMsg)
	time.Sleep(200 * time.Millisecond)

	path := dir + "/bbbbbbbb-1111-4111-8111-111111111111.cast"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cast file missing: %v", err)
	}
	if !strings.Contains(string(raw), "echo:whoami") {
		t.Fatalf("cast does not contain the session output:\n%s", raw)
	}
}

// awaitUserType waits for a JSON control message of the given type.
func awaitUserType(t *testing.T, conn *websocket.Conn, want string, timeout time.Duration) bool {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))

		msgType, raw, err := conn.ReadMessage()
		if err != nil {
			continue
		}
		if msgType != websocket.TextMessage {
			continue
		}

		var msg struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &msg) == nil && msg.Type == want {
			return true
		}
	}

	return false
}

// e2eSGR matches the colour escapes the server adds when shaping output.
var e2eSGR = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// displayText strips display-only shaping (colour, CRLF) so a test can assert
// on the text a user reads rather than the exact bytes.
func displayText(data []byte) string {
	plain := e2eSGR.ReplaceAllString(string(data), "")

	return strings.ReplaceAll(plain, "\r\n", "\n")
}

// awaitUserBinary waits for a binary PTY data frame whose (displayed) payload
// contains want.
func awaitUserBinary(t *testing.T, conn *websocket.Conn, want string, timeout time.Duration) bool {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))

		msgType, raw, err := conn.ReadMessage()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}

			return false
		}
		if msgType != websocket.BinaryMessage {
			continue
		}

		channel, frameType, payload, err := hub.DecodePTYFrame(raw)
		if err != nil || channel != hub.ChannelPTY || frameType != hub.PTYTypeData {
			continue
		}

		_, data, err := hub.DecodeSessionData(payload)
		if err == nil && strings.Contains(displayText(data), want) {
			return true
		}
	}

	return false
}
