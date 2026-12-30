package model

import "time"

// RefreshToken is stored hashed; the raw token is only ever seen by the client.
type RefreshToken struct {
	ID        string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
}

// AuditEntry is one row of the append-only audit log.
type AuditEntry struct {
	ActorID    string
	Action     string
	EntityType string
	EntityID   string
	Metadata   map[string]any
}

// Principal is the authenticated caller with the permissions it holds right now.
type Principal struct {
	UserID             string
	Email              string
	Roles              []string
	Permissions        []string
	MustChangePassword bool
}

func (p Principal) Can(permission string) bool {
	for _, x := range p.Permissions {
		if x == permission {
			return true
		}
	}
	return false
}

// AccessSnapshot is everything Authenticate needs to know about a user, loaded in one round trip.
type AccessSnapshot struct {
	Principal         Principal
	Status            string
	PasswordChangedAt *time.Time
}
