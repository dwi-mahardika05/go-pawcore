package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// ErrorFunc writes the HTTP response for an error. The handler package supplies it, so every
// failure, inside or outside a middleware, has the same JSON shape and status mapping.
type ErrorFunc func(w http.ResponseWriter, r *http.Request, err error)

// Authenticator verifies an access token and returns who the caller is right now.
// core.AuthService implements it.
type Authenticator interface {
	Authenticate(ctx context.Context, accessToken string) (model.Principal, error)
}

type principalKey struct{}

// PrincipalFrom returns the caller put in the context by Authenticate.
func PrincipalFrom(ctx context.Context) (model.Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(model.Principal)
	return p, ok
}

// Authenticate requires "Authorization: Bearer <access token>" and stores the Principal in the
// request context. Permissions are not checked here: core checks them per operation.
func Authenticate(a Authenticator, fail ErrorFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearerToken(r)
			if !ok {
				fail(w, r, constants.ErrUnauthenticated)
				return
			}
			p, err := a.Authenticate(r.Context(), token)
			if err != nil {
				fail(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
		})
	}
}

// RequirePasswordChanged blocks callers who still have to change their password (the seeded or
// bootstrap administrator). It must run after Authenticate. Leave it off the routes that let
// them fix that: /me, /me/password and logout.
func RequirePasswordChanged(fail ErrorFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if p, ok := PrincipalFrom(r.Context()); ok && p.MustChangePassword {
				fail(w, r, constants.ErrPasswordChangeRequired)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}
