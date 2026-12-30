-- +goose Up
-- Landing colour theme and the full cover layout.
ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_input_type_check;
ALTER TABLE settings ADD CONSTRAINT settings_input_type_check CHECK (input_type IN
    ('text', 'textarea', 'image', 'url', 'email', 'layout', 'background', 'blocks', 'font', 'toggle', 'phone', 'location', 'chrome', 'theme'));

INSERT INTO settings (key, value, group_name, label, input_type, is_public, sort_order) VALUES
    ('landing_theme',       'default', 'appearance', 'Tema warna',        'theme', TRUE, 5),
    ('landing_cover_image', '',        'appearance', 'Gambar full cover', 'image', TRUE, 15)
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM settings WHERE key IN ('landing_theme', 'landing_cover_image');
UPDATE settings SET value = 'classic' WHERE key = 'landing_layout' AND value = 'fullcover';
ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_input_type_check;
ALTER TABLE settings ADD CONSTRAINT settings_input_type_check CHECK (input_type IN
    ('text', 'textarea', 'image', 'url', 'email', 'layout', 'background', 'blocks', 'font', 'toggle', 'phone', 'location', 'chrome'));
