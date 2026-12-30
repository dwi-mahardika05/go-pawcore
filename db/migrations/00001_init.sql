-- +goose Up
-- Conventions used by every table below:
--   * id           application-generated UUID stored as VARCHAR(36)
--   * created_at / updated_at   set on insert; updated_at is refreshed by a trigger on every update
--   * deleted_at   soft delete. Rows are never removed; reads filter "deleted_at IS NULL" and
--                  uniqueness is enforced only among live rows (partial unique indexes)
--   * created_by / updated_by / deleted_by   the acting user, NULL for the system

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- ---------------------------------------------------------------- access control
CREATE TABLE permissions (
    id          VARCHAR(36)  PRIMARY KEY,
    code        VARCHAR(100) NOT NULL,
    resource    VARCHAR(50)  NOT NULL,
    action      VARCHAR(50)  NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX ux_permissions_code_active ON permissions (code) WHERE deleted_at IS NULL;

CREATE TABLE roles (
    id          VARCHAR(36)  PRIMARY KEY,
    name        VARCHAR(100) NOT NULL CHECK (name = lower(name)),
    description VARCHAR(255) NOT NULL DEFAULT '',
    is_system   BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ,
    created_by  VARCHAR(36),
    updated_by  VARCHAR(36),
    deleted_by  VARCHAR(36)
);
CREATE UNIQUE INDEX ux_roles_name_active ON roles (name) WHERE deleted_at IS NULL;

CREATE TABLE role_permissions (
    role_id       VARCHAR(36) NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission_id VARCHAR(36) NOT NULL REFERENCES permissions (id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by    VARCHAR(36),
    PRIMARY KEY (role_id, permission_id)
);

-- ---------------------------------------------------------------- users
CREATE TABLE users (
    id                    VARCHAR(36)  PRIMARY KEY,
    email                 VARCHAR(255) NOT NULL CHECK (email = lower(email)),
    email_verified_at     TIMESTAMPTZ,
    name                  VARCHAR(255) NOT NULL,
    password_hash         VARCHAR(255),          -- NULL for accounts that only use OAuth
    status                VARCHAR(20)  NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'pending')),
    must_change_password  BOOLEAN      NOT NULL DEFAULT FALSE,
    failed_login_attempts INTEGER      NOT NULL DEFAULT 0,
    locked_until          TIMESTAMPTZ,
    last_login_at         TIMESTAMPTZ,
    password_changed_at   TIMESTAMPTZ,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at            TIMESTAMPTZ,
    created_by            VARCHAR(36),
    updated_by            VARCHAR(36),
    deleted_by            VARCHAR(36)
);
CREATE UNIQUE INDEX ux_users_email_active ON users (email) WHERE deleted_at IS NULL;
CREATE INDEX ix_users_status ON users (status) WHERE deleted_at IS NULL;

CREATE TABLE user_roles (
    user_id    VARCHAR(36) NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id    VARCHAR(36) NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by VARCHAR(36),
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX ix_user_roles_role ON user_roles (role_id);

-- ---------------------------------------------------------------- sessions
CREATE TABLE refresh_tokens (
    id         VARCHAR(36)  PRIMARY KEY,
    user_id    VARCHAR(36)  NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash VARCHAR(64)  NOT NULL UNIQUE,   -- SHA-256 of the token; the token itself is never stored
    expires_at TIMESTAMPTZ  NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX ix_refresh_tokens_user ON refresh_tokens (user_id);
CREATE INDEX ix_refresh_tokens_expires ON refresh_tokens (expires_at);

-- ---------------------------------------------------------------- oauth
CREATE TABLE oauth_providers (
    id           VARCHAR(36)  PRIMARY KEY,
    code         VARCHAR(50)  NOT NULL,
    name         VARCHAR(100) NOT NULL,
    auth_url     VARCHAR(500) NOT NULL,
    token_url    VARCHAR(500) NOT NULL,
    userinfo_url VARCHAR(500) NOT NULL,
    scopes       VARCHAR(500) NOT NULL DEFAULT '',   -- space separated
    enabled      BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);
CREATE UNIQUE INDEX ux_oauth_providers_code_active ON oauth_providers (code) WHERE deleted_at IS NULL;

CREATE TABLE user_identities (
    id               VARCHAR(36)  PRIMARY KEY,
    user_id          VARCHAR(36)  NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider_id      VARCHAR(36)  NOT NULL REFERENCES oauth_providers (id),
    provider_user_id VARCHAR(255) NOT NULL,
    email            VARCHAR(255),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at       TIMESTAMPTZ
);
CREATE UNIQUE INDEX ux_user_identities_provider_user_active
    ON user_identities (provider_id, provider_user_id) WHERE deleted_at IS NULL;
CREATE INDEX ix_user_identities_user ON user_identities (user_id);

-- ---------------------------------------------------------------- audit
-- Append-only. No foreign keys on purpose: the log must outlive the rows it describes.
CREATE TABLE audit_logs (
    id          BIGSERIAL    PRIMARY KEY,
    actor_id    VARCHAR(36),
    action      VARCHAR(100) NOT NULL,
    entity_type VARCHAR(50)  NOT NULL,
    entity_id   VARCHAR(36),
    metadata    JSONB        NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX ix_audit_logs_entity ON audit_logs (entity_type, entity_id);
CREATE INDEX ix_audit_logs_actor ON audit_logs (actor_id);
CREATE INDEX ix_audit_logs_created ON audit_logs (created_at);

-- ---------------------------------------------------------------- updated_at triggers
CREATE TRIGGER trg_permissions_updated_at     BEFORE UPDATE ON permissions     FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_roles_updated_at           BEFORE UPDATE ON roles           FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_users_updated_at           BEFORE UPDATE ON users           FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_refresh_tokens_updated_at  BEFORE UPDATE ON refresh_tokens  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_oauth_providers_updated_at BEFORE UPDATE ON oauth_providers FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_user_identities_updated_at BEFORE UPDATE ON user_identities FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS user_identities;
DROP TABLE IF EXISTS oauth_providers;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS role_permissions;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS permissions;
DROP FUNCTION IF EXISTS set_updated_at();
