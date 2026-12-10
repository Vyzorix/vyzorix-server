package terminalformat

import (
	"bytes"
	"strings"
	"sync"
)

// Terminal display formatting.
//
// The browser terminal used to shape every output chunk in JavaScript on the
// main thread: regex-matching logcat records, JSON.parse/stringify-ing JSON
// lines and tokenising each line for syntax colour. On a large burst that work
// blocks requestAnimationFrame and freezes xterm.js. This file moves it to the
// server, where a []byte stream can be transformed without touching the UI
// thread; the browser now receives bytes it can write straight to xterm.
//
// The shaping is deliberately conservative. Anything carrying an ANSI escape or
// a mid-line carriage return (colours, prompts, progress bars, full-screen
// apps) is passed through untouched, and only complete plain lines are shaped.
// A per-line byte cap stops a single multi-megabyte line (a minified JSON blob
// or a base64 dump) from making xterm compute millions of columns.
const (
	// defaultPTYMaxLineLen caps one displayed line. Past this xterm has to wrap
	// across an unreasonable width and can stall on a single long line.
	defaultPTYMaxLineLen = 4096
	// defaultPTYMaxJSONIn bounds the JSON a line may carry to be parsed.
	defaultPTYMaxJSONIn = 256 << 10
	// defaultPTYMaxJSONOut bounds the pretty-printed result.
	defaultPTYMaxJSONOut = 60 << 10
	// MaxFramePayload is the PTY frame payload bound this package is written
	// against. The hub's MaxPTYPayload must equal it (a hub test asserts that), so
	// a formatted payload always fits one frame once the session header is added.
	MaxFramePayload = 64 << 10
	// ptyFormatOutLimit keeps a formatted payload comfortably below the frame
	// maximum.
	ptyFormatOutLimit = MaxFramePayload - 256
)

const ptyTruncatedMarker = " ... [TRUNCATED]"

// SGR colour codes. The logcat palette matches the browser formatter this
// replaces so the console looks the same; the highlight palette is used for the
// token colouring.
const (
	sgrReset   = "\x1b[0m"
	sgrDim     = "\x1b[38;2;128;128;136m"
	sgrTag     = "\x1b[38;2;110;168;254m"
	sgrVerbose = "\x1b[38;2;128;128;136m"
	sgrDebug   = "\x1b[38;2;110;168;254m"
	sgrInfo    = "\x1b[38;2;115;191;105m"
	sgrWarn    = "\x1b[38;2;242;204;96m"
	sgrError   = "\x1b[38;2;251;113;133m"

	sgrKeyword = "\x1b[38;2;249;117;131m"
	sgrString  = "\x1b[38;2;133;232;157m"
	sgrNumber  = "\x1b[38;2;242;204;96m"
	sgrComment = "\x1b[38;2;128;128;136m"
	sgrKey     = "\x1b[38;2;110;168;254m"
	sgrPath    = "\x1b[38;2;137;221;255m"
	sgrFlag    = "\x1b[38;2;242;204;96m"
)

var ptyKeywords = map[string]struct{}{
	"abstract": {}, "and": {}, "as": {}, "async": {}, "await": {}, "bool": {}, "break": {},
	"case": {}, "catch": {}, "chan": {}, "char": {}, "class": {}, "const": {}, "continue": {},
	"def": {}, "defer": {}, "do": {}, "double": {}, "elif": {}, "else": {}, "enum": {},
	"except": {}, "export": {}, "extends": {}, "false": {}, "final": {}, "finally": {},
	"float": {}, "fn": {}, "for": {}, "from": {}, "func": {}, "go": {}, "if": {}, "impl": {},
	"implements": {}, "import": {}, "in": {}, "int": {}, "interface": {}, "is": {},
	"lambda": {}, "let": {}, "long": {}, "map": {}, "match": {}, "mod": {}, "new": {},
	"nil": {}, "None": {}, "not": {}, "null": {}, "or": {}, "package": {}, "private": {},
	"protected": {}, "public": {}, "range": {}, "return": {}, "select": {}, "self": {},
	"short": {}, "static": {}, "struct": {}, "switch": {}, "throw": {}, "throws": {},
	"true": {}, "True": {}, "False": {}, "try": {}, "type": {}, "use": {}, "var": {},
	"void": {}, "while": {}, "with": {}, "yield": {},
}

