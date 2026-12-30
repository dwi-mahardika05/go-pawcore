// Package locale serves languages and interface texts.
package locale

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	core "github.com/dwi-mahardika05/go-pawcore/core/locale"
	"github.com/dwi-mahardika05/go-pawcore/external/geoip"
	"github.com/dwi-mahardika05/go-pawcore/external/translator"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// Handler serves the locale API. Permissions are enforced by core.
type Handler struct {
	svc    *core.Service
	guards handler.Guards
}

// NewHandler returns a Handler.
func NewHandler(svc *core.Service, guards handler.Guards) *Handler {
	return &Handler{svc: svc, guards: guards}
}

// InitializeRoute registers the routes.
func (h *Handler) InitializeRoute(r handler.Router) {
	r.Get(handler.APIPrefix+"/public/i18n", h.active)
	r.Get(handler.APIPrefix+"/public/i18n/{scope}/{code}", h.public)
	r.Get(handler.APIPrefix+"/public/geo", h.geo)
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Get(handler.APIPrefix+"/locales", h.list)
		g.Post(handler.APIPrefix+"/locales", h.add)
		g.Patch(handler.APIPrefix+"/locales/{code}", h.setActive)
		g.Delete(handler.APIPrefix+"/locales/{code}", h.remove)
		g.Get(handler.APIPrefix+"/translations/{scope}/{code}", h.texts)
		g.Put(handler.APIPrefix+"/translations/{scope}/{code}", h.save)
		g.Post(handler.APIPrefix+"/translations/{scope}/{code}/auto", h.translate)
		g.Get(handler.APIPrefix+"/translator", h.config)
		g.Put(handler.APIPrefix+"/translator", h.saveConfig)
	})
}

func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	if v == nil {
		handler.WriteNoContent(w)
		return
	}
	handler.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) active(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Active(r.Context())
	reply(w, r, list, err)
}

func (h *Handler) public(w http.ResponseWriter, r *http.Request) {
	texts, err := h.svc.Public(r.Context(), chi.URLParam(r, "scope"), chi.URLParam(r, "code"))
	reply(w, r, texts, err)
}

func (h *Handler) geo(w http.ResponseWriter, r *http.Request) {
	handler.WriteJSON(w, http.StatusOK, map[string]string{"country": geoip.Country(r.Context(), handler.ClientIP(r))})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	list, err := h.svc.Locales(r.Context(), p)
	reply(w, r, list, err)
}

func (h *Handler) add(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Name string }
	if !handler.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	reply(w, r, nil, h.svc.Add(r.Context(), p, in.Code, in.Name))
}

func (h *Handler) setActive(w http.ResponseWriter, r *http.Request) {
	var in struct{ Active, Force bool }
	if !handler.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	missing, err := h.svc.SetActive(r.Context(), p, chi.URLParam(r, "code"), in.Active, in.Force)
	if err == nil && len(missing) > 0 {
		handler.WriteJSON(w, http.StatusConflict, map[string]any{"code": "untranslated", "message": "some texts are not translated", "missing": missing})
		return
	}
	reply(w, r, nil, err)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	reply(w, r, nil, h.svc.Delete(r.Context(), p, chi.URLParam(r, "code")))
}

func (h *Handler) texts(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	texts, err := h.svc.Texts(r.Context(), p, chi.URLParam(r, "scope"), chi.URLParam(r, "code"))
	reply(w, r, texts, err)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Values      map[string]string `json:"values"`
		OnlyMissing bool              `json:"only_missing"`
	}
	if !handler.DecodeJSONMax(w, r, &in, 2<<20) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	reply(w, r, nil, h.svc.Save(r.Context(), p, chi.URLParam(r, "scope"), chi.URLParam(r, "code"), in.Values, !in.OnlyMissing))
}

func (h *Handler) translate(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	done, remaining, err := h.svc.Translate(r.Context(), p, chi.URLParam(r, "scope"), r.URL.Query().Get("menu"), chi.URLParam(r, "code"))
	reply(w, r, map[string]int{"translated": done, "remaining": remaining}, err)
}

func (h *Handler) config(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	c, hasKey, err := h.svc.Config(r.Context(), p)
	reply(w, r, map[string]any{"config": c, "has_api_key": hasKey}, err)
}

func (h *Handler) saveConfig(w http.ResponseWriter, r *http.Request) {
	var in translator.Config
	if !handler.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	reply(w, r, nil, h.svc.SaveConfig(r.Context(), p, in))
}
