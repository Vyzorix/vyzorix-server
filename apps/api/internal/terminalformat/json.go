package terminalformat

import "strings"

// Hand-written JSON helpers for the terminal formatter.
//
// `encoding/json` is replaced here for the same reason the regular expressions
// were: the formatter is compiled to WebAssembly for local mode, and the json
// package's reflection machinery is most of the binary. What the formatter needs
// is narrow — is this line valid JSON, print it indented, and read the device's
// `{"lines":[...]}` logcat wrapper — so it is written out rather than pulled in.
//
// indentJSON reproduces encoding/json.Indent with a two-space indent exactly:
// every token is copied verbatim, a newline and indentation are inserted at each
// structural point, and a single space follows a colon. The golden fixture pins
// the output byte for byte.

// indentJSON indents one compact JSON value. It reports false for anything that
// is not exactly one valid JSON value, which is what json.Valid did before.
func indentJSON(src string) (string, bool) {
	p := &jsonPrinter{src: src}
	p.skipSpace()
	if !p.value(0) {
		return "", false
	}
	p.skipSpace()
	if p.i != len(p.src) {
		return "", false
	}

	return p.out.String(), true
}

type jsonPrinter struct {
	src string
	out strings.Builder
	i   int
}

func (p *jsonPrinter) skipSpace() {
	for p.i < len(p.src) && isSpaceByte(p.src[p.i]) {
		p.i++
	}
}

func (p *jsonPrinter) value(depth int) bool {
	if p.i >= len(p.src) {
		return false
	}

	switch p.src[p.i] {
	case '{':
		return p.object(depth)
	case '[':
		return p.array(depth)
	case '"':
		return p.str()
	case 't':
		return p.literal("true")
	case 'f':
		return p.literal("false")
	case 'n':
		return p.literal("null")
	default:
		return p.number()
	}
}

func (p *jsonPrinter) object(depth int) bool {
	p.out.WriteByte('{')
	p.i++
	p.skipSpace()
	if p.i < len(p.src) && p.src[p.i] == '}' {
		p.out.WriteByte('}')
		p.i++

		return true
	}

	for {
		p.newline(depth + 1)
		p.skipSpace()
		if p.i >= len(p.src) || p.src[p.i] != '"' || !p.str() {
			return false
		}
		p.skipSpace()
		if p.i >= len(p.src) || p.src[p.i] != ':' {
			return false
		}
		p.i++
		p.out.WriteString(": ")
		p.skipSpace()
		if !p.value(depth + 1) {
			return false
		}
		p.skipSpace()
		if p.i >= len(p.src) {
			return false
		}

		switch p.src[p.i] {
		case ',':
			p.i++
			p.out.WriteByte(',')
		case '}':
			p.i++
			p.newline(depth)
			p.out.WriteByte('}')

			return true
		default:
			return false
		}
	}
}

func (p *jsonPrinter) array(depth int) bool {
	p.out.WriteByte('[')
	p.i++
	p.skipSpace()
	if p.i < len(p.src) && p.src[p.i] == ']' {
		p.out.WriteByte(']')
		p.i++

		return true
	}

	for {
		p.newline(depth + 1)
		p.skipSpace()
		if !p.value(depth + 1) {
			return false
		}
		p.skipSpace()
		if p.i >= len(p.src) {
			return false
		}

		switch p.src[p.i] {
		case ',':
			p.i++
			p.out.WriteByte(',')
		case ']':
			p.i++
			p.newline(depth)
			p.out.WriteByte(']')

			return true
		default:
			return false
		}
	}
}

func (p *jsonPrinter) newline(depth int) {
	p.out.WriteByte('\n')
	for i := 0; i < depth; i++ {
		p.out.WriteString("  ")
	}
}