// PTYFormatter shapes one terminal session's output. It is stateful because a
// line can span reads: the current line's length is tracked so an overlong line
// is truncated once rather than per chunk. It is safe for concurrent use; the
// device read pump formats while the user read pump reports keystrokes.
type PTYFormatter struct {
	partial    []byte
	lineLen    int
	maxLineLen int
	maxJSONIn  int
	maxJSONOut int
	outLimit   int
	mu         sync.Mutex
	highlight  bool
	typing     bool
	midLine    bool
	dropping   bool
}

// NewPTYFormatter creates a formatter. highlight selects the shaped view (logcat
// colours, pretty JSON, token colours); when false the output is passed through
// almost verbatim, matching the console's "syntax highlighting off" mode.
func NewPTYFormatter(highlight bool) *PTYFormatter {
	return &PTYFormatter{
		highlight:  highlight,
		maxLineLen: defaultPTYMaxLineLen,
		maxJSONIn:  defaultPTYMaxJSONIn,
		maxJSONOut: defaultPTYMaxJSONOut,
		outLimit:   ptyFormatOutLimit,
	}
}

// SetHighlight turns shaping on or off for subsequent output.
func (f *PTYFormatter) SetHighlight(on bool) {
	f.mu.Lock()
	f.highlight = on
	f.mu.Unlock()
}

// Typed records that the user typed input. While a line is being typed the
// shell echoes it back; shaping that echo (especially pretty-printing a command
// that happens to look like JSON) would mangle the line, so formatting is held
// off until the command is submitted.
func (f *PTYFormatter) Typed(input []byte) {
	f.mu.Lock()
	f.typing = !bytes.ContainsAny(input, "\r\n")
	f.mu.Unlock()
}

// Reset clears the per-line state. It is called when a session is (re)opened so
// a reattach starts from a clean line boundary.
func (f *PTYFormatter) Reset() {
	f.mu.Lock()
	f.lineLen = 0
	f.midLine = false
	f.dropping = false
	f.typing = false
	f.partial = nil
	f.mu.Unlock()
}

// Flush emits a structured record whose newline never arrived, so a stalled
// line is not held forever. It returns nil when nothing is pending.
func (f *PTYFormatter) Flush() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.partial) == 0 {
		return nil
	}

	out := make([]byte, len(f.partial))
	copy(out, f.partial)
	f.partial = nil
	f.midLine = true

	return capOutput(out, f.outLimit)
}

// Format transforms one device payload into display bytes. It always returns at
// most a frame-sized result; an empty result means every byte was buffered (a
// structured record awaiting its newline) or dropped (the tail of a truncated
// line), so the caller should return the flow-control credit.
func (f *PTYFormatter) Format(data []byte) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()

	data = stripNUL(data)
	if len(f.partial) > 0 {
		data = append(f.partial, data...)
		f.partial = nil
	}
	if len(data) == 0 {
		return nil
	}

	// Highlighting is always on. The console no longer exposes an off switch,
	// and a stale client that sends highlight=false must not turn shaping off.
	highlight := true
	shape := !f.typing

	var out bytes.Buffer

	// A truncated line from a previous chunk: drop until its newline, then
	// terminate the line so the terminal does not stay on a swallowed line.
	if f.dropping {
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			return nil
		}
		out.WriteString("\r\n")
		f.dropping = false
		f.lineLen = 0
		f.midLine = false
		data = data[idx+1:]
		if len(data) == 0 {
			return capOutput(out.Bytes(), f.outLimit)
		}
	}

	// A previous chunk ended mid-line. This chunk's first newline ends that
	// line, so emit it raw: a plain line split across reads must not be
	// reclassified halfway through.
	if f.midLine {
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			f.handleTrailing(&out, data, shape)
			return capOutput(out.Bytes(), f.outLimit)
		}
		out.Write(data[:idx+1])
		f.midLine = false
		f.lineLen = 0
		data = data[idx+1:]
		if len(data) == 0 {
			return capOutput(out.Bytes(), f.outLimit)
		}
	}

	// Split the remainder into complete lines and a trailing partial.
	var lines []ptyLine
	rest := data
	for {
		idx := bytes.IndexByte(rest, '\n')
		if idx < 0 {
			break
		}
		body := rest[:idx]
		term := "\n"
		for len(body) > 0 && body[len(body)-1] == '\r' {
			body = body[:len(body)-1]
			term = "\r\n"
		}
		lines = append(lines, ptyLine{body: body, term: term})
		rest = rest[idx+1:]
	}

	if len(lines) > 0 {
		out.Write(f.processLines(lines, highlight, shape))
	}
	if len(rest) > 0 {
		f.handleTrailing(&out, rest, shape)
	}

	return capOutput(out.Bytes(), f.outLimit)
}

