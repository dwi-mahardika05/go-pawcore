package dto

import (
	"time"

	core "github.com/dwi-mahardika05/go-pawcore/core/plugin"
	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
)

type PluginPermissionResponse struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

// PluginResponse is one installed plugin, for the plugin manager page (plugin:manage).
type PluginResponse struct {
	Name          string                     `json:"name"`
	Version       string                     `json:"version"`
	Title         string                     `json:"title"`
	Description   string                     `json:"description"`
	Enabled       bool                       `json:"enabled"`
	Running       bool                       `json:"running"`
	Permissions   []PluginPermissionResponse `json:"permissions"`
	InstalledAt   time.Time                  `json:"installed_at"`
	PublicRoutes  []string                   `json:"public_routes"`
	PublicEnabled bool                       `json:"public_enabled"`
}

func NewPluginResponse(p model.Plugin) PluginResponse {
	perms := make([]PluginPermissionResponse, 0, len(p.Manifest.Permissions))
	for _, x := range p.Manifest.Permissions {
		perms = append(perms, PluginPermissionResponse{Code: x.Code, Description: x.Description})
	}
	return PluginResponse{
		Name: p.Name, Version: p.Version, Title: p.Title, Description: p.Description,
		Enabled: p.Enabled, Running: p.Running, Permissions: perms, InstalledAt: p.InstalledAt,
		PublicRoutes: p.Manifest.PublicRoutes, PublicEnabled: p.PublicEnabled,
	}
}

type PluginListResponse struct {
	Items []PluginResponse `json:"items"`
}

func NewPluginListResponse(list []model.Plugin) PluginListResponse {
	items := make([]PluginResponse, len(list))
	for i, p := range list {
		items[i] = NewPluginResponse(p)
	}
	return PluginListResponse{Items: items}
}

type PluginUIResponse struct {
	Entry string `json:"entry"` // URL, relative to the API origin
	CSS   string `json:"css,omitempty"`
}

type PluginMenuResponse struct {
	Label string `json:"label"`
	Path  string `json:"path"`
	Icon  string `json:"icon"`
}

// ActivePluginResponse is what the admin frontend loads at start-up: where the plugin's
// script and style are, and the menu entries this user may see.
type ActivePluginResponse struct {
	Name    string               `json:"name"`
	Version string               `json:"version"`
	Title   string               `json:"title"`
	UI      *PluginUIResponse    `json:"ui,omitempty"`
	Menu    []PluginMenuResponse `json:"menu"`
}

type ActivePluginListResponse struct {
	Items []ActivePluginResponse `json:"items"`
}

// NewActivePluginListResponse builds the asset URLs here, because the URL layout is an HTTP concern.
func NewActivePluginListResponse(list []core.ActivePlugin, apiPrefix string) ActivePluginListResponse {
	items := make([]ActivePluginResponse, len(list))
	for i, a := range list {
		r := ActivePluginResponse{Name: a.Name, Version: a.Version, Title: a.Title, Menu: make([]PluginMenuResponse, len(a.Menu))}
		base := apiPrefix + "/plugin-assets/" + a.Name + "/" + a.Version + "/"
		if a.UI != nil {
			r.UI = &PluginUIResponse{Entry: base + a.UI.Entry}
			if a.UI.CSS != "" {
				r.UI.CSS = base + a.UI.CSS
			}
		}
		for j, m := range a.Menu {
			r.Menu[j] = PluginMenuResponse{Label: m.Label, Path: m.Path, Icon: m.Icon}
		}
		items[i] = r
	}
	return ActivePluginListResponse{Items: items}
}
