-- +goose Up
-- Seed data. Nothing is created from application code: roles, OAuth providers and the default
-- administrator come from here, so every environment starts identical. Permissions are seeded
-- by their own migration (00003_permissions.sql). All inserts are idempotent.

INSERT INTO roles (id, name, description, is_system) VALUES
    ('00000000-0000-4000-8000-000000001101', 'admin', 'Full access', TRUE),
    ('00000000-0000-4000-8000-000000001102', 'user',  'Default role for registered users', TRUE)
ON CONFLICT DO NOTHING;

-- Default administrator: admin@example.com / admin.
-- must_change_password forces a new password at first login; until then the account can do nothing else.
INSERT INTO users (id, email, email_verified_at, name, password_hash, status, must_change_password)
VALUES ('00000000-0000-4000-8000-000000002001', 'admin@example.com', now(), 'Administrator',
        '$2a$12$SCNoLvrLb.oXWw0LA7k39uDECUjfWScOUsLjoNheIattLVgVKr3nC', 'active', TRUE)
ON CONFLICT DO NOTHING;

INSERT INTO user_roles (user_id, role_id)
VALUES ('00000000-0000-4000-8000-000000002001', '00000000-0000-4000-8000-000000001101')
ON CONFLICT DO NOTHING;

-- Providers are active only when OAUTH_<PROVIDER>_CLIENT_ID and _CLIENT_SECRET are set.
INSERT INTO oauth_providers (id, code, name, auth_url, token_url, userinfo_url, scopes) VALUES
    ('00000000-0000-4000-8000-000000003001', 'google', 'Google',
     'https://accounts.google.com/o/oauth2/v2/auth', 'https://oauth2.googleapis.com/token',
     'https://openidconnect.googleapis.com/v1/userinfo', 'openid email profile'),
    ('00000000-0000-4000-8000-000000003002', 'github', 'GitHub',
     'https://github.com/login/oauth/authorize', 'https://github.com/login/oauth/access_token',
     'https://api.github.com/user', 'read:user user:email')
ON CONFLICT DO NOTHING;

INSERT INTO audit_logs (action, entity_type, metadata)
VALUES ('system.seed', 'system', '{"note": "initial seed applied"}');

-- +goose Down
DELETE FROM audit_logs WHERE action = 'system.seed';
DELETE FROM oauth_providers WHERE id IN ('00000000-0000-4000-8000-000000003001', '00000000-0000-4000-8000-000000003002');
DELETE FROM user_roles WHERE user_id = '00000000-0000-4000-8000-000000002001';
DELETE FROM users WHERE id = '00000000-0000-4000-8000-000000002001';
DELETE FROM roles WHERE id IN ('00000000-0000-4000-8000-000000001101', '00000000-0000-4000-8000-000000001102');
