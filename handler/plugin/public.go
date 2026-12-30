package handler

import (
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// window is a small fixed-window limiter per address. It is generous because a server-rendering
// landing site makes its visitors' requests from few addresses.
type window struct {
	mu    sync.Mutex
	start time.Time
	count map[string]int
}

const perMinute = 600

func (l *window) allow(key string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); l.count == nil || now.Sub(l.start) >= time.Minute {
		l.start, l.count = now, map[string]int{}
	}
	l.count[key]++
	return l.count[key] <= limit
}

func (h *PluginHandler) public(w http.ResponseWriter, r *http.Request) {
	ip := handler.ClientIP(r)
	// writes get a much smaller allowance than reads
	if !h.limiter.allow(ip, perMinute) || (r.Method == http.MethodPost && !h.limiter.allow("post:"+ip, 20)) {
		handler.WriteError(w, r, constants.ErrRateLimited)
		return
	}
	if err := h.svc.ForwardPublic(w, r, chi.URLParam(r, "name"), chi.URLParam(r, "*"), ip, chimw.GetReqID(r.Context())); err != nil {
		handler.WriteError(w, r, err)
	}
}

func (h *PluginHandler) setPublic(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	pl, err := h.svc.SetPublic(r.Context(), p, chi.URLParam(r, "name"), req.Enabled)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewPluginResponse(pl))
}
