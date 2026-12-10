package crypto_test

import (
	"bytes"
	"errors"
	"testing"

	cryptohmac "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/crypto"
)

// The package path below is rewritten by the import; see the alias above.
var _ = errors.Is

func keys() cryptohmac.ChannelKeys {
	shared := bytes.Repeat([]byte{0x2a}, 32)

	derived, err := cryptohmac.DeriveChannelKeys(shared, "transcript")
	if err != nil {
		panic(err)
	}

	return derived
}

func TestChannelRoundTripBothDirections(t *testing.T) {
	k := keys()
	server := cryptohmac.NewChannel(k.HTTPToConsole, k.HTTPToServer, 8)
	console := cryptohmac.NewConsoleChannel(k.HTTPToServer, k.HTTPToConsole, 8)

	toServer := []byte(`{"hello":"server"}`)
	sealed, err := console.Seal(toServer)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	opened, err := server.Open(sealed)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Equal(opened, toServer) {
		t.Fatalf("round trip changed the payload: %q", opened)
	}

	toConsole := []byte(`{"hello":"console"}`)
	sealedReply, err := server.Seal(toConsole)
	if err != nil {
		t.Fatalf("seal reply: %v", err)
	}
	openedReply, err := console.Open(sealedReply)
	if err != nil {
		t.Fatalf("open reply: %v", err)
	}
	if !bytes.Equal(openedReply, toConsole) {
		t.Fatalf("reply round trip changed the payload: %q", openedReply)
	}
}

func TestChannelRefusesTamperedEnvelope(t *testing.T) {
	k := keys()
	server := cryptohmac.NewChannel(k.HTTPToConsole, k.HTTPToServer, 8)
	console := cryptohmac.NewConsoleChannel(k.HTTPToServer, k.HTTPToConsole, 8)

	sealed, err := console.Seal([]byte("write /etc/passwd"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	sealed[len(sealed)-1] ^= 0xff

	if _, err := server.Open(sealed); !errors.Is(err, cryptohmac.ErrChannelEnvelope) {
		t.Fatalf("a tampered envelope must be refused, got %v", err)
	}
}

func TestChannelRefusesReplay(t *testing.T) {
	k := keys()
	server := cryptohmac.NewChannel(k.HTTPToConsole, k.HTTPToServer, 8)
	console := cryptohmac.NewConsoleChannel(k.HTTPToServer, k.HTTPToConsole, 8)

	sealed, err := console.Seal([]byte("delete everything"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := server.Open(sealed); err != nil {
		t.Fatalf("first open: %v", err)
	}
	if _, err := server.Open(sealed); !errors.Is(err, cryptohmac.ErrChannelReplay) {
		t.Fatalf("a replayed envelope must be refused, got %v", err)
	}
}

func TestChannelRefusesReflection(t *testing.T) {
	k := keys()
	server := cryptohmac.NewChannel(k.HTTPToConsole, k.HTTPToServer, 8)

	// Sealed by the server, then offered back to the server.
	sealed, err := server.Seal([]byte("nope"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := server.Open(sealed); err == nil {
		t.Fatal("a reflected envelope must not open")
	}
}

func TestChannelFramesLargeBodies(t *testing.T) {
	k := keys()
	server := cryptohmac.NewChannel(k.HTTPToConsole, k.HTTPToServer, 8)
	console := cryptohmac.NewConsoleChannel(k.HTTPToServer, k.HTTPToConsole, 8)

	// Three frames: two full, one partial.
	body := bytes.Repeat([]byte("abcdefgh"), cryptohmac.ChannelMaxFrame/4)
	framed, err := console.SealFrames(body)
	if err != nil {
		t.Fatalf("seal frames: %v", err)
	}
	if len(framed) <= len(body) {
		t.Fatalf("framing did not add per-frame headers: %d -> %d", len(body), len(framed))
	}

	opened, err := server.OpenFrames(framed)
	if err != nil {
		t.Fatalf("open frames: %v", err)
	}
	if !bytes.Equal(opened, body) {
		t.Fatalf("framing changed the body (%d vs %d bytes)", len(opened), len(body))
	}
}

func TestChannelFramesRefuseATruncatedBody(t *testing.T) {
	k := keys()
	console := cryptohmac.NewConsoleChannel(k.HTTPToServer, k.HTTPToConsole, 8)
	server := cryptohmac.NewChannel(k.HTTPToConsole, k.HTTPToServer, 8)

	framed, err := console.SealFrames(bytes.Repeat([]byte("x"), cryptohmac.ChannelMaxFrame+16))
	if err != nil {
		t.Fatalf("seal frames: %v", err)
	}

	if _, err := server.OpenFrames(framed[:len(framed)-8]); err == nil {
		t.Fatal("a truncated frame sequence must not open")
	}
}

func TestChannelFramesHandleAnEmptyBody(t *testing.T) {
	k := keys()
	console := cryptohmac.NewConsoleChannel(k.HTTPToServer, k.HTTPToConsole, 8)
	server := cryptohmac.NewChannel(k.HTTPToConsole, k.HTTPToServer, 8)

	framed, err := console.SealFrames(nil)
	if err != nil {
		t.Fatalf("seal frames: %v", err)
	}
	opened, err := server.OpenFrames(framed)
	if err != nil {
		t.Fatalf("open frames: %v", err)
	}
	if len(opened) != 0 {
		t.Fatalf("an empty body must open empty, got %d bytes", len(opened))
	}
}

func TestDeriveChannelKeysSeparatesEveryTransportAndDirection(t *testing.T) {
	k := keys()
	seen := map[string]string{
		"httpToServer":  string(k.HTTPToServer),
		"httpToConsole": string(k.HTTPToConsole),
		"wsToServer":    string(k.WSToServer),
		"wsToConsole":   string(k.WSToConsole),
	}
	distinct := map[string]bool{}
	for name, key := range seen {
		if len(key) != 32 {
			t.Fatalf("%s is %d bytes, want 32", name, len(key))
		}
		if distinct[key] {
			t.Fatalf("%s collides with another key", name)
		}
		distinct[key] = true
	}
}

func TestDecodeChannelPublicKeyRefusesNonP256(t *testing.T) {
	if _, err := cryptohmac.DecodeChannelPublicKey("not-a-key"); err == nil {
		t.Fatal("garbage must be refused")
	}
}
