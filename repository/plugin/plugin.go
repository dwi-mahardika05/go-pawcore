// Package repository (plugin) is the PostgreSQL implementation of the plugin module's core.Store.
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	core "github.com/dwi-mahardika05/go-pawcore/core/plugin"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
)

// adminRoleID is the seeded admin role (see 00002_seed.sql): it gets every permission a plugin adds.
const adminRoleID = "00000000-0000-4000-8000-000000001101"

type Store struct{ x *dbx.Executor }

var _ core.Store = (*Store)(nil)

func NewStore(rw *dbx.ReaderWriter) *Store { return &Store{x: dbx.NewExecutor(rw)} }

func mapErr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return constants.ErrNotFound
	}
	return err
}

const cols = `name, version, title, description, enabled, manifest::text, installed_at, public_enabled`

func scan(row dbx.Scanner) (model.Plugin, error) {
	var p model.Plugin
	var raw string
	if err := row.Scan(&p.Name, &p.Version, &p.Title, &p.Description, &p.Enabled, &raw, &p.InstalledAt, &p.PublicEnabled); err != nil {
		return p, mapErr(err)
	}
	p.InstalledAt = p.InstalledAt.UTC()
	return p, json.Unmarshal([]byte(raw), &p.Manifest)
}

func (s *Store) ListPlugins(ctx context.Context) ([]model.Plugin, error) {
	rows, err := s.x.Writer.QueryContext(ctx, `SELECT `+cols+` FROM plugins ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Plugin{}
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) PluginByName(ctx context.Context, name string) (model.Plugin, error) {
	return scan(s.x.Writer.QueryRowContext(ctx, s.x.Q(`SELECT `+cols+` FROM plugins WHERE name = ?`), name))
}

func (s *Store) SavePlugin(ctx context.Context, p model.Plugin, checksum, actorID string) error {
	manifest, err := json.Marshal(p.Manifest)
	if err != nil {
		return err
	}
	return s.x.InTx(ctx, func(tx *dbx.Executor) error {
		if _, err := tx.Writer.ExecContext(ctx, tx.Q(`
			INSERT INTO plugins (name, version, title, description, enabled, manifest, checksum, installed_by)
			VALUES (?, ?, ?, ?, ?, ?::jsonb, ?, NULLIF(?, ''))
			ON CONFLICT (name) DO UPDATE SET
				version = EXCLUDED.version, title = EXCLUDED.title, description = EXCLUDED.description,
				manifest = EXCLUDED.manifest, checksum = EXCLUDED.checksum,
				-- an upgrade that changes what is public has to be approved again
				public_enabled = plugins.public_enabled AND (plugins.manifest->'public_routes') IS NOT DISTINCT FROM (EXCLUDED.manifest->'public_routes')`),
			p.Name, p.Version, p.Title, p.Description, p.Enabled, string(manifest), checksum, actorID); err != nil {
			return err
		}
		if len(p.Manifest.Permissions) == 0 {
			return nil
		}
		codes := make([]any, 0, len(p.Manifest.Permissions))
		for _, perm := range p.Manifest.Permissions {
			_, action, _ := strings.Cut(perm.Code, ":")
			// An existing active permission with the same code is kept as it is (reinstall, upgrade).
			if _, err := tx.Writer.ExecContext(ctx, tx.Q(`
				INSERT INTO permissions (id, code, resource, action, description) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT DO NOTHING`),
				uuid.NewString(), perm.Code, p.Name, action, perm.Description); err != nil {
				return err
			}
			codes = append(codes, perm.Code)
		}
		args := append([]any{adminRoleID}, codes...)
		_, err := tx.Writer.ExecContext(ctx, tx.Q(`
			INSERT INTO role_permissions (role_id, permission_id)
			SELECT ?, id FROM permissions WHERE deleted_at IS NULL AND code IN (`+dbx.Placeholders(len(codes))+`)
			ON CONFLICT DO NOTHING`), args...)
		return err
	})
}

func (s *Store) SetEnabled(ctx context.Context, name string, enabled bool) error {
	res, err := s.x.Writer.ExecContext(ctx, s.x.Q(`UPDATE plugins SET enabled = ? WHERE name = ?`), enabled, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return constants.ErrNotFound
	}
	return nil
}

func (s *Store) SetPublic(ctx context.Context, name string, on bool) error {
	_, err := s.x.Writer.ExecContext(ctx, s.x.Q(`UPDATE plugins SET public_enabled = ? WHERE name = ?`), on, name)
	return err
}

func (s *Store) DeletePlugin(ctx context.Context, name string) error {
	return s.x.InTx(ctx, func(tx *dbx.Executor) error {
		// role_permissions rows go with the permissions (ON DELETE CASCADE). The name is a validated
		// slug, so it holds no LIKE wildcard other than '-', which is not one.
		if _, err := tx.Writer.ExecContext(ctx, tx.Q(`DELETE FROM permissions WHERE code LIKE ?`), name+":%"); err != nil {
			return err
		}
		res, err := tx.Writer.ExecContext(ctx, tx.Q(`DELETE FROM plugins WHERE name = ?`), name)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return constants.ErrNotFound
		}
		return nil
	})
}

func (s *Store) ApplyMigration(ctx context.Context, plugin, file, sqlText string) error {
	return s.x.InTx(ctx, func(tx *dbx.Executor) error {
		res, err := tx.Writer.ExecContext(ctx, tx.Q(
			`INSERT INTO plugin_migrations (plugin, file) VALUES (?, ?) ON CONFLICT DO NOTHING`), plugin, file)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil // already applied
		}
		// The plugin's SQL goes straight to the driver, NOT through Q: it may contain a '?'
		// (jsonb operators). With no arguments pgx uses the simple protocol, so one file may hold
		// several statements.
		_, err = tx.Writer.ExecContext(ctx, sqlText)
		return err
	})
}
