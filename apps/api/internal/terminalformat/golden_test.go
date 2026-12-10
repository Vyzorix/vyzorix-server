package terminalformat

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// The golden fixture for the terminal formatter.
//
// Local mode bypasses the API server (the browser talks to the phone directly),
// so the browser shapes those bytes itself by running this same package compiled
// to wasm (apps/api/cmd/ptyfmt-wasm, loaded by
// apps/VyzoriX_web/src/lib/terminal/ptyfmt.worker.ts). This fixture keeps the two
// runs honest: it is generated from the Go implementation and replayed by the Go
// tests and by tooling/wasm/check-ptyfmt-parity.cjs, so a divergence fails a test
// rather than showing up as output that looks different in local mode.
//
// Regenerate with:
//
//	go test ./internal/terminalformat -run TestPTYFormatGolden -update-golden
//
// then rebuild the browser artifact with tooling/wasm/build-ptyfmt.sh, which
// runs the parity check.
const goldenFixturePath = "testdata/pty_format_golden.json"

var updateGolden = flag.Bool("update-golden", false, "rewrite the terminal formatter golden fixture")

// goldenCase is one scenario: the input arrives in chunks (a line may span
// reads), and the expected output is the concatenation of what Format and Flush
// return.
type goldenCase struct {
	Name      string   `json:"name"`
	Expected  string   `json:"expected"`
	Typing    []string `json:"typing,omitempty"`
	Chunks    []string `json:"chunks"`
	Highlight bool     `json:"highlight"`
	Flush     bool     `json:"flush,omitempty"`
}

