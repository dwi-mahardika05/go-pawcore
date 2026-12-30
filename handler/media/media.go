package handler

import (
	"io"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"

	core "github.com/dwi-mahardika05/go-pawcore/core/media"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// Handler serves uploads and the file manager.
//
//	POST /api/v1/media                                   multipart "file": public landing image -> {url}
//	POST /api/v1/files/upload                            multipart "file", bucket, prefix -> {key}
//	GET /api/v1/files/buckets                            list (buckets are not created here)
//	POST /api/v1/files/folders                           {bucket, prefix}: create a folder
//	GET /api/v1/files/buckets/{bucket}/files             browse
//	GET /api/v1/files/buckets/{bucket}/download-url      signed link
//	DELETE /api/v1/files/buckets/{bucket}/object?key=    delete
type Handler struct {
	svc    *core.Service
	guards handler.Guards
}

func NewHandler(svc *core.Service, guards handler.Guards) *Handler {
	return &Handler{svc: svc, guards: guards}
}

func (h *Handler) InitializeRoute(r handler.Router) {
	const files = "/files/buckets"
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Post(handler.APIPrefix+"/media", h.image)
		g.Get(handler.APIPrefix+"/media", h.library)
		g.Post(handler.APIPrefix+"/files/upload", h.file)
		g.Get(handler.APIPrefix+files, h.buckets)
		g.Post(handler.APIPrefix+"/files/folders", h.createFolder)
		g.Get(handler.APIPrefix+files+"/{bucket}/files", h.forward("/files", "prefix", "q", "sort", "order", "page", "page_size"))
		g.Get(handler.APIPrefix+files+"/{bucket}/download-url", h.forward("/download-url", "key", "name"))
		g.Delete(handler.APIPrefix+files+"/{bucket}/object", h.forward("/object", "key"))
	})
}

func (h *Handler) forward(suffix string, params ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		target := "/api/v1/buckets"
		if b := chi.URLParam(r, "bucket"); b != "" {
			target += "/" + url.PathEscape(b) + suffix
		}
		q := url.Values{}
		for _, k := range params {
			if v := r.URL.Query().Get(k); v != "" {
				q.Set(k, v)
			}
		}
		h.call(w, r, r.Method, target, q, nil)
	}
}

func (h *Handler) buckets(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	data, err := h.svc.Buckets(r.Context(), p)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, data)
}

func (h *Handler) createFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Bucket string `json:"bucket"`
		Prefix string `json:"prefix"`
	}
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	if err := h.svc.CreateFolder(r.Context(), p, req.Bucket, req.Prefix); err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteNoContent(w)
}

func (h *Handler) call(w http.ResponseWriter, r *http.Request, method, target string, q url.Values, body any) {
	p, _ := middleware.PrincipalFrom(r.Context())
	data, err := h.svc.Forward(r.Context(), p, method, target, q, body)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	if data == nil {
		handler.WriteNoContent(w)
		return
	}
	handler.WriteJSON(w, http.StatusOK, data)
}

// library serves GET /api/v1/media?folder=&q=&page= (the public folder only).
func (h *Handler) library(w http.ResponseWriter, r *http.Request) {
	q := url.Values{"page_size": {"48"}}
	for _, k := range []string{"q", "page"} {
		if v := r.URL.Query().Get(k); v != "" {
			q.Set(k, v)
		}
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	data, err := h.svc.Library(r.Context(), p, r.URL.Query().Get("folder"), q)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, data)
}

// readFile reads the multipart "file", refusing more than max bytes.
func readFile(w http.ResponseWriter, r *http.Request, max int64) ([]byte, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, max+1<<20)
	f, head, err := r.FormFile("file")
	if err == nil {
		defer f.Close()
		var content []byte
		content, err = io.ReadAll(io.LimitReader(f, max+1))
		if err == nil && int64(len(content)) <= max {
			return content, head.Filename, true
		}
	}
	handler.WriteError(w, r, validate.Invalid("a file is required, within the size limit"))
	return nil, "", false
}

func (h *Handler) image(w http.ResponseWriter, r *http.Request) {
	content, name, ok := readFile(w, r, core.MaxImageBytes)
	if !ok {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	u, err := h.svc.UploadImage(r.Context(), p, name, content)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusCreated, map[string]string{"url": u})
}

func (h *Handler) file(w http.ResponseWriter, r *http.Request) {
	content, name, ok := readFile(w, r, core.MaxFileBytes)
	if !ok {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	key, err := h.svc.UploadFile(r.Context(), p, r.FormValue("bucket"), r.FormValue("prefix"), name, content)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusCreated, map[string]string{"key": key})
}
