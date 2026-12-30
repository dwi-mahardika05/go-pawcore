// Package oauthclient implements core.OAuthGateway over HTTP. It is the only place that talks
// to OAuth providers; core depends on the interface, not on this package.
package oauthclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	core "github.com/dwi-mahardika05/go-pawcore/core/user"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
	"github.com/dwi-mahardika05/go-paw-kit/breaker"
)

// Gateway talks to OAuth providers with the HTTP client it is given. Give it a client built by
// NewBreakerClient so an unhealthy provider is cut off instead of piling up requests.
type Gateway struct{ http *http.Client }

var _ core.OAuthGateway = (*Gateway)(nil)

func New(httpClient *http.Client) *Gateway {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Gateway{http: httpClient}
}

func config(p model.OAuthProvider, c core.OAuthClient, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		Endpoint:     oauth2.Endpoint{AuthURL: p.AuthURL, TokenURL: p.TokenURL},
		RedirectURL:  redirectURL,
		Scopes:       p.Scopes,
	}
}

func (g *Gateway) AuthCodeURL(p model.OAuthProvider, c core.OAuthClient, redirectURL, state string) string {
	return config(p, c, redirectURL).AuthCodeURL(state)
}

// FetchProfile exchanges the authorization code and reads the provider's profile of the user.
// An open circuit breaker is reported as constants.ErrUnavailable.
func (g *Gateway) FetchProfile(ctx context.Context, p model.OAuthProvider, c core.OAuthClient, redirectURL, code string) (core.OAuthProfile, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, g.http)
	cfg := config(p, c, redirectURL)
	tok, err := cfg.Exchange(ctx, code)
	if err != nil {
		return core.OAuthProfile{}, wrap("exchange code", err)
	}
	prof, err := fetchProfile(ctx, p, cfg.Client(ctx, tok))
	if err != nil {
		return core.OAuthProfile{}, wrap("fetch profile", err)
	}
	return prof, nil
}

func wrap(what string, err error) error {
	if errors.Is(err, breaker.ErrOpen) {
		return fmt.Errorf("%s: %w: %w", what, constants.ErrUnavailable, err)
	}
	return fmt.Errorf("%s: %w", what, err)
}
