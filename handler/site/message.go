package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"fmt"
	"github.com/dwi-mahardika05/go-pawcore/constants"
	core "github.com/dwi-mahardika05/go-pawcore/core/site"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// MessageHandler serves the contact form and its inbox. Permissions are enforced by core.
//
//	POST   /api/v1/public/contact   public, rate limited per address
//	GET    /api/v1/messages         message:manage, paged: ?status=read|unread&page=&limit=
//	PATCH  /api/v1/messages/{id}    message:manage, body {"read": true}
//	DELETE /api/v1/messages/{id}    message:manage
type MessageHandler struct {
	site   *core.Service
	guards handler.Guards
}

func NewMessageHandler(site *core.Service, guards handler.Guards) *MessageHandler {
	return &MessageHandler{site: site, guards: guards}
}

func (h *MessageHandler) InitializeRoute(r handler.Router) {
	r.Post(handler.APIPrefix+"/public/contact", h.submit)
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Get(handler.APIPrefix+"/messages", h.list)
		g.Patch(handler.APIPrefix+"/messages/{id}", h.setRead)
		g.Delete(handler.APIPrefix+"/messages/{id}", h.delete)
	})
}

func (h *MessageHandler) submit(w http.ResponseWriter, r *http.Request) {
	var req dto.ContactRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.site.SubmitContact(r.Context(), req.Input(handler.ClientIP(r), r.UserAgent())); err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteNoContent(w)
}

func (h *MessageHandler) list(w http.ResponseWriter, r *http.Request) {
	req, err := handler.PagingFrom(r)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	list, err := h.site.ListMessages(r.Context(), p, r.URL.Query().Get("status"), req.Query())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewMessageListResponse(list))
}

func (h *MessageHandler) setRead(w http.ResponseWriter, r *http.Request) {
	var req dto.SetMessageReadRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	if req.Read == nil {
		handler.WriteError(w, r, fmt.Errorf("%w: read is required", constants.ErrInvalid))
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	m, err := h.site.SetMessageRead(r.Context(), p, chi.URLParam(r, "id"), *req.Read)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewMessageResponse(m))
}

func (h *MessageHandler) delete(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	if err := h.site.DeleteMessage(r.Context(), p, chi.URLParam(r, "id")); err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteNoContent(w)
}
