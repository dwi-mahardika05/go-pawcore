-- +goose Up
-- Public (anonymous, read-only) routes of a plugin are off until an administrator turns them on.
ALTER TABLE plugins ADD COLUMN IF NOT EXISTS public_enabled BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE plugins DROP COLUMN IF EXISTS public_enabled;
