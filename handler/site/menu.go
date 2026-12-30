package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	core "github.com/dwi-mahardika05/go-pawcore/core/site"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// MenuHandler serves the navigation menus (header and footer). Permissions are enforced by core.
//
//	GET /api/v1/public/menus        public: active items only
//	GET /api/v1/menus               setting:manage: every item
//	PUT /api/v1/menus/{location}    setting:manage, replaces the whole menu; location is header or footer
type MenuHandler struct {
	site   *core.Service
	guards handler.Guards
}

func NewMenuHandler(site *core.Service, guards handler.Guards) *MenuHandler {
	return &MenuHandler{site: site, guards: guards}
}

func (h *MenuHandler) InitializeRoute(r handler.Router) {
	r.Get(handler.APIPrefix+"/public/menus", h.public)
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Get(handler.APIPrefix+"/menus", h.list)
		g.Put(handler.APIPrefix+"/menus/{location}", h.set)
	})
}

func (h *MenuHandler) public(w http.ResponseWriter, r *http.Request) {
	list, err := h.site.PublicMenus(r.Context())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewMenuListResponse(list))
}

func (h *MenuHandler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	list, err := h.site.Menus(r.Context(), p)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewMenuListResponse(list))
}

func (h *MenuHandler) set(w http.ResponseWriter, r *http.Request) {
	var req dto.SetMenuRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	m, err := h.site.SetMenu(r.Context(), p, chi.URLParam(r, "location"), req.Model())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewMenuResponse(m))
}
