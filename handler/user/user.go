package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	core "github.com/dwi-mahardika05/go-pawcore/core/user"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// UserHandler serves reading and deleting users. Permissions are enforced by core.
//
//	GET    /api/v1/users         user:list, paged: ?page=&limit=
//	GET    /api/v1/users/{id}    yourself, or user:read
//	DELETE /api/v1/users/{id}    user:delete
type UserHandler struct {
	users  *core.UserService
	guards handler.Guards
}

func NewUserHandler(users *core.UserService, guards handler.Guards) *UserHandler {
	return &UserHandler{users: users, guards: guards}
}

func (h *UserHandler) InitializeRoute(r handler.Router) {
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Get(handler.APIPrefix+"/users", h.list)
		g.Get(handler.APIPrefix+"/users/{id}", h.get)
		g.Delete(handler.APIPrefix+"/users/{id}", h.delete)
	})
}

func (h *UserHandler) list(w http.ResponseWriter, r *http.Request) {
	req, err := handler.PagingFrom(r)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	users, err := h.users.ListUsers(r.Context(), p, req.Query())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewListResponse(users, dto.NewUserResponse))
}

func (h *UserHandler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	u, err := h.users.GetUser(r.Context(), p, chi.URLParam(r, "id"))
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewUserResponse(u))
}

func (h *UserHandler) delete(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	if err := h.users.DeleteUser(r.Context(), p, chi.URLParam(r, "id")); err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteNoContent(w)
}
