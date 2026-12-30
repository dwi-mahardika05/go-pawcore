package core

import (
	"context"

	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// Permission codes this service enforces. The set of permissions itself lives in the database
// (permissions table, see db/00003_permissions.sql); these are only the names the code checks
// for, and must match the seeded rows. Roles may be built from any permission in the table,
// not just these.
const (
	permUserList   = "user:list"
	permUserRead   = "user:read"
	permUserDelete = "user:delete"
	permRoleRead   = "role:read"
	permRoleManage = "role:manage"
	permRoleAssign = "role:assign"
)

// require fails with constants.ErrForbidden unless the caller holds the permission.
func require(ctx context.Context, p model.Principal, permission string) error {
	return acl.Require(ctx, p, permission)
}
