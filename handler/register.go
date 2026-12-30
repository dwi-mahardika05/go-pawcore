package handler

import (
	"context"
	"log"
	"net/http"
	"time"
)

// RegisterHandler mounts the health endpoints and every handler passed in.
//
//	GET /hc, /livez  liveness: the process is up
//	GET /readyz      readiness: not shutting down and dependencies reachable (see ready)
//
// Adding a transport or a feature means implementing Handler and passing it here
// from the server package; this file does not change.
func RegisterHandler(r Router, ready func(context.Context) error, handlers ...Handler) {
	live := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeStatus(w, http.StatusOK, "ok")
	})
	Mount(r, http.MethodGet, "/hc", live)
	Mount(r, http.MethodGet, "/livez", live)
	Mount(r, http.MethodGet, "/readyz", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if ready != nil {
			if err := ready(ctx); err != nil {
				log.Printf("readiness check failed: %v", err)
				writeStatus(w, http.StatusServiceUnavailable, "not ready")
				return
			}
		}
		writeStatus(w, http.StatusOK, "ready")
	}))
	Mount(r, http.MethodGet, "/swagger.yaml", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.ServeFile(w, req, "./swagger.yaml")
	}))
	Mount(r, http.MethodGet, "/swagger/*", http.StripPrefix("/swagger/", http.FileServer(http.Dir("./static/swagger-ui"))))

	for _, h := range handlers {
		h.InitializeRoute(r)
	}
}

func writeStatus(w http.ResponseWriter, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(`{"status":"` + status + `"}`))
}
