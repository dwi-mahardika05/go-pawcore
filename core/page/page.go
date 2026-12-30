// Package core (page) is the business logic of static pages: editing them (page:manage) and
// serving the published ones to the public. The body is a Tiptap document that is validated
// and rendered to safe HTML here, on every save.
package core

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	"github.com/dwi-mahardika05/go-pawcore/core/blocks"
	"github.com/dwi-mahardika05/go-pawcore/core/page/richtext"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	model "github.com/dwi-mahardika05/go-pawcore/model/page"
	"github.com/dwi-mahardika05/go-pawcore/model/paging"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
	"github.com/google/uuid"
)

const maxDocBytes = 2 << 20 // 2 MiB of Tiptap JSON

// Auditor records security-relevant events. core/user's auditor satisfies it.
type Auditor interface {
	// Record never fails the caller: a failing audit write is logged and swallowed.
	Record(ctx context.Context, actorID, action, entityType, entityID string, meta map[string]any)
}

// Service serves pages on behalf of a caller, enforcing permissions.
type Service struct {
	store Store
	audit Auditor
}

func NewService(store Store, audit Auditor) *Service { return &Service{store: store, audit: audit} }

// record writes an audit entry without the request's cancellation: the change it describes is
// already committed even when the client has hung up.
func (s *Service) record(ctx context.Context, actorID, action, entityType, entityID string, meta map[string]any) {
	s.audit.Record(context.WithoutCancel(ctx), actorID, action, entityType, entityID, meta)
}

// Input is what the editor sends to create or replace a page.
type Input struct {
	Title       string
	Slug        string // empty: derived from the title (create) or kept (update)
	ContentJSON string // a Tiptap "doc"; empty means an empty page
	Status      string // draft (default) or published
	Blocks      string // JSON list of components; empty keeps the current ones on update
	Seo         model.Seo
	Kind        string // page (default) or article; fixed once created
	Excerpt     string
	Cover       string

	Translations string // JSON object, see Translation
}

// ---------------------------------------------------------------- admin

// ListPages needs page:manage. status is "" (all), "draft" or "published". The pages come
// without their content; GetPage returns it.
func (s *Service) ListPages(ctx context.Context, p user.Principal, kind, status string, q paging.Query) (paging.Result[model.Page], error) {
	if err := acl.Require(ctx, p, permPageManage); err != nil {
		return paging.Result[model.Page]{}, err
	}
	if status != "" && !validStatus(status) {
		return paging.Result[model.Page]{}, validate.Invalid("status must be draft or published")
	}
	return s.list(ctx, kind, status, q)
}

func (s *Service) list(ctx context.Context, kind, status string, q paging.Query) (paging.Result[model.Page], error) {
	q = q.Normalize()
	pages, total, err := s.store.ListPages(ctx, kindOrPage(kind), status, q.Limit, q.Offset())
	if err != nil {
		return paging.Result[model.Page]{}, err
	}
	return paging.NewResult(pages, q, total), nil
}

// GetPage needs page:manage and returns the page with its content, whatever its status.
func (s *Service) GetPage(ctx context.Context, p user.Principal, id string) (model.Page, error) {
	if err := acl.Require(ctx, p, permPageManage); err != nil {
		return model.Page{}, err
	}
	return s.store.PageByID(ctx, id)
}

// CreatePage needs page:manage.
func (s *Service) CreatePage(ctx context.Context, p user.Principal, in Input) (model.Page, error) {
	if err := acl.Require(ctx, p, permPageManage); err != nil {
		return model.Page{}, err
	}
	pg, err := build(in)
	if err != nil {
		return model.Page{}, err
	}
	if pg.Slug, err = s.resolveSlug(ctx, pg.Slug, pg.Title, "", ""); err != nil {
		return model.Page{}, err
	}
	pg.ID = uuid.NewString()
	pg, err = s.store.CreatePage(ctx, pg, p.UserID)
	if err != nil {
		return model.Page{}, err
	}
	s.record(ctx, p.UserID, "page.create", "page", pg.ID, map[string]any{"title": pg.Title})
	return pg, nil
}

// UpdatePage needs page:manage. It replaces the page; an empty slug keeps the current one.
func (s *Service) UpdatePage(ctx context.Context, p user.Principal, id string, in Input) (model.Page, error) {
	if err := acl.Require(ctx, p, permPageManage); err != nil {
		return model.Page{}, err
	}
	cur, err := s.store.PageByID(ctx, id)
	if err != nil {
		return model.Page{}, err
	}
	pg, err := build(in)
	if err != nil {
		return model.Page{}, err
	}
	if pg.Slug == "" {
		pg.Slug = cur.Slug
	}
	if pg.Slug, err = s.resolveSlug(ctx, pg.Slug, pg.Title, id, cur.Slug); err != nil {
		return model.Page{}, err
	}
	if in.Blocks == "" && cur.Blocks != "" {
		pg.Blocks = cur.Blocks
	}
	pg.ID = id
	pg.Kind = cur.Kind
	pg, err = s.store.UpdatePage(ctx, pg, p.UserID)
	if err != nil {
		return model.Page{}, err
	}
	s.record(ctx, p.UserID, "page.update", "page", id, map[string]any{"title": pg.Title, "status": pg.Status})
	return pg, nil
}

