package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// RoleRepository covers the roles and role_permissions tables.
type RoleRepository struct{ x *dbx.Executor }

func NewRoleRepository(x *dbx.Executor) *RoleRepository { return &RoleRepository{x: x} }

// CreateRole creates the role and its permission links in one transaction. Every permission
// code must exist in the permissions table; an unknown code fails the whole call with
// constants.ErrNotFound and nothing is saved.
func (r *RoleRepository) CreateRole(ctx context.Context, role model.Role, actorID string) (model.Role, error) {
	err := r.x.InTx(ctx, func(tx *dbx.Executor) error { return r.createRole(ctx, tx, role, actorID) })
	if err != nil {
		return model.Role{}, err
	}
	return role, nil
}

func (r *RoleRepository) createRole(ctx context.Context, tx *dbx.Executor, role model.Role, actorID string) error {
	now := time.Now().UTC()
	_, err := tx.Writer.ExecContext(ctx, tx.Q(`INSERT INTO roles (id, name, description, is_system, created_at, updated_at, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?)`), role.ID, role.Name, role.Description, false, now, now, dbx.Nullable(actorID))
	if err != nil {
		if dbx.IsDuplicate(err) {
			return constants.ErrRoleExists
		}
		return err
	}
	for _, code := range role.Permissions {
		if err := dbx.Affected(tx.Writer.ExecContext(ctx, tx.Q(`INSERT INTO role_permissions (role_id, permission_id, created_at, created_by)
			SELECT ?, id, ?, ? FROM permissions WHERE code = ? AND deleted_at IS NULL`),
			role.ID, now, dbx.Nullable(actorID), code)); err != nil {
			if errors.Is(err, constants.ErrNotFound) {
				return fmt.Errorf("permission %q: %w", code, err)
			}
			return err
		}
	}
	return nil
}

func (r *RoleRepository) roleByName(ctx context.Context, db dbx.DBTX, name string) (model.Role, error) {
	var role model.Role
	err := db.QueryRowContext(ctx,
		r.x.Q(`SELECT id, name, description, is_system FROM roles WHERE name = ? AND deleted_at IS NULL`), name).
		Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Role{}, constants.ErrNotFound
	}
	if err != nil {
		return model.Role{}, err
	}
	role.Permissions, err = r.x.QueryStrings(ctx, db, `SELECT p.code FROM permissions p
		JOIN role_permissions rp ON rp.permission_id = p.id
		WHERE rp.role_id = ? AND p.deleted_at IS NULL ORDER BY p.code`, role.ID)
	return role, err
}

func (r *RoleRepository) RoleByName(ctx context.Context, name string) (model.Role, error) {
	return r.roleByName(ctx, r.x.Reader, name)
}

// ListRoles returns one page of roles ordered by name, with their permission codes loaded in
// one extra query for the whole page (not one query per role).
func (r *RoleRepository) ListRoles(ctx context.Context, limit, offset int) ([]model.Role, int, error) {
	var total int
	if err := r.x.Reader.QueryRowContext(ctx, `SELECT count(*) FROM roles WHERE deleted_at IS NULL`).Scan(&total); err != nil {
		return nil, 0, err
	}
	roles := []model.Role{}
	if offset >= total {
		return roles, total, nil
	}
	rows, err := r.x.Reader.QueryContext(ctx, r.x.Q(`SELECT id, name, description, is_system FROM roles
		WHERE deleted_at IS NULL ORDER BY name, id LIMIT ? OFFSET ?`), limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	index := map[string]int{}
	var ids []any
	for rows.Next() {
		var role model.Role
		if err := rows.Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem); err != nil {
			return nil, 0, err
		}
		role.Permissions = []string{}
		index[role.ID] = len(roles)
		ids = append(ids, role.ID)
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(ids) == 0 {
		return roles, total, nil
	}
	prows, err := r.x.Reader.QueryContext(ctx, r.x.Q(`SELECT rp.role_id, p.code FROM role_permissions rp
		JOIN permissions p ON p.id = rp.permission_id
		WHERE p.deleted_at IS NULL AND rp.role_id IN (`+dbx.Placeholders(len(ids))+`)
		ORDER BY rp.role_id, p.code`), ids...)
	if err != nil {
		return nil, 0, err
	}
	defer prows.Close()
	for prows.Next() {
		var roleID, code string
		if err := prows.Scan(&roleID, &code); err != nil {
			return nil, 0, err
		}
		i := index[roleID]
		roles[i].Permissions = append(roles[i].Permissions, code)
	}
	return roles, total, prows.Err()
}
