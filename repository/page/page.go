// Package repository (page) is the PostgreSQL implementation of the page module's core.Store.
package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	core "github.com/dwi-mahardika05/go-pawcore/core/page"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/page"
)

// Store covers the pages table.
type Store struct{ x *dbx.Executor }

var _ core.Store = (*Store)(nil)

// NewStore builds the Store on the pools of rw.
func NewStore(rw *dbx.ReaderWriter) *Store { return &Store{x: dbx.NewExecutor(rw)} }

// summaryCols are the columns of a list: everything except the (large) content.
const summaryCols = `id, title, slug, status, seo_title, seo_description, seo_keywords,
	canonical_url, og_image, noindex, created_at, updated_at, kind, excerpt, cover, published_at, translations::text`

// pageCols adds the content. content_json is jsonb, read back as text.
const pageCols = `id, title, slug, status, seo_title, seo_description, seo_keywords,
	canonical_url, og_image, noindex, created_at, updated_at, kind, excerpt, cover, published_at, translations::text, content_json::text, content_html, blocks::text`

func scanSummary(row dbx.Scanner, withContent bool) (model.Page, error) {
	var p model.Page
	dest := []any{&p.ID, &p.Title, &p.Slug, &p.Status, &p.Seo.Title, &p.Seo.Description, &p.Seo.Keywords,
		&p.Seo.CanonicalURL, &p.Seo.OGImage, &p.Seo.NoIndex, &p.CreatedAt, &p.UpdatedAt, &p.Kind, &p.Excerpt, &p.Cover, &p.PublishedAt, &p.Translations}
	if withContent {
		dest = append(dest, &p.ContentJSON, &p.ContentHTML, &p.Blocks)
	}
	err := row.Scan(dest...)
	p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
	return p, mapErr(err)
}

// mapErr turns driver errors into the errors core knows.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return constants.ErrNotFound
	case dbx.IsDuplicate(err):
		return constants.ErrSlugTaken
	}
	return err
}

func (s *Store) ListPages(ctx context.Context, kind, status string, limit, offset int) ([]model.Page, int, error) {
	where, args := ` WHERE deleted_at IS NULL AND kind = ?`, []any{kind}
	if status != "" {
		where += ` AND status = ?`
		args = append(args, status)
	}
	var total int
	if err := s.x.Reader.QueryRowContext(ctx, s.x.Q(`SELECT count(*) FROM pages`+where), args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	out := []model.Page{}
	if offset >= total {
		return out, total, nil
	}
	order := `title, id`
	if kind == "article" {
		order = `published_at DESC NULLS FIRST, created_at DESC, id`
	}
	rows, err := s.x.Reader.QueryContext(ctx,
		s.x.Q(`SELECT `+summaryCols+` FROM pages`+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`), append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanSummary(rows, false)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// PageByID reads from the primary: the editor opens a page right after saving it.
func (s *Store) PageByID(ctx context.Context, id string) (model.Page, error) {
	return scanSummary(s.x.Writer.QueryRowContext(ctx,
		s.x.Q(`SELECT `+pageCols+` FROM pages WHERE id = ? AND deleted_at IS NULL`), id), true)
}

func (s *Store) PublishedPageBySlug(ctx context.Context, slug string) (model.Page, error) {
	return scanSummary(s.x.Reader.QueryRowContext(ctx,
		s.x.Q(`SELECT `+pageCols+` FROM pages WHERE slug = ? AND status = 'published' AND deleted_at IS NULL`), slug), true)
}

func (s *Store) CreatePage(ctx context.Context, p model.Page, actorID string) (model.Page, error) {
	return scanSummary(s.x.Writer.QueryRowContext(ctx, s.x.Q(`INSERT INTO pages
		(id, title, slug, content_json, content_html, status, seo_title, seo_description, seo_keywords,
		 canonical_url, og_image, noindex, created_by, updated_by, blocks, kind, excerpt, cover, translations, published_at)
		VALUES (?, ?, ?, ?::jsonb, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?, ?::jsonb, CASE WHEN ? = 'published' THEN now() END)
		RETURNING `+pageCols),
		p.ID, p.Title, p.Slug, p.ContentJSON, p.ContentHTML, p.Status, p.Seo.Title, p.Seo.Description, p.Seo.Keywords,
		p.Seo.CanonicalURL, p.Seo.OGImage, p.Seo.NoIndex, dbx.Nullable(actorID), dbx.Nullable(actorID), p.Blocks, p.Kind, p.Excerpt, p.Cover, p.Translations, p.Status), true)
}

func (s *Store) UpdatePage(ctx context.Context, p model.Page, actorID string) (model.Page, error) {
	return scanSummary(s.x.Writer.QueryRowContext(ctx, s.x.Q(`UPDATE pages SET
		title = ?, slug = ?, content_json = ?::jsonb, content_html = ?, status = ?, seo_title = ?,
		seo_description = ?, seo_keywords = ?, canonical_url = ?, og_image = ?, noindex = ?, updated_by = ?, blocks = ?::jsonb,
		excerpt = ?, cover = ?, translations = ?::jsonb,
		published_at = CASE WHEN ? = 'published' THEN COALESCE(published_at, now()) ELSE published_at END
		WHERE id = ? AND deleted_at IS NULL
		RETURNING `+pageCols),
		p.Title, p.Slug, p.ContentJSON, p.ContentHTML, p.Status, p.Seo.Title, p.Seo.Description, p.Seo.Keywords,
		p.Seo.CanonicalURL, p.Seo.OGImage, p.Seo.NoIndex, dbx.Nullable(actorID), p.Blocks, p.Excerpt, p.Cover, p.Translations, p.Status, p.ID), true)
}

func (s *Store) SoftDeletePage(ctx context.Context, id, actorID string) error {
	return dbx.Affected(s.x.Writer.ExecContext(ctx,
		s.x.Q(`UPDATE pages SET deleted_at = now(), deleted_by = ? WHERE id = ? AND deleted_at IS NULL`), dbx.Nullable(actorID), id))
}

// PageSlugExists reads from the primary, so a slug taken a moment ago is seen as taken.
func (s *Store) PageSlugExists(ctx context.Context, slug, exceptID string) (bool, error) {
	var ok bool
	err := s.x.Writer.QueryRowContext(ctx,
		s.x.Q(`SELECT EXISTS (SELECT 1 FROM pages WHERE slug = ? AND id <> ? AND deleted_at IS NULL)`), slug, exceptID).Scan(&ok)
	return ok, err
}
