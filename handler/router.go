package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// APIPrefix is the path every versioned API route lives under.
var APIPrefix = "/api/v1"

type Router = *chi.Mux

// Handler is implemented by every HTTP handler; InitializeRoute registers its routes.
type Handler interface {
	InitializeRoute(r Router)
}

// Middleware is a plain net/http middleware.
type Middleware = func(http.Handler) http.Handler

// Guards are the middlewares that protect routes. Handlers receive them from the server
// package, so they never build authentication themselves.
type Guards struct {
	// Authenticated needs a valid access token and puts the Principal in the request context.
	Authenticated Middleware
	// Ready is Authenticated plus "has already changed the initial password".
	Ready Middleware
}

func NewGuards(a middleware.Authenticator) Guards {
	authn := middleware.Authenticate(a, WriteError)
	ready := middleware.RequirePasswordChanged(WriteError)
	return Guards{
		Authenticated: authn,
		Ready:         func(next http.Handler) http.Handler { return authn(ready(next)) },
	}
}

// NewRouter builds the router with the common middleware. trustProxyHeaders lets chi read the
// caller's address from X-Forwarded-For / X-Real-IP; turn it off when the service is reachable
// without a proxy in front, because then any client could fake its address (and get around
// the per-address limit of the contact form). extra middlewares (CORS, for one) run after the
// request id, real IP, logging and panic recovery, and before any route is matched.
func NewRouter(trustProxyHeaders bool, extra ...Middleware) Router {
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	if trustProxyHeaders {
		r.Use(chimw.RealIP)
	}
	r.Use(middleware.RequestLogger, chimw.Recoverer)
	r.Use(extra...)
	return r
}

// Mount registers a plain net/http handler. A trailing "*" matches a subtree.
func Mount(r Router, method, path string, h http.Handler) {
	r.Method(method, path, h)
}
