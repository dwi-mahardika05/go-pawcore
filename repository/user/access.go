package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// AccessRepository answers "who is this user and what may they do" across users, roles and
// permissions in one query. It is not a table of its own.
type AccessRepository struct{ x *dbx.Executor }

func NewAccessRepository(x *dbx.Executor) *AccessRepository { return &AccessRepository{x: x} }

const accessQueryPostgres = `SELECT u.id, u.email, u.status, u.must_change_password, u.password_changed_at,
	COALESCE((SELECT json_agg(r.name ORDER BY r.name)
		FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = u.id AND r.deleted_at IS NULL), '[]'::json),
	COALESCE((SELECT json_agg(x.code ORDER BY x.code) FROM (
		SELECT DISTINCT p.code
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
		JOIN role_permissions rp ON rp.role_id = r.id
		JOIN permissions p ON p.id = rp.permission_id AND p.deleted_at IS NULL
		WHERE ur.user_id = u.id) x), '[]'::json)
FROM users u WHERE u.id = $1 AND u.deleted_at IS NULL`

// LoadAccess reads a user's status, roles and permissions in one query so that
// authenticating a request costs one round trip instead of three. With fresh set it reads from
// the primary instead of the replica.
func (r *AccessRepository) LoadAccess(ctx context.Context, userID string, fresh bool) (model.AccessSnapshot, error) {
	db := r.x.Reader
	if fresh {
		db = r.x.Writer
	}
	var snap model.AccessSnapshot
	p := &snap.Principal
	var rolesJSON, permsJSON []byte
	err := db.QueryRowContext(ctx, accessQueryPostgres, userID).
		Scan(&p.UserID, &p.Email, &snap.Status, &p.MustChangePassword, &snap.PasswordChangedAt, &rolesJSON, &permsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AccessSnapshot{}, constants.ErrNotFound
	}
	if err != nil {
		return model.AccessSnapshot{}, err
	}
	if err := json.Unmarshal(rolesJSON, &p.Roles); err != nil {
		return model.AccessSnapshot{}, fmt.Errorf("decode roles: %w", err)
	}
	if err := json.Unmarshal(permsJSON, &p.Permissions); err != nil {
		return model.AccessSnapshot{}, fmt.Errorf("decode permissions: %w", err)
	}
	return snap, nil
}
