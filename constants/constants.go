package constants

// Built-in roles, created by the seed migration.
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// DefaultAdminID is the administrator created by the seed migration (admin@example.com).
// It ships with a well-known password, so production disables it unless it has been taken over.
const (
	DefaultAdminID    = "00000000-0000-4000-8000-000000002001"
	DefaultAdminEmail = "admin@example.com"
)

const (
	StatusActive    = "active"
	StatusSuspended = "suspended"
	StatusPending   = "pending"
)

// Permissions are not declared here: they live in the permissions table (see
// db/00003_permissions.sql) and are read from the database at runtime.
