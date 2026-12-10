package legal

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Admin-uploaded legal documents are rendered on the public site. The HTML is
// sanitised on the way in so a compromised or careless upload cannot introduce
// scripts, event handlers or external active content.

var allowedTags = map[atom.Atom]struct{}{
	atom.H1: {}, atom.H2: {}, atom.H3: {}, atom.H4: {}, atom.H5: {}, atom.H6: {},
	atom.P: {}, atom.Br: {}, atom.Hr: {}, atom.Blockquote: {},
	atom.Ul: {}, atom.Ol: {}, atom.Li: {},
	atom.Strong: {}, atom.B: {}, atom.Em: {}, atom.I: {}, atom.U: {}, atom.S: {},
	atom.Del: {}, atom.Ins: {}, atom.Small: {}, atom.Mark: {}, atom.Sub: {}, atom.Sup: {},
	atom.A: {}, atom.Code: {}, atom.Pre: {},
	atom.Table: {}, atom.Thead: {}, atom.Tbody: {}, atom.Tfoot: {}, atom.Tr: {},
	atom.Th: {}, atom.Td: {}, atom.Caption: {}, atom.Colgroup: {}, atom.Col: {},
	atom.Dl: {}, atom.Dt: {}, atom.Dd: {},
	atom.Span: {}, atom.Div: {}, atom.Section: {}, atom.Article: {},
	atom.Header: {}, atom.Footer: {}, atom.Figure: {}, atom.Figcaption: {},
	atom.Img: {},
}

var droppedTags = map[atom.Atom]struct{}{
	atom.Script: {}, atom.Style: {}, atom.Iframe: {}, atom.Object: {}, atom.Embed: {},
	atom.Form: {}, atom.Input: {}, atom.Button: {}, atom.Select: {}, atom.Option: {},
	atom.Textarea: {}, atom.Link: {}, atom.Meta: {}, atom.Base: {}, atom.Svg: {},
	atom.Math: {}, atom.Video: {}, atom.Audio: {}, atom.Canvas: {}, atom.Source: {},
	atom.Track: {}, atom.Picture: {}, atom.Template: {}, atom.Noscript: {},
}

var blockTags = map[atom.Atom]struct{}{
	atom.H1: {}, atom.H2: {}, atom.H3: {}, atom.H4: {}, atom.H5: {}, atom.H6: {},
	atom.P: {}, atom.Blockquote: {}, atom.Ul: {}, atom.Ol: {},
	atom.Pre: {}, atom.Table: {}, atom.Thead: {}, atom.Tbody: {}, atom.Tfoot: {},
	atom.Tr: {}, atom.Th: {}, atom.Td: {}, atom.Caption: {}, atom.Dl: {}, atom.Dt: {},
	atom.Dd: {}, atom.Div: {}, atom.Section: {}, atom.Article: {}, atom.Header: {},
	atom.Footer: {}, atom.Figure: {}, atom.Figcaption: {}, atom.Hr: {},
}

// SanitizeHTML returns the safe subset of an HTML fragment. Unknown elements are
// unwrapped, active elements are dropped with their contents, and every
// attribute outside the allowlist is removed.
func SanitizeHTML(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}

	context := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(input), context)
	if err != nil {
		return html.EscapeString(input)
	}

	wrapper := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	for _, node := range nodes {
		wrapper.AppendChild(node)
	}
	sanitizeChildren(wrapper)

	var out strings.Builder
	for child := wrapper.FirstChild; child != nil; child = child.NextSibling {
		_ = html.Render(&out, child)
	}

	return strings.TrimSpace(out.String())
}

func sanitizeChildren(parent *html.Node) {
	for child := parent.FirstChild; child != nil; {
		next := child.NextSibling
		switch child.Type {
		default:
		case html.CommentNode, html.DoctypeNode:
			parent.RemoveChild(child)
		case html.ElementNode:
			if _, drop := droppedTags[child.DataAtom]; drop {
				parent.RemoveChild(child)
			} else if _, allowed := allowedTags[child.DataAtom]; !allowed {
				sanitizeChildren(child)
				for grandchild := child.FirstChild; grandchild != nil; {
					nextGrandchild := grandchild.NextSibling
					child.RemoveChild(grandchild)
					parent.InsertBefore(grandchild, child)
					grandchild = nextGrandchild
				}
				parent.RemoveChild(child)
			} else {
				sanitizeAttributes(child)
				sanitizeChildren(child)
			}
		}
		child = next
	}
}

func sanitizeAttributes(node *html.Node) {
	attrs := node.Attr[:0]
	for _, attr := range node.Attr {
		key := strings.ToLower(strings.TrimSpace(attr.Key))
		if key == "" || strings.HasPrefix(key, "on") || key == "style" || key == "srcdoc" {
			continue
		}

		switch key {
		case "class", "id", "title", "alt", "width", "height", "colspan", "rowspan":
			attrs = append(attrs, attr)
		case "href":
			if safeLink(attr.Val) {
				attrs = append(attrs, attr)
			}
		case "src":
			if node.DataAtom == atom.Img && safeImage(attr.Val) {
				attrs = append(attrs, attr)
			}
		}
	}
	node.Attr = attrs

	if node.DataAtom == atom.A && hasAttribute(node, "href") && !hasAttribute(node, "rel") {
		node.Attr = append(node.Attr, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
	}
}

func hasAttribute(node *html.Node, key string) bool {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) {
			return true
		}
	}

	return false
}

func safeLink(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))

	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "tel:") ||
		strings.HasPrefix(lower, "/") ||
		strings.HasPrefix(lower, "#")
}

func safeImage(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))

	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "/")
}

// PlainTextFromHTML is the canonical text of a document, used for the consent
// content hash and as a fallback for clients that do not render HTML.
func PlainTextFromHTML(input string) string {
	context := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(input), context)
	if err != nil {
		return strings.TrimSpace(html.EscapeString(input))
	}

	var raw strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		switch node.Type {
		case html.TextNode:
			raw.WriteString(node.Data)
		case html.ElementNode:
			if node.DataAtom == atom.Br {
				raw.WriteString("\n")
			}
			if node.DataAtom == atom.Li {
				raw.WriteString("\n• ")
			}
			if _, block := blockTags[node.DataAtom]; block {
				raw.WriteString("\n")
			}
		default:
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}

		if node.Type == html.ElementNode {
			if _, block := blockTags[node.DataAtom]; block {
				raw.WriteString("\n")
			}
		}
	}
	for _, node := range nodes {
		walk(node)
	}

	lines := strings.Split(raw.String(), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			out = append(out, line)
		}
	}

	return strings.Join(out, "\n")
}
