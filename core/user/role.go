package core

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dwi-mahardika05/go-pawcore/model/paging"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
	"github.com/dwi-mahardika05/go-paw-kit/logger"
)

// RoleService manages roles and role assignments, enforcing permissions.
type RoleService struct {
	store Store
	audit Auditor
}

func NewRoleService(store Store, audit Auditor) *RoleService {
	return &RoleService{store: store, audit: audit}
}

// CreateRole needs role:manage. Every permission must exist in the permissions table.
func (s *RoleService) CreateRole(ctx context.Context, p model.Principal, name, description string, permissions []string) (model.Role, error) {
	log := logger.FromContext(ctx).With("component", "role")
	if err := require(ctx, p, permRoleManage); err != nil {
		return model.Role{}, err
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || len(name) > 100 {
		return model.Role{}, invalid("role name is required (max 100 characters)")
	}
	all, err := s.store.ListPermissions(ctx)
	if err != nil {
		log.Error("create role: load permissions", "err", err)
		return model.Role{}, err
	}
	known := make(map[string]bool, len(all))
	for _, perm := range all {
		known[perm.Code] = true
	}
	for _, perm := range permissions {
		if !known[perm] {
			return model.Role{}, invalid("unknown permission " + perm)
		}
	}
	r, err := s.store.CreateRole(ctx, model.Role{
		ID:          uuid.NewString(),
		Name:        name,
		Description: strings.TrimSpace(description),
		Permissions: permissions,
	}, p.UserID)
	if err != nil {
		log.Error("create role failed", "actor_id", p.UserID, "role", name, "err", err)
		return model.Role{}, err
	}
	s.audit.Record(ctx, p.UserID, "role.create", "role", r.ID, map[string]any{"name": r.Name})
	log.Info("role created", "actor_id", p.UserID, "role", r.Name, "permissions", len(r.Permissions))
	return r, nil
}

// ListRoles needs role:read. It returns one page of roles with their permission codes.
func (s *RoleService) ListRoles(ctx context.Context, p model.Principal, q paging.Query) (paging.Result[model.Role], error) {
	if err := require(ctx, p, permRoleRead); err != nil {
		return paging.Result[model.Role]{}, err
	}
	q = q.Normalize()
	roles, total, err := s.store.ListRoles(ctx, q.Limit, q.Offset())
	if err != nil {
		return paging.Result[model.Role]{}, err
	}
	return paging.NewResult(roles, q, total), nil
}

// ListPermissions needs role:read. It returns one page of the permissions a role can be built from.
func (s *RoleService) ListPermissions(ctx context.Context, p model.Principal, q paging.Query) (paging.Result[model.Permission], error) {
	if err := require(ctx, p, permRoleRead); err != nil {
		return paging.Result[model.Permission]{}, err
	}
	q = q.Normalize()
	perms, total, err := s.store.ListPermissionsPage(ctx, q.Limit, q.Offset())
	if err != nil {
		return paging.Result[model.Permission]{}, err
	}
	return paging.NewResult(perms, q, total), nil
}

func (s *RoleService) AssignRole(ctx context.Context, p model.Principal, userID, role string) error {
	log := logger.FromContext(ctx).With("component", "role")
	if err := require(ctx, p, permRoleAssign); err != nil {
		return err
	}
	if _, err := s.store.UserByID(ctx, userID); err != nil {
		return err
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if err := s.store.AssignRole(ctx, userID, role, p.UserID); err != nil {
		return err
	}
	s.audit.Record(ctx, p.UserID, "role.assign", "user", userID, map[string]any{"role": role})
	log.Info("role assigned", "actor_id", p.UserID, "user_id", userID, "role", role)
	return nil
}

func (s *RoleService) RevokeRole(ctx context.Context, p model.Principal, userID, role string) error {
	log := logger.FromContext(ctx).With("component", "role")
	if err := require(ctx, p, permRoleAssign); err != nil {
		return err
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if err := s.store.RevokeRole(ctx, userID, role); err != nil {
		return err
	}
	s.audit.Record(ctx, p.UserID, "role.revoke", "user", userID, map[string]any{"role": role})
	log.Info("role revoked", "actor_id", p.UserID, "user_id", userID, "role", role)
	return nil
}
