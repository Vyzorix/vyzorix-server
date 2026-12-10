package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/crypto/hkdf"
)

// Channel tickets: the sealed channel made stateless.
//
// A handshake derives four keys and, until now, the server remembered them in
// process memory. That works for one instance and breaks the moment there are
// two: a console that handshook with replica A gets "the channel is not
// established" from replica B, and a single retry can land on the wrong one
// again.
//
// So the handshake's result is handed back to the console as an opaque ticket: the
// four keys, the channel id and an expiry, sealed with AES-256-GCM under a key
// derived from the server signing key that every replica already shares. Any
// replica can open it, so any replica can serve the request. The ticket travels
// over TLS inside a header, exactly like a session id, and it is a *transport*
// credential only: authorization is still the session cookie, checked per
// request.
//
// The per-replica cache in front of this is a cache, not the authority: it keeps
// the replay window warm, and losing it (a restart) costs nothing but a decrypt.

const (
	// channelTicketVersion is the ticket format version.
	channelTicketVersion byte = 1

	// channelTicketInfo separates the ticket key from every other key derived from
	// the signing key.
	channelTicketInfo = "vyzorix-channel-ticket-v1"

	// ChannelTicketMaxAge is how long a ticket is honoured. It matches the idle
	// channel lifetime: a console re-handshakes when it expires, which the client
	// already handles as a stale channel.
	ChannelTicketMaxAge = 30 * time.Minute
)

// ErrChannelTicket is returned for a ticket that cannot be trusted.
var ErrChannelTicket = errors.New("channel ticket is invalid")

// ticketPayload is what a ticket carries.
type ticketPayload struct {
	ChannelID     string `json:"id"`
	HTTPToServer  []byte `json:"h2s"`
	HTTPToConsole []byte `json:"h2c"`
	WSToServer    []byte `json:"w2s"`
	WSToConsole   []byte `json:"w2c"`
	ExpiresAt     int64  `json:"exp"`
	Version       byte   `json:"v"`
}

// ChannelTicketSealer seals and opens channel tickets under one server key.
type ChannelTicketSealer struct {
	aead cipher.AEAD
	now  func() time.Time
}

// NewChannelTicketSealer derives the ticket key from the server signing key.
//
// Every replica loads the same signing key, so every replica derives the same
// ticket key without any new configuration or shared store. A replica that has a
// *different* signing key cannot read another's tickets, which is correct: they
// are different servers.
func NewChannelTicketSealer(signer *ServerSigner) (*ChannelTicketSealer, error) {
	if signer == nil {
		return nil, errors.New("a server signer is required to seal channel tickets")
	}

	// The private scalar is the shared secret here: all replicas hold it, and it is
	// never transmitted. HKDF gives a key that is not the signing key itself.
	ikm := signer.key.D.Bytes() //nolint:staticcheck // read-only: the scalar is HKDF input, never mutated or encoded.
	reader := hkdf.New(sha256.New, ikm, nil, []byte(channelTicketInfo))
	key := make([]byte, 32)
	if _, err := io.ReadFull(reader, key); err != nil {
		return nil, fmt.Errorf("derive ticket key: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("ticket cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("ticket aead: %w", err)
	}

	return &ChannelTicketSealer{aead: aead, now: time.Now}, nil
}

// ExpiresAt is when a ticket sealed now stops being honoured.
func (s *ChannelTicketSealer) ExpiresAt() int64 {
	return s.now().Add(ChannelTicketMaxAge).UnixMilli()
}

// Seal renders a ticket for a channel.
func (s *ChannelTicketSealer) Seal(channelID string, keys ChannelKeys) (string, error) {
	payload := ticketPayload{
		Version:       channelTicketVersion,
		ChannelID:     channelID,
		ExpiresAt:     s.now().Add(ChannelTicketMaxAge).UnixMilli(),
		HTTPToServer:  keys.HTTPToServer,
		HTTPToConsole: keys.HTTPToConsole,
		WSToServer:    keys.WSToServer,
		WSToConsole:   keys.WSToConsole,
	}
	plaintext, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode ticket: %w", err)
	}

	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("ticket nonce: %w", err)
	}

	sealed := s.aead.Seal(nonce, nonce, plaintext, []byte{channelTicketVersion})

	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open authenticates a ticket and returns what it carries. Every failure is a
// refusal: an unreadable ticket is never treated as "no channel" and passed on.
func (s *ChannelTicketSealer) Open(ticket string) (channelID string, keys ChannelKeys, expiresAt int64, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(ticket)
	if err != nil {
		return "", ChannelKeys{}, 0, ErrChannelTicket
	}
	nonceSize := s.aead.NonceSize()
	if len(raw) <= nonceSize {
		return "", ChannelKeys{}, 0, ErrChannelTicket
	}

	plaintext, err := s.aead.Open(nil, raw[:nonceSize], raw[nonceSize:], []byte{channelTicketVersion})
	if err != nil {
		return "", ChannelKeys{}, 0, ErrChannelTicket
	}

	var payload ticketPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return "", ChannelKeys{}, 0, ErrChannelTicket
	}
	if payload.Version != channelTicketVersion || payload.ChannelID == "" {
		return "", ChannelKeys{}, 0, ErrChannelTicket
	}
	if s.now().UnixMilli() >= payload.ExpiresAt {
		return "", ChannelKeys{}, 0, ErrChannelTicket
	}
	keys = ChannelKeys{
		HTTPToServer:  payload.HTTPToServer,
		HTTPToConsole: payload.HTTPToConsole,
		WSToServer:    payload.WSToServer,
		WSToConsole:   payload.WSToConsole,
	}
	if len(keys.HTTPToServer) != 32 || len(keys.HTTPToConsole) != 32 ||
		len(keys.WSToServer) != 32 || len(keys.WSToConsole) != 32 {
		return "", ChannelKeys{}, 0, ErrChannelTicket
	}

	return payload.ChannelID, keys, payload.ExpiresAt, nil
}