func (p *jsonPrinter) str() bool {
	start := p.i
	p.i++
	for p.i < len(p.src) {
		c := p.src[p.i]
		switch {
		case c == '"':
			p.i++
			p.out.WriteString(p.src[start:p.i])

			return true
		case c == '\\':
			p.i++
			if p.i >= len(p.src) {
				return false
			}
			switch p.src[p.i] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				p.i++
			case 'u':
				if p.i+4 >= len(p.src) {
					return false
				}
				for k := 1; k <= 4; k++ {
					if !isHexDigit(p.src[p.i+k]) {
						return false
					}
				}
				p.i += 5
			default:
				return false
			}
		case c < 0x20:
			return false
		default:
			p.i++
		}
	}

	return false
}

//nolint:gocyclo // implements the JSON number grammar branch by branch.
func (p *jsonPrinter) number() bool {
	start := p.i
	if p.i < len(p.src) && p.src[p.i] == '-' {
		p.i++
	}
	if p.i >= len(p.src) || !isDigitByte(p.src[p.i]) {
		return false
	}
	if p.src[p.i] == '0' {
		p.i++
	} else {
		for p.i < len(p.src) && isDigitByte(p.src[p.i]) {
			p.i++
		}
	}
	if p.i < len(p.src) && p.src[p.i] == '.' {
		p.i++
		digits := p.i
		for p.i < len(p.src) && isDigitByte(p.src[p.i]) {
			p.i++
		}
		if p.i == digits {
			return false
		}
	}
	if p.i < len(p.src) && (p.src[p.i] == 'e' || p.src[p.i] == 'E') {
		p.i++
		if p.i < len(p.src) && (p.src[p.i] == '+' || p.src[p.i] == '-') {
			p.i++
		}
		digits := p.i
		for p.i < len(p.src) && isDigitByte(p.src[p.i]) {
			p.i++
		}
		if p.i == digits {
			return false
		}
	}
	if p.i == start {
		return false
	}
	p.out.WriteString(p.src[start:p.i])

	return true
}

func (p *jsonPrinter) literal(word string) bool {
	if !strings.HasPrefix(p.src[p.i:], word) {
		return false
	}
	p.i += len(word)
	p.out.WriteString(word)

	return true
}

