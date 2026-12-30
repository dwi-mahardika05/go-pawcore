-- +goose Up
-- The blog is a separate service now, so the site seed no longer points to it. Only rows that
-- still hold the seeded values are touched: whatever the administrator already changed stays.

UPDATE settings SET value = 'Kenali kami lebih dekat dan hubungi kami kapan saja.'
WHERE key = 'hero_subtitle' AND value = 'Baca berita dan artikel terbaru kami.';

UPDATE settings SET value = 'Tentang kami'
WHERE key = 'hero_cta_label' AND value = 'Baca artikel';

UPDATE settings SET value = '/tentang-kami'
WHERE key = 'hero_cta_url' AND value = '/blog';

-- The two seeded "Blog" links (header and footer). Children, if any, go with them (ON DELETE CASCADE).
DELETE FROM menu_items
WHERE id IN ('00000000-0000-4000-8000-000000021002', '00000000-0000-4000-8000-000000021011')
  AND url = '/blog';

-- +goose Down
UPDATE settings SET value = 'Baca berita dan artikel terbaru kami.'
WHERE key = 'hero_subtitle' AND value = 'Kenali kami lebih dekat dan hubungi kami kapan saja.';

UPDATE settings SET value = 'Baca artikel'
WHERE key = 'hero_cta_label' AND value = 'Tentang kami';

UPDATE settings SET value = '/blog'
WHERE key = 'hero_cta_url' AND value = '/tentang-kami';

INSERT INTO menu_items (id, location, label, url, sort_order) VALUES
    ('00000000-0000-4000-8000-000000021002', 'header', 'Blog', '/blog', 20),
    ('00000000-0000-4000-8000-000000021011', 'footer', 'Blog', '/blog', 10)
ON CONFLICT DO NOTHING;
