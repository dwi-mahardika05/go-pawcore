package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	core "github.com/dwi-mahardika05/go-pawcore/core/site"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// SettingHandler serves the site settings. Permissions are enforced by core.
//
//	GET /api/v1/public/settings   public: the settings the landing page may read
//	GET /api/v1/settings          setting:manage: every setting
//	PUT /api/v1/settings          setting:manage, body {"values": {"site_name": "..."}}
type SettingHandler struct {
	site   *core.Service
	guards handler.Guards
}

func NewSettingHandler(site *core.Service, guards handler.Guards) *SettingHandler {
	return &SettingHandler{site: site, guards: guards}
}

func (h *SettingHandler) InitializeRoute(r handler.Router) {
	r.Get(handler.APIPrefix+"/public/settings", h.public)
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Get(handler.APIPrefix+"/settings", h.list)
		g.Put(handler.APIPrefix+"/settings", h.update)
	})
}

func (h *SettingHandler) public(w http.ResponseWriter, r *http.Request) {
	list, err := h.site.PublicSettings(r.Context())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewSettingListResponse(list))
}

func (h *SettingHandler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	list, err := h.site.Settings(r.Context(), p)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewSettingListResponse(list))
}

func (h *SettingHandler) update(w http.ResponseWriter, r *http.Request) {
	var req dto.UpdateSettingsRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	list, err := h.site.UpdateSettings(r.Context(), p, req.Values)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewSettingListResponse(list))
}
