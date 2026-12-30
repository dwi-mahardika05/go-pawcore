package middleware

import (
	"net/http"
	"strings"
)

// CORS lets browsers on the listed origins call the API from another address (the admin panel
// or the landing page served from their own domain).
//
// allowed holds exact origins such as "https://admin.example.com" (scheme, host and optional port,
// no path), or the single entry "*" for any origin. An empty list turns CORS off: no headers are
// added, so browsers keep to same-origin calls.
//
// Credentials are never allowed: the API authenticates with a bearer token in the Authorization
// header, not with cookies, so a page on another origin cannot ride on the visitor's session.
//
// A preflight (OPTIONS with Access-Control-Request-Method) from an allowed origin is answered here
// with 204 and never reaches a route. Requests from other origins pass through unchanged and
// simply get no CORS headers, which makes the browser block the response.
func CORS(allowed []string) func(http.Handler) http.Handler {
	origins := make(map[string]struct{}, len(allowed))
	any := false
	for _, o := range allowed {
		o = strings.ToLower(strings.TrimRight(strings.TrimSpace(o), "/"))
		switch o {
		case "":
		case "*":
			any = true
		default:
			origins[o] = struct{}{}
		}
	}
	if !any && len(origins) == 0 {
		return func(next http.Handler) http.Handler { return next }
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// The answer depends on the Origin header, so caches must key on it.
			w.Header().Add("Vary", "Origin")

			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}
			if !any {
				if _, ok := origins[strings.ToLower(origin)]; !ok {
					next.ServeHTTP(w, r)
					return
				}
			}

			if any {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h := w.Header()
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
