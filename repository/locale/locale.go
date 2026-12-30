// Package locale stores languages, texts and the translator settings.
package locale

import (
	"context"
	"encoding/json"

	core "github.com/dwi-mahardika05/go-pawcore/core/locale"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	"github.com/dwi-mahardika05/go-pawcore/external/translator"
)

// Store implements core.Store.
type Store struct{ x *dbx.Executor }

// NewStore returns a Store.
func NewStore(rw *dbx.ReaderWriter) *Store { return &Store{x: dbx.NewExecutor(rw)} }

func (s *Store) exec(ctx context.Context, q string, args ...any) error {
	_, err := s.x.Writer.ExecContext(ctx, s.x.Q(q), args...)
	return err
}

func (s *Store) Locales(ctx context.Context) ([]core.Locale, error) {
	rows, err := s.x.Writer.QueryContext(ctx, `SELECT code, name, active, is_default FROM locales ORDER BY is_default DESC, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []core.Locale{}
	for rows.Next() {
		var l core.Locale
		if err := rows.Scan(&l.Code, &l.Name, &l.Active, &l.IsDefault); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) AddLocale(ctx context.Context, code, name string) error {
	return s.exec(ctx, `INSERT INTO locales (code, name) VALUES (?, ?) ON CONFLICT DO NOTHING`, code, name)
}

func (s *Store) SetActive(ctx context.Context, code string, active bool) error {
	return s.exec(ctx, `UPDATE locales SET active = ? WHERE code = ?`, active, code)
}

func (s *Store) DeleteLocale(ctx context.Context, code string) error {
	return s.exec(ctx, `DELETE FROM locales WHERE code = ?`, code)
}

func (s *Store) Texts(ctx context.Context, scope, locale string) (map[string]string, error) {
	rows, err := s.x.Writer.QueryContext(ctx, s.x.Q(`SELECT key, value FROM translations WHERE scope = ? AND locale = ?`), scope, locale)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) SaveText(ctx context.Context, scope, locale, key, value string, manual bool) error {
	q := `INSERT INTO translations (scope, locale, key, value, is_manual) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (scope, locale, key) DO `
	if manual {
		q += `UPDATE SET value = EXCLUDED.value, is_manual = TRUE`
	} else {
		q += `NOTHING`
	}
	return s.exec(ctx, q, scope, locale, key, value, manual)
}

func (s *Store) Config(ctx context.Context) (c translator.Config, err error) {
	var headers string
	err = s.x.Writer.QueryRowContext(ctx, `SELECT url, headers, body, response_path, api_key FROM translator_config WHERE id = 1`).
		Scan(&c.URL, &headers, &c.Body, &c.ResponsePath, &c.APIKey)
	if err == nil {
		err = json.Unmarshal([]byte(headers), &c.Headers)
	}
	return
}

func (s *Store) SaveConfig(ctx context.Context, c translator.Config) error {
	headers, err := json.Marshal(c.Headers)
	if err != nil {
		return err
	}
	return s.exec(ctx, `UPDATE translator_config SET url = ?, headers = ?, body = ?, response_path = ?, api_key = ? WHERE id = 1`,
		c.URL, string(headers), c.Body, c.ResponsePath, c.APIKey)
}
