package constants

import "errors"

var (
	ErrNotFound               = errors.New("not found")
	ErrInvalid                = errors.New("invalid input")
	ErrEmailTaken             = errors.New("email already registered")
	ErrRoleExists             = errors.New("role already exists")
	ErrIdentityExists         = errors.New("account already linked")
	ErrSlugTaken              = errors.New("slug already in use")
	ErrRateLimited            = errors.New("too many requests")
	ErrInvalidCredentials     = errors.New("invalid email or password")
	ErrUnauthenticated        = errors.New("unauthenticated")
	ErrForbidden              = errors.New("permission denied")
	ErrPasswordChangeRequired = errors.New("password change required")
	ErrUnavailable            = errors.New("dependency unavailable")
)
