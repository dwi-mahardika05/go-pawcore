package core

import (
	"context"

	"github.com/dwi-mahardika05/go-pawcore/model/paging"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
	"github.com/dwi-mahardika05/go-paw-kit/logger"
)

// UserService reads and deletes users on behalf of a caller, enforcing permissions.
type UserService struct {
	store Store
	audit Auditor
}

func NewUserService(store Store, audit Auditor) *UserService {
	return &UserService{store: store, audit: audit}
}

// GetUser returns a user. Anyone may read themselves; reading others needs user:read.
func (s *UserService) GetUser(ctx context.Context, p model.Principal, id string) (model.User, error) {
	if id != p.UserID {
		if err := require(ctx, p, permUserRead); err != nil {
			return model.User{}, err
		}
	}
	u, err := s.store.UserByID(ctx, id)
	if err != nil {
		return model.User{}, err
	}
	u.Roles, err = s.store.UserRoles(ctx, id)
	if err != nil {
		logger.FromContext(ctx).Error("get user: load roles", "component", "user", "user_id", id, "err", err)
		return model.User{}, err
	}
	return u, nil
}

// ListUsers needs user:list. It returns one page of users, each with its roles.
func (s *UserService) ListUsers(ctx context.Context, p model.Principal, q paging.Query) (paging.Result[model.User], error) {
	if err := require(ctx, p, permUserList); err != nil {
		return paging.Result[model.User]{}, err
	}
	q = q.Normalize()
	users, total, err := s.store.ListUsers(ctx, q.Limit, q.Offset())
	if err != nil {
		logger.FromContext(ctx).Error("list users", "component", "user", "err", err)
		return paging.Result[model.User]{}, err
	}
	// One query for the whole page instead of one per user.
	ids := make([]string, len(users))
	for i := range users {
		ids[i] = users[i].ID
	}
	roles, err := s.store.UserRolesByIDs(ctx, ids)
	if err != nil {
		logger.FromContext(ctx).Error("list users: load roles", "component", "user", "err", err)
		return paging.Result[model.User]{}, err
	}
	for i := range users {
		users[i].Roles = roles[users[i].ID]
		if users[i].Roles == nil {
			users[i].Roles = []string{}
		}
	}
	return paging.NewResult(users, q, total), nil
}

// DeleteUser soft-deletes a user (the row stays, with deleted_at set) and ends their sessions,
// in one transaction: a user is never left deleted but still able to refresh a token.
func (s *UserService) DeleteUser(ctx context.Context, p model.Principal, id string) error {
	log := logger.FromContext(ctx).With("component", "user")
	if err := require(ctx, p, permUserDelete); err != nil {
		return err
	}
	if id == p.UserID {
		return invalid("you cannot delete your own account")
	}
	err := s.store.WithTx(ctx, func(tx Store) error {
		if err := tx.SoftDeleteUser(ctx, id, p.UserID); err != nil {
			return err
		}
		return tx.RevokeUserRefreshTokens(ctx, id)
	})
	if err != nil {
		log.Error("delete user failed", "actor_id", p.UserID, "user_id", id, "err", err)
		return err
	}
	s.audit.Record(ctx, p.UserID, "user.delete", "user", id, nil)
	log.Info("user deleted", "actor_id", p.UserID, "user_id", id)
	return nil
}