// ptyLine is one complete input line (without its terminator).
type ptyLine struct {
	term string
	body []byte
}

// ptyPrepared is one line after classification, before runs are aligned.
type ptyPrepared struct {
	text   string
	term   string
	indent string
	key    string
	sep    string
	val    string
	kv     bool
}

// processLines shapes a batch of complete lines and aligns key/value runs.
//
//nolint:gocyclo // line-oriented shaping of terminal output with one branch per record shape.
func (f *PTYFormatter) processLines(lines []ptyLine, highlight, shape bool) []byte {
	prepared := make([]ptyPrepared, len(lines))

	for i, line := range lines {
		body := line.body
		// Empty lines and lines carrying ANSI or a mid-line CR pass through.
		if !highlight || len(body) == 0 || bytes.IndexByte(body, '\x1b') >= 0 || bytes.IndexByte(body, '\r') >= 0 {
			prepared[i] = ptyPrepared{text: string(body), term: line.term}
			continue
		}
		text := string(body)
		if shape {
			if shaped, ok := f.formatLogcat(text); ok {
				prepared[i] = ptyPrepared{text: shaped, term: formattedTerm(line.term)}
				continue
			}
		}
		// The device logcat wrapper is output, not the echoed command, so unwrap
		// it even while the user is typing.
		if shape || strings.HasPrefix(text, `{"lines"`) {
			if pretty, ok := f.formatJSON(text); ok {
				prepared[i] = ptyPrepared{text: pretty, term: formattedTerm(line.term)}
				continue
			}
		}
		if len(body) > f.maxLineLen {
			prepared[i] = ptyPrepared{
				text: string(body[:runeSafeCut(body, f.maxLineLen)]) + ptyTruncatedMarker,
				term: formattedTerm(line.term),
			}
			continue
		}
		if shape {
			if indent, key, _, sep, _, value, ok := splitKeyValue(text); ok && len(key) <= 40 && !isSchemeKey(key) {
				prepared[i] = ptyPrepared{
					text:   text,
					term:   formattedTerm(line.term),
					kv:     true,
					indent: indent,
					key:    key,
					sep:    sep,
					val:    value,
				}
				continue
			}
		}
		// Token colouring is SGR-only, so it is safe even while the user is typing.
		prepared[i] = ptyPrepared{text: f.highlightLine(text), term: formattedTerm(line.term)}
	}

	// Align runs of two or more key/value lines on the separator.
	for i := 0; i < len(prepared); {
		if !prepared[i].kv {
			i++
			continue
		}
		j := i
		width := 0
		for j < len(prepared) && prepared[j].kv {
			if len(prepared[j].key) > width {
				width = len(prepared[j].key)
			}
			j++
		}
		if j-i >= 2 {
			for k := i; k < j; k++ {
				p := prepared[k]
				aligned := p.indent + p.key + strings.Repeat(" ", width-len(p.key)) + " " + p.sep
				if p.val != "" {
					aligned += " " + p.val
				}
				prepared[k].text = f.highlightLine(aligned)
			}
		} else {
			prepared[i].text = f.highlightLine(prepared[i].text)
		}
		i = j
	}

	var b strings.Builder
	for _, p := range prepared {
		b.WriteString(p.text)
		b.WriteString(p.term)
	}
	return []byte(b.String())
}

