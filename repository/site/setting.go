package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/site"
)

// SettingRepository covers the settings table.
type SettingRepository struct{ x *dbx.Executor }

func NewSettingRepository(x *dbx.Executor) *SettingRepository { return &SettingRepository{x: x} }

func (r *SettingRepository) ListSettings(ctx context.Context, publicOnly bool) ([]model.Setting, error) {
	return r.list(ctx, r.x.Reader, publicOnly)
}

func (r *SettingRepository) list(ctx context.Context, db dbx.DBTX, publicOnly bool) ([]model.Setting, error) {
	q := `SELECT key, value, group_name, label, input_type, is_public FROM settings`
	if publicOnly {
		q += ` WHERE is_public`
	}
	rows, err := db.QueryContext(ctx, q+` ORDER BY group_name, sort_order, key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Setting{}
	for rows.Next() {
		var s model.Setting
		if err := rows.Scan(&s.Key, &s.Value, &s.Group, &s.Label, &s.InputType, &s.IsPublic); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// UpdateSettings changes the given keys in one transaction and returns every setting as it is
// afterwards, read inside that transaction. Keys are updated in sorted order, so two concurrent
// calls lock rows in the same order and cannot deadlock.
func (r *SettingRepository) UpdateSettings(ctx context.Context, values map[string]string, actorID string) ([]model.Setting, error) {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []model.Setting
	err := r.x.InTx(ctx, func(tx *dbx.Executor) error {
		for _, k := range keys {
			err := dbx.Affected(tx.Writer.ExecContext(ctx,
				tx.Q(`UPDATE settings SET value = ?, updated_by = ? WHERE key = ?`), values[k], dbx.Nullable(actorID), k))
			if errors.Is(err, constants.ErrNotFound) {
				return fmt.Errorf("%w: unknown setting %q", constants.ErrInvalid, k)
			}
			if err != nil {
				return err
			}
		}
		var err error
		out, err = r.list(ctx, tx.Reader, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
