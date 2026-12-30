// Package richtext turns a Tiptap (ProseMirror) JSON document into safe HTML and plain text.
//
// Only a fixed set of nodes and marks is rendered, every text and attribute is escaped and URLs
// are restricted to http(s), mailto and site-relative paths. Anything unknown is dropped (its
// text children are kept), so the output can be put on a page without further sanitising.
package richtext

import (
	"encoding/json"
	"errors"
	"html"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

const maxDepth = 32

type node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs"`
	Content []node         `json:"content"`
	Text    string         `json:"text"`
	Marks   []mark         `json:"marks"`
}

type mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs"`
}

// Result is the rendered form of a document.
type Result struct {
	HTML  string
	Text  string
	Words int
	// Lead is the text of the first non-empty paragraph; it makes a better automatic excerpt
	// than the start of the full text, which usually begins with a heading.
	Lead string
}

// Render parses doc and renders it. An empty string is an empty document.
func Render(doc string) (Result, error) {
	if strings.TrimSpace(doc) == "" {
		return Result{}, nil
	}
	var root node
	if err := json.Unmarshal([]byte(doc), &root); err != nil {
		return Result{}, errors.New("content is not valid JSON")
	}
	if root.Type != "doc" {
		return Result{}, errors.New(`content must be a Tiptap "doc" node`)
	}
	var h, t strings.Builder
	lead := ""
	for _, c := range root.Content {
		before := t.Len()
		renderNode(&h, &t, c, 0)
		if lead == "" && c.Type == "paragraph" {
			lead = strings.Join(strings.Fields(t.String()[before:]), " ")
		}
	}
	text := strings.Join(strings.Fields(t.String()), " ")
	return Result{HTML: h.String(), Text: text, Words: len(strings.FieldsFunc(text, unicode.IsSpace)), Lead: lead}, nil
}

func renderChildren(h, t *strings.Builder, n node, depth int) {
	for _, c := range n.Content {
		renderNode(h, t, c, depth+1)
	}
}

func renderNode(h, t *strings.Builder, n node, depth int) {
	if depth > maxDepth {
		return
	}
	switch n.Type {
	case "text":
		renderText(h, t, n)
	case "paragraph":
		h.WriteString("<p" + alignAttr(n) + ">")
		renderChildren(h, t, n, depth)
		h.WriteString("</p>")
		t.WriteString("\n")
	case "heading":
		lvl := intAttr(n.Attrs, "level", 2)
		if lvl < 2 {
			lvl = 2 // the page title is the only h1
		}
		if lvl > 6 {
			lvl = 6
		}
		tag := "h" + strconv.Itoa(lvl)
		h.WriteString("<" + tag + alignAttr(n) + ">")
		renderChildren(h, t, n, depth)
		h.WriteString("</" + tag + ">")
		t.WriteString("\n")
	case "bulletList":
		h.WriteString("<ul>")
		renderChildren(h, t, n, depth)
		h.WriteString("</ul>")
	case "orderedList":
		start := intAttr(n.Attrs, "start", 1)
		if start != 1 && start > 0 {
			h.WriteString(`<ol start="` + strconv.Itoa(start) + `">`)
		} else {
			h.WriteString("<ol>")
		}
		renderChildren(h, t, n, depth)
		h.WriteString("</ol>")
	case "listItem":
		h.WriteString("<li>")
		renderChildren(h, t, n, depth)
		h.WriteString("</li>")
		t.WriteString("\n")
	case "blockquote":
		h.WriteString("<blockquote>")
		renderChildren(h, t, n, depth)
		h.WriteString("</blockquote>")
	case "codeBlock":
		cls := ""
		if lang, _ := n.Attrs["language"].(string); lang != "" && safeToken(lang) {
			cls = ` class="language-` + lang + `"`
		}
		h.WriteString("<pre><code" + cls + ">")
		for _, c := range n.Content {
			if c.Type == "text" {
				h.WriteString(html.EscapeString(c.Text))
				t.WriteString(c.Text)
			}
		}
		h.WriteString("</code></pre>")
		t.WriteString("\n")
	case "horizontalRule":
		h.WriteString("<hr>")
	case "hardBreak":
		h.WriteString("<br>")
		t.WriteString("\n")
	case "image":
		src, _ := n.Attrs["src"].(string)
		if !safeURL(src, false) {
			return
		}
		alt, _ := n.Attrs["alt"].(string)
		title, _ := n.Attrs["title"].(string)
		h.WriteString(`<img src="` + html.EscapeString(src) + `" alt="` + html.EscapeString(alt) + `" loading="lazy" decoding="async"`)
		if title != "" {
			h.WriteString(` title="` + html.EscapeString(title) + `"`)
		}
		h.WriteString(">")
	case "table":
		h.WriteString("<table><tbody>")
		renderChildren(h, t, n, depth)
		h.WriteString("</tbody></table>")
	case "tableRow":
		h.WriteString("<tr>")
		renderChildren(h, t, n, depth)
		h.WriteString("</tr>")
	case "tableCell", "tableHeader":
		tag := "td"
		if n.Type == "tableHeader" {
			tag = "th"
		}
		h.WriteString("<" + tag + ">")
		renderChildren(h, t, n, depth)
		h.WriteString("</" + tag + ">")
		t.WriteString(" ")
	default:
		// Unknown node: drop the wrapper but keep what it contains.
		renderChildren(h, t, n, depth)
	}
}

func renderText(h, t *strings.Builder, n node) {
	t.WriteString(n.Text)
	var open, closing []string
	for _, m := range n.Marks {
		switch m.Type {
		case "bold":
			open, closing = append(open, "<strong>"), append([]string{"</strong>"}, closing...)
		case "italic":
			open, closing = append(open, "<em>"), append([]string{"</em>"}, closing...)
		case "strike":
			open, closing = append(open, "<s>"), append([]string{"</s>"}, closing...)
		case "underline":
			open, closing = append(open, "<u>"), append([]string{"</u>"}, closing...)
		case "code":
			open, closing = append(open, "<code>"), append([]string{"</code>"}, closing...)
		case "link":
			href, _ := m.Attrs["href"].(string)
			if !safeURL(href, true) {
				continue
			}
			tag := `<a href="` + html.EscapeString(href) + `"`
			if strings.HasPrefix(href, "http") {
				tag += ` target="_blank" rel="noopener noreferrer"`
			}
			open, closing = append(open, tag+">"), append([]string{"</a>"}, closing...)
		}
	}
	for _, o := range open {
		h.WriteString(o)
	}
	h.WriteString(html.EscapeString(n.Text))
	for _, c := range closing {
		h.WriteString(c)
	}
}

func alignAttr(n node) string {
	switch a, _ := n.Attrs["textAlign"].(string); a {
	case "left", "center", "right", "justify":
		return ` style="text-align:` + a + `"`
	}
	return ""
}

func intAttr(a map[string]any, key string, def int) int {
	if f, ok := a[key].(float64); ok {
		return int(f)
	}
	return def
}

func safeToken(s string) bool {
	if len(s) > 30 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '+' || r == '#') {
			return false
		}
	}
	return true
}

// safeURL allows http(s), site-relative paths and (for links) mailto/tel.
func safeURL(raw string, link bool) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return false
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto", "tel":
		return link
	}
	return false
}