// handleTrailing handles the incomplete line at the end of a chunk. A record
// that looks structured is held until its newline arrives so it is shaped as a
// whole; anything else is emitted raw immediately (a prompt must not wait).
func (f *PTYFormatter) handleTrailing(out *bytes.Buffer, rest []byte, format bool) {
	if len(rest) == 0 {
		return
	}
	// Continue a buffered structured/JSON line across reads. The CLI's logcat
	// wrapper is one JSON object spanning several 4 KiB reads, so it must be
	// held until its newline, not emitted (and truncated) piecemeal.
	if format && len(f.partial) > 0 {
		if len(f.partial)+len(rest) <= f.maxJSONIn {
			f.partial = append(f.partial, rest...)

			return
		}
		out.Write(f.partial)
		f.partial = nil
		f.lineLen = 0
		f.dropping = true

		return
	}
	// Start buffering a JSON object/array.
	if format && (rest[0] == '{' || rest[0] == '[') && len(rest) <= f.maxJSONIn {
		f.partial = append(f.partial[:0], rest...)

		return
	}
	// Interactive content passes through immediately. A carriage return moves the
	// cursor back to column 0, so it ends the current line: whatever follows (a
	// prompt redraw, or the next command's output) starts a fresh line and may be
	// shaped. A bare escape with no CR leaves the cursor mid-line — a coloured run
	// split across reads — so its remainder must stay raw.
	if bytes.IndexByte(rest, '\r') >= 0 {
		out.Write(rest)
		f.midLine = false
		f.lineLen = 0

		return
	}
	if bytes.IndexByte(rest, '\x1b') >= 0 {
		out.Write(rest)
		f.midLine = true
		f.lineLen = 0

		return
	}
	if format && len(rest) <= f.maxLineLen && startsStructuredRecord(rest) {
		f.partial = append(f.partial[:0], rest...)

		return
	}
	f.emitRawCapped(out, rest)
	f.midLine = !f.dropping
}

// emitRawCapped writes plain bytes, truncating a line that exceeds the cap.
func (f *PTYFormatter) emitRawCapped(out *bytes.Buffer, data []byte) {
	remaining := f.maxLineLen - f.lineLen
	if remaining <= 0 {
		f.dropping = true
		return
	}
	if len(data) > remaining {
		out.Write(data[:runeSafeCut(data, remaining)])
		out.WriteString(ptyTruncatedMarker)
		f.lineLen = f.maxLineLen
		f.dropping = true
		return
	}
	out.Write(data)
	f.lineLen += len(data)
}

// formatLogcat shapes a complete logcat record, returning false when the line
// is not one.
func (f *PTYFormatter) formatLogcat(line string) (string, bool) {
	if !looksLikeLogcat(line) {
		return "", false
	}
	if date, clock, pid, tid, level, tag, msg, ok := logcatThreadtime(line); ok {
		return sgrDim + date + " " + clock + sgrReset +
			" " + levelColor(level) + level + sgrReset +
			" " + sgrTag + strings.TrimSpace(tag) + sgrReset +
			sgrDim + "(" + pid + "/" + tid + ")" + sgrReset +
			" " + msg, true
	}
	if clock, pid, tid, level, tag, msg, ok := logcatTime(line); ok {
		return sgrDim + clock + sgrReset +
			" " + levelColor(level) + level + sgrReset +
			" " + sgrTag + strings.TrimSpace(tag) + sgrReset +
			sgrDim + "(" + pid + "/" + tid + ")" + sgrReset +
			" " + msg, true
	}
	if level, tag, pid, msg, ok := logcatBrief(line); ok {
		return levelColor(level) + level + sgrReset +
			" " + sgrTag + strings.TrimSpace(tag) + sgrReset +
			sgrDim + "(" + pid + ")" + sgrReset +
			" " + msg, true
	}

	return "", false
}

