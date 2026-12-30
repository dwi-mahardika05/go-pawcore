package dto

import core "github.com/dwi-mahardika05/go-pawcore/core/user"

type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"` // may be empty for accounts that have no password yet
	NewPassword     string `json:"new_password"`
}

// OAuthCallbackRequest carries the query parameters the provider sends back. The provider code
// comes from the route (/auth/oauth/{provider}/callback), not from the body.
type OAuthCallbackRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

type OAuthStartResponse struct {
	AuthURL string `json:"auth_url"`
	State   string `json:"state"` // the handler also sets it as a cookie and compares it on callback
}

type TokenResponse struct {
	AccessToken        string `json:"access_token"`
	RefreshToken       string `json:"refresh_token"`
	TokenType          string `json:"token_type"`
	ExpiresIn          int64  `json:"expires_in"` // seconds
	MustChangePassword bool   `json:"must_change_password"`
}

func NewTokenResponse(t core.Tokens) TokenResponse {
	return TokenResponse{
		AccessToken:        t.AccessToken,
		RefreshToken:       t.RefreshToken,
		TokenType:          "Bearer",
		ExpiresIn:          t.ExpiresIn,
		MustChangePassword: t.MustChangePassword,
	}
}

func NewOAuthStartResponse(authURL, state string) OAuthStartResponse {
	return OAuthStartResponse{AuthURL: authURL, State: state}
}
