package terminalformat

import "strings"

// Hand-written scanners for the terminal formatter.
//
// These replace five regular expressions and encoding/json. Two reasons:
//
//   - The formatter is compiled to WebAssembly for local mode (cmd/ptyfmt-wasm),
//     where `regexp` and `encoding/json` account for most of a multi-megabyte
//     binary. Scanners cost a few hundred lines and a fraction of the size.
//   - The patterns run per line on every output burst, so a single pass over the
//     bytes is cheaper than a regexp match, on the server too.
//
// The behaviour is the patterns' behaviour, byte for byte: the golden fixture in
// testdata/pty_format_golden.json and the formatter tests pin it, so a difference
// here fails a test rather than changing what a terminal shows.

// isSpaceByte matches Go's `\s` in RE2: space, tab, newline, form feed, return.
func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

func isDigitByte(c byte) bool { return c >= '0' && c <= '9' }

func isLogLevelByte(c byte) bool { return strings.IndexByte("VDIWEFAS", c) >= 0 }

// logcatThreadtime matches
// `^(\d{2}-\d{2})\s+(\d{2}:\d{2}:\d{2}\.\d+)\s+(\d+)\s+(\d+)\s+([VDIWEFAS])\s+(.+?)\s*:\s?(.*)$`.
func logcatThreadtime(line string) (date, clock, pid, tid, level, tag, msg string, ok bool) {
	i := 0
	date, i, ok = takeTwo(line, i, isDigitByte)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	if i >= len(line) || line[i] != '-' {
		return "", "", "", "", "", "", "", false
	}
	var tail string
	tail, i, ok = takeTwo(line, i+1, isDigitByte)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	date += "-" + tail

	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	clock, i, ok = takeClock(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	pid, i, ok = takeDigits(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	tid, i, ok = takeDigits(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	if i >= len(line) || !isLogLevelByte(line[i]) {
		return "", "", "", "", "", "", "", false
	}
	level = string(line[i])
	i++
	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}
	tag, msg, ok = splitTagMessage(line, i)
	if !ok {
		return "", "", "", "", "", "", "", false
	}

	return date, clock, pid, tid, level, tag, msg, true
}

// logcatTime matches
// `^(\d{2}:\d{2}:\d{2}\.\d+)\s+(\d+)\s+(\d+)\s+([VDIWEFAS])\s+(.+?)\s*:\s?(.*)$`.
func logcatTime(line string) (clock, pid, tid, level, tag, msg string, ok bool) {
	i := 0
	clock, i, ok = takeClock(line, i)
	if !ok {
		return "", "", "", "", "", "", false
	}
	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", false
	}
	pid, i, ok = takeDigits(line, i)
	if !ok {
		return "", "", "", "", "", "", false
	}
	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", false
	}
	tid, i, ok = takeDigits(line, i)
	if !ok {
		return "", "", "", "", "", "", false
	}
	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", false
	}
	if i >= len(line) || !isLogLevelByte(line[i]) {
		return "", "", "", "", "", "", false
	}
	level = string(line[i])
	i++
	i, ok = skipSpaces(line, i)
	if !ok {
		return "", "", "", "", "", "", false
	}
	tag, msg, ok = splitTagMessage(line, i)
	if !ok {
		return "", "", "", "", "", "", false
	}

	return clock, pid, tid, level, tag, msg, true
}

// logcatBrief matches `^([VDIWEFAS])/([^(]+)\(\s*(\d+)\):\s?(.*)$`.
func logcatBrief(line string) (level, tag, pid, msg string, ok bool) {
	if len(line) < 2 || !isLogLevelByte(line[0]) || line[1] != '/' {
		return "", "", "", "", false
	}
	level = string(line[0])

	open := strings.IndexByte(line[2:], '(')
	if open < 0 {
		return "", "", "", "", false
	}
	tag = line[2 : 2+open]
	if tag == "" {
		return "", "", "", "", false
	}
	i := 2 + open + 1
	for i < len(line) && isSpaceByte(line[i]) {
		i++
	}
	pid, i, ok = takeDigits(line, i)
	if !ok {
		return "", "", "", "", false
	}
	if i >= len(line) || line[i] != ')' {
		return "", "", "", "", false
	}
	i++
	if i >= len(line) || line[i] != ':' {
		return "", "", "", "", false
	}
	i++
	// `\s?` eats exactly one space, not a run.
	if i < len(line) && isSpaceByte(line[i]) {
		i++
	}

	return level, tag, pid, line[i:], true
}

// splitTagMessage implements `(.+?)\s*:\s?(.*)$`: the tag is everything up to the
// first colon, with trailing whitespace trimmed, and one space after the colon is
// consumed.
func splitTagMessage(line string, start int) (tag, msg string, ok bool) {
	for i := start; i < len(line); i++ {
		if line[i] != ':' {
			continue
		}
		tag = strings.TrimRight(line[start:i], " \t\n\f\r")
		if tag == "" {
			return "", "", false
		}
		i++
		if i < len(line) && isSpaceByte(line[i]) {
			i++
		}

		return tag, line[i:], true
	}

	return "", "", false
}

// splitKeyValue matches `^(\s*)([A-Za-z_][A-Za-z0-9_.-]*)(\s*)([:=])(\s*)(.*)$`.
func splitKeyValue(line string) (indent, key, gap, sep, gap2, value string, ok bool) {
	i := 0
	for i < len(line) && isSpaceByte(line[i]) {
		i++
	}
	indent = line[:i]
	if i >= len(line) || !isWordStartByte(line[i]) {
		return "", "", "", "", "", "", false
	}
	keyStart := i
	i++
	for i < len(line) && isKeyByte(line[i]) {
		i++
	}
	key = line[keyStart:i]

	gapStart := i
	for i < len(line) && isSpaceByte(line[i]) {
		i++
	}
	gap = line[gapStart:i]
	if i >= len(line) || (line[i] != ':' && line[i] != '=') {
		return "", "", "", "", "", "", false
	}
	sep = string(line[i])
	i++
	gapStart = i
	for i < len(line) && isSpaceByte(line[i]) {
		i++
	}
	gap2 = line[gapStart:i]

	return indent, key, gap, sep, gap2, line[i:], true
}

