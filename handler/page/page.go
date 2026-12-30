package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	core "github.com/dwi-mahardika05/go-pawcore/core/page"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
	model "github.com/dwi-mahardika05/go-pawcore/model/page"
)

// maxPageBody is the largest request body of a page: the Tiptap document may be up to 2 MiB.
const maxPageBody = 3 << 20

// PageHandler serves static pages. Permissions are enforced by core.
//
//	GET    /api/v1/public/pages          public, published pages without content, paged
//	GET    /api/v1/public/pages/{slug}   public, a published page with its HTML
//	GET    /api/v1/pages                 page:manage, paged: ?status=draft|published&page=&limit=
//	POST   /api/v1/pages                 page:manage
//	GET    /api/v1/pages/{id}            page:manage
//	PUT    /api/v1/pages/{id}            page:manage, replaces the page
//	DELETE /api/v1/pages/{id}            page:manage
type PageHandler struct {
	pages  *core.Service
	guards handler.Guards
}

func NewPageHandler(pages *core.Service, guards handler.Guards) *PageHandler {
	return &PageHandler{pages: pages, guards: guards}
}

func (h *PageHandler) InitializeRoute(r handler.Router) {
	r.Get(handler.APIPrefix+"/public/pages", h.publicList)
	r.Get(handler.APIPrefix+"/public/pages/{slug}", h.publicGet)
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Get(handler.APIPrefix+"/pages", h.list)
		g.Post(handler.APIPrefix+"/pages", h.create)
		g.Get(handler.APIPrefix+"/pages/{id}", h.get)
		g.Put(handler.APIPrefix+"/pages/{id}", h.update)
		g.Delete(handler.APIPrefix+"/pages/{id}", h.delete)
	})
}

func (h *PageHandler) publicList(w http.ResponseWriter, r *http.Request) {
	req, err := handler.PagingFrom(r)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	list, err := h.pages.ListPublicPages(r.Context(), r.URL.Query().Get("kind"), req.Query())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	lang := r.URL.Query().Get("lang")
	handler.WriteJSON(w, http.StatusOK, dto.NewListResponse(list, func(p model.Page) dto.PublicPageResponse {
		return dto.NewPublicPageResponse(core.Localize(p, lang))
	}))
}

func (h *PageHandler) publicGet(w http.ResponseWriter, r *http.Request) {
	pg, err := h.pages.GetPublicPage(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewPublicPageResponse(core.Localize(pg, r.URL.Query().Get("lang"))))
}

func (h *PageHandler) list(w http.ResponseWriter, r *http.Request) {
	req, err := handler.PagingFrom(r)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	list, err := h.pages.ListPages(r.Context(), p, r.URL.Query().Get("kind"), r.URL.Query().Get("status"), req.Query())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewListResponse(list, dto.NewPageSummaryResponse))
}

func (h *PageHandler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	pg, err := h.pages.GetPage(r.Context(), p, chi.URLParam(r, "id"))
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewPageResponse(pg))
}

func (h *PageHandler) create(w http.ResponseWriter, r *http.Request) {
	var req dto.PageRequest
	if !handler.DecodeJSONMax(w, r, &req, maxPageBody) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	pg, err := h.pages.CreatePage(r.Context(), p, req.Input())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusCreated, dto.NewPageResponse(pg))
}

func (h *PageHandler) update(w http.ResponseWriter, r *http.Request) {
	var req dto.PageRequest
	if !handler.DecodeJSONMax(w, r, &req, maxPageBody) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	pg, err := h.pages.UpdatePage(r.Context(), p, chi.URLParam(r, "id"), req.Input())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewPageResponse(pg))
}

func (h *PageHandler) delete(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	if err := h.pages.DeletePage(r.Context(), p, chi.URLParam(r, "id")); err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteNoContent(w)
}