// formatJSON pretty-prints a JSON object/array line, returning false when the
// line is not compact JSON or would expand past the cap.
func (f *PTYFormatter) formatJSON(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 2 || len(trimmed) > f.maxJSONIn {
		return "", false
	}
	if trimmed[0] != '{' && trimmed[0] != '[' {
		return "", false
	}

	// A device logcat wrapper: {"lines":["...","..."],"truncated":false}. Render
	// each entry as a logcat record instead of one giant horizontal JSON blob.
	if wrapperLines, truncated, ok := decodeLinesWrapper(trimmed); ok {
		var b strings.Builder
		for i, entry := range wrapperLines {
			if i > 0 {
				b.WriteString("\r\n")
			}
			if shaped, ok := f.formatLogcat(entry); ok {
				b.WriteString(shaped)
			} else {
				b.WriteString(f.highlightLine(entry))
			}
			if b.Len() > f.maxJSONOut {
				b.WriteString("\r\n... [output truncated]")

				break
			}
		}
		if truncated && b.Len() <= f.maxJSONOut {
			b.WriteString("\r\n... [output truncated by the device]")
		}

		return b.String(), true
	}

	indented, ok := indentJSON(trimmed)
	if !ok {
		return "", false
	}
	if len(indented) > f.maxJSONOut {
		return "", false
	}

	return f.highlightMultiline(indented), true
}

// highlightMultiline colours each line of a pretty-printed JSON block.
func (f *PTYFormatter) highlightMultiline(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = f.highlightLine(line)
	}
	return strings.Join(lines, "\r\n")
}

// highlightLine recolours one plain line, preserving its text exactly.
func (f *PTYFormatter) highlightLine(line string) string {
	if !worthHighlighting(line) {
		return line
	}
	if indent, timestamp, level, prefix, ok := logHead(line); ok {
		rest := line[prefix:]
		stamp := ""
		if timestamp != "" {
			stamp = sgrDim + timestamp + sgrReset + " "
		}

		return indent + stamp + highlightLevelColor(level) + level + sgrReset + f.highlightTokens(rest)
	}
	if indent, key, gap, sep, gap2, value, ok := splitKeyValue(line); ok && !isSchemeKey(key) {
		return indent + sgrKey + key + sgrReset + gap + sep + f.highlightTokens(gap2+value)
	}

	return f.highlightTokens(line)
}

