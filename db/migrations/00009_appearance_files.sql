-- +goose Up
-- Landing appearance (layout, background, components), page components and the file manager.

ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_input_type_check;
ALTER TABLE settings ADD CONSTRAINT settings_input_type_check
    CHECK (input_type IN ('text', 'textarea', 'image', 'url', 'email', 'layout', 'background', 'blocks'));

INSERT INTO settings (key, value, group_name, label, input_type, is_public, sort_order) VALUES
    ('landing_layout',     'classic', 'appearance', 'Layout beranda',    'layout',     TRUE, 10),
    ('landing_background', '',        'appearance', 'Latar beranda',     'background', TRUE, 20),
    ('landing_blocks',     '',        'appearance', 'Komponen beranda',  'blocks',     TRUE, 30)
ON CONFLICT DO NOTHING;

ALTER TABLE pages ADD COLUMN IF NOT EXISTS blocks JSONB NOT NULL DEFAULT '[]';

INSERT INTO permissions (id, code, resource, action, description) VALUES
    ('00000000-0000-4000-8000-000000001011', 'file:manage', 'file', 'manage', 'Browse, upload and delete files')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-4000-8000-000000001101', id FROM permissions WHERE deleted_at IS NULL
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM permissions WHERE id = '00000000-0000-4000-8000-000000001011';
ALTER TABLE pages DROP COLUMN IF EXISTS blocks;
DELETE FROM settings WHERE key IN ('landing_layout', 'landing_background', 'landing_blocks');
ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_input_type_check;
ALTER TABLE settings ADD CONSTRAINT settings_input_type_check
    CHECK (input_type IN ('text', 'textarea', 'image', 'url', 'email'));
