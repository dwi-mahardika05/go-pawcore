package richtext

import (
	"strings"
	"testing"
)

func TestRenderEscapesAndWhitelists(t *testing.T) {
	doc := `{"type":"doc","content":[
	 {"type":"heading","attrs":{"level":1},"content":[{"type":"text","text":"Judul <b>"}]},
	 {"type":"paragraph","content":[
	   {"type":"text","text":"Halo ","marks":[{"type":"bold"}]},
	   {"type":"text","text":"klik","marks":[{"type":"link","attrs":{"href":"javascript:alert(1)"}}]},
	   {"type":"text","text":"aman","marks":[{"type":"link","attrs":{"href":"https://example.com/a?b=1&c=2"}}]}]},
	 {"type":"image","attrs":{"src":"javascript:alert(1)"}},
	 {"type":"image","attrs":{"src":"https://cdn.example.com/a.jpg","alt":"x\"y"}},
	 {"type":"script","content":[{"type":"text","text":"<script>alert(1)</script>"}]}
	]}`
	r, err := Render(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script", "javascript:", "<b>", "<h1"} {
		if strings.Contains(r.HTML, bad) {
			t.Fatalf("output contains %q: %s", bad, r.HTML)
		}
	}
	for _, want := range []string{"<h2>Judul &lt;b&gt;</h2>", "<strong>Halo </strong>", `href="https://example.com/a?b=1&amp;c=2"`, `alt="x&#34;y"`} {
		if !strings.Contains(r.HTML, want) {
			t.Fatalf("missing %q in %s", want, r.HTML)
		}
	}
	if r.Words == 0 {
		t.Fatal("expected words")
	}
}

func TestLeadIsFirstParagraph(t *testing.T) {
	r, err := Render(`{"type":"doc","content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Judul"}]},
	 {"type":"paragraph","content":[{"type":"text","text":"Paragraf pertama."}]},{"type":"paragraph","content":[{"type":"text","text":"Kedua."}]}]}`)
	if err != nil || r.Lead != "Paragraf pertama." {
		t.Fatalf("lead=%q err=%v", r.Lead, err)
	}
}

func TestRenderRejectsNonDoc(t *testing.T) {
	if _, err := Render(`{"type":"paragraph"}`); err == nil {
		t.Fatal("expected error")
	}
	if _, err := Render(`nope`); err == nil {
		t.Fatal("expected error")
	}
	if r, err := Render(""); err != nil || r.HTML != "" {
		t.Fatal("empty doc should be fine")
	}
}
