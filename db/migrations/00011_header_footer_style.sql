-- +goose Up
-- Look of the landing header and footer.
ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_input_type_check;
ALTER TABLE settings ADD CONSTRAINT settings_input_type_check CHECK (input_type IN
    ('text', 'textarea', 'image', 'url', 'email', 'layout', 'background', 'blocks', 'font', 'toggle', 'phone', 'location', 'chrome'));

INSERT INTO settings (key, value, group_name, label, input_type, is_public, sort_order) VALUES
    ('header_style', '', 'appearance', 'Tampilan header', 'chrome', TRUE, 50),
    ('footer_style', '', 'appearance', 'Tampilan footer', 'chrome', TRUE, 60)
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM settings WHERE key IN ('header_style', 'footer_style');
ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_input_type_check;
ALTER TABLE settings ADD CONSTRAINT settings_input_type_check CHECK (input_type IN
    ('text', 'textarea', 'image', 'url', 'email', 'layout', 'background', 'blocks', 'font', 'toggle', 'phone', 'location'));
