package handler

import (
	"net/http"
	"os"
	"path"
	"path/filepath"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	core "github.com/dwi-mahardika05/go-pawcore/core/plugin"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

const maxPluginUpload = 200 << 20 // 200 MiB

// PluginHandler manages plugins and is the gateway to them. Permissions are enforced by core.
//
//	GET    /api/v1/plugin-manager                  plugin:manage, installed plugins
//	POST   /api/v1/plugin-manager/install          plugin:manage, multipart: file (zip), sha256 (optional)
//	POST   /api/v1/plugin-manager/{name}/enable    plugin:manage
//	POST   /api/v1/plugin-manager/{name}/disable   plugin:manage
//	DELETE /api/v1/plugin-manager/{name}           plugin:manage
//	GET    /api/v1/plugin-manager/active           signed in: running plugins + menu for the admin frontend
//	ANY    /api/v1/plugins/{name}/*                signed in: forwarded to the plugin (its access_permission applies)
//	GET    /api/v1/plugin-assets/{name}/{version}/* public: the plugin's built frontend (script, css)
type PluginHandler struct {
	limiter window
	svc     *core.Service
	guards  handler.Guards
}

func NewPluginHandler(svc *core.Service, guards handler.Guards) *PluginHandler {
	return &PluginHandler{svc: svc, guards: guards}
}

func (h *PluginHandler) InitializeRoute(r handler.Router) {
	// Public on purpose: the browser loads these with <script src> and <link href>, which cannot
	// send an Authorization header. They are the same files for everyone and hold no secrets;
	// what a plugin's API returns is protected by the guard below.
	r.Get(handler.APIPrefix+"/plugin-assets/{name}/{version}/*", h.asset)

	// Anonymous and read-only, off unless an administrator enabled it for the plugin.
	r.Get(handler.APIPrefix+"/public/plugins/{name}/*", h.public)
	r.Post(handler.APIPrefix+"/public/plugins/{name}/*", h.public)

	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Get(handler.APIPrefix+"/plugin-manager", h.list)
		g.Get(handler.APIPrefix+"/plugin-manager/active", h.active)
		g.Post(handler.APIPrefix+"/plugin-manager/install", h.install)
		g.Post(handler.APIPrefix+"/plugin-manager/{name}/enable", h.enable(true))
		g.Post(handler.APIPrefix+"/plugin-manager/{name}/disable", h.enable(false))
		g.Delete(handler.APIPrefix+"/plugin-manager/{name}", h.uninstall)
		g.Post(handler.APIPrefix+"/plugin-manager/{name}/public", h.setPublic)

		// One catch-all for every plugin: installing a plugin never adds a route, which is why no
		// restart is needed.
		g.HandleFunc(handler.APIPrefix+"/plugins/{name}", h.proxy)
		g.HandleFunc(handler.APIPrefix+"/plugins/{name}/*", h.proxy)
	})
}

func (h *PluginHandler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	list, err := h.svc.List(r.Context(), p)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewPluginListResponse(list))
}

func (h *PluginHandler) active(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	handler.WriteJSON(w, http.StatusOK, dto.NewActivePluginListResponse(h.svc.Active(r.Context(), p), handler.APIPrefix))
}

func (h *PluginHandler) install(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPluginUpload)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		status, code := http.StatusBadRequest, "invalid_form"
		if _, tooBig := err.(*http.MaxBytesError); tooBig {
			status, code = http.StatusRequestEntityTooLarge, "request_too_large"
		}
		handler.WriteJSON(w, status, dto.ErrorResponse{Code: code, Message: "send the plugin as multipart/form-data with a zip in the field \"file\" (max 200 MB)"})
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		handler.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Code: "invalid_input", Message: "the field \"file\" is required"})
		return
	}
	defer f.Close()

	p, _ := middleware.PrincipalFrom(r.Context())
	pl, err := h.svc.Install(r.Context(), p, f, hdr.Size, r.FormValue("sha256"))
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusCreated, dto.NewPluginResponse(pl))
}

func (h *PluginHandler) enable(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		pl, err := h.svc.SetEnabled(r.Context(), p, chi.URLParam(r, "name"), on)
		if err != nil {
			handler.WriteError(w, r, err)
			return
		}
		handler.WriteJSON(w, http.StatusOK, dto.NewPluginResponse(pl))
	}
}

func (h *PluginHandler) uninstall(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	if err := h.svc.Uninstall(r.Context(), p, chi.URLParam(r, "name")); err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteNoContent(w)
}

func (h *PluginHandler) proxy(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	err := h.svc.Forward(w, r, p, chi.URLParam(r, "name"), chi.URLParam(r, "*"),
		handler.ClientIP(r), chimw.GetReqID(r.Context()))
	if err != nil {
		handler.WriteError(w, r, err) // only reached before anything was written to w
	}
}

func (h *PluginHandler) asset(w http.ResponseWriter, r *http.Request) {
	dir, err := h.svc.AssetDir(chi.URLParam(r, "name"), chi.URLParam(r, "version"))
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	// path.Clean on a rooted path removes every "..", so the result cannot leave dir.
	file := filepath.Join(dir, filepath.FromSlash(path.Clean("/"+chi.URLParam(r, "*"))))
	if st, err := os.Stat(file); err != nil || st.IsDir() {
		handler.WriteError(w, r, constants.ErrNotFound)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // the URL holds the version
	http.ServeFile(w, r, file)
}
