// Package repository is the PostgreSQL implementation of core.Store.
//
// There is one repository per table (user.go, role.go, ...). Each receives a *db.Executor
// through its constructor, so it can be built and tested on its own. Store wires them together
// and is what the rest of the service sees as core.Store. Connections, transactions and query
// helpers live in the db package, not here.
package repository

import (
	"context"

	core "github.com/dwi-mahardika05/go-pawcore/core/user"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
)

// ---------------------------------------------------------------- Store

// Store bundles the repositories into one core.Store. The embedded repositories promote their
// methods, so a method added to a repository is automatically part of the Store.
type Store struct {
	x *dbx.Executor

	*UserRepository
	*RoleRepository
	*PermissionRepository
	*UserRoleRepository
	*RefreshTokenRepository
	*OAuthProviderRepository
	*UserIdentityRepository
	*AuditRepository
	*AccessRepository
}

var _ core.Store = (*Store)(nil)

// NewStore builds the Store on the pools of rw.
func NewStore(rw *dbx.ReaderWriter) *Store { return newStore(dbx.NewExecutor(rw)) }

// newStore wires every repository to the same Executor. WithTx calls it again with a
// transaction-scoped Executor, so all repositories join the same transaction.
func newStore(x *dbx.Executor) *Store {
	users := NewUserRepository(x)
	roles := NewRoleRepository(x)
	permissions := NewPermissionRepository(x)
	userRoles := NewUserRoleRepository(x, roles)

	return &Store{
		x:                       x,
		UserRepository:          users,
		RoleRepository:          roles,
		PermissionRepository:    permissions,
		UserRoleRepository:      userRoles,
		RefreshTokenRepository:  NewRefreshTokenRepository(x),
		OAuthProviderRepository: NewOAuthProviderRepository(x),
		UserIdentityRepository:  NewUserIdentityRepository(x),
		AuditRepository:         NewAuditRepository(x),
		AccessRepository:        NewAccessRepository(x),
	}
}

// WithTx runs fn in one transaction on the primary. The core.Store passed to fn is bound to
// that transaction. Calling WithTx again from inside joins it.
func (s *Store) WithTx(ctx context.Context, fn func(core.Store) error) error {
	return s.x.InTx(ctx, func(tx *dbx.Executor) error { return fn(newStore(tx)) })
}
