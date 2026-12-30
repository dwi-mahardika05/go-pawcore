package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	core "github.com/dwi-mahardika05/go-pawcore/core/user"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

// RoleHandler serves roles, permissions and role assignment. Permissions are enforced by core.
//
//	GET    /api/v1/roles                    role:read, paged: ?page=&limit=
//	POST   /api/v1/roles                    role:manage
//	GET    /api/v1/permissions              role:read, paged: ?page=&limit=
//	POST   /api/v1/users/{id}/roles         role:assign, body {"role": "..."}
//	DELETE /api/v1/users/{id}/roles/{role}  role:assign
type RoleHandler struct {
	roles  *core.RoleService
	guards handler.Guards
}

func NewRoleHandler(roles *core.RoleService, guards handler.Guards) *RoleHandler {
	return &RoleHandler{roles: roles, guards: guards}
}

func (h *RoleHandler) InitializeRoute(r handler.Router) {
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Ready)
		g.Get(handler.APIPrefix+"/roles", h.list)
		g.Post(handler.APIPrefix+"/roles", h.create)
		g.Get(handler.APIPrefix+"/permissions", h.permissions)
		g.Post(handler.APIPrefix+"/users/{id}/roles", h.assign)
		g.Delete(handler.APIPrefix+"/users/{id}/roles/{role}", h.revoke)
	})
}

func (h *RoleHandler) list(w http.ResponseWriter, r *http.Request) {
	req, err := handler.PagingFrom(r)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	roles, err := h.roles.ListRoles(r.Context(), p, req.Query())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewListResponse(roles, dto.NewRoleResponse))
}

func (h *RoleHandler) create(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateRoleRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	role, err := h.roles.CreateRole(r.Context(), p, req.Name, req.Description, req.Permissions)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusCreated, dto.NewRoleResponse(role))
}

func (h *RoleHandler) permissions(w http.ResponseWriter, r *http.Request) {
	req, err := handler.PagingFrom(r)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	perms, err := h.roles.ListPermissions(r.Context(), p, req.Query())
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteJSON(w, http.StatusOK, dto.NewListResponse(perms, dto.NewPermissionResponse))
}

func (h *RoleHandler) assign(w http.ResponseWriter, r *http.Request) {
	var req dto.AssignRoleRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	if err := h.roles.AssignRole(r.Context(), p, chi.URLParam(r, "id"), req.Role); err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteNoContent(w)
}

func (h *RoleHandler) revoke(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	if err := h.roles.RevokeRole(r.Context(), p, chi.URLParam(r, "id"), chi.URLParam(r, "role")); err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteNoContent(w)
}
