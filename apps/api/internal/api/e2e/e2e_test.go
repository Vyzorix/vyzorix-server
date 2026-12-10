package e2e_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/e2e"
	cryptohmac "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/crypto"
)

// testSigner builds a real P-256 server signer, so the handshake signature is
// verified here the way the console verifies it.
func testSigner(t *testing.T) *cryptohmac.ServerSigner {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	encoded := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))

	signer, err := cryptohmac.NewServerSigner(encoded)
	if err != nil {
		t.Fatalf("server signer: %v", err)
	}

	return signer
}

// verifyRaw checks an r||s signature, the form the console verifies.
func verifyRaw(t *testing.T, pub *ecdsa.PublicKey, message string, raw []byte) bool {
	t.Helper()

	if len(raw) != 64 {
		return false
	}
	digest := sha256.Sum256([]byte(message))

	return ecdsa.Verify(pub, digest[:], new(big.Int).SetBytes(raw[:32]), new(big.Int).SetBytes(raw[32:]))
}

type harness struct {
	handler  *e2e.Handler
	router   *gin.Engine
	signer   *cryptohmac.ServerSigner
	console  *cryptohmac.Channel
	serverID string
	keys     cryptohmac.ChannelKeys
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	gin.SetMode(gin.TestMode)

	signer := testSigner(t)

	handler := e2e.NewHandler(signer, slog.New(slog.NewTextHandler(io.Discard, nil)))

	router := gin.New()
	router.Use(handler.Middleware())
	router.POST(e2e.ChannelPath, handler.Handshake)
	router.POST("/v1/echo", func(c *gin.Context) {
		var body map[string]any
		_ = c.ShouldBindJSON(&body)
		c.JSON(http.StatusOK, gin.H{"echo": body, "contentType": c.ContentType()})
	})
	router.GET("/v1/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"pong": true})
	})
	router.DELETE("/v1/empty", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.GET("/v1/stream", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		_, _ = c.Writer.WriteString("data: one\n\n")
		c.Writer.Flush()
		_, _ = c.Writer.WriteString("data: two\n\n")
	})

	h := &harness{handler: handler, router: router, signer: signer, serverID: "server-key"}
	h.handshake(t, signer)

	return h
}

// newReplicaRouter builds a second instance over the same signing key: its own
// handler, its own empty ticket cache, the same shared secret. It is what a load
// balancer puts in front of two API processes.
func newReplicaRouter(t *testing.T, signer *cryptohmac.ServerSigner) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	handler := e2e.NewHandler(signer, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := gin.New()
	router.Use(handler.Middleware())
	router.POST(e2e.ChannelPath, handler.Handshake)
	router.POST("/v1/echo", func(c *gin.Context) {
		var body map[string]any
		_ = c.ShouldBindJSON(&body)
		c.JSON(http.StatusOK, gin.H{"echo": body, "contentType": c.ContentType()})
	})
	router.GET("/v1/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"pong": true})
	})

	return router
}