// highlightTokens colours strings, comments, numbers and keywords. It is a
// hand-written scanner rather than a regexp: this runs for every line of a
// burst, and a single pass over the bytes is cheaper than the backtracking the
// equivalent pattern would invite.
//
//nolint:gocyclo // tokenizer with one branch per token class; splitting it would hide the grammar.
func (f *PTYFormatter) highlightTokens(line string) string {
	var out strings.Builder
	i := 0
	for i < len(line) {
		c := line[i]
		if c == '"' || c == '\'' || c == '`' {
			if end, ok := scanQuoted(line, i); ok {
				token := line[i:end]
				if isKeyPosition(line[end:]) {
					out.WriteString(sgrKey)
				} else {
					out.WriteString(sgrString)
				}
				out.WriteString(token)
				out.WriteString(sgrReset)
				i = end
				continue
			}
			out.WriteByte(c)
			i++
			continue
		}
		if strings.HasPrefix(line[i:], "http://") || strings.HasPrefix(line[i:], "https://") {
			end := i
			for end < len(line) && line[end] != ' ' && line[end] != '\t' {
				end++
			}
			out.WriteString(sgrPath)
			out.WriteString(line[i:end])
			out.WriteString(sgrReset)
			i = end
			continue
		}
		if c == '/' && (i == 0 || !isWordByte(line[i-1])) && i+1 < len(line) && line[i+1] != '/' && isPathByte(line[i+1]) {
			end := i + 1
			for end < len(line) && isPathByte(line[end]) {
				end++
			}
			out.WriteString(sgrPath)
			out.WriteString(line[i:end])
			out.WriteString(sgrReset)
			i = end
			continue
		}
		if c == '#' || (c == '/' && i+1 < len(line) && line[i+1] == '/') {
			out.WriteString(sgrComment)
			out.WriteString(line[i:])
			out.WriteString(sgrReset)
			return out.String()
		}
		if c == '-' && (i == 0 || !isWordByte(line[i-1])) && i+1 < len(line) &&
			(line[i+1] == '-' || isWordStartByte(line[i+1])) {
			end := i + 1
			if line[end] == '-' {
				end++
			}
			for end < len(line) && (isWordByte(line[end]) || line[end] == '-') {
				end++
			}
			out.WriteString(sgrFlag)
			out.WriteString(line[i:end])
			out.WriteString(sgrReset)
			i = end
			continue
		}
		if end, ok := scanNumber(line, i); ok {
			out.WriteString(sgrNumber)
			out.WriteString(line[i:end])
			out.WriteString(sgrReset)
			i = end
			continue
		}
		if end, ok := scanWord(line, i); ok {
			word := line[i:end]
			switch {
			case isKeywordWord(word):
				out.WriteString(sgrKeyword)
				out.WriteString(word)
				out.WriteString(sgrReset)
			case logLevelColour(word) != "":
				out.WriteString(logLevelColour(word))
				out.WriteString(word)
				out.WriteString(sgrReset)
			case isHexWord(word):
				out.WriteString(sgrNumber)
				out.WriteString(word)
				out.WriteString(sgrReset)
			default:
				out.WriteString(word)
			}
			i = end
			continue
		}
		out.WriteByte(c)
		i++
	}
	return out.String()
}

// scanQuoted returns the index just past a quoted token starting at start.
func scanQuoted(s string, start int) (int, bool) {
	quote := s[start]
	for i := start + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case quote:
			return i + 1, true
		}
	}
	return 0, false
}

// isKeyPosition reports whether the text after a quoted token is `:`, the JSON
// object-key shape.
func isKeyPosition(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n', '\f':
			continue
		case ':':
			return true
		default:
			return false
		}
	}
	return false
}

// scanNumber matches `-?\d+(\.\d+)?` on word boundaries.
func scanNumber(s string, start int) (int, bool) {
	if !isBoundary(s, start) {
		return 0, false
	}
	i := start
	if s[i] == '-' {
		i++
		if i >= len(s) || !isDigit(s[i]) {
			return 0, false
		}
	} else if !isDigit(s[i]) {
		return 0, false
	}
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	if i+1 < len(s) && s[i] == '.' && isDigit(s[i+1]) {
		i++
		for i < len(s) && isDigit(s[i]) {
			i++
		}
	}
	if i < len(s) && isWordByte(s[i]) {
		return 0, false
	}
	return i, true
}

// scanWord matches an identifier on a word boundary.
func scanWord(s string, start int) (int, bool) {
	if !isWordStartByte(s[start]) || !isBoundary(s, start) {
		return 0, false
	}
	i := start + 1
	for i < len(s) && isWordByte(s[i]) {
		i++
	}
	return i, true
}

