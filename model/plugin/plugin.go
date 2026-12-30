// Package model (plugin) holds the plain types of the plugin module.
package model

import "time"

// Manifest is manifest.json at the root of a plugin zip. It is an external file format, so it is
// the one model in this codebase that carries json tags.
type Manifest struct {
	Name        string `json:"name"`    // lower-case slug, also the URL segment: /api/v1/plugins/{name}/...
	Version     string `json:"version"` // 1.2.3 (or 1.2.3-rc1)
	Title       string `json:"title"`   // shown in the admin
	Description string `json:"description"`
	// Permissions the plugin adds. Every code must start with "<name>:". They are created at
	// install time and granted to the admin role; other roles get them from the Roles page.
	Permissions []Permission `json:"permissions"`
	// AccessPermission, when set, is required to call ANY route of the plugin and to see its menu.
	AccessPermission string     `json:"access_permission"`
	Menu             []MenuItem `json:"menu"`
	// PublicRoutes describes the anonymous GET routes the plugin serves under /public/. They are
	// shown to the administrator, who has to switch them on.
	PublicRoutes []string `json:"public_routes,omitempty"`
	// UI is the built frontend (relative to ui/ inside the zip). Omit it for an API-only plugin.
	UI *UI `json:"ui,omitempty"`
}

type Permission struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

// MenuItem is a sidebar entry. Path is relative to the plugin: "/files" becomes "/p/<name>/files".
type MenuItem struct {
	Label      string `json:"label"`
	Path       string `json:"path"`
	Icon       string `json:"icon"`       // key of the admin's icon set; unknown keys fall back to a default
	Permission string `json:"permission"` // optional: hide the entry unless the user holds it
}

type UI struct {
	Entry string `json:"entry"` // e.g. "entry.js"
	CSS   string `json:"css"`   // e.g. "entry.css" (optional)
}

// Plugin is an installed plugin.
type Plugin struct {
	Name          string
	Version       string
	Title         string
	Description   string
	Enabled       bool
	PublicEnabled bool
	Manifest      Manifest
	Running       bool // filled by core from the runtime, not stored
	InstalledAt   time.Time
}
