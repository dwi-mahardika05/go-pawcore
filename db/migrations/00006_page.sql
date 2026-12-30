-- +goose Up
-- Page module: static pages whose body is a Tiptap document (content_json) plus the HTML core
-- rendered from it (content_html).
CREATE TABLE pages (
    id              VARCHAR(36)  PRIMARY KEY,
    title           VARCHAR(255) NOT NULL,
    slug            VARCHAR(255) NOT NULL,
    content_json    JSONB        NOT NULL DEFAULT '{"type":"doc","content":[]}',
    content_html    TEXT         NOT NULL DEFAULT '',
    status          VARCHAR(20)  NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    seo_title       VARCHAR(255) NOT NULL DEFAULT '',
    seo_description VARCHAR(320) NOT NULL DEFAULT '',
    seo_keywords    VARCHAR(500) NOT NULL DEFAULT '',
    canonical_url   VARCHAR(500) NOT NULL DEFAULT '',
    og_image        VARCHAR(500) NOT NULL DEFAULT '',
    noindex         BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ,
    created_by      VARCHAR(36),
    updated_by      VARCHAR(36),
    deleted_by      VARCHAR(36)
);
CREATE UNIQUE INDEX ux_pages_slug_active ON pages (slug) WHERE deleted_at IS NULL;
CREATE INDEX ix_pages_status_title ON pages (status, title) WHERE deleted_at IS NULL;

CREATE TRIGGER trg_pages_updated_at BEFORE UPDATE ON pages FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO pages (id, title, slug, content_json, content_html, status, seo_title, seo_description) VALUES
    ('00000000-0000-4000-8000-000000012001', 'Tentang Kami', 'tentang-kami',
     '{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Halaman ini bisa diubah dari panel admin."}]}]}',
     '<p>Halaman ini bisa diubah dari panel admin.</p>', 'published', 'Tentang Kami', 'Kenali kami lebih dekat.')
ON CONFLICT DO NOTHING;

INSERT INTO permissions (id, code, resource, action, description) VALUES
    ('00000000-0000-4000-8000-000000001009', 'page:manage', 'page', 'manage', 'Create, edit, publish and delete pages')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-4000-8000-000000001101', id FROM permissions WHERE deleted_at IS NULL
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM permissions WHERE id = '00000000-0000-4000-8000-000000001009';
DROP TABLE IF EXISTS pages;
