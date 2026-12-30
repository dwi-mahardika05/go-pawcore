package core

import (
	"context"
	"time"

	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// The persistence port, implemented in the repository package.
//
// It is split into small interfaces by table, so a component can depend on just the part it
// uses (the Janitor needs two purge methods, not the whole Store). Store is the union of them
// plus WithTx; services that run transactions take a Store.
//
// Rules every implementation follows:
//   - soft-deleted rows (deleted_at set) are never returned and never counted for uniqueness;
//   - list methods take the already-normalized limit and offset (see model/paging) and return
//     the total number of live rows next to the page;
//   - lookups return constants.ErrNotFound when nothing matches;
//   - CreateUser returns constants.ErrEmailTaken, CreateRole constants.ErrRoleExists and
//     CreateIdentity constants.ErrIdentityExists on duplicates;
//   - actorID is the user who performed the change ("" for the system) and is stored in the
//     created_by / deleted_by columns.

// UserStore covers the users table.
type UserStore interface {
	CreateUser(ctx context.Context, u model.User) (model.User, error)
	UserByEmail(ctx context.Context, email string) (model.User, error)
	UserByID(ctx context.Context, id string) (model.User, error)
	// ListUsers returns one page of users (oldest first) and how many users exist in total.
	ListUsers(ctx context.Context, limit, offset int) ([]model.User, int, error)
	SoftDeleteUser(ctx context.Context, id, actorID string) error
	// SetPassword stores a new hash ("" clears it) and the must-change flag.
	SetPassword(ctx context.Context, userID, hash string, mustChange bool) error
	SetUserStatus(ctx context.Context, userID, status string) error
	MarkEmailVerified(ctx context.Context, userID string) error
	RecordLoginSuccess(ctx context.Context, userID string) error
	// RecordLoginFailure counts a failed attempt and locks the account for lockFor after maxAttempts.
	RecordLoginFailure(ctx context.Context, userID string, maxAttempts int, lockFor time.Duration) error
}

// RoleStore covers roles, role_permissions and user_roles.
type RoleStore interface {
	UserRoles(ctx context.Context, userID string) ([]string, error)
	// UserRolesByIDs returns the role names of many users in one query. Users without roles
	// are absent from the map.
	UserRolesByIDs(ctx context.Context, userIDs []string) (map[string][]string, error)
	// LoadAccess returns the user's status, roles and permissions in one round trip. With
	// fresh set it reads from the primary database, so it cannot lag behind a just-made change.
	LoadAccess(ctx context.Context, userID string, fresh bool) (model.AccessSnapshot, error)
	// CountUsersWithRole counts active, non-deleted users holding the role.
	CountUsersWithRole(ctx context.Context, roleName string) (int, error)
	CreateRole(ctx context.Context, r model.Role, actorID string) (model.Role, error)
	RoleByName(ctx context.Context, name string) (model.Role, error)
	// ListRoles returns one page of roles (by name), each with its permission codes, and how
	// many roles exist in total.
	ListRoles(ctx context.Context, limit, offset int) ([]model.Role, int, error)
	AssignRole(ctx context.Context, userID, roleName, actorID string) error
	RevokeRole(ctx context.Context, userID, roleName string) error
}

// PermissionStore covers the permissions table. Permissions are data, added by migrations.
type PermissionStore interface {
	// ListPermissions returns every permission. Core uses it to validate the codes of a new
	// role; the API lists permissions through ListPermissionsPage.
	ListPermissions(ctx context.Context) ([]model.Permission, error)
	// ListPermissionsPage returns one page of permissions (by code) and how many exist in total.
	ListPermissionsPage(ctx context.Context, limit, offset int) ([]model.Permission, int, error)
	UserPermissions(ctx context.Context, userID string) ([]string, error)
}

// SessionStore covers refresh_tokens.
type SessionStore interface {
	SaveRefreshToken(ctx context.Context, t model.RefreshToken) error
	RefreshTokenByHash(ctx context.Context, hash string) (model.RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, hash string) error
	// ConsumeRefreshToken revokes a token that is still live (not revoked, not expired) and
	// returns constants.ErrNotFound when it is not. It is a single atomic statement, so of two
	// concurrent callers with the same token exactly one succeeds.
	ConsumeRefreshToken(ctx context.Context, hash string) error
	RevokeUserRefreshTokens(ctx context.Context, userID string) error
	// PurgeRefreshTokens deletes tokens that expired or were revoked before the cutoff.
	PurgeRefreshTokens(ctx context.Context, before time.Time) (int64, error)
}

// OAuthStore covers oauth_providers and user_identities.
type OAuthStore interface {
	ProviderByCode(ctx context.Context, code string) (model.OAuthProvider, error)
	IdentityByProviderUser(ctx context.Context, providerID, providerUserID string) (model.Identity, error)
	CreateIdentity(ctx context.Context, i model.Identity) error
}

// AuditStore covers audit_logs.
type AuditStore interface {
	RecordAudit(ctx context.Context, e model.AuditEntry) error
	// PurgeAudit deletes audit entries created before the cutoff.
	PurgeAudit(ctx context.Context, before time.Time) (int64, error)
}

// Store is every table's port plus transactions.
type Store interface {
	UserStore
	RoleStore
	PermissionStore
	SessionStore
	OAuthStore
	AuditStore

	// WithTx runs fn in one database transaction: everything fn does through the Store it is
	// given commits together, and returns an error (or panics) to roll all of it back.
	// Calling WithTx on the Store passed to fn joins that transaction instead of nesting.
	// Keep fn short and do not call other services from it.
	WithTx(ctx context.Context, fn func(Store) error) error
}