// handshake performs the console's side: ephemeral key, signature check, key
// derivation. It is the same sequence local-crypto.ts runs in the browser.
func (h *harness) handshake(t *testing.T, signer *cryptohmac.ServerSigner) {
	t.Helper()

	client, err := cryptohmac.GenerateChannelKeyPair()
	if err != nil {
		t.Fatalf("client key: %v", err)
	}
	clientPub, err := cryptohmac.EncodeChannelPublicKey(&client.PublicKey)
	if err != nil {
		t.Fatalf("encode client key: %v", err)
	}
	nonce := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 16))

	payload, _ := json.Marshal(map[string]any{"v": 1, "clientPub": clientPub, "nonce": nonce})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, e2e.ChannelPath, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("handshake failed: %d %s", recorder.Code, recorder.Body.String())
	}

	var answer struct {
		ChannelID   string `json:"channelId"`
		ServerPub   string `json:"serverPub"`
		ServerKey   string `json:"serverKey"`
		Signature   string `json:"signature"`
		Fingerprint string `json:"fingerprint"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
		t.Fatalf("decode handshake: %v", err)
	}

	// The console verifies the signature over the transcript with the server key.
	transcript := cryptohmac.ChannelTranscript(clientPub, answer.ServerPub, nonce)
	rawSignature, err := base64.RawURLEncoding.DecodeString(answer.Signature)
	if err != nil || len(rawSignature) != 64 {
		t.Fatalf("signature is not raw r||s: %v (%d bytes)", err, len(rawSignature))
	}
	serverPub := signer.PublicKey()
	if !verifyRaw(t, &serverPub, transcript, rawSignature) {
		t.Fatal("the handshake signature did not verify")
	}

	// And the published key's fingerprint is the one it signs with.
	expected, err := cryptohmac.DeviceKeyFingerprint(answer.ServerKey)
	if err != nil || expected != answer.Fingerprint {
		t.Fatalf("fingerprint mismatch: %q vs %q (%v)", expected, answer.Fingerprint, err)
	}

	peer, err := cryptohmac.DecodeChannelPublicKey(answer.ServerPub)
	if err != nil {
		t.Fatalf("decode server key: %v", err)
	}
	shared, err := cryptohmac.ChannelSharedSecret(client, peer)
	if err != nil {
		t.Fatalf("agree: %v", err)
	}
	h.keys, err = cryptohmac.DeriveChannelKeys(shared, transcript)
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	h.console = cryptohmac.NewConsoleChannel(h.keys.HTTPToServer, h.keys.HTTPToConsole, 64)
	h.serverID = answer.ChannelID
}

func (h *harness) sealedPost(t *testing.T, path string, body []byte) (*httptest.ResponseRecorder, []byte) {
	t.Helper()

	sealed, err := h.console.SealFrames(body)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(sealed))
	request.Header.Set("Content-Type", e2e.SealedContentType)
	request.Header.Set(e2e.HeaderSealed, "1")
	request.Header.Set(e2e.HeaderChannel, h.serverID)
	request.Header.Set(e2e.HeaderOriginalType, "application/json")

	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	return recorder, sealed
}

func (h *harness) openResponse(t *testing.T, recorder *httptest.ResponseRecorder) []byte {
	t.Helper()

	if got := recorder.Header().Get("Content-Type"); got != e2e.SealedContentType {
		t.Fatalf("response is not sealed: %q", got)
	}
	opened, err := h.console.OpenFrames(recorder.Body.Bytes())
	if err != nil {
		t.Fatalf("open response: %v", err)
	}

	return opened
}

func TestSealedRequestAndResponse(t *testing.T) {
	h := newHarness(t)

	recorder, _ := h.sealedPost(t, "/v1/echo", []byte(`{"secret":"value"}`))
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	opened := h.openResponse(t, recorder)
	if !bytes.Contains(opened, []byte(`"secret":"value"`)) {
		t.Fatalf("the handler did not see the plaintext body: %s", opened)
	}
	// The handler saw the content type the console had before sealing.
	if !bytes.Contains(opened, []byte(`"contentType":"application/json"`)) {
		t.Fatalf("the original content type was not restored: %s", opened)
	}
	// And nothing in the wire bytes is readable.
	if bytes.Contains(recorder.Body.Bytes(), []byte("secret")) {
		t.Fatal("the response body is readable on the wire")
	}
}

func TestUnsealedTrafficPassesThrough(t *testing.T) {
	h := newHarness(t)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got == e2e.SealedContentType {
		t.Fatal("a request that named no channel must not be sealed")
	}
}

func TestSealedGetResponse(t *testing.T) {
	h := newHarness(t)

	request := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	request.Header.Set(e2e.HeaderChannel, h.serverID)
	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	opened := h.openResponse(t, recorder)
	if !bytes.Contains(opened, []byte(`"pong":true`)) {
		t.Fatalf("unexpected body: %s", opened)
	}
}

func TestUnknownChannelIsRefused(t *testing.T) {
	h := newHarness(t)

	request := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	request.Header.Set(e2e.HeaderChannel, "not-a-channel")
	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", recorder.Code)
	}
}

func TestABodyThatDoesNotOpenIsRefused(t *testing.T) {
	h := newHarness(t)

	request := httptest.NewRequest(http.MethodPost, "/v1/echo", bytes.NewReader(bytes.Repeat([]byte{0xab}, 64)))
	request.Header.Set("Content-Type", e2e.SealedContentType)
	request.Header.Set(e2e.HeaderChannel, h.serverID)
	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestReplayedRequestIsRefused(t *testing.T) {
	h := newHarness(t)

	_, sealed := h.sealedPost(t, "/v1/echo", []byte(`{"secret":"value"}`))

	// The identical bytes again: the message id is already in the replay window.
	request := httptest.NewRequest(http.MethodPost, "/v1/echo", bytes.NewReader(sealed))
	request.Header.Set("Content-Type", e2e.SealedContentType)
	request.Header.Set(e2e.HeaderChannel, h.serverID)
	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a replayed body, got %d", recorder.Code)
	}
}

// TestSealedAnswerForABodilessRequest pins the tolerant rule: a GET that asks for a
// sealed answer has no body to open, and must still get one.
func TestSealedAnswerForABodilessRequest(t *testing.T) {
	h := newHarness(t)

	request := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	request.Header.Set(e2e.HeaderChannel, h.serverID)
	request.Header.Set(e2e.HeaderSealed, "1")
	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", recorder.Code, recorder.Body.String())
	}
	opened := h.openResponse(t, recorder)
	if !bytes.Contains(opened, []byte(`"pong":true`)) {
		t.Fatalf("unexpected body: %s", opened)
	}
}

func TestNoContentIsNotSealed(t *testing.T) {
	h := newHarness(t)

	request := httptest.NewRequest(http.MethodDelete, "/v1/empty", nil)
	request.Header.Set(e2e.HeaderChannel, h.serverID)
	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("204 must carry no body, got %d bytes", recorder.Body.Len())
	}
}

func TestStreamingResponsesAreNotBuffered(t *testing.T) {
	h := newHarness(t)

	request := httptest.NewRequest(http.MethodGet, "/v1/stream", nil)
	request.Header.Set(e2e.HeaderChannel, h.serverID)
	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	// An SSE stream cannot be sealed without breaking the stream, so it passes
	// through as it is: a documented exception, not a silent downgrade of a body
	// that could have been sealed.
	if got := recorder.Header().Get("Content-Type"); got == e2e.SealedContentType {
		t.Fatal("a flushed stream must not be labelled sealed")
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("data: one")) {
		t.Fatalf("the stream was not written through: %s", recorder.Body.String())
	}
}

// TestTicketIsHonouredByEveryReplica is the multi-replica contract: a console
// handshakes with one instance and its next request lands on another, which has
// never seen that channel. The ticket carries the keys, so any instance can serve
// it without a shared store or sticky sessions.
func TestTicketIsHonouredByEveryReplica(t *testing.T) {
	h := newHarness(t) // replica A: handshake completed here

	// Replica B: a different handler, a different (empty) cache, the same signing key.
	other := newReplicaRouter(t, h.signer)

	sealed, err := h.console.SealFrames([]byte(`{"secret":"value"}`))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/echo", bytes.NewReader(sealed))
	request.Header.Set("Content-Type", e2e.SealedContentType)
	request.Header.Set(e2e.HeaderChannel, h.serverID) // the ticket from replica A
	request.Header.Set(e2e.HeaderOriginalType, "application/json")

	recorder := httptest.NewRecorder()
	other.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("replica B refused a ticket from replica A: %d %s", recorder.Code, recorder.Body.String())
	}
	opened := h.openResponse(t, recorder)
	if !bytes.Contains(opened, []byte(`"secret":"value"`)) {
		t.Fatalf("replica B did not decrypt the body: %s", opened)
	}
}

// TestTicketFromAnotherServerIsRefused keeps the multi-replica story honest: the
// ticket is only portable between instances that share the signing key.
func TestTicketFromAnotherServerIsRefused(t *testing.T) {
	h := newHarness(t)
	stranger := newHarness(t) // a different signing key

	request := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	request.Header.Set(e2e.HeaderChannel, stranger.serverID)

	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("a ticket from another server must be refused, got %d", recorder.Code)
	}
}

func TestTamperedTicketIsRefused(t *testing.T) {
	h := newHarness(t)

	tampered := h.serverID[:len(h.serverID)-2] + "AA"
	request := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	request.Header.Set(e2e.HeaderChannel, tampered)

	recorder := httptest.NewRecorder()
	h.router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("a tampered ticket must be refused, got %d", recorder.Code)
	}
}

func TestHandshakeIsUnavailableWithoutASigner(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := e2e.NewHandler(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if handler.Enabled() {
		t.Fatal("a handler without a signer must be disabled")
	}

	router := gin.New()
	router.Use(handler.Middleware())
	router.GET("/v1/ping", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"pong": true}) })

	request := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	request.Header.Set(e2e.HeaderChannel, "anything")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	// Pass-through: no channel, no sealing, and no way to obtain one.
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
}
