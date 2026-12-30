-- +goose Up
-- Supports the janitor's purge of revoked refresh tokens (it already has ix_refresh_tokens_expires
-- for expired ones). Partial, so live tokens (revoked_at IS NULL) cost nothing.
CREATE INDEX IF NOT EXISTS ix_refresh_tokens_revoked ON refresh_tokens (revoked_at) WHERE revoked_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS ix_refresh_tokens_revoked;
