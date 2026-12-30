package repository

import (
	"context"

	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// PermissionRepository covers the permissions table. Permissions are data: they are added by
// migrations (db/00003_permissions.sql and later), never declared in Go.
type PermissionRepository struct{ x *dbx.Executor }

func NewPermissionRepository(x *dbx.Executor) *PermissionRepository {
	return &PermissionRepository{x: x}
}

// ListPermissions returns every live permission, so callers can see which codes a role can be built from.
func (r *PermissionRepository) ListPermissions(ctx context.Context) ([]model.Permission, error) {
	rows, err := r.x.Reader.QueryContext(ctx, r.x.Q(`SELECT id, code, resource, action, description
		FROM permissions WHERE deleted_at IS NULL ORDER BY code`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Permission{}
	for rows.Next() {
		var p model.Permission
		if err := rows.Scan(&p.ID, &p.Code, &p.Resource, &p.Action, &p.Description); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListPermissionsPage returns one page of live permissions ordered by code, and how many exist.
func (r *PermissionRepository) ListPermissionsPage(ctx context.Context, limit, offset int) ([]model.Permission, int, error) {
	var total int
	if err := r.x.Reader.QueryRowContext(ctx, `SELECT count(*) FROM permissions WHERE deleted_at IS NULL`).Scan(&total); err != nil {
		return nil, 0, err
	}
	out := []model.Permission{}
	if offset >= total {
		return out, total, nil
	}
	rows, err := r.x.Reader.QueryContext(ctx, r.x.Q(`SELECT id, code, resource, action, description
		FROM permissions WHERE deleted_at IS NULL ORDER BY code LIMIT ? OFFSET ?`), limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var p model.Permission
		if err := rows.Scan(&p.ID, &p.Code, &p.Resource, &p.Action, &p.Description); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// UserPermissions returns the permission codes a user holds through their roles.
func (r *PermissionRepository) UserPermissions(ctx context.Context, userID string) ([]string, error) {
	return r.userPermissions(ctx, r.x.Reader, userID)
}

func (r *PermissionRepository) userPermissions(ctx context.Context, db dbx.DBTX, userID string) ([]string, error) {
	return r.x.QueryStrings(ctx, db, `SELECT DISTINCT p.code FROM permissions p
		JOIN role_permissions rp ON rp.permission_id = p.id
		JOIN user_roles ur ON ur.role_id = rp.role_id
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = ? AND p.deleted_at IS NULL AND r.deleted_at IS NULL ORDER BY p.code`, userID)
}