func isBoundary(s string, i int) bool {
	if i == 0 {
		return true
	}
	return isWordByte(s[i-1]) != isWordByte(s[i])
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isWordByte(c byte) bool {
	return c == '_' || isDigit(c) || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func isKeywordWord(word string) bool {
	_, ok := ptyKeywords[word]

	return ok
}

func logLevelColour(word string) string {
	switch word {
	case "ERROR", "FATAL", "CRITICAL":
		return sgrError
	case "WARN", "WARNING":
		return sgrWarn
	case "INFO":
		return sgrInfo
	case "DEBUG", "TRACE":
		return sgrDim
	default:
		return ""
	}
}

func isHexWord(word string) bool {
	if len(word) < 8 {
		return false
	}
	for i := 0; i < len(word); i++ {
		c := word[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}

	return true
}

func isPathByte(c byte) bool {
	return isWordByte(c) || c == '.' || c == '/' || c == '-' || c == '~'
}

func isWordStartByte(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

// startsStructuredRecord reports whether a partial line begins like a logcat
// record, so its tail can be held until the newline rather than emitted raw and
// then formatted in two halves.
//
//nolint:gocyclo // format sniffing across several record shapes, kept together so the order is visible.
func startsStructuredRecord(text []byte) bool {
	i := 0
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	value := text[i:]
	if len(value) == 0 {
		return false
	}
	if len(value) > 12 && isDigit(value[0]) && isDigit(value[1]) && isDigit(value[3]) && isDigit(value[4]) &&
		value[2] == '-' && value[5] == ' ' {
		return true
	}
	if len(value) > 10 && isDigit(value[0]) && isDigit(value[1]) && isDigit(value[3]) && isDigit(value[4]) &&
		value[2] == ':' && value[5] == ':' {
		return true
	}
	return len(value) > 3 && value[1] == '/' && strings.IndexByte("VDIWEFAS", value[0]) >= 0
}

// looksLikeLogcat is a cheap prefix test that avoids running the regexes on
// every ordinary line.
func looksLikeLogcat(line string) bool {
	if len(line) > 20 && isDigit(line[0]) && isDigit(line[1]) && isDigit(line[3]) && isDigit(line[4]) &&
		line[2] == '-' && line[5] == ' ' {
		return true
	}
	if len(line) > 12 && isDigit(line[0]) && isDigit(line[1]) && isDigit(line[3]) && isDigit(line[4]) &&
		line[2] == ':' && line[5] == ':' {
		return true
	}
	return len(line) > 4 && line[1] == '/' && strings.IndexByte("VDIWEFAS", line[0]) >= 0
}

func worthHighlighting(line string) bool {
	for i := 0; i < len(line); i++ {
		c := line[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			return true
		}
	}
	return false
}

func levelColor(level string) string {
	switch level {
	case "E", "F", "A":
		return sgrError
	case "W":
		return sgrWarn
	case "I":
		return sgrInfo
	case "D":
		return sgrDebug
	default:
		return sgrVerbose
	}
}

func highlightLevelColor(level string) string {
	switch level {
	case "ERROR", "FATAL", "CRITICAL":
		return sgrError
	case "WARN", "WARNING":
		return sgrWarn
	case "INFO":
		return sgrInfo
	default:
		return sgrDim
	}
}

// formattedTerm upgrades a bare LF to CRLF for lines we rebuild, so a formatted
// line never leaves the cursor in a stair-stepped column.
func formattedTerm(term string) string {
	if term == "\n" {
		return "\r\n"
	}
	return term
}

// stripNUL drops null bytes, the usual filler in a binary-ish dump.
func stripNUL(data []byte) []byte {
	if bytes.IndexByte(data, 0) < 0 {
		return data
	}
	out := make([]byte, 0, len(data))
	for _, b := range data {
		if b != 0 {
			out = append(out, b)
		}
	}
	return out
}

// runeSafeCut backs a byte offset off a UTF-8 continuation byte so a truncated
// line does not end mid-rune.
func runeSafeCut(b []byte, cut int) int {
	if cut > len(b) {
		cut = len(b)
	}
	for cut > 0 && cut < len(b) && b[cut]&0xC0 == 0x80 {
		cut--
	}
	return cut
}

// capOutput is the last-resort bound on a formatted payload.
func capOutput(b []byte, limit int) []byte {
	if len(b) <= limit {
		return b
	}
	cut := runeSafeCut(b, limit)
	out := make([]byte, 0, cut+len(ptyTruncatedMarker))
	out = append(out, b[:cut]...)
	out = append(out, ptyTruncatedMarker...)
	return out
}
