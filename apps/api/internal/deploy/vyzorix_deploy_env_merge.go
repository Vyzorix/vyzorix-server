package deploy

import (
	"sort"
	"strings"
)

// MergeEnvOverrides applies plain env overrides to a rendered vyzorix.v document
// and returns the unsigned result. The caller re-signs it, because changing the
// body invalidates the existing signature.
//
// Overrides are keyed app → key → value. An existing `env KEY=VALUE` line under
// the named app is replaced; a key the app does not yet carry is appended to that
// app's env block. An app the document does not declare is left untouched: an
// override cannot invent an app the deploy did not define.
//
// The merge is deliberately line-based. The format has no list syntax, so an app
// is a depth-3 `app` node and its env lines are the depth-4 `env` children before
// the next depth-3 node. Reading the tree with libv would lose the line layout the
// signature is computed over, and re-rendering the whole document would need the
// full deploy.Config, which this path does not have.
//
//nolint:gocyclo // parses and re-emits the document while preserving comments and ordering.
func MergeEnvOverrides(document string, overrides map[string]map[string]string) (string, error) {
	if len(overrides) == 0 {
		return document, nil
	}

	lines := strings.Split(document, "\n")
	hadTrailingNewline := false
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
		hadTrailingNewline = true
	}

	// The signature must be the last node, so strip it before editing and let the
	// caller's signer append a fresh one.
	stripped := make([]string, 0, len(lines))
	for _, line := range lines {
		if depth, tokens, ok := parseVyzorixLine(line); ok && depth == 1 && tokens[0] == "sig" {
			continue
		}
		stripped = append(stripped, line)
	}
	lines = stripped

	type insertion struct {
		lines []string
		at    int
	}
	var inserts []insertion

	for i := 0; i < len(lines); i++ {
		depth, tokens, ok := parseVyzorixLine(lines[i])
		if !ok || depth != 3 || tokens[0] != "app" || len(tokens) < 2 {
			continue
		}

		want, has := overrides[tokens[1]]
		if !has || len(want) == 0 {
			continue
		}

		// The app's children run until the next node at depth 3 or shallower.
		end := i + 1
		for end < len(lines) {
			if childDepth, _, childOK := parseVyzorixLine(lines[end]); childOK && childDepth <= 3 {
				break
			}
			end++
		}

		applied := map[string]bool{}
		for j := i + 1; j < end; j++ {
			childDepth, childTokens, childOK := parseVyzorixLine(lines[j])
			if !childOK || childDepth != 4 || childTokens[0] != "env" || len(childTokens) < 2 {
				continue
			}
			key, _, found := strings.Cut(childTokens[1], "=")
			if !found {
				continue
			}
			value, replace := want[key]
			if !replace {
				continue
			}
			line, err := renderEnvLine(key, value)
			if err != nil {
				return "", err
			}
			lines[j] = line
			applied[key] = true
		}

		missing := make([]string, 0, len(want))
		for key := range want {
			if !applied[key] {
				missing = append(missing, key)
			}
		}
		if len(missing) == 0 {
			continue
		}

		sort.Strings(missing)
		add := make([]string, 0, len(missing))
		for _, key := range missing {
			line, err := renderEnvLine(key, want[key])
			if err != nil {
				return "", err
			}
			add = append(add, line)
		}
		inserts = append(inserts, insertion{at: end, lines: add})
	}

	// Apply from the back so the earlier insert offsets stay valid.
	for k := len(inserts) - 1; k >= 0; k-- {
		ins := inserts[k]
		lines = append(lines[:ins.at], append(ins.lines, lines[ins.at:]...)...)
	}

	out := strings.Join(lines, "\n")
	if hadTrailingNewline {
		out += "\n"
	}

	return out, nil
}

// renderEnvLine writes one depth-4 env node, quoting the value when the format
// requires it. token rejects a value carrying a quote or newline, so the merge
// fails rather than writing a line that would parse as something else.
func renderEnvLine(key, value string) (string, error) {
	tok, err := token(value)
	if err != nil {
		return "", err
	}

	return "vvvv env " + key + "=" + tok, nil
}

// parseVyzorixLine returns a line's node depth and its tokens (key first). Blank
// lines and comments report ok=false. Leading whitespace is tolerated because the
// format treats indentation as depth.
func parseVyzorixLine(line string) (int, []string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if trimmed == "" || strings.HasPrefix(trimmed, "'") {
		return 0, nil, false
	}

	depth := 0
	for depth < len(trimmed) && trimmed[depth] == 'v' {
		depth++
	}
	if depth == 0 || depth >= len(trimmed) || (trimmed[depth] != ' ' && trimmed[depth] != '\t') {
		return 0, nil, false
	}

	tokens := splitVyzorixTokens(strings.TrimLeft(trimmed[depth:], " \t"))
	if len(tokens) == 0 {
		return 0, nil, false
	}

	return depth, tokens, true
}

// splitVyzorixTokens splits a node body on whitespace, treating a double-quoted
// run as one token. The format forbids an embedded quote or newline, so there is
// no escape sequence to handle.
func splitVyzorixTokens(s string) []string {
	var (
		out     []string
		current strings.Builder
		inQuote bool
	)

	flush := func() {
		if current.Len() > 0 {
			out = append(out, current.String())
			current.Reset()
		}
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			inQuote = !inQuote
		case !inQuote && (c == ' ' || c == '\t'):
			flush()
		default:
			current.WriteByte(c)
		}
	}
	flush()

	return out
}
