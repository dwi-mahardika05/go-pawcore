package core

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	model "github.com/dwi-mahardika05/go-pawcore/model/site"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

const maxMenuItems = 30 // per level

var menuLocations = map[string]bool{"header": true, "footer": true}

// PublicMenus are the menus as the landing page shows them: inactive items are left out.
func (s *Service) PublicMenus(ctx context.Context) ([]model.Menu, error) {
	menus, err := s.store.Menus(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.Menu, len(menus))
	for i, m := range menus {
		out[i] = model.Menu{Location: m.Location, Items: activeItems(m.Items)}
	}
	return out, nil
}

func activeItems(items []model.MenuItem) []model.MenuItem {
	out := make([]model.MenuItem, 0, len(items))
	for _, it := range items {
		if !it.IsActive {
			continue
		}
		it.Children = activeItems(it.Children)
		out = append(out, it)
	}
	return out
}

// Menus needs setting:manage and returns both menus with their inactive items.
func (s *Service) Menus(ctx context.Context, p user.Principal) ([]model.Menu, error) {
	if err := acl.Require(ctx, p, permSettingManage); err != nil {
		return nil, err
	}
	return s.store.Menus(ctx)
}

// SetMenu needs setting:manage. It replaces the whole menu of a location (header or footer).
func (s *Service) SetMenu(ctx context.Context, p user.Principal, location string, items []model.MenuItem) (model.Menu, error) {
	if err := acl.Require(ctx, p, permSettingManage); err != nil {
		return model.Menu{}, err
	}
	if !menuLocations[location] {
		return model.Menu{}, validate.Invalid("location must be header or footer")
	}
	if err := checkItems(items, 0); err != nil {
		return model.Menu{}, err
	}
	m, err := s.store.ReplaceMenu(ctx, location, items, p.UserID)
	if err != nil {
		return model.Menu{}, err
	}
	s.record(ctx, p.UserID, "menu.update", "menu", "", map[string]any{"location": location, "items": len(items)})
	return m, nil
}

// checkItems validates one level of items (and, through checkItem, the level below it) and
// trims the label and URL in place.
func checkItems(items []model.MenuItem, depth int) error {
	if len(items) > maxMenuItems {
		return validate.Invalid("too many menu items (max 30 per level)")
	}
	for i := range items {
		if err := checkItem(&items[i], depth); err != nil {
			return err
		}
	}
	return nil
}

func checkItem(it *model.MenuItem, depth int) error {
	it.Label, it.URL = strings.TrimSpace(it.Label), strings.TrimSpace(it.URL)
	if it.Label == "" || utf8.RuneCountInString(it.Label) > 100 {
		return validate.Invalid("menu label is required (max 100 characters)")
	}
	if !validate.Link(it.URL, true, "http", "https", "mailto", "tel") {
		return validate.Invalid("menu url must be a site path (/x), http(s), mailto, tel or #anchor")
	}
	if depth >= 1 && len(it.Children) > 0 {
		return validate.Invalid("menus can only be two levels deep")
	}
	return checkItems(it.Children, depth+1)
}
