package repository

import (
	"context"
	"time"

	dbx "github.com/dwi-mahardika05/go-pawcore/db"
)

// UserRoleRepository covers the user_roles table (which roles each user holds).
type UserRoleRepository struct {
	x     *dbx.Executor
	roles *RoleRepository
}

func NewUserRoleRepository(x *dbx.Executor, roles *RoleRepository) *UserRoleRepository {
	return &UserRoleRepository{x: x, roles: roles}
}

func (r *UserRoleRepository) UserRoles(ctx context.Context, userID string) ([]string, error) {
	return r.userRoles(ctx, r.x.Reader, userID)
}

func (r *UserRoleRepository) userRoles(ctx context.Context, db dbx.DBTX, userID string) ([]string, error) {
	return r.x.QueryStrings(ctx, db, `SELECT r.name FROM roles r
		JOIN user_roles ur ON ur.role_id = r.id
		WHERE ur.user_id = ? AND r.deleted_at IS NULL ORDER BY r.name`, userID)
}

// UserRolesByIDs loads the roles of many users with one query.
func (r *UserRoleRepository) UserRolesByIDs(ctx context.Context, userIDs []string) (map[string][]string, error) {
	out := make(map[string][]string, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(userIDs))
	for i, id := range userIDs {
		args[i] = id
	}
	rows, err := r.x.Reader.QueryContext(ctx, r.x.Q(`SELECT ur.user_id, r.name FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE r.deleted_at IS NULL AND ur.user_id IN (`+dbx.Placeholders(len(userIDs))+`)
		ORDER BY ur.user_id, r.name`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid, name string
		if err := rows.Scan(&uid, &name); err != nil {
			return nil, err
		}
		out[uid] = append(out[uid], name)
	}
	return out, rows.Err()
}

// AssignRole gives a user a role. Assigning a role the user already has is not an error.
func (r *UserRoleRepository) AssignRole(ctx context.Context, userID, roleName, actorID string) error {
	role, err := r.roles.roleByName(ctx, r.x.Writer, roleName)
	if err != nil {
		return err
	}
	_, err = r.x.Writer.ExecContext(ctx, r.x.Q(`INSERT INTO user_roles (user_id, role_id, created_at, created_by) VALUES (?, ?, ?, ?)`),
		userID, role.ID, time.Now().UTC(), dbx.Nullable(actorID))
	if err != nil && !dbx.IsDuplicate(err) {
		return err
	}
	return nil
}

func (r *UserRoleRepository) RevokeRole(ctx context.Context, userID, roleName string) error {
	_, err := r.x.Writer.ExecContext(ctx, r.x.Q(`DELETE FROM user_roles WHERE user_id = ?
		AND role_id IN (SELECT id FROM roles WHERE name = ? AND deleted_at IS NULL)`), userID, roleName)
	return err
}

// CountUsersWithRole counts active, non-deleted users holding the role.
func (r *UserRoleRepository) CountUsersWithRole(ctx context.Context, roleName string) (int, error) {
	var n int
	err := r.x.Reader.QueryRowContext(ctx, r.x.Q(`SELECT COUNT(DISTINCT u.id) FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles r ON r.id = ur.role_id
		WHERE r.name = ? AND r.deleted_at IS NULL AND u.deleted_at IS NULL AND u.status = 'active'`), roleName).Scan(&n)
	return n, err
}
