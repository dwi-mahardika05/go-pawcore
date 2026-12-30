package core

import (
	"encoding/json"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/core/blocks"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	model "github.com/dwi-mahardika05/go-pawcore/model/page"
)

// Translation is the content of a page in one language. An empty field falls back to the
// page's main content.
type Translation struct {
	Title          string          `json:"title,omitempty"`
	Excerpt        string          `json:"excerpt,omitempty"`
	ContentJSON    json.RawMessage `json:"content_json,omitempty"`
	ContentHTML    string          `json:"content_html,omitempty"`
	Blocks         json.RawMessage `json:"blocks,omitempty"`
	SeoTitle       string          `json:"seo_title,omitempty"`
	SeoDescription string          `json:"seo_description,omitempty"`
}

// buildTranslations validates every language and renders its HTML, so that HTML sent by
// a client is never stored.
func buildTranslations(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "{}", nil
	}
	var all map[string]Translation
	if len(raw) > 4*maxDocBytes || json.Unmarshal([]byte(raw), &all) != nil {
		return "", validate.Invalid("translations are invalid or too large")
	}
	for code, t := range all {
		if len(code) > 6 {
			return "", validate.Invalid("unknown language")
		}
		if err := validate.MaxLen("title", t.Title, 255); err != nil {
			return "", err
		}
		t.ContentHTML = ""
		if len(t.ContentJSON) > 0 && string(t.ContentJSON) != "null" {
			_, html, err := renderDoc(string(t.ContentJSON))
			if err != nil {
				return "", err
			}
			t.ContentHTML = html
		}
		if len(t.Blocks) > 0 && string(t.Blocks) != "null" {
			list, err := blocks.Normalize(string(t.Blocks))
			if err != nil {
				return "", err
			}
			t.Blocks = json.RawMessage(list)
		}
		all[code] = t
	}
	out, err := json.Marshal(all)
	return string(out), err
}

// Localize returns the page in the given language, keeping the main content where a
// translation is missing.
func Localize(p model.Page, code string) model.Page {
	// articles copied from the former plugin have a document but no rendered HTML yet
	if p.ContentHTML == "" && p.ContentJSON != "" {
		if _, html, err := renderDoc(p.ContentJSON); err == nil {
			p.ContentHTML = html
		}
	}
	var all map[string]Translation
	if code == "" || json.Unmarshal([]byte(p.Translations), &all) != nil {
		return p
	}
	t := all[code]
	set := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	set(&p.Title, t.Title)
	set(&p.Excerpt, t.Excerpt)
	set(&p.ContentHTML, t.ContentHTML)
	set(&p.Seo.Title, t.SeoTitle)
	set(&p.Seo.Description, t.SeoDescription)
	if len(t.Blocks) > 0 && string(t.Blocks) != "[]" {
		p.Blocks = string(t.Blocks)
	}
	return p
}
