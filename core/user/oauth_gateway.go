package core

import (
	"context"

	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// OAuthClient holds the credentials this service has at one OAuth provider.
type OAuthClient struct {
	ClientID     string
	ClientSecret string
}

// OAuthProfile is what a provider tells us about the account that signed in.
type OAuthProfile struct {
	ID            string
	Email         string
	Name          string
	EmailVerified bool
}

// OAuthGateway is the port to the outside world for OAuth: it builds the consent URL and, after
// the browser comes back, trades the code for the provider's profile. All network access lives
// behind it (see package oauthclient), so core itself never touches HTTP.
//
// FetchProfile returns an error wrapping constants.ErrUnavailable when the provider cannot be
// reached right now (for example an open circuit breaker); any other error means the exchange failed.
type OAuthGateway interface {
	AuthCodeURL(p model.OAuthProvider, c OAuthClient, redirectURL, state string) string
	FetchProfile(ctx context.Context, p model.OAuthProvider, c OAuthClient, redirectURL, code string) (OAuthProfile, error)
}
