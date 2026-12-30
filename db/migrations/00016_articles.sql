-- +goose Up
-- Articles are pages of kind 'article', so they share the editor, blocks, SEO and languages.
ALTER TABLE pages
    ADD COLUMN IF NOT EXISTS kind         TEXT  NOT NULL DEFAULT 'page' CHECK (kind IN ('page', 'article')),
    ADD COLUMN IF NOT EXISTS excerpt      TEXT  NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS cover        TEXT  NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS published_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS translations JSONB NOT NULL DEFAULT '{}';

-- Copy the articles of the former plugin. Its table is left untouched as a backup.
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('artikel_articles') IS NULL THEN
        RETURN;
    END IF;
    INSERT INTO pages (id, title, slug, content_json, content_html, status, seo_title, seo_description,
        seo_keywords, canonical_url, og_image, noindex, blocks, kind, excerpt, cover, published_at, created_at, updated_at)
    SELECT gen_random_uuid(), a.title,
        CASE WHEN EXISTS (SELECT 1 FROM pages p WHERE p.slug = a.slug AND p.deleted_at IS NULL)
             THEN a.slug || '-artikel' ELSE a.slug END,
        jsonb_build_object('type', 'doc', 'content', COALESCE((
            SELECT jsonb_agg(node ORDER BY s.n, c.n)
            FROM jsonb_array_elements(a.sections) WITH ORDINALITY s(v, n),
                 jsonb_array_elements(COALESCE(s.v -> 'doc' -> 'content', '[]')) WITH ORDINALITY c(node, n)
            WHERE s.v ->> 'type' = 'content'), '[]')),
        '', a.status, a.meta_title, a.meta_description, '', '', '', a.noindex,
        COALESCE((SELECT jsonb_agg(v ORDER BY n) FROM jsonb_array_elements(a.sections) WITH ORDINALITY x(v, n)
                  WHERE v ->> 'type' <> 'content'), '[]'),
        'article', a.excerpt, a.cover, a.published_at, a.created_at, a.updated_at
    FROM artikel_articles a;
END $$;
-- +goose StatementEnd

-- +goose Down
DELETE FROM pages WHERE kind = 'article';
ALTER TABLE pages DROP COLUMN kind, DROP COLUMN excerpt, DROP COLUMN cover, DROP COLUMN published_at, DROP COLUMN translations;
