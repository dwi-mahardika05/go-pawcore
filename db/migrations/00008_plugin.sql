-- +goose Up
-- Plugin system: one row per installed plugin, plus the plugin-owned migrations already applied.
-- plugin_migrations has no foreign key on purpose: uninstalling keeps the data and the record of
-- what ran, so installing the plugin again does not run its CREATE TABLE a second time.
CREATE TABLE plugins (
    name         VARCHAR(40)  PRIMARY KEY,
    version      VARCHAR(30)  NOT NULL,
    title        VARCHAR(120) NOT NULL,
    description  VARCHAR(500) NOT NULL DEFAULT '',
    enabled      BOOLEAN      NOT NULL DEFAULT FALSE,
    manifest     JSONB        NOT NULL,
    checksum     VARCHAR(64)  NOT NULL DEFAULT '',
    installed_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    installed_by VARCHAR(36)
);
CREATE TRIGGER trg_plugins_updated_at BEFORE UPDATE ON plugins FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE plugin_migrations (
    plugin     VARCHAR(40)  NOT NULL,
    file       VARCHAR(200) NOT NULL,
    applied_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    PRIMARY KEY (plugin, file)
);

INSERT INTO permissions (id, code, resource, action, description) VALUES
    ('00000000-0000-4000-8000-000000001010', 'plugin:manage', 'plugin', 'manage', 'Install, enable, disable and remove plugins')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-4000-8000-000000001101', id FROM permissions WHERE deleted_at IS NULL
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM permissions WHERE id = '00000000-0000-4000-8000-000000001010';
DROP TABLE IF EXISTS plugin_migrations;
DROP TABLE IF EXISTS plugins;
