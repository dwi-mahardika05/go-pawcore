-- +goose Up
-- Landing font, WhatsApp bubble and the map on the contact page.
ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_input_type_check;
ALTER TABLE settings ADD CONSTRAINT settings_input_type_check CHECK (input_type IN
    ('text', 'textarea', 'image', 'url', 'email', 'layout', 'background', 'blocks', 'font', 'toggle', 'phone', 'location'));

INSERT INTO settings (key, value, group_name, label, input_type, is_public, sort_order) VALUES
    ('landing_font',         'bricolage', 'appearance', 'Font',                            'font',     TRUE, 40),
    ('whatsapp_number',      '',          'social',     'WhatsApp (nomor, mis. 62812...)', 'phone',    TRUE, 60),
    ('whatsapp_bubble',      'false',     'social',     'Tampilkan bubble WhatsApp',       'toggle',   TRUE, 61),
    ('whatsapp_message',     '',          'social',     'Pesan awal WhatsApp',             'text',     TRUE, 62),
    ('contact_map_enabled',  'false',     'contact',    'Tampilkan peta di halaman Kontak','toggle',   TRUE, 40),
    ('contact_map_location', '',          'contact',    'Titik lokasi di peta',            'location', TRUE, 41)
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM settings WHERE key IN ('landing_font', 'whatsapp_number', 'whatsapp_bubble', 'whatsapp_message',
    'contact_map_enabled', 'contact_map_location');
ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_input_type_check;
ALTER TABLE settings ADD CONSTRAINT settings_input_type_check
    CHECK (input_type IN ('text', 'textarea', 'image', 'url', 'email', 'layout', 'background', 'blocks'));