// DeletePage needs page:manage. The page is soft-deleted.
func (s *Service) DeletePage(ctx context.Context, p user.Principal, id string) error {
	if err := acl.Require(ctx, p, permPageManage); err != nil {
		return err
	}
	if err := s.store.SoftDeletePage(ctx, id, p.UserID); err != nil {
		return err
	}
	s.record(ctx, p.UserID, "page.delete", "page", id, nil)
	return nil
}

// ---------------------------------------------------------------- public

// ListPublicPages returns one page of the published pages (without content).
func (s *Service) ListPublicPages(ctx context.Context, kind string, q paging.Query) (paging.Result[model.Page], error) {
	return s.list(ctx, kind, model.StatusPublished, q)
}

// GetPublicPage returns a published page by slug; a draft is constants.ErrNotFound.
func (s *Service) GetPublicPage(ctx context.Context, slug string) (model.Page, error) {
	return s.store.PublishedPageBySlug(ctx, strings.TrimSpace(slug))
}

// ---------------------------------------------------------------- helpers

func kindOrPage(kind string) string {
	if kind == "article" {
		return kind
	}
	return "page"
}

func validStatus(s string) bool { return s == model.StatusDraft || s == model.StatusPublished }

// build validates the input and renders the document; it does not touch the store.
func build(in Input) (model.Page, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return model.Page{}, validate.Invalid("title is required")
	}
	if err := validate.MaxLen("title", title, 255); err != nil {
		return model.Page{}, err
	}
	if in.Status == "" {
		in.Status = model.StatusDraft
	}
	if !validStatus(in.Status) {
		return model.Page{}, validate.Invalid("status must be draft or published")
	}
	slug, err := explicitSlug(in.Slug)
	if err != nil {
		return model.Page{}, err
	}
	seo, err := checkSeo(in.Seo)
	if err != nil {
		return model.Page{}, err
	}
	doc, html, err := renderDoc(in.ContentJSON)
	if err != nil {
		return model.Page{}, err
	}
	list, err := blocks.Normalize(in.Blocks)
	if err != nil {
		return model.Page{}, err
	}
	excerpt, cover := strings.TrimSpace(in.Excerpt), strings.TrimSpace(in.Cover)
	if err := validate.MaxLen("excerpt", excerpt, 500); err != nil {
		return model.Page{}, err
	}
	if cover != "" && !validate.Link(cover, false, "http", "https") {
		return model.Page{}, validate.Invalid("cover must be a site path or an http(s) address")
	}
	translations, err := buildTranslations(in.Translations)
	if err != nil {
		return model.Page{}, err
	}
	return model.Page{Kind: kindOrPage(in.Kind), Excerpt: excerpt, Cover: cover, Translations: translations, Blocks: list, Title: title, Slug: slug, ContentJSON: doc, ContentHTML: html, Status: in.Status, Seo: seo}, nil
}

// resolveSlug turns the slug the user gave (or "" for none) into one that is free. A given slug
// that is reserved or taken is an error; a slug made from the title gets a "-2", "-3", ...
// suffix instead. currentSlug is the slug the page already has, which stays allowed even if it
// became reserved later.
func (s *Service) resolveSlug(ctx context.Context, slug, title, exceptID, currentSlug string) (string, error) {
	if slug != "" {
		if reservedSlugs[slug] && slug != currentSlug {
			return "", validate.Invalid("this slug is reserved")
		}
		taken, err := s.store.PageSlugExists(ctx, slug, exceptID)
		if err != nil {
			return "", err
		}
		if taken {
			return "", constants.ErrSlugTaken
		}
		return slug, nil
	}
	base := Slugify(title)
	if reservedSlugs[base] {
		base += "-page"
	}
	return uniqueSlug(base, func(c string) (bool, error) { return s.store.PageSlugExists(ctx, c, exceptID) })
}

// checkSeo trims the SEO fields and checks their lengths and links.
func checkSeo(s model.Seo) (model.Seo, error) {
	s.Title, s.Description, s.Keywords = strings.TrimSpace(s.Title), strings.TrimSpace(s.Description), strings.TrimSpace(s.Keywords)
	s.CanonicalURL, s.OGImage = strings.TrimSpace(s.CanonicalURL), strings.TrimSpace(s.OGImage)
	for _, c := range []struct {
		name, v string
		max     int
	}{{"seo title", s.Title, 255}, {"seo description", s.Description, 320}, {"seo keywords", s.Keywords, 500}} {
		if err := validate.MaxLen(c.name, c.v, c.max); err != nil {
			return s, err
		}
	}
	if s.CanonicalURL != "" && (!validate.Link(s.CanonicalURL, false, "http", "https") || strings.HasPrefix(s.CanonicalURL, "/")) {
		return s, validate.Invalid("canonical url must be an http:// or https:// address (max 500 characters)")
	}
	if s.OGImage != "" && !validate.Link(s.OGImage, false, "http", "https") {
		return s, validate.Invalid("og image must be a site path (/x) or an http(s) address (max 500 characters)")
	}
	return s, nil
}

// renderDoc validates a Tiptap document and renders it to HTML. An empty document is an empty page.
func renderDoc(doc string) (string, string, error) {
	if strings.TrimSpace(doc) == "" {
		doc = `{"type":"doc","content":[]}`
	}
	if len(doc) > maxDocBytes {
		return "", "", validate.Invalid("content is too large")
	}
	if !json.Valid([]byte(doc)) {
		return "", "", validate.Invalid("content is not valid JSON")
	}
	res, err := richtext.Render(doc)
	if err != nil {
		return "", "", validate.Invalid(err.Error())
	}
	return doc, res.HTML, nil
}
