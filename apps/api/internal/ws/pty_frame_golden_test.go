package hub

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

type goldenFrameCase struct {
	Identity  *SessionIdentity `json:"identity"`
	Name      string           `json:"name"`
	SessionID string           `json:"sessionId"`
	DataHex   string           `json:"dataHex"`
	FrameHex  string           `json:"frameHex"`
	Rows      uint16           `json:"rows"`
	Cols      uint16           `json:"cols"`
	Channel   byte             `json:"channel"`
	Type      byte             `json:"type"`
}

// TestFrameGoldenVectors pins the wire bytes the browser must decode. The same
// fixture drives the TypeScript codec test, so the two encoders cannot drift.
func TestFrameGoldenVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/pty_frames.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	var doc struct {
		Cases []goldenFrameCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(doc.Cases) == 0 {
		t.Fatal("fixture has no cases")
	}

	for _, tc := range doc.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			var data []byte
			if tc.DataHex != "" {
				data, err = hex.DecodeString(tc.DataHex)
				if err != nil {
					t.Fatalf("decode data hex: %v", err)
				}
			}

			var payload []byte
			switch tc.Type {
			case PTYTypeOpen:
				identity := SessionIdentity{}
				if tc.Identity != nil {
					identity = *tc.Identity
				}
				payload = EncodeSessionOpen(tc.SessionID, tc.Rows, tc.Cols, identity)
			case PTYTypeResize:
				payload = EncodeSessionData(tc.SessionID, EncodePTYResize(tc.Rows, tc.Cols))
			default:
				payload = EncodeSessionData(tc.SessionID, data)
			}

			frame := EncodePTYFrame(tc.Channel, tc.Type, payload)
			if got := hex.EncodeToString(frame); got != tc.FrameHex {
				t.Fatalf("frame bytes = %s, want %s", got, tc.FrameHex)
			}
		})
	}
}