// logHead matches
// `^(\s*)(\d{4}-\d{2}-\d{2}[T ][0-9:.+\-Zz]+)?\s*\b(TRACE|DEBUG|INFO|WARN|WARNING|ERROR|FATAL|CRITICAL)\b`
// and returns the matched prefix length so the caller can take the remainder.
func logHead(line string) (indent, stamp, level string, prefix int, ok bool) {
	levels := []string{"TRACE", "DEBUG", "INFO", "WARN", "WARNING", "ERROR", "FATAL", "CRITICAL"}

	i := 0
	for i < len(line) && isSpaceByte(line[i]) {
		i++
	}
	indent = line[:i]

	// The timestamp group is optional and greedy, so it is tried first and dropped
	// if no level follows it — the same backtracking the pattern does.
	if end, ok := takeTimestamp(line, i); ok {
		if matchedIndent, level, prefix, ok := matchLevelAfter(line, i, end, indent, levels); ok {
			return matchedIndent, line[i:end], level, prefix, true
		}
	}
	if matchedIndent, level, prefix, ok := matchLevelAfter(line, i, i, indent, levels); ok {
		return matchedIndent, "", level, prefix, true
	}

	return "", "", "", 0, false
}

func matchLevelAfter(
	line string,
	_, from int,
	indent string,
	levels []string,
) (string, string, int, bool) {
	i := from
	for i < len(line) && isSpaceByte(line[i]) {
		i++
	}
	// `\b` before the level: the preceding byte must not be a word byte.
	if i > 0 && isWordByte(line[i-1]) {
		return "", "", 0, false
	}
	for _, candidate := range levels {
		if !strings.HasPrefix(line[i:], candidate) {
			continue
		}
		end := i + len(candidate)
		// `\b` after the level.
		if end < len(line) && isWordByte(line[end]) {
			continue
		}

		return indent, candidate, end, true
	}

	return "", "", 0, false
}

// takeTimestamp matches `\d{4}-\d{2}-\d{2}[T ][0-9:.+\-Zz]+` at i.
func takeTimestamp(line string, i int) (int, bool) {
	if i+10 > len(line) {
		return 0, false
	}
	for k := 0; k < 4; k++ {
		if !isDigitByte(line[i+k]) {
			return 0, false
		}
	}
	if line[i+4] != '-' {
		return 0, false
	}
	for k := 5; k < 7; k++ {
		if !isDigitByte(line[i+k]) {
			return 0, false
		}
	}
	if line[i+7] != '-' {
		return 0, false
	}
	for k := 8; k < 10; k++ {
		if !isDigitByte(line[i+k]) {
			return 0, false
		}
	}
	if line[i+10] != 'T' && line[i+10] != ' ' {
		return 0, false
	}
	end := i + 11
	start := end
	for end < len(line) && isTimeByte(line[end]) {
		end++
	}
	if end == start {
		return 0, false
	}

	return end, true
}

// isTimeByte matches `[0-9:.+\-Zz]`.
func isTimeByte(c byte) bool {
	return isDigitByte(c) || c == ':' || c == '.' || c == '+' || c == '-' || c == 'Z' || c == 'z'
}

// isSchemeKey matches `(?i)^(https?|file|mailto)$`.
func isSchemeKey(key string) bool {
	switch strings.ToLower(key) {
	case "http", "https", "file", "mailto":
		return true
	}

	return false
}

func isKeyByte(c byte) bool {
	return isWordByte(c) || c == '.' || c == '-'
}

// takeTwo reads exactly two bytes at i, each accepted by test.
func takeTwo(line string, i int, test func(byte) bool) (string, int, bool) {
	if i+2 > len(line) {
		return "", 0, false
	}
	if !test(line[i]) || !test(line[i+1]) {
		return "", 0, false
	}

	return line[i : i+2], i + 2, true
}

// takeDigits reads one or more digits at i.
func takeDigits(line string, i int) (string, int, bool) {
	start := i
	for i < len(line) && isDigitByte(line[i]) {
		i++
	}
	if i == start {
		return "", 0, false
	}

	return line[start:i], i, true
}

// skipSpaces reads at least min whitespace bytes at i and returns the new offset.
func skipSpaces(line string, i int) (int, bool) {
	start := i
	for i < len(line) && isSpaceByte(line[i]) {
		i++
	}
	if i == start {
		return 0, false
	}

	return i, true
}

// takeClock matches `\d{2}:\d{2}:\d{2}\.\d+` at i.
func takeClock(line string, i int) (string, int, bool) {
	start := i
	for _, sep := range []byte{':', ':'} {
		if _, next, ok := takeTwo(line, i, isDigitByte); ok {
			i = next
		} else {
			return "", 0, false
		}
		if i >= len(line) || line[i] != sep {
			return "", 0, false
		}
		i++
	}
	if _, next, ok := takeTwo(line, i, isDigitByte); ok {
		i = next
	} else {
		return "", 0, false
	}
	if i >= len(line) || line[i] != '.' {
		return "", 0, false
	}
	i++
	if _, next, ok := takeDigits(line, i); ok {
		i = next
	} else {
		return "", 0, false
	}

	return line[start:i], i, true
}
