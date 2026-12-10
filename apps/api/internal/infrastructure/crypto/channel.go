package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"golang.org/x/crypto/hkdf"
)

// The sealed channel between the console and the API server.
//
// TLS already protects the wire, but it ends at the first hop that terminates it:
// the console's proxy, a reverse proxy, a load balancer, an APM agent. This layer
// is end-to-end between the browser and this process, so those hops carry
// ciphertext. It is the same envelope the device-local channel uses, with a
// different domain string, so one mental model covers both.
//
// It is a *transport*, never an authorization: every request still carries its
// session cookie and goes through the same middleware chain.

const (
	// ChannelVersion is the envelope version. A peer that does not send this is
	// refused rather than guessed at.
	ChannelVersion byte = 1

	// ChannelDomain separates this channel's signatures from every other use of the
	// server key, so one can never be replayed as another.
	ChannelDomain = "vyzorix-server-channel-v1"

	channelMessageIDBytes = 16
	channelNonceBytes     = 12
	// ChannelHeaderSize is version + message id + nonce.
	ChannelHeaderSize = 1 + channelMessageIDBytes + channelNonceBytes

	// ChannelMaxFrame is the plaintext a single envelope carries. Larger bodies are
	// split into frames, which bounds the memory a single message can cost.
	ChannelMaxFrame = 256 * 1024

	// Direction bytes in the additional data. They stop a frame from being reflected
	// back to its sender, even if both directions ever shared a key.
	channelToServer  byte = 1
	channelToConsole byte = 2
)

var (
	// ErrChannelEnvelope is returned when an envelope cannot be authenticated.
	ErrChannelEnvelope = errors.New("channel envelope is invalid")
	// ErrChannelReplay is returned for a message id already accepted.
	ErrChannelReplay = errors.New("channel message was replayed")
)

// ChannelKeys are the four AES-256 keys one handshake produces: a pair per
// transport, each direction separate.
type ChannelKeys struct {
	HTTPToServer  []byte
	HTTPToConsole []byte
	WSToServer    []byte
	WSToConsole   []byte
}

// ChannelTranscript is the string the server signs and the console verifies.
//
// It names both ephemeral keys, so a recorded handshake cannot be replayed to a
// new client: the signature only covers the key the caller actually generated.
func ChannelTranscript(clientPublicKey, serverPublicKey, nonce string) string {
	return strings.Join([]string{ChannelDomain, clientPublicKey, serverPublicKey, nonce}, "|")
}

// GenerateChannelKeyPair creates the server's ephemeral P-256 key for one handshake.
func GenerateChannelKeyPair() (*ecdsa.PrivateKey, error) {
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

// EncodeChannelPublicKey renders a public key as the SPKI DER both sides exchange,
// base64url without padding.
func EncodeChannelPublicKey(pub *ecdsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", fmt.Errorf("marshal channel key: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(der), nil
}

// DecodeChannelPublicKey parses a peer's base64url SPKI DER key and requires P-256.
func DecodeChannelPublicKey(encoded string) (*ecdh.PublicKey, error) {
	der, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("%w: not base64url", ErrChannelEnvelope)
	}

	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrChannelEnvelope, err)
	}

	ecKey, ok := parsed.(*ecdsa.PublicKey)
	if !ok || ecKey.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%w: not a P-256 key", ErrChannelEnvelope)
	}

	return ecKey.ECDH()
}

// ChannelSharedSecret performs ECDH and returns the 32-byte secret.
func ChannelSharedSecret(priv *ecdsa.PrivateKey, peer *ecdh.PublicKey) ([]byte, error) {
	own, err := priv.ECDH()
	if err != nil {
		return nil, fmt.Errorf("channel key: %w", err)
	}

	shared, err := own.ECDH(peer)
	if err != nil {
		return nil, fmt.Errorf("channel agree: %w", err)
	}

	return shared, nil
}

// DeriveChannelKeys turns the shared secret into the four transport keys.
func DeriveChannelKeys(shared []byte, transcript string) (ChannelKeys, error) {
	salt := sha256.Sum256([]byte(transcript))

	derive := func(label string) ([]byte, error) {
		reader := hkdf.New(sha256.New, shared, salt[:], []byte(ChannelDomain+" "+label))
		key := make([]byte, 32)
		if _, err := io.ReadFull(reader, key); err != nil {
			return nil, fmt.Errorf("derive %s: %w", label, err)
		}

		return key, nil
	}

	httpToServer, err := derive("http c2s")
	if err != nil {
		return ChannelKeys{}, err
	}
	httpToConsole, err := derive("http s2c")
	if err != nil {
		return ChannelKeys{}, err
	}
	wsToServer, err := derive("ws c2s")
	if err != nil {
		return ChannelKeys{}, err
	}
	wsToConsole, err := derive("ws s2c")
	if err != nil {
		return ChannelKeys{}, err
	}

	return ChannelKeys{
		HTTPToServer:  httpToServer,
		HTTPToConsole: httpToConsole,
		WSToServer:    wsToServer,
		WSToConsole:   wsToConsole,
	}, nil
}

// ReplayWindow remembers recently accepted message ids so a captured envelope
// cannot be replayed. It is bounded: an unbounded set is a memory leak with a
// random-id attacker driving it.
type ReplayWindow struct {
	seen map[string]struct{}
	ring []string
	next int
	mu   sync.Mutex
}