type goldenFile struct {
	GeneratedBy string       `json:"generatedBy"`
	Note        string       `json:"note"`
	Cases       []goldenCase `json:"cases"`
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// goldenScenarios is the corpus. Each entry is deliberately small: the fixture
// is a contract, not a regression dump, so every case names one behaviour.
func goldenScenarios() []struct {
	name      string
	typing    []string
	chunks    []string
	highlight bool
	flush     bool
} {
	longLine := ""
	for i := 0; i < 300; i++ {
		longLine += "abcdefghij"
	}

	return []struct {
		name      string
		typing    []string
		chunks    []string
		highlight bool
		flush     bool
	}{
		{name: "plain line", highlight: true, chunks: []string{"hello world\n"}},
		{name: "ansi passthrough", highlight: true, chunks: []string{"\x1b[31mred\x1b[0m line\n"}},
		{name: "carriage return passthrough", highlight: true, chunks: []string{"progress 10%\rprogress 20%\n"}},
		{name: "logcat threadtime", highlight: true, chunks: []string{"12-06 13:20:01.123  1234  5678 I ActivityManager: Start proc 4242\n"}},
		{name: "logcat time", highlight: true, chunks: []string{"13:20:01.123  1234  5678 W WindowManager: Slow operation\n"}},
		{name: "logcat brief", highlight: true, chunks: []string{"E/AndroidRuntime( 4242): FATAL EXCEPTION: main\n"}},
		{name: "json object", highlight: true, chunks: []string{`{"name":"demo","count":3,"nested":{"ok":true},"list":[1,2]}` + "\n"}},
		{name: "json array", highlight: true, chunks: []string{`[{"a":1},{"b":2}]` + "\n"}},
		{name: "device logcat wrapper", highlight: true, chunks: []string{`{"lines":["12-06 13:20:01.123  1  2 I Tag: one","12-06 13:20:02.000  1  2 E Tag: two"],"truncated":false}` + "\n"}},
		{name: "key value run aligned", highlight: true, chunks: []string{"name: alpha\nlonger_key: beta\n"}},
		{name: "token highlighting", highlight: true, chunks: []string{"func main() { x := 42; s := \"str\" } // done\n"}},
		{name: "path and flag tokens", highlight: true, chunks: []string{"ls -la /home/apps/config.json https://example.test/x\n"}},
		{name: "hex token", highlight: true, chunks: []string{"digest deadbeefcafe1234 ok\n"}},
		{name: "long line truncated", highlight: true, chunks: []string{longLine + "\n"}},
		{name: "null bytes stripped", highlight: true, chunks: []string{"a\x00b\x00c\n"}},
		{name: "line split across reads", highlight: true, chunks: []string{"partial li", "ne continues\n"}},
		{name: "logcat split across reads", highlight: true, chunks: []string{"12-06 13:20:01.123  1  2 I Tag: fir", "st part\n"}},
		{name: "json split across reads", highlight: true, chunks: []string{`{"a":`, `1,"b":2}` + "\n"}},
		{name: "pending partial is flushed", highlight: true, chunks: []string{`{"a":1`}, flush: true},
		{name: "typing suppresses shaping", highlight: true, typing: []string{"echo hi"}, chunks: []string{"echo hi\n"}},
		{name: "highlight off still tokenises", highlight: false, chunks: []string{"func main() {}\n"}},
	}
}

func runGolden(t *testing.T, c struct {
	name      string
	typing    []string
	chunks    []string
	highlight bool
	flush     bool
}) string {
	t.Helper()

	formatter := NewPTYFormatter(c.highlight)
	var out []byte
	for _, typed := range c.typing {
		formatter.Typed([]byte(typed))
	}
	for _, chunk := range c.chunks {
		out = append(out, formatter.Format([]byte(chunk))...)
	}
	if c.flush {
		out = append(out, formatter.Flush()...)
	}

	return string(out)
}

// TestPTYFormatGolden checks the fixture against the implementation, or rewrites
// it with -update-golden.
func TestPTYFormatGolden(t *testing.T) {
	if *updateGolden {
		file := goldenFile{
			GeneratedBy: "apps/api/internal/terminalformat",
			Note:        "Replayed by the Go formatter tests and tooling/wasm/check-ptyfmt-parity.cjs; regenerate with -update-golden.",
		}
		for _, scenario := range goldenScenarios() {
			c := goldenCase{
				Name:      scenario.name,
				Highlight: scenario.highlight,
				Flush:     scenario.flush,
				Expected:  b64(runGolden(t, scenario)),
			}
			for _, typed := range scenario.typing {
				c.Typing = append(c.Typing, b64(typed))
			}
			for _, chunk := range scenario.chunks {
				c.Chunks = append(c.Chunks, b64(chunk))
			}
			file.Cases = append(file.Cases, c)
		}

		if err := os.MkdirAll(filepath.Dir(goldenFixturePath), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		encoded, err := json.MarshalIndent(file, "", "  ")
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		if err := os.WriteFile(goldenFixturePath, append(encoded, '\n'), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		t.Logf("wrote %s (%d cases)", goldenFixturePath, len(file.Cases))

		return
	}

	raw, err := os.ReadFile(goldenFixturePath)
	if err != nil {
		t.Fatalf("read fixture (run with -update-golden to create it): %v", err)
	}
	var file goldenFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if len(file.Cases) == 0 {
		t.Fatal("the fixture has no cases")
	}

	for _, c := range file.Cases {
		chunks := make([]string, 0, len(c.Chunks))
		for _, encoded := range c.Chunks {
			decoded, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatalf("%s: decode chunk: %v", c.Name, err)
			}
			chunks = append(chunks, string(decoded))
		}
		typing := make([]string, 0, len(c.Typing))
		for _, encoded := range c.Typing {
			decoded, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatalf("%s: decode typing: %v", c.Name, err)
			}
			typing = append(typing, string(decoded))
		}
		expected, err := base64.StdEncoding.DecodeString(c.Expected)
		if err != nil {
			t.Fatalf("%s: decode expected: %v", c.Name, err)
		}

		got := runGolden(t, struct {
			name      string
			typing    []string
			chunks    []string
			highlight bool
			flush     bool
		}{name: c.Name, highlight: c.Highlight, typing: typing, chunks: chunks, flush: c.Flush})

		if got != string(expected) {
			t.Errorf("%s:\n got %q\nwant %q", c.Name, got, string(expected))
		}
	}
}
