package dto

import model "github.com/dwi-mahardika05/go-pawcore/model/user"

type CreateRoleRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"` // permission codes; each must exist in the permissions table
}

// AssignRoleRequest assigns a role; the user id comes from the route. Revoking takes the role
// name from the route too (DELETE /users/{id}/roles/{role}), so it has no body.
type AssignRoleRequest struct {
	Role string `json:"role"`
}

type RoleResponse struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IsSystem    bool     `json:"is_system"`
	Permissions []string `json:"permissions"`
}

func NewRoleResponse(r model.Role) RoleResponse {
	return RoleResponse{
		ID:          r.ID,
		Name:        r.Name,
		Description: r.Description,
		IsSystem:    r.IsSystem,
		Permissions: nonNil(r.Permissions),
	}
}

type PermissionResponse struct {
	Code        string `json:"code"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

func NewPermissionResponse(p model.Permission) PermissionResponse {
	return PermissionResponse{Code: p.Code, Resource: p.Resource, Action: p.Action, Description: p.Description}
}