// NewReplayWindow creates a window of the given size.
func NewReplayWindow(size int) *ReplayWindow {
	if size <= 0 {
		size = 4096
	}

	return &ReplayWindow{
		seen: make(map[string]struct{}, size),
		ring: make([]string, 0, size),
	}
}

// accept records an id, reporting false when it has already been seen.
func (w *ReplayWindow) accept(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	if _, ok := w.seen[id]; ok {
		return false
	}

	if len(w.ring) < cap(w.ring) {
		w.ring = append(w.ring, id)
	} else {
		delete(w.seen, w.ring[w.next])
		w.ring[w.next] = id
		w.next = (w.next + 1) % cap(w.ring)
	}
	w.seen[id] = struct{}{}

	return true
}

// Channel seals and opens one direction-pair of a transport.
type Channel struct {
	replay     *ReplayWindow
	sendKey    []byte
	receiveKey []byte
	sendDir    byte
	receiveDir byte
}

// NewChannel builds the server's view of one transport.
func NewChannel(sendKey, receiveKey []byte, replaySize int) *Channel {
	return &Channel{
		sendKey:    sendKey,
		receiveKey: receiveKey,
		sendDir:    channelToConsole,
		receiveDir: channelToServer,
		replay:     NewReplayWindow(replaySize),
	}
}

// NewConsoleChannel builds the console's view of one transport: the mirror image
// of NewChannel, with the directions and keys swapped.
//
// It exists so both ends can be exercised in one test, and so the protocol's
// symmetry is expressed in code rather than only in the browser.
func NewConsoleChannel(sendKey, receiveKey []byte, replaySize int) *Channel {
	return &Channel{
		sendKey:    sendKey,
		receiveKey: receiveKey,
		sendDir:    channelToServer,
		receiveDir: channelToConsole,
		replay:     NewReplayWindow(replaySize),
	}
}

// Seal encrypts one message into a self-describing envelope.
func (c *Channel) Seal(plaintext []byte) ([]byte, error) {
	messageID := make([]byte, channelMessageIDBytes)
	if _, err := rand.Read(messageID); err != nil {
		return nil, fmt.Errorf("channel id: %w", err)
	}
	nonce := make([]byte, channelNonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("channel nonce: %w", err)
	}

	aead, err := newAEAD(c.sendKey)
	if err != nil {
		return nil, err
	}

	out := make([]byte, ChannelHeaderSize, ChannelHeaderSize+len(plaintext)+aead.Overhead())
	out[0] = ChannelVersion
	copy(out[1:], messageID)
	copy(out[1+channelMessageIDBytes:], nonce)

	sealed := aead.Seal(out, nonce, plaintext, channelAAD(messageID, c.sendDir))

	return sealed, nil
}

// Open authenticates and decrypts one envelope. Every failure is a refusal: a
// caller must never fall back to treating the bytes as plaintext.
func (c *Channel) Open(envelope []byte) ([]byte, error) {
	if len(envelope) <= ChannelHeaderSize || envelope[0] != ChannelVersion {
		return nil, ErrChannelEnvelope
	}

	messageID := envelope[1 : 1+channelMessageIDBytes]
	nonce := envelope[1+channelMessageIDBytes : ChannelHeaderSize]

	aead, err := newAEAD(c.receiveKey)
	if err != nil {
		return nil, err
	}

	plaintext, err := aead.Open(nil, nonce, envelope[ChannelHeaderSize:], channelAAD(messageID, c.receiveDir))
	if err != nil {
		return nil, ErrChannelEnvelope
	}

	if !c.replay.accept(base64.RawURLEncoding.EncodeToString(messageID)) {
		return nil, ErrChannelReplay
	}

	return plaintext, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("channel cipher: %w", err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("channel aead: %w", err)
	}

	return aead, nil
}

func channelAAD(messageID []byte, direction byte) []byte {
	aad := make([]byte, 2+len(messageID))
	aad[0] = ChannelVersion
	aad[1] = direction
	copy(aad[2:], messageID)

	return aad
}

// SealFrames splits a body into bounded frames and seals each one.
//
// Framing is what keeps a large download from becoming one multi-megabyte
// ciphertext: the console opens frame by frame, and the memory a message can cost
// is capped at ChannelMaxFrame.
func (c *Channel) SealFrames(body []byte) ([]byte, error) {
	var out []byte
	for offset := 0; offset < len(body) || offset == 0; offset += ChannelMaxFrame {
		end := offset + ChannelMaxFrame
		if end > len(body) {
			end = len(body)
		}

		sealed, err := c.Seal(body[offset:end])
		if err != nil {
			return nil, err
		}

		header := make([]byte, 4)
		binary.BigEndian.PutUint32(header, uint32(len(sealed)))
		out = append(out, header...)
		out = append(out, sealed...)

		if len(body) == 0 {
			break
		}
	}

	return out, nil
}

// OpenFrames reverses SealFrames. Every frame must authenticate; a single bad
// frame fails the whole body rather than yielding a partial one.
func (c *Channel) OpenFrames(framed []byte) ([]byte, error) {
	var out []byte
	for len(framed) > 0 {
		if len(framed) < 4 {
			return nil, ErrChannelEnvelope
		}

		length := int(binary.BigEndian.Uint32(framed[:4]))
		if length <= 0 || length > len(framed)-4 {
			return nil, ErrChannelEnvelope
		}

		opened, err := c.Open(framed[4 : 4+length])
		if err != nil {
			return nil, err
		}
		out = append(out, opened...)
		framed = framed[4+length:]
	}

	return out, nil
}