func isHexDigit(c byte) bool {
	return isDigitByte(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// decodeLinesWrapper reads the device's logcat wrapper,
// `{"lines":["…"],"truncated":false}`, which is rendered as one record per entry
// instead of a single horizontal JSON blob.
//
// ok is false when the value is not an object carrying a "lines" array of
// strings, which is exactly when json.Unmarshal into the wrapper struct failed or
// left Lines nil.
//
//nolint:gocyclo // unwraps several wrapper shapes; the branches are the specification.
func decodeLinesWrapper(src string) (lines []string, truncated bool, ok bool) {
	p := &jsonPrinter{src: src}
	p.skipSpace()
	if p.i >= len(p.src) || p.src[p.i] != '{' {
		return nil, false, false
	}
	p.i++
	p.skipSpace()
	hasLines := false

	if p.i < len(p.src) && p.src[p.i] == '}' {
		return nil, false, false
	}

	for {
		p.skipSpace()
		if p.i >= len(p.src) || p.src[p.i] != '"' {
			return nil, false, false
		}
		keyStart := p.i
		if !p.str() {
			return nil, false, false
		}
		key, ok := jsonUnquote(src[keyStart:p.i])
		if !ok {
			return nil, false, false
		}
		p.skipSpace()
		if p.i >= len(p.src) || p.src[p.i] != ':' {
			return nil, false, false
		}
		p.i++
		p.skipSpace()

		switch key {
		case "lines":
			decoded, ok := p.stringArray()
			if !ok {
				return nil, false, false
			}
			lines = decoded
			hasLines = true
		case "truncated":
			value, ok := p.boolean()
			if !ok {
				return nil, false, false
			}
			truncated = value
		default:
			if !p.skipValue() {
				return nil, false, false
			}
		}

		p.skipSpace()
		if p.i >= len(p.src) {
			return nil, false, false
		}
		switch p.src[p.i] {
		case ',':
			p.i++
		case '}':
			p.i++
			p.skipSpace()
			if p.i != len(p.src) || !hasLines {
				return nil, false, false
			}

			return lines, truncated, true
		default:
			return nil, false, false
		}
	}
}

func (p *jsonPrinter) stringArray() ([]string, bool) {
	if p.i >= len(p.src) || p.src[p.i] != '[' {
		return nil, false
	}
	p.i++
	p.skipSpace()

	out := []string{}
	if p.i < len(p.src) && p.src[p.i] == ']' {
		p.i++

		return out, true
	}

	for {
		p.skipSpace()
		if p.i >= len(p.src) || p.src[p.i] != '"' {
			return nil, false
		}
		start := p.i
		if !p.str() {
			return nil, false
		}
		value, ok := jsonUnquote(p.src[start:p.i])
		if !ok {
			return nil, false
		}
		out = append(out, value)

		p.skipSpace()
		if p.i >= len(p.src) {
			return nil, false
		}
		switch p.src[p.i] {
		case ',':
			p.i++
		case ']':
			p.i++

			return out, true
		default:
			return nil, false
		}
	}
}

func (p *jsonPrinter) boolean() (bool, bool) {
	switch {
	case strings.HasPrefix(p.src[p.i:], "true"):
		p.i += 4

		return true, true
	case strings.HasPrefix(p.src[p.i:], "false"):
		p.i += 5

		return false, true
	}

	return false, false
}

// skipValue consumes one value of any shape, for an unknown wrapper field.
func (p *jsonPrinter) skipValue() bool {
	if p.i >= len(p.src) {
		return false
	}
	switch p.src[p.i] {
	case '{', '[':
		depth := 0
		inString := false
		for p.i < len(p.src) {
			c := p.src[p.i]
			if inString {
				if c == '\\' {
					p.i += 2
					continue
				}
				if c == '"' {
					inString = false
				}
				p.i++
				continue
			}
			switch c {
			case '"':
				inString = true
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					p.i++

					return true
				}
			}
			p.i++
		}

		return false
	default:
		start := p.i
		for p.i < len(p.src) && !isSpaceByte(p.src[p.i]) && p.src[p.i] != ',' && p.src[p.i] != '}' {
			p.i++
		}

		return p.i > start
	}
}

// jsonUnquote decodes one `"…"` token, including the escapes json.Unmarshal
// accepts. Invalid escapes are refused rather than guessed at.
//
//nolint:gocyclo // escape decoder with one branch per escape form.
func jsonUnquote(token string) (string, bool) {
	if len(token) < 2 || token[0] != '"' || token[len(token)-1] != '"' {
		return "", false
	}
	body := token[1 : len(token)-1]
	if !strings.ContainsRune(body, '\\') {
		return body, true
	}

	var out strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c != '\\' {
			out.WriteByte(c)
			continue
		}
		i++
		if i >= len(body) {
			return "", false
		}
		switch body[i] {
		case '"':
			out.WriteByte('"')
		case '\\':
			out.WriteByte('\\')
		case '/':
			out.WriteByte('/')
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'u':
			if i+4 >= len(body) {
				return "", false
			}
			r, ok := hexQuad(body[i+1 : i+5])
			if !ok {
				return "", false
			}
			i += 4
			// A surrogate pair is two \u escapes; decode the low half when it follows.
			if r >= 0xD800 && r <= 0xDBFF && i+6 < len(body) && body[i+1] == '\\' && body[i+2] == 'u' {
				low, ok := hexQuad(body[i+3 : i+7])
				if ok && low >= 0xDC00 && low <= 0xDFFF {
					r = 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
					i += 6
				}
			}
			out.WriteRune(rune(r))
		default:
			return "", false
		}
	}

	return out.String(), true
}

func hexQuad(s string) (int, bool) {
	if len(s) != 4 {
		return 0, false
	}
	value := 0
	for i := 0; i < 4; i++ {
		c := s[i]
		switch {
		case isDigitByte(c):
			value = value*16 + int(c-'0')
		case c >= 'a' && c <= 'f':
			value = value*16 + int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			value = value*16 + int(c-'A') + 10
		default:
			return 0, false
		}
	}

	return value, true
}
