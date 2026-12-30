-- +goose Up
-- Site module: settings, navigation menus and the contact form inbox. Uses the conventions of
-- 00001_init.sql (set_updated_at trigger, soft delete on contact_messages, audit_logs shared).

-- Site settings. The set of keys is fixed by this migration; the administrator only changes values.
CREATE TABLE settings (
    key         VARCHAR(100) PRIMARY KEY,
    value       TEXT         NOT NULL DEFAULT '',
    group_name  VARCHAR(50)  NOT NULL,
    label       VARCHAR(150) NOT NULL,
    input_type  VARCHAR(20)  NOT NULL DEFAULT 'text' CHECK (input_type IN ('text', 'textarea', 'image', 'url', 'email')),
    is_public   BOOLEAN      NOT NULL DEFAULT TRUE,
    sort_order  INTEGER      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by  VARCHAR(36)
);

-- Navigation. Replaced as a whole per location, so rows are removed for real.
CREATE TABLE menu_items (
    id           VARCHAR(36)  PRIMARY KEY,
    location     VARCHAR(20)  NOT NULL CHECK (location IN ('header', 'footer')),
    parent_id    VARCHAR(36)  REFERENCES menu_items (id) ON DELETE CASCADE,
    label        VARCHAR(100) NOT NULL,
    url          VARCHAR(500) NOT NULL,
    open_new_tab BOOLEAN      NOT NULL DEFAULT FALSE,
    is_active    BOOLEAN      NOT NULL DEFAULT TRUE,
    sort_order   INTEGER      NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by   VARCHAR(36)
);
CREATE INDEX ix_menu_items_location ON menu_items (location, sort_order);

CREATE TABLE contact_messages (
    id         VARCHAR(36)  PRIMARY KEY,
    name       VARCHAR(120) NOT NULL,
    email      VARCHAR(255) NOT NULL,
    subject    VARCHAR(200) NOT NULL DEFAULT '',
    message    TEXT         NOT NULL,
    ip         VARCHAR(45)  NOT NULL DEFAULT '',
    user_agent VARCHAR(300) NOT NULL DEFAULT '',
    is_read    BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(36)
);
CREATE INDEX ix_contact_messages_created ON contact_messages (created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX ix_contact_messages_unread ON contact_messages (is_read) WHERE deleted_at IS NULL;
CREATE INDEX ix_contact_messages_ip ON contact_messages (ip, created_at);

CREATE TRIGGER trg_settings_updated_at         BEFORE UPDATE ON settings         FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_menu_items_updated_at       BEFORE UPDATE ON menu_items       FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_contact_messages_updated_at BEFORE UPDATE ON contact_messages FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Seed. hero_cta_url is typed 'url' so it is checked as a link when edited.
INSERT INTO settings (key, value, group_name, label, input_type, is_public, sort_order) VALUES
    ('site_name',                'Go CMS',                     'general', 'Nama situs',               'text',     TRUE, 10),
    ('tagline',                  'Konten yang cepat dan rapi', 'general', 'Tagline',                  'text',     TRUE, 20),
    ('logo',                     '',                           'general', 'Logo',                     'image',    TRUE, 30),
    ('favicon',                  '',                           'general', 'Favicon',                  'image',    TRUE, 40),
    ('footer_text',              '',                           'general', 'Teks footer',              'text',     TRUE, 50),
    ('site_description',         'Situs resmi kami.',          'seo',     'Deskripsi situs (meta)',   'textarea', TRUE, 10),
    ('default_og_image',         '',                           'seo',     'Gambar share bawaan (OG)', 'image',    TRUE, 20),
    ('google_site_verification', '',                           'seo',     'Google Search Console (kode verifikasi)', 'text', TRUE, 30),
    ('contact_email',            '',                           'contact', 'Email',                    'email',    TRUE, 10),
    ('contact_phone',            '',                           'contact', 'Telepon',                  'text',     TRUE, 20),
    ('contact_address',          '',                           'contact', 'Alamat',                   'textarea', TRUE, 30),
    ('social_facebook',          '',                           'social',  'Facebook',                 'url',      TRUE, 10),
    ('social_instagram',         '',                           'social',  'Instagram',                'url',      TRUE, 20),
    ('social_x',                 '',                           'social',  'X (Twitter)',              'url',      TRUE, 30),
    ('social_youtube',           '',                           'social',  'YouTube',                  'url',      TRUE, 40),
    ('social_linkedin',          '',                           'social',  'LinkedIn',                 'url',      TRUE, 50),
    ('hero_title',               'Selamat datang di Go CMS',   'landing', 'Judul hero',               'text',     TRUE, 10),
    ('hero_subtitle',            'Baca berita dan artikel terbaru kami.', 'landing', 'Subjudul hero', 'textarea', TRUE, 20),
    ('hero_image',               '',                           'landing', 'Gambar hero',              'image',    TRUE, 30),
    ('hero_cta_label',           'Baca artikel',               'landing', 'Label tombol hero',        'text',     TRUE, 40),
    ('hero_cta_url',             '/blog',                      'landing', 'Tautan tombol hero',       'url',      TRUE, 50)
ON CONFLICT DO NOTHING;

INSERT INTO menu_items (id, location, label, url, sort_order) VALUES
    ('00000000-0000-4000-8000-000000021001', 'header', 'Beranda', '/',             10),
    ('00000000-0000-4000-8000-000000021002', 'header', 'Blog',    '/blog',         20),
    ('00000000-0000-4000-8000-000000021003', 'header', 'Tentang', '/tentang-kami', 30),
    ('00000000-0000-4000-8000-000000021004', 'header', 'Kontak',  '/kontak',       40),
    ('00000000-0000-4000-8000-000000021011', 'footer', 'Blog',    '/blog',         10),
    ('00000000-0000-4000-8000-000000021012', 'footer', 'Kontak',  '/kontak',       20)
ON CONFLICT DO NOTHING;

-- Permissions of this module. admin gets them (and everything else that exists), as in 00003.
INSERT INTO permissions (id, code, resource, action, description) VALUES
    ('00000000-0000-4000-8000-000000001007', 'setting:manage', 'setting', 'manage', 'Change site settings and menus'),
    ('00000000-0000-4000-8000-000000001008', 'message:manage', 'message', 'manage', 'Read, mark and delete contact messages')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-4000-8000-000000001101', id FROM permissions WHERE deleted_at IS NULL
ON CONFLICT DO NOTHING;

-- +goose Down
-- role_permissions rows go with the permissions (ON DELETE CASCADE).
DELETE FROM permissions WHERE id IN ('00000000-0000-4000-8000-000000001007', '00000000-0000-4000-8000-000000001008');
DROP TABLE IF EXISTS contact_messages;
DROP TABLE IF EXISTS menu_items;
DROP TABLE IF EXISTS settings;
