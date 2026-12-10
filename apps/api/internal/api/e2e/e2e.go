// Package e2e provides the sealed channel between the console and the API
// server: the handshake that establishes it, the registry that remembers it, and
// the middleware that seals request and response bodies.
//
// TLS already protects the wire, but it ends at the first hop that terminates it:
// the console's proxy, a reverse proxy, a load balancer, an APM agent. This layer
// is end-to-end between the browser and this process, so those hops carry
// ciphertext and nothing else.
//
// It is a transport, never an authorization. A request still carries its session
// cookie and still goes through every middleware, scope check and audit path it
// did before; the only difference is that the body arrives sealed and leaves
// sealed.
package e2e

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/asn1"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	cryptohmac "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/crypto"
)

// Headers and content types the console and this middleware agree on.
const (
	// HeaderChannel names the handshake that produced the keys.
	HeaderChannel = "X-Vyzorix-Channel"
	// HeaderSealed marks a request whose body is sealed (and asks for a sealed
	// response when there is no body, as with a GET).
	HeaderSealed = "X-Vyzorix-Sealed"
	// HeaderOriginalType carries the content type the body had before sealing.
	HeaderOriginalType = "X-Vyzorix-Content-Type"

	// SealedContentType is what a sealed body is labelled.
	SealedContentType = "application/vnd.vyzorix.sealed"

	// ChannelPath is where a handshake is posted.
	ChannelPath = "/v1/crypto/channel"

	// channelCacheMax bounds the per-replica ticket cache. It is a cache, not a
	// limit on how many consoles may exist: an evicted ticket still opens.
	channelCacheMax = 512

	// replayWindow is how many message ids a channel remembers.
	replayWindow = 8192

	// maxSealedBody bounds the ciphertext this middleware will read. It is twice the
	// global plaintext limit plus framing overhead: enough for any body the handler
	// is allowed to see, and still a hard bound on memory.
	maxSealedBody = 2 << 20
)

// entry is one opened ticket: its two transports and when it was last used.
type entry struct {
	lastUsed  time.Time
	http      *cryptohmac.Channel
	ws        *cryptohmac.Channel
	expiresAt int64
}

// Registry caches opened channel tickets.
//
// It is a cache, not the authority: the authority is the ticket, which any replica
// can open with the key every replica derives from the shared signing key. A
// replica that has never seen a console still serves its request by opening the
// ticket; one that has seen it keeps the replay window warm. Losing the cache (a
// restart) costs a decrypt, nothing more.
type Registry struct {
	tickets  *cryptohmac.ChannelTicketSealer
	channels map[string]*entry
	now      func() time.Time
	max      int
	mu       sync.Mutex
}

// NewRegistry creates a cache over a ticket sealer.
func NewRegistry(tickets *cryptohmac.ChannelTicketSealer) *Registry {
	return &Registry{
		tickets:  tickets,
		channels: make(map[string]*entry),
		max:      channelCacheMax,
		now:      time.Now,
	}
}

