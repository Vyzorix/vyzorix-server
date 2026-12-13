package crypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"
)

// testSignerPEM builds a PKCS#8 P-256 private key PEM, the shape the server loads.
func testSignerPEM(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func ticketKeys() ChannelKeys {
	return ChannelKeys{
		HTTPToServer:  make([]byte, 32),
		HTTPToConsole: make([]byte, 32),
		WSToServer:    make([]byte, 32),
		WSToConsole:   make([]byte, 32),
	}
}

func TestTicketRoundTrips(t *testing.T) {
	signer, err := NewServerSigner(testSignerPEM(t))
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	sealer, err := NewChannelTicketSealer(signer)
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}

	keys := ticketKeys()
	for i := range keys.HTTPToServer {
		keys.HTTPToServer[i] = byte(i)
		keys.HTTPToConsole[i] = byte(i + 1)
		keys.WSToServer[i] = byte(i + 2)
		keys.WSToConsole[i] = byte(i + 3)
	}

	ticket, err := sealer.Seal("channel-1", keys)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	channelID, opened, expiresAt, err := sealer.Open(ticket)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if channelID != "channel-1" {
		t.Fatalf("channel id = %q", channelID)
	}
	if string(opened.HTTPToServer) != string(keys.HTTPToServer) ||
		string(opened.WSToConsole) != string(keys.WSToConsole) {
		t.Fatal("the keys did not survive the ticket")
	}
	if expiresAt <= time.Now().UnixMilli() {
		t.Fatalf("ticket expired on issue: %d", expiresAt)
	}
}

// TestTicketOpensOnAnotherReplica is the point of the ticket: two processes that
// share the signing key can each open what the other sealed, with no shared store.
func TestTicketOpensOnAnotherReplica(t *testing.T) {
	pemKey := testSignerPEM(t)

	first, err := NewServerSigner(pemKey)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	second, err := NewServerSigner(pemKey)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}

	sealerA, err := NewChannelTicketSealer(first)
	if err != nil {
		t.Fatalf("sealer A: %v", err)
	}
	sealerB, err := NewChannelTicketSealer(second)
	if err != nil {
		t.Fatalf("sealer B: %v", err)
	}

	ticket, err := sealerA.Seal("channel-1", ticketKeys())
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	channelID, _, _, err := sealerB.Open(ticket)
	if err != nil || channelID != "channel-1" {
		t.Fatalf("replica B could not open replica A's ticket: %q %v", channelID, err)
	}
}

// TestTicketFromADifferentSignerIsRefused keeps that portability honest.
func TestTicketFromADifferentSignerIsRefused(t *testing.T) {
	signerA, err := NewServerSigner(testSignerPEM(t))
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	signerB, err := NewServerSigner(testSignerPEM(t))
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	sealerA, _ := NewChannelTicketSealer(signerA)
	sealerB, _ := NewChannelTicketSealer(signerB)

	ticket, err := sealerA.Seal("channel-1", ticketKeys())
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	if _, _, _, err := sealerB.Open(ticket); err == nil {
		t.Fatal("a ticket sealed under another signing key must be refused")
	}
}

func TestTicketIsRefusedAfterItExpires(t *testing.T) {
	signer, err := NewServerSigner(testSignerPEM(t))
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	sealer, err := NewChannelTicketSealer(signer)
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}

	clock := time.Unix(1_700_000_000, 0)
	sealer.now = func() time.Time { return clock }

	ticket, err := sealer.Seal("channel-1", ticketKeys())
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, _, _, err := sealer.Open(ticket); err != nil {
		t.Fatalf("a fresh ticket must open: %v", err)
	}

	clock = clock.Add(ChannelTicketMaxAge + time.Second)
	if _, _, _, err := sealer.Open(ticket); err == nil {
		t.Fatal("an expired ticket must be refused")
	}
}

func TestTicketIsRefusedWhenTampered(t *testing.T) {
	signer, err := NewServerSigner(testSignerPEM(t))
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	sealer, _ := NewChannelTicketSealer(signer)

	ticket, err := sealer.Seal("channel-1", ticketKeys())
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	// Drop a character from the middle: the last base64 character can share its
	// padding bits with another character and decode to the same bytes, which
	// would make the "tampered" ticket valid. A middle removal always changes the
	// decoded payload or the payload/signature separator.
	mid := len(ticket) / 2
	for _, broken := range []string{
		"",
		"not-base64!!",
		ticket[:mid] + ticket[mid+1:],
		ticket[2:],
	} {
		if _, _, _, err := sealer.Open(broken); err == nil {
			t.Fatalf("a tampered ticket must be refused: %q", broken)
		}
	}
}
