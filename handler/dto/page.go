package dto

import (
	"encoding/json"
	"time"

	core "github.com/dwi-mahardika05/go-pawcore/core/page"
	model "github.com/dwi-mahardika05/go-pawcore/model/page"
)

// SeoDTO is the SEO block of a page, in requests and responses.
type SeoDTO struct {
	Title        string `json:"title"`
	Description  string `json:"description"`
	Keywords     string `json:"keywords"`
	CanonicalURL string `json:"canonical_url"`
	OGImage      string `json:"og_image"`
	NoIndex      bool   `json:"noindex"`
}

func newSeoDTO(s model.Seo) SeoDTO {
	return SeoDTO{Title: s.Title, Description: s.Description, Keywords: s.Keywords, CanonicalURL: s.CanonicalURL, OGImage: s.OGImage, NoIndex: s.NoIndex}
}

func (s SeoDTO) model() model.Seo {
	return model.Seo{Title: s.Title, Description: s.Description, Keywords: s.Keywords, CanonicalURL: s.CanonicalURL, OGImage: s.OGImage, NoIndex: s.NoIndex}
}

// PageRequest creates or replaces a page. content_json is the Tiptap document itself (a JSON
// object, not a string holding JSON).
type PageRequest struct {
	Kind         string          `json:"kind"`
	Excerpt      string          `json:"excerpt"`
	Cover        string          `json:"cover"`
	Translations json.RawMessage `json:"translations"`
	Title        string          `json:"title"`
	Slug         string          `json:"slug"`
	ContentJSON  json.RawMessage `json:"content_json"`
	Status       string          `json:"status"`
	Seo          SeoDTO          `json:"seo"`
	Blocks       json.RawMessage `json:"blocks"`
}

// Input converts the request for core. A missing or null content_json is an empty page.
func (r PageRequest) Input() core.Input {
	content := ""
	if len(r.ContentJSON) > 0 && string(r.ContentJSON) != "null" {
		content = string(r.ContentJSON)
	}
	blocks := ""
	if len(r.Blocks) > 0 && string(r.Blocks) != "null" {
		blocks = string(r.Blocks)
	}
	return core.Input{Kind: r.Kind, Excerpt: r.Excerpt, Cover: r.Cover, Translations: string(r.Translations), Blocks: blocks, Title: r.Title, Slug: r.Slug, ContentJSON: content, Status: r.Status, Seo: r.Seo.model()}
}

// PageResponse is a page for the editor. In a list the content fields are left out.
type PageResponse struct {
	Kind         string          `json:"kind"`
	Excerpt      string          `json:"excerpt"`
	Cover        string          `json:"cover"`
	PublishedAt  *time.Time      `json:"published_at"`
	Translations json.RawMessage `json:"translations,omitempty"`
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Slug         string          `json:"slug"`
	Status       string          `json:"status"`
	Seo          SeoDTO          `json:"seo"`
	ContentJSON  json.RawMessage `json:"content_json,omitempty"`
	ContentHTML  string          `json:"content_html,omitempty"`
	Blocks       json.RawMessage `json:"blocks,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// NewPageResponse is the full page, content included.
func NewPageResponse(p model.Page) PageResponse {
	r := NewPageSummaryResponse(p)
	if p.ContentJSON != "" {
		r.ContentJSON = json.RawMessage(p.ContentJSON)
	}
	r.ContentHTML = p.ContentHTML
	r.Blocks = json.RawMessage(p.Blocks)
	r.Translations = json.RawMessage(p.Translations)
	return r
}

// NewPageSummaryResponse is the page without its content, for lists.
func NewPageSummaryResponse(p model.Page) PageResponse {
	return PageResponse{Kind: p.Kind, Excerpt: p.Excerpt, Cover: p.Cover, PublishedAt: p.PublishedAt, ID: p.ID, Title: p.Title, Slug: p.Slug, Status: p.Status, Seo: newSeoDTO(p.Seo), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

// PublicPageResponse is a published page as the landing page needs it: the rendered HTML, never
// the editor's document, and no internal ids or status.
type PublicPageResponse struct {
	Kind        string          `json:"kind"`
	Excerpt     string          `json:"excerpt"`
	Cover       string          `json:"cover"`
	PublishedAt *time.Time      `json:"published_at"`
	Blocks      json.RawMessage `json:"blocks,omitempty"`
	Title       string          `json:"title"`
	Slug        string          `json:"slug"`
	ContentHTML string          `json:"content_html,omitempty"`
	Seo         SeoDTO          `json:"seo"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func NewPublicPageResponse(p model.Page) PublicPageResponse {
	return PublicPageResponse{Kind: p.Kind, Excerpt: p.Excerpt, Cover: p.Cover, PublishedAt: p.PublishedAt, Blocks: json.RawMessage(p.Blocks), Title: p.Title, Slug: p.Slug, ContentHTML: p.ContentHTML, Seo: newSeoDTO(p.Seo), UpdatedAt: p.UpdatedAt}
}