// Remember primes the cache after a handshake, so the console's first request does
// not pay for a decrypt.
func (r *Registry) Remember(ticket, channelID string, keys cryptohmac.ChannelKeys, expiresAt int64) {
	if ticket == "" {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.cacheLocked(ticket, newEntry(channelID, keys, expiresAt))
}

// HTTP returns the HTTP transport for a ticket, opening it when this replica has
// not seen it before.
func (r *Registry) HTTP(ticket string) (*cryptohmac.Channel, bool) {
	return r.channel(ticket, false)
}

// WS returns the WebSocket transport for a ticket.
func (r *Registry) WS(ticket string) (*cryptohmac.Channel, bool) {
	return r.channel(ticket, true)
}

func (r *Registry) channel(ticket string, ws bool) (*cryptohmac.Channel, bool) {
	if ticket == "" || r.tickets == nil {
		return nil, false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	if cached, ok := r.channels[ticket]; ok {
		if now.UnixMilli() >= cached.expiresAt {
			delete(r.channels, ticket)
		} else {
			cached.lastUsed = now

			return transportOf(cached, ws), true
		}
	}

	channelID, keys, expiresAt, err := r.tickets.Open(ticket)
	if err != nil {
		return nil, false
	}

	opened := newEntry(channelID, keys, expiresAt)
	r.cacheLocked(ticket, opened)

	return transportOf(opened, ws), true
}

// cacheLocked stores an entry, dropping the least recently used one when the cache
// is full. Evicting is safe: the ticket still opens, so the next request simply
// decrypts again.
func (r *Registry) cacheLocked(ticket string, opened *entry) {
	if len(r.channels) >= r.max {
		var oldestTicket string
		var oldest time.Time
		for key, candidate := range r.channels {
			if oldestTicket == "" || candidate.lastUsed.Before(oldest) {
				oldestTicket, oldest = key, candidate.lastUsed
			}
		}
		if oldestTicket != "" {
			delete(r.channels, oldestTicket)
		}
	}

	r.channels[ticket] = opened
}

func newEntry(_ string, keys cryptohmac.ChannelKeys, expiresAt int64) *entry {
	return &entry{
		http:      cryptohmac.NewChannel(keys.HTTPToConsole, keys.HTTPToServer, replayWindow),
		ws:        cryptohmac.NewChannel(keys.WSToConsole, keys.WSToServer, replayWindow),
		expiresAt: expiresAt,
		lastUsed:  time.Now(),
	}
}

func transportOf(opened *entry, ws bool) *cryptohmac.Channel {
	if ws {
		return opened.ws
	}

	return opened.http
}

// Handler serves the handshake and the sealing middleware.
type Handler struct {
	signer   *cryptohmac.ServerSigner
	tickets  *cryptohmac.ChannelTicketSealer
	registry *Registry
	log      Logger
}

// Logger is the tiny logging surface this package needs.
type Logger interface {
	Warn(msg string, args ...any)
}

// NewHandler creates the handler. A nil signer disables the channel: no key can be
// published, so no console can pin one, and the middleware passes everything
// through untouched.
func NewHandler(signer *cryptohmac.ServerSigner, log Logger) *Handler {
	if signer == nil {
		return &Handler{log: log}
	}

	tickets, err := cryptohmac.NewChannelTicketSealer(signer)
	if err != nil {
		if log != nil {
			log.Warn("the sealed channel is disabled: its ticket key could not be derived", "error", err)
		}

		return &Handler{log: log}
	}

	return &Handler{signer: signer, tickets: tickets, registry: NewRegistry(tickets), log: log}
}

// Registry exposes the channel registry to the WebSocket handler.
func (h *Handler) Registry() *Registry { return h.registry }

// Enabled reports whether the channel is available at all.
func (h *Handler) Enabled() bool { return h != nil && h.signer != nil && h.tickets != nil }

// Handshake handles POST /v1/crypto/channel.
//
// The console sends an ephemeral key; the server answers with its own ephemeral
// key and a signature over the pair. Nothing secret crosses the wire, and the
// signature proves which server answered.
func (h *Handler) Handshake(c *gin.Context) {
	if !h.Enabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "the sealed channel is not available"})

		return
	}

	var body struct {
		ClientPub string `json:"clientPub"`
		Nonce     string `json:"nonce"`
		V         int    `json:"v"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid handshake"})

		return
	}
	if body.V != int(cryptohmac.ChannelVersion) || body.ClientPub == "" || body.Nonce == "" || len(body.Nonce) > 128 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported handshake"})

		return
	}

	peer, err := cryptohmac.DecodeChannelPublicKey(body.ClientPub)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the handshake key is not a P-256 key"})

		return
	}

	ephemeral, err := cryptohmac.GenerateChannelKeyPair()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not generate a channel key"})

		return
	}
	serverPub, err := cryptohmac.EncodeChannelPublicKey(&ephemeral.PublicKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not encode the channel key"})

		return
	}

	shared, err := cryptohmac.ChannelSharedSecret(ephemeral, peer)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the handshake key could not be used"})

		return
	}

	transcript := cryptohmac.ChannelTranscript(body.ClientPub, serverPub, body.Nonce)
	signature, err := signTranscript(h.signer, transcript)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not sign the handshake"})

		return
	}

	keys, err := cryptohmac.DeriveChannelKeys(shared, transcript)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not derive the channel keys"})

		return
	}

	channelID, err := randomID()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not allocate a channel"})

		return
	}

	// The ticket *is* the channel id the console sends back: it carries the keys,
	// sealed under the key every replica derives from the shared signing key. That
	// is what makes the channel survive a load balancer — any replica can open it,
	// so no shared store and no sticky sessions are needed.
	ticket, err := h.tickets.Seal(channelID, keys)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not seal the channel"})

		return
	}
	h.registry.Remember(ticket, channelID, keys, h.tickets.ExpiresAt())

	serverKey := h.signer.PublicKey()
	publicKey, err := cryptohmac.EncodePublicKey(&serverKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not publish the channel key"})

		return
	}

	c.JSON(http.StatusOK, gin.H{
		"v":           int(cryptohmac.ChannelVersion),
		"channelId":   ticket,
		"serverPub":   serverPub,
		"serverKey":   publicKey,
		"signature":   signature,
		"fingerprint": fingerprintOf(publicKey),
	})
}

// Middleware seals the bodies of requests and responses that name a channel.
//
// It must run before anything that reads the body (auth, scopes, handlers) and
// after the body-size limit, which is what keeps a sealed payload bounded.
func (h *Handler) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.Enabled() {
			c.Next()

			return
		}

		channelID := c.GetHeader(HeaderChannel)
		if channelID == "" {
			c.Next()

			return
		}

		channel, ok := h.registry.HTTP(channelID)
		if !ok {
			// The same envelope every other error uses: a client that parses it shows
			// this message rather than guessing one from the status code.
			responses.RespondStructuredAbort(c, http.StatusConflict, "the sealed channel is not established")

			return
		}

		if err := openRequest(c, channel); err != nil {
			responses.RespondStructuredAbort(c, http.StatusBadRequest, err.Error())

			return
		}

		writer := &sealingWriter{
			ResponseWriter: c.Writer,
			channel:        channel,
			originalType:   c.Writer.Header().Get("Content-Type"),
			log:            h.log,
		}
		c.Writer = writer

		// A panicking handler unwinds past this middleware to the recovery handler,
		// which writes its own response. Hand the real writer back first, or that
		// response would land in a buffer nothing flushes.
		defer func() {
			if r := recover(); r != nil {
				c.Writer = writer.ResponseWriter

				panic(r)
			}

			writer.finish()
		}()

		c.Next()
	}
}

// openRequest replaces a sealed body with its plaintext and restores the content
// type the handler expects. A body that is labelled sealed but does not open is a
// refusal, never a pass-through.
func openRequest(c *gin.Context, channel *cryptohmac.Channel) error {
	sealed := c.GetHeader(HeaderSealed) == "1" || strings.HasPrefix(c.ContentType(), SealedContentType)
	if !sealed {
		return nil
	}

	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxSealedBody+1))
	if err != nil {
		return fmt.Errorf("could not read the sealed body")
	}
	if len(raw) == 0 {
		// A bodiless request (GET, DELETE) that asked for a sealed answer has nothing
		// to open; its response is still sealed, because the channel header is what
		// asks for that. Refusing it would make the marker's meaning depend on the
		// method.
		return nil
	}
	if len(raw) > maxSealedBody {
		return fmt.Errorf("the sealed body is too large")
	}

	opened, err := channel.OpenFrames(raw)
	if err != nil {
		return fmt.Errorf("the sealed body could not be opened")
	}

	originalType := c.GetHeader(HeaderOriginalType)
	if originalType == "" {
		originalType = "application/json"
	}

	c.Request.Body = io.NopCloser(bytes.NewReader(opened))
	c.Request.ContentLength = int64(len(opened))
	c.Request.Header.Set("Content-Type", originalType)
	c.Request.Header.Del(HeaderSealed)
	c.Request.Header.Del(HeaderOriginalType)

	return nil
}

// sealingWriter buffers a response so it can be sealed whole, and forwards
// anything that must stream (hijack, flush) untouched.
type sealingWriter struct {
	gin.ResponseWriter
	channel      *cryptohmac.Channel
	originalType string
	log          Logger

	buf         bytes.Buffer
	status      int
	wroteHeader bool
	hijacked    bool
	streaming   bool
	// sealedSize is what was actually written once the body was sealed, so the
	// access log reports bytes on the wire rather than the plaintext it replaced.
	sealedSize int
}

func (w *sealingWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = code
}

func (w *sealingWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}

	return w.buf.Write(b)
}

func (w *sealingWriter) WriteString(s string) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}

	return w.buf.WriteString(s)
}

func (w *sealingWriter) Written() bool { return w.wroteHeader || w.buf.Len() > 0 }

func (w *sealingWriter) Status() int {
	if w.status == 0 {
		return http.StatusOK
	}

	return w.status
}

func (w *sealingWriter) Size() int {
	if w.sealedSize > 0 {
		return w.sealedSize
	}

	return w.buf.Len()
}

// Hijack hands the connection to the WebSocket upgrader. Nothing is sealed here:
// the socket seals its own frames.
func (w *sealingWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("the connection cannot be hijacked")
	}
	w.hijacked = true

	return hijacker.Hijack()
}

// Flush turns the response into a stream: what has been buffered goes out as it
// is, and the rest is written through unsealed.
func (w *sealingWriter) Flush() {
	if !w.streaming {
		w.streaming = true
		w.ResponseWriter.WriteHeader(w.Status())
		if w.buf.Len() > 0 {
			_, _ = w.ResponseWriter.Write(w.buf.Bytes())
			w.buf.Reset()
		}
	}
	w.ResponseWriter.Flush()
}

// finish seals the buffered body, or writes it through when the response was a
// stream or a hijacked socket.
func (w *sealingWriter) finish() {
	if w.hijacked || w.streaming {
		return
	}

	header := w.Header()
	status := w.Status()

	// A response with no body of its own (204, 304) is left alone: there is nothing
	// to seal and a body would be a protocol violation.
	if status == http.StatusNoContent || status == http.StatusNotModified {
		w.ResponseWriter.WriteHeader(status)

		return
	}

	sealed, err := w.channel.SealFrames(w.buf.Bytes())
	if err != nil {
		// Fail closed: an unsealed body would silently undo the channel, so the
		// console gets an error instead of plaintext.
		if w.log != nil {
			w.log.Warn("could not seal a response", "error", err)
		}
		header.Del("Content-Length")
		header.Set("Content-Type", "application/json")
		w.ResponseWriter.WriteHeader(http.StatusInternalServerError)
		_, _ = w.ResponseWriter.Write([]byte(`{"error":"the response could not be sealed"}`))

		return
	}

	originalType := w.originalType
	if originalType == "" {
		originalType = header.Get("Content-Type")
	}

	header.Del("Content-Length")
	header.Del("Content-Encoding")
	header.Set("Content-Type", SealedContentType)
	header.Set(HeaderOriginalType, originalType)
	header.Set("Content-Length", strconv.Itoa(len(sealed)))

	w.sealedSize = len(sealed)
	w.ResponseWriter.WriteHeader(status)
	_, _ = w.ResponseWriter.Write(sealed)
}

// signTranscript signs the handshake and returns the raw r||s form, which is what
// WebCrypto verifies. The DER the signer produces is converted here so the console
// needs no ASN.1 parser.
func signTranscript(signer *cryptohmac.ServerSigner, transcript string) (string, error) {
	encoded, err := signer.SignCanonical(transcript)
	if err != nil {
		return "", err
	}

	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("signature is not base64: %w", err)
	}

	raw, err := DERToRaw(der)
	if err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// DERToRaw converts an ASN.1 DER ECDSA signature into the fixed-width r||s pair
// WebCrypto expects.
func DERToRaw(der []byte) ([]byte, error) {
	var signature struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(der, &signature); err != nil {
		return nil, fmt.Errorf("signature is not DER: %w", err)
	}
	if signature.R == nil || signature.S == nil {
		return nil, fmt.Errorf("signature is incomplete")
	}

	raw := make([]byte, 64)
	signature.R.FillBytes(raw[:32])
	signature.S.FillBytes(raw[32:])

	return raw, nil
}

// randomID returns 16 random bytes, base64url without padding.
func randomID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func fingerprintOf(publicKeyPEM string) string {
	fingerprint, err := cryptohmac.DeviceKeyFingerprint(publicKeyPEM)
	if err != nil {
		return ""
	}

	return fingerprint
}
