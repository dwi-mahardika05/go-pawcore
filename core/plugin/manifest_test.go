package core

import (
	"strings"
	"testing"

	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
)

func TestCheckManifest(t *testing.T) {
	ok := func() model.Manifest {
		return model.Manifest{
			Name: "file-manager", Version: "1.2.0", Title: "Files",
			Permissions:      []model.Permission{{Code: "file-manager:read"}},
			AccessPermission: "file-manager:read",
			Menu:             []model.MenuItem{{Label: "Files", Path: "/files", Permission: "file-manager:read"}},
			UI:               &model.UI{Entry: "entry.js", CSS: "entry.css"},
		}
	}
	m := ok()
	if err := checkManifest(&m); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}

	bad := map[string]func(*model.Manifest){
		"name with slash":            func(m *model.Manifest) { m.Name = "a/b" },
		"name too short":             func(m *model.Manifest) { m.Name = "ab" },
		"version not semver":         func(m *model.Manifest) { m.Version = "../1.0.0" },
		"permission of another area": func(m *model.Manifest) { m.Permissions[0].Code = "user:delete" },
		"access perm not declared":   func(m *model.Manifest) { m.AccessPermission = "file-manager:other" },
		"menu path traversal":        func(m *model.Manifest) { m.Menu[0].Path = "/../../x" },
		"menu perm not declared":     func(m *model.Manifest) { m.Menu[0].Permission = "user:list" },
		"ui entry escapes ui/":       func(m *model.Manifest) { m.UI.Entry = "../entry.js" },
		"ui entry absolute":          func(m *model.Manifest) { m.UI.Entry = "/etc/passwd" },
	}
	for name, mutate := range bad {
		m := ok()
		mutate(&m)
		if err := checkManifest(&m); err == nil {
			t.Errorf("%s: expected an error", name)
		} else if !strings.Contains(err.Error(), "invalid input") {
			t.Errorf("%s: want an ErrInvalid, got %v", name, err)
		}
	}
}
