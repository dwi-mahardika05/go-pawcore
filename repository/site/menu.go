package repository

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/site"
)

// MenuRepository covers the menu_items table. A menu is replaced as a whole, so its rows are
// deleted for real (no soft delete) and get new ids on every save.
type MenuRepository struct{ x *dbx.Executor }

func NewMenuRepository(x *dbx.Executor) *MenuRepository { return &MenuRepository{x: x} }

func (r *MenuRepository) Menus(ctx context.Context) ([]model.Menu, error) {
	return r.menus(ctx, r.x.Reader)
}

func (r *MenuRepository) menus(ctx context.Context, db dbx.DBTX) ([]model.Menu, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, location, parent_id, label, url, open_new_tab, is_active
		  FROM menu_items ORDER BY location, sort_order, created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type row struct {
		location string
		parent   sql.NullString
		item     model.MenuItem
	}
	var all []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.item.ID, &x.location, &x.parent, &x.item.Label, &x.item.URL, &x.item.OpenNewTab, &x.item.IsActive); err != nil {
			return nil, err
		}
		all = append(all, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	children := map[string][]model.MenuItem{}
	for _, x := range all {
		if x.parent.Valid {
			children[x.parent.String] = append(children[x.parent.String], x.item)
		}
	}
	header, footer := model.Menu{Location: "header", Items: []model.MenuItem{}}, model.Menu{Location: "footer", Items: []model.MenuItem{}}
	for _, x := range all {
		if x.parent.Valid {
			continue
		}
		it := x.item
		it.Children = children[it.ID]
		if it.Children == nil {
			it.Children = []model.MenuItem{}
		}
		if x.location == "footer" {
			footer.Items = append(footer.Items, it)
		} else {
			header.Items = append(header.Items, it)
		}
	}
	return []model.Menu{header, footer}, nil
}

// ReplaceMenu deletes the menu of a location and inserts the new items in one transaction, and
// returns the menu as it is afterwards.
func (r *MenuRepository) ReplaceMenu(ctx context.Context, location string, items []model.MenuItem, actorID string) (model.Menu, error) {
	var out model.Menu
	err := r.x.InTx(ctx, func(tx *dbx.Executor) error {
		if _, err := tx.Writer.ExecContext(ctx, tx.Q(`DELETE FROM menu_items WHERE location = ?`), location); err != nil {
			return err
		}
		insert := func(it model.MenuItem, parent any, order int) (string, error) {
			id := uuid.NewString()
			_, err := tx.Writer.ExecContext(ctx, tx.Q(`INSERT INTO menu_items
				(id, location, parent_id, label, url, open_new_tab, is_active, sort_order, updated_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`),
				id, location, parent, it.Label, it.URL, it.OpenNewTab, it.IsActive, order, dbx.Nullable(actorID))
			return id, err
		}
		for i, it := range items {
			id, err := insert(it, nil, (i+1)*10)
			if err != nil {
				return err
			}
			for j, ch := range it.Children {
				if _, err := insert(ch, id, (j+1)*10); err != nil {
					return err
				}
			}
		}
		menus, err := r.menus(ctx, tx.Reader)
		if err != nil {
			return err
		}
		out = model.Menu{Location: location, Items: []model.MenuItem{}}
		for _, m := range menus {
			if m.Location == location {
				out = m
			}
		}
		return nil
	})
	if err != nil {
		return model.Menu{}, err
	}
	return out, nil
}
