package model

import "time"

const (
	StatusDraft     = "draft"
	StatusPublished = "published"
)

// Seo is what search engines and social networks read about a page.
type Seo struct {
	Title        string
	Description  string
	Keywords     string
	CanonicalURL string
	OGImage      string
	NoIndex      bool
}

// Page is a static page of the site ("About us", "Privacy"). Its body is a Tiptap document
// (ContentJSON, what the editor works with) and the HTML core rendered from it (ContentHTML,
// what the landing page shows). The landing page never has to trust client supplied HTML.
type Page struct {
	ID          string
	Title       string
	Slug        string
	ContentJSON string
	ContentHTML string
	Blocks      string // JSON list of components, see core/blocks
	Status      string // draft | published
	Seo         Seo
	Kind        string // page | article
	Excerpt     string
	Cover       string
	PublishedAt *time.Time
	// Translations is a JSON object of language code to translated content.
	Translations string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
