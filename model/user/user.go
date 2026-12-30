package model

import "time"

type User struct {
	ID                  string
	Email               string
	EmailVerifiedAt     *time.Time
	Name                string
	PasswordHash        string // empty for accounts that only sign in with OAuth
	Status              string
	MustChangePassword  bool
	FailedLoginAttempts int
	LockedUntil         *time.Time
	LastLoginAt         *time.Time
	PasswordChangedAt   *time.Time
	Roles               []string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type OAuthProvider struct {
	ID          string
	Code        string
	Name        string
	AuthURL     string
	TokenURL    string
	UserInfoURL string
	Scopes      []string
	Enabled     bool
}

// Identity links a user to an account at an OAuth provider.
type Identity struct {
	ID             string
	UserID         string
	ProviderID     string
	ProviderUserID string
	Email          string
}
