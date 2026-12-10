package terminalformat

import (
	"regexp"
	"strings"
	"testing"
)

var sgrPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripSGR(s string) string {
	return sgrPattern.ReplaceAllString(s, "")
}

// normalize folds CRLF back to LF for text comparisons that are about content,
// not line endings.
func normalize(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func formatOnce(t *testing.T, highlight bool, input string) string {
	t.Helper()

	f := NewPTYFormatter(highlight)

	return string(f.Format([]byte(input)))
}

func TestFormatLogcatThreadtime(t *testing.T) {
	line := "12-06 13:20:01.123  1234  5678 I ActivityManager: Start proc 4242"
	out := formatOnce(t, true, line+"\n")

	if !strings.Contains(out, "\x1b[38;2;128;128;136m12-06 13:20:01.123\x1b[0m") {
		t.Fatalf("timestamp not dimmed: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;115;191;105mI\x1b[0m") {
		t.Fatalf("info level not green: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;110;168;254mActivityManager\x1b[0m") {
		t.Fatalf("tag not coloured: %q", out)
	}
	if got := normalize(stripSGR(out)); got != "12-06 13:20:01.123 I ActivityManager(1234/5678) Start proc 4242\n" {
		t.Fatalf("text changed: %q", got)
	}
}

func TestFormatLogcatBriefErrorIsRed(t *testing.T) {
	out := formatOnce(t, true, "E/AndroidRuntime( 4321): FATAL EXCEPTION\n")

	if !strings.Contains(out, "\x1b[38;2;251;113;133mE\x1b[0m") {
		t.Fatalf("error level not red: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;110;168;254mAndroidRuntime\x1b[0m") {
		t.Fatalf("tag not coloured: %q", out)
	}
	if got := normalize(stripSGR(out)); got != "E AndroidRuntime(4321) FATAL EXCEPTION\n" {
		t.Fatalf("text changed: %q", got)
	}
}

func TestFormatJSONPrettyPrints(t *testing.T) {
	out := formatOnce(t, true, `{"name":"vyzorix","count":2}`+"\n")
	text := normalize(stripSGR(out))

	if !strings.Contains(text, "\n  \"name\": \"vyzorix\"") {
		t.Fatalf("json not pretty-printed: %q", text)
	}
	if !strings.Contains(text, "\n  \"count\": 2") {
		t.Fatalf("json not pretty-printed: %q", text)
	}
	if !strings.HasSuffix(strings.TrimRight(text, "\n"), "}") {
		t.Fatalf("json did not end with closing brace: %q", text)
	}
	if !strings.Contains(out, "\r\n  ") {
		t.Fatalf("pretty json kept bare LF line endings: %q", out)
	}
}

func TestFormatLeavesANSIUntouched(t *testing.T) {
	ansi := "\x1b[32mgreen\x1b[0m\n"
	if out := formatOnce(t, true, ansi); out != ansi {
		t.Fatalf("ANSI line was modified: %q", out)
	}
}

func TestFormatLeavesPlainPartialLineUntouched(t *testing.T) {
	// A prompt or a half-typed command is not structured, so it must appear
	// immediately rather than wait for a newline.
	partial := "root@vyzorix:~# ls -la"
	if out := formatOnce(t, true, partial); out != partial {
		t.Fatalf("plain partial line was modified: %q", out)
	}
}

func TestFormatAlignsKeyValueRun(t *testing.T) {
	out := formatOnce(t, true, "A=1\nLONG_KEY=2\n")
	if got := normalize(stripSGR(out)); got != "A        = 1\nLONG_KEY = 2\n" {
		t.Fatalf("key/value run not aligned: %q", got)
	}
}

func TestFormatLeavesSingleKeyValueAlone(t *testing.T) {
	out := formatOnce(t, true, "ONLY=1\n")
	if got := normalize(stripSGR(out)); got != "ONLY=1\n" {
		t.Fatalf("single key/value line was changed: %q", got)
	}
}

func TestFormatLeavesProseAlone(t *testing.T) {
	out := formatOnce(t, true, "hello world\n")
	if got := normalize(stripSGR(out)); got != "hello world\n" {
		t.Fatalf("prose was changed: %q", got)
	}
}

func TestHighlightKeywordsStringsNumbers(t *testing.T) {
	line := `const answer = "hello" + 42`
	out := formatOnce(t, true, line+"\n")

	if !strings.Contains(out, "\x1b[38;2;249;117;131mconst\x1b[0m") {
		t.Fatalf("keyword not coloured: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;133;232;157m\"hello\"\x1b[0m") {
		t.Fatalf("string not coloured: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;242;204;96m42\x1b[0m") {
		t.Fatalf("number not coloured: %q", out)
	}
	if got := normalize(stripSGR(out)); got != line+"\n" {
		t.Fatalf("text changed: %q", got)
	}
}

func TestHighlightJSONKeyDistinctFromValue(t *testing.T) {
	out := formatOnce(t, true, `{"name": "vyzorix"}`+"\n")

	if !strings.Contains(out, "\x1b[38;2;110;168;254m\"name\"\x1b[0m") {
		t.Fatalf("json key not coloured as key: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;133;232;157m\"vyzorix\"\x1b[0m") {
		t.Fatalf("json value not coloured as string: %q", out)
	}
}

func TestHighlightLogTimestampAndLevel(t *testing.T) {
	out := formatOnce(t, true, "2026-12-06T12:00:02Z ERROR failed to connect\n")

	if !strings.Contains(out, "\x1b[38;2;128;128;136m2026-12-06T12:00:02Z\x1b[0m") {
		t.Fatalf("timestamp not dimmed: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;251;113;133mERROR\x1b[0m") {
		t.Fatalf("level not coloured: %q", out)
	}
	if got := normalize(stripSGR(out)); got != "2026-12-06T12:00:02Z ERROR failed to connect\n" {
		t.Fatalf("text changed: %q", got)
	}
}

func TestHighlightConfigKey(t *testing.T) {
	out := formatOnce(t, true, "PATH=/usr/local/bin\n")

	if !strings.Contains(out, "\x1b[38;2;110;168;254mPATH\x1b[0m") {
		t.Fatalf("config key not coloured: %q", out)
	}
	if got := normalize(stripSGR(out)); got != "PATH=/usr/local/bin\n" {
		t.Fatalf("text changed: %q", got)
	}
}

func TestHighlightNumberOnlyUntouched(t *testing.T) {
	out := formatOnce(t, true, "16042\n16043\n")
	if normalize(stripSGR(out)) != "16042\n16043\n" {
		t.Fatalf("number-only output changed: %q", out)
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("number-only output should not be coloured: %q", out)
	}
}

func TestHighlightComment(t *testing.T) {
	out := formatOnce(t, true, "# this is a comment with 42 numbers\n")

	if !strings.HasPrefix(stripSGR(out), "\x1b[38;2;128;128;136m# this is a comment") &&
		!strings.HasPrefix(out, "\x1b[38;2;128;128;136m# this is a comment") {
		t.Fatalf("comment not coloured: %q", out)
	}
	if got := normalize(stripSGR(out)); got != "# this is a comment with 42 numbers\n" {
		t.Fatalf("text changed: %q", got)
	}
}

func TestFormatUpgradesBareLFToCRLF(t *testing.T) {
	out := formatOnce(t, true, "hello world\n")
	if out != "hello world\r\n" {
		t.Fatalf("bare LF should be upgraded for a formatted line: %q", out)
	}
}

func TestFormatLeavesCRLFCRLF(t *testing.T) {
	out := formatOnce(t, true, "hello world\r\n")
	if out != "hello world\r\n" {
		t.Fatalf("CRLF should be preserved: %q", out)
	}
}

func TestFormatPassesProgressCarriageReturn(t *testing.T) {
	progress := "downloading... 42%\r"
	if out := formatOnce(t, true, progress); out != progress {
		t.Fatalf("carriage-return progress was modified: %q", out)
	}
}

func TestFormatTruncatesOverlongLine(t *testing.T) {
	line := strings.Repeat("a", 5000) + "\n"
	out := formatOnce(t, true, line)

	if !strings.Contains(out, ptyTruncatedMarker) {
		t.Fatalf("overlong line was not truncated: %q", out[:64])
	}
	if len(out) > defaultPTYMaxLineLen+len(ptyTruncatedMarker)+4 {
		t.Fatalf("truncated line still too long: %d bytes", len(out))
	}
}

func TestFormatDropsRemainderOfTruncatedLine(t *testing.T) {
	f := NewPTYFormatter(true)

	first := string(f.Format([]byte(strings.Repeat("a", 5000))))
	if !strings.Contains(first, ptyTruncatedMarker) {
		t.Fatalf("first chunk should be truncated: %q", first[len(first)-32:])
	}

	// The rest of the overlong line, up to its newline, must be swallowed.
	second := string(f.Format([]byte("bbbbbb\nnext\n")))
	if strings.Contains(second, "bbbbbb") {
		t.Fatalf("remainder of truncated line was not dropped: %q", second)
	}
	if !strings.HasSuffix(normalize(second), "next\n") {
		t.Fatalf("line after the truncated one was lost: %q", second)
	}
}

func TestFormatBuffersStructuredSplitLine(t *testing.T) {
	f := NewPTYFormatter(true)

	// The first read ends mid-logcat-record; it must be held, not emitted.
	if out := f.Format([]byte("12-06 13:20:01.123  1234  5678 I ActivityManager: Star")); out != nil {
		t.Fatalf("structured partial should be buffered, got %q", out)
	}

	out := string(f.Format([]byte("t proc 4242\n")))
	if !strings.Contains(out, "\x1b[38;2;115;191;105mI\x1b[0m") {
		t.Fatalf("buffered record was not shaped as one line: %q", out)
	}
	if got := normalize(stripSGR(out)); got != "12-06 13:20:01.123 I ActivityManager(1234/5678) Start proc 4242\n" {
		t.Fatalf("buffered record text changed: %q", got)
	}
}

func TestFormatFlushEmitsBufferedRecord(t *testing.T) {
	f := NewPTYFormatter(true)

	partial := "12-06 13:20:01.123  1234  5678 I ActivityManager: Star"
	if out := f.Format([]byte(partial)); out != nil {
		t.Fatalf("structured partial should be buffered, got %q", out)
	}

	if out := string(f.Flush()); out != partial {
		t.Fatalf("Flush should emit the buffered bytes raw: %q", out)
	}
	if out := f.Flush(); out != nil {
		t.Fatalf("a second Flush should be empty: %q", out)
	}
}

func TestFormatDoesNotBufferANSITrailingFragment(t *testing.T) {
	// A TUI fragment that starts like a timestamp but carries an escape must be
	// written immediately, not held for the flush ticker (which split the
	// sequence and made full-screen CLIs redraw very slowly).
	f := NewPTYFormatter(true)
	fragment := "12:00:01 \x1b[31mred"

	if out := string(f.Format([]byte(fragment))); out != fragment {
		t.Fatalf("ANSI fragment should pass straight through: %q", out)
	}
	if out := f.Flush(); out != nil {
		t.Fatalf("nothing should be buffered for an ANSI fragment: %q", out)
	}
}

func TestFormatSplitLineIsEmittedRaw(t *testing.T) {
	f := NewPTYFormatter(true)

	first := string(f.Format([]byte("con")))
	if first != "con" {
		t.Fatalf("first fragment should pass through: %q", first)
	}
	second := string(f.Format([]byte("st x\n")))
	if second != "st x\n" {
		t.Fatalf("continuation should be raw, not reclassified: %q", second)
	}
}

func TestFormatStripsNUL(t *testing.T) {
	out := formatOnce(t, true, "a\x00b\n")
	if got := normalize(stripSGR(out)); got != "ab\n" {
		t.Fatalf("NUL was not stripped: %q", got)
	}
}

func TestFormatHighlightIsAlwaysOn(t *testing.T) {
	// The console no longer exposes an off switch; a stale highlight=false must
	// not disable shaping.
	line := "12-06 13:20:01.123  1234  5678 I ActivityManager: Start proc 4242\n"
	out := formatOnce(t, false, line)
	if !strings.Contains(out, "\x1b[38;2;115;191;105mI\x1b[0m") {
		t.Fatalf("highlighting should always be on: %q", out)
	}
}

func TestFormatTypingSuppressesShaping(t *testing.T) {
	f := NewPTYFormatter(true)
	f.Typed([]byte("x"))

	// While typing, layout-changing shaping (JSON pretty-print, alignment) is off,
	// but SGR token colouring still applies: it never changes the text.
	typedEcho := `{"a":1}` + "\n"
	out := string(f.Format([]byte(typedEcho)))
	if strings.Contains(out, "\r\n  ") {
		t.Fatalf("typing should not pretty-print the echo: %q", out)
	}
	if got := normalize(stripSGR(out)); got != typedEcho {
		t.Fatalf("typing changed the echo text: %q", got)
	}

	f.Typed([]byte("\r"))
	shaped := string(f.Format([]byte("hello world\n")))
	if shaped != "hello world\r\n" {
		t.Fatalf("after Enter, output should be shaped again: %q", shaped)
	}
}

func TestFormatStripsRepeatedCarriageReturns(t *testing.T) {
	out := formatOnce(t, true, "hello world\r\r\n")
	if got := normalize(stripSGR(out)); got != "hello world\n" {
		t.Fatalf("repeated CR not handled: %q", got)
	}
}

func TestHighlightPathAndURL(t *testing.T) {
	out := formatOnce(t, true, "open /usr/local/bin and https://example.com/x\n")
	if !strings.Contains(out, "\x1b[38;2;137;221;255m/usr/local/bin\x1b[0m") {
		t.Fatalf("path not coloured: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;137;221;255mhttps://example.com/x\x1b[0m") {
		t.Fatalf("url not coloured: %q", out)
	}
}

func TestFormatEmptyInput(t *testing.T) {
	f := NewPTYFormatter(true)
	if out := f.Format(nil); out != nil {
		t.Fatalf("empty input should yield no output: %q", out)
	}
}

func TestFormatNeverExceedsFrameBudget(t *testing.T) {
	// A single very large line: the cap must keep the result under the frame
	// payload limit so EncodePTYFrame cannot panic.
	f := NewPTYFormatter(true)
	out := f.Format([]byte(strings.Repeat("x", MaxFramePayload*2)))
	if len(out) > MaxFramePayload {
		t.Fatalf("formatted output %d exceeds frame budget %d", len(out), MaxFramePayload)
	}
}

func TestSetHighlightAndReset(t *testing.T) {
	f := NewPTYFormatter(false)
	f.SetHighlight(true)
	if out := string(f.Format([]byte("hello world\n"))); out != "hello world\r\n" {
		t.Fatalf("SetHighlight(true) did not enable shaping: %q", out)
	}

	// Reset clears the typing flag: a JSON line is pretty-printed again.
	f.Reset()
	pretty := string(f.Format([]byte(`{"a":1}` + "\n")))
	if !strings.Contains(pretty, "\r\n  ") {
		t.Fatalf("Reset did not clear typing state: %q", pretty)
	}

	// Typing suppresses layout shaping but keeps SGR colouring.
	f.Typed([]byte("abc"))
	typed := string(f.Format([]byte(`{"a":1}` + "\n")))
	if strings.Contains(typed, "\r\n  ") {
		t.Fatalf("typing should suppress pretty-print: %q", typed)
	}
}

func TestFormatUnwrapsLogcatJSON(t *testing.T) {
	input := `{"lines":["12-07 05:00:01.123  1  2 I Tag: hello","12-07 05:00:02.000  1  2 E Tag: boom"],"truncated":false}` + "\n"
	out := formatOnce(t, true, input)

	if !strings.Contains(out, "\x1b[38;2;115;191;105mI\x1b[0m") {
		t.Fatalf("info level not coloured: %q", out)
	}
	if !strings.Contains(out, "\x1b[38;2;251;113;133mE\x1b[0m") {
		t.Fatalf("error level not coloured: %q", out)
	}
	if strings.Contains(out, `"lines"`) {
		t.Fatalf("wrapper was not unwrapped: %q", out)
	}
	if got := normalize(stripSGR(out)); !strings.Contains(got, "Tag(1/2) hello") {
		t.Fatalf("logcat line not shaped: %q", got)
	}
}

func TestFormatBuffersLogcatJSONAcrossReads(t *testing.T) {
	f := NewPTYFormatter(true)

	first := `{"lines":["12-07 05:00:01.123  1  2 I Tag: hel`
	if out := f.Format([]byte(first)); out != nil {
		t.Fatalf("JSON wrapper should be buffered, got %q", out)
	}

	out := string(f.Format([]byte(`lo"],"truncated":false}` + "\n")))
	if !strings.Contains(out, "\x1b[38;2;115;191;105mI\x1b[0m") {
		t.Fatalf("buffered JSON wrapper not shaped: %q", out)
	}
	if strings.Contains(out, `"lines"`) {
		t.Fatalf("wrapper was not unwrapped: %q", out)
	}
}

func TestFormatUnwrapsLogcatJSONWhileTyping(t *testing.T) {
	f := NewPTYFormatter(true)
	f.Typed([]byte("logcat"))
	out := string(f.Format([]byte(`{"lines":["12-07 05:00:01.123  1  2 I Tag: hello"],"truncated":false}` + "\n")))
	if !strings.Contains(out, "\x1b[38;2;115;191;105mI\x1b[0m") {
		t.Fatalf("logcat wrapper should unwrap even while typing: %q", out)
	}
	if strings.Contains(out, `"lines"`) {
		t.Fatalf("wrapper was not unwrapped while typing: %q", out)
	}
}

func TestFormatShapesJSONAfterPromptCarriageReturn(t *testing.T) {
	// An interactive shell ends the echoed command with a bare CR (bracketed-paste
	// off, then column 0). The next line is the command's output and must be shaped,
	// not emitted raw because the previous read happened to end without a newline.
	f := NewPTYFormatter(true)

	if out := f.Format([]byte("\r\n\x1b[?2004l\r")); string(out) != "\r\n\x1b[?2004l\r" {
		t.Fatalf("prompt control bytes should pass through unchanged: %q", out)
	}

	out := string(f.Format([]byte(`{"rootfsReady":true,"rootfsDir":"/data"}` + "\n")))
	if !strings.Contains(out, "38;2") {
		t.Fatalf("JSON after a prompt CR was not shaped: %q", out)
	}
	if !strings.Contains(out, "\r\n  ") {
		t.Fatalf("JSON after a prompt CR was not pretty-printed: %q", out)
	}
}

func TestFormatShapesLogcatWrapperSplitAfterPromptCarriageReturn(t *testing.T) {
	// The real failure: a logcat wrapper arrives in several reads right after a
	// prompt CR, so it is buffered for shaping. It must be shaped when the newline
	// finally arrives, not replayed raw.
	f := NewPTYFormatter(true)
	f.Format([]byte("\r\n\x1b[?2004l\r"))

	record := `{"lines":["12-07 05:00:01.123  1  2 I Tag: hello"],"truncated":false}` + "\n"
	var out strings.Builder
	for i := 0; i < len(record); i += 16 {
		end := i + 16
		if end > len(record) {
			end = len(record)
		}
		out.Write(f.Format([]byte(record[i:end])))
	}

	got := out.String()
	if !strings.Contains(got, "\x1b[38;2;115;191;105mI\x1b[0m") {
		t.Fatalf("logcat wrapper after a prompt CR was not shaped: %q", got)
	}
	if strings.Contains(got, `"lines"`) {
		t.Fatalf("logcat wrapper was replayed raw: %q", got)
	}
}

func TestFormatKeepsANSIContinuationRaw(t *testing.T) {
	// A coloured run split across reads has no CR, so its continuation must stay raw
	// or token colouring would reset the device's own colour mid-line.
	f := NewPTYFormatter(true)
	if out := string(f.Format([]byte("\x1b[32mvalue"))); out != "\x1b[32mvalue" {
		t.Fatalf("ANSI fragment should pass through: %q", out)
	}
	if out := string(f.Format([]byte(" 42\n"))); strings.Contains(out, "38;2") {
		t.Fatalf("continuation of an ANSI line must not be token-coloured: %q", out)
	}
}
