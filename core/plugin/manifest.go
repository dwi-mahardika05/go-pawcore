package core

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
)

var (
	reName    = regexp.MustCompile(`^[a-z][a-z0-9-]{1,38}[a-z0-9]$`)
	reVersion = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}(-[a-z0-9.]{1,20})?$`)
	rePermAct = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,38}$`)
	reIcon    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
)

const maxManifestBytes = 64 << 10

// readManifest reads and validates manifest.json from the zip.
func readManifest(zr *zip.Reader) (model.Manifest, error) {
	var m model.Manifest
	for _, f := range zr.File {
		if f.Name != "manifest.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return m, validate.Invalid("manifest.json cannot be read")
		}
		defer rc.Close()
		dec := json.NewDecoder(io.LimitReader(rc, maxManifestBytes))
		dec.DisallowUnknownFields() // a typo in the manifest should fail loudly, not be ignored
		if err := dec.Decode(&m); err != nil {
			return m, validate.Invalid("manifest.json is not valid: " + err.Error())
		}
		return m, checkManifest(&m)
	}
	return m, validate.Invalid("manifest.json not found at the root of the zip")
}

// checkManifest enforces everything that ends up in a path, a URL, a header or the permissions
// table, because the manifest comes from an untrusted zip.
func checkManifest(m *model.Manifest) error {
	m.Title, m.Description = strings.TrimSpace(m.Title), strings.TrimSpace(m.Description)
	if !reName.MatchString(m.Name) {
		return validate.Invalid("name must be 3-40 characters: a-z, 0-9 and '-', starting with a letter")
	}
	if !reVersion.MatchString(m.Version) {
		return validate.Invalid("version must look like 1.2.3")
	}
	if m.Title == "" || len(m.Title) > 120 || len(m.Description) > 500 {
		return validate.Invalid("title is required (max 120 characters), description max 500")
	}
	declared := map[string]bool{}
	if len(m.Permissions) > 50 {
		return validate.Invalid("too many permissions (max 50)")
	}
	for _, p := range m.Permissions {
		prefix, action, ok := strings.Cut(p.Code, ":")
		// "user:delete" in a plugin manifest would otherwise hand the plugin someone else's permission.
		if !ok || prefix != m.Name || !rePermAct.MatchString(action) {
			return validate.Invalid(fmt.Sprintf("permission %q must be written as %s:<action>", p.Code, m.Name))
		}
		if len(p.Description) > 255 {
			return validate.Invalid("permission description is too long")
		}
		declared[p.Code] = true
	}
	if m.AccessPermission != "" && !declared[m.AccessPermission] {
		return validate.Invalid("access_permission must be one of the plugin's own permissions")
	}
	if len(m.Menu) > 20 {
		return validate.Invalid("too many menu items (max 20)")
	}
	for i := range m.Menu {
		it := &m.Menu[i]
		it.Label = strings.TrimSpace(it.Label)
		if it.Label == "" || len(it.Label) > 100 {
			return validate.Invalid("menu label is required (max 100 characters)")
		}
		if it.Path == "" {
			it.Path = "/"
		}
		if !strings.HasPrefix(it.Path, "/") || strings.Contains(it.Path, "..") || strings.ContainsAny(it.Path, " ?#\\") {
			return validate.Invalid("menu path must be a path inside the plugin, like /files")
		}
		if it.Icon != "" && !reIcon.MatchString(it.Icon) {
			return validate.Invalid("menu icon is not valid")
		}
		if it.Permission != "" && !declared[it.Permission] {
			return validate.Invalid("menu permission must be one of the plugin's own permissions")
		}
	}
	if len(m.PublicRoutes) > 20 {
		return validate.Invalid("too many public routes (max 20)")
	}
	for _, route := range m.PublicRoutes {
		if !strings.HasPrefix(route, "/") || len(route) > 100 || strings.Contains(route, "..") {
			return validate.Invalid("public route must be a path like /articles")
		}
	}
	if m.UI != nil {
		if !localFile(m.UI.Entry) || (m.UI.CSS != "" && !localFile(m.UI.CSS)) {
			return validate.Invalid("ui.entry and ui.css must be file names inside ui/")
		}
	}
	return nil
}

func localFile(p string) bool {
	return p != "" && p == path.Clean(p) && !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "..") && !strings.ContainsAny(p, "\\?#")
}
