-- +goose Up
-- Permissions live in the database, not in Go constants. Services read them from the
-- permissions table; roles are built from whatever codes exist here.
--
-- To add a permission later, write a new migration that inserts it AND grants it to the admin
-- role (see the last statement below), since "admin gets everything" is applied per migration,
-- not enforced automatically.

INSERT INTO permissions (id, code, resource, action, description) VALUES
    ('00000000-0000-4000-8000-000000001001', 'user:list',   'user', 'list',   'List all users'),
    ('00000000-0000-4000-8000-000000001002', 'user:read',   'user', 'read',   'Read any user'),
    ('00000000-0000-4000-8000-000000001003', 'user:delete', 'user', 'delete', 'Soft-delete a user'),
    ('00000000-0000-4000-8000-000000001004', 'role:read',   'role', 'read',   'List roles'),
    ('00000000-0000-4000-8000-000000001005', 'role:manage', 'role', 'manage', 'Create roles'),
    ('00000000-0000-4000-8000-000000001006', 'role:assign', 'role', 'assign', 'Assign or revoke roles for users')
ON CONFLICT DO NOTHING;

-- admin gets every permission that exists; "user" gets none beyond reading its own account.
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-4000-8000-000000001101', id FROM permissions WHERE deleted_at IS NULL
ON CONFLICT DO NOTHING;

-- +goose Down
-- role_permissions rows go with the permissions (ON DELETE CASCADE).
DELETE FROM permissions WHERE id IN (
    '00000000-0000-4000-8000-000000001001', '00000000-0000-4000-8000-000000001002',
    '00000000-0000-4000-8000-000000001003', '00000000-0000-4000-8000-000000001004',
    '00000000-0000-4000-8000-000000001005', '00000000-0000-4000-8000-000000001006');
