package dto

import (
	"time"

	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// UserResponse is the public view of a user. It never carries the password hash or the
// lockout counters.
type UserResponse struct {
	ID                 string     `json:"id"`
	Email              string     `json:"email"`
	EmailVerified      bool       `json:"email_verified"`
	Name               string     `json:"name"`
	Status             string     `json:"status"`
	MustChangePassword bool       `json:"must_change_password"`
	Roles              []string   `json:"roles"`
	LastLoginAt        *time.Time `json:"last_login_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func NewUserResponse(u model.User) UserResponse {
	return UserResponse{
		ID:                 u.ID,
		Email:              u.Email,
		EmailVerified:      u.EmailVerifiedAt != nil,
		Name:               u.Name,
		Status:             u.Status,
		MustChangePassword: u.MustChangePassword,
		Roles:              nonNil(u.Roles),
		LastLoginAt:        u.LastLoginAt,
		CreatedAt:          u.CreatedAt,
		UpdatedAt:          u.UpdatedAt,
	}
}

// MeResponse is what the caller is allowed to do right now (the authenticated principal).
type MeResponse struct {
	UserID             string   `json:"user_id"`
	Email              string   `json:"email"`
	Roles              []string `json:"roles"`
	Permissions        []string `json:"permissions"`
	MustChangePassword bool     `json:"must_change_password"`
}

func NewMeResponse(p model.Principal) MeResponse {
	return MeResponse{
		UserID:             p.UserID,
		Email:              p.Email,
		Roles:              nonNil(p.Roles),
		Permissions:        nonNil(p.Permissions),
		MustChangePassword: p.MustChangePassword,
	}
}
