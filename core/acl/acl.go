// Package acl is the one place that answers "may this caller do this?". Every core service
// calls Require at the top of an operation, so every transport gets the same check.
package acl

import (
	"context"

	"github.com/dwi-mahardika05/go-paw-kit/logger"
	"github.com/dwi-mahardika05/go-pawcore/constants"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// Require fails with constants.ErrForbidden unless the caller holds the permission.
func Require(ctx context.Context, p model.Principal, permission string) error {
	if !p.Can(permission) {
		logger.FromContext(ctx).Warn("permission denied", "component", "acl", "user_id", p.UserID, "permission", permission)
		return constants.ErrForbidden
	}
	return nil
}
