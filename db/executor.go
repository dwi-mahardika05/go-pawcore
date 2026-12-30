package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/constants"
)

// DBTX is what *sql.DB and *sql.Tx have in common, so every query works in or out of a transaction.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Scanner is what *sql.Row and *sql.Rows have in common.
type Scanner interface{ Scan(dest ...any) error }

// Executor is the query access shared by every repository. It is built from the ReaderWriter
// pools, so repositories never open or know about connections themselves.
//
// Reads that can tolerate replica lag use Reader; everything that writes, and reads that must
// see fresh data (login, token lookups, role assignment), use Writer. Without a replica both
// are the same pool. Queries are written with "?" placeholders and rewritten to $1, $2, ...
// through Q.
type Executor struct {
	Reader DBTX
	Writer DBTX
	pool   *sql.DB // the primary pool; nil on a transaction-scoped Executor
}

// NewExecutor builds an Executor on the pools of rw.
func NewExecutor(rw *ReaderWriter) *Executor {
	return &Executor{Reader: rw.Reader, Writer: rw.Writer, pool: rw.Writer}
}

// InTx runs fn in one transaction on the primary. Inside the transaction both reads and
// writes go to it, so fn sees its own changes. Calling InTx again from inside joins it.
func (x *Executor) InTx(ctx context.Context, fn func(*Executor) error) error {
	if x.pool == nil {
		return fn(x)
	}
	tx, err := x.pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(&Executor{Reader: tx, Writer: tx}); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Q rewrites "?" placeholders to $1, $2, ... for PostgreSQL.
func (x *Executor) Q(query string) string {
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			fmt.Fprintf(&b, "$%d", n)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Placeholders returns n comma separated "?" for an IN (...) list: Placeholders(3) is "?,?,?".
func Placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// QueryStrings runs a query that returns one string column.
func (x *Executor) QueryStrings(ctx context.Context, db DBTX, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, x.Q(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

const purgeBatch = 5000

// Purge deletes rows in batches so one huge DELETE never holds locks for long.
func (x *Executor) Purge(ctx context.Context, table, where string, args ...any) (int64, error) {
	var total int64
	for {
		res, err := x.Writer.ExecContext(ctx, x.Q(`DELETE FROM `+table+` WHERE id IN (
			SELECT id FROM `+table+` WHERE `+where+` LIMIT `+fmt.Sprint(purgeBatch)+`)`), args...)
		if err != nil {
			return total, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, err
		}
		total += n
		if n < purgeBatch {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}

// IsDuplicate reports whether err is a unique-constraint violation.
func IsDuplicate(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "duplicate") || strings.Contains(m, "unique constraint")
}

// Nullable turns "" into NULL.
func Nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// Affected reports constants.ErrNotFound when an UPDATE matched nothing.
func Affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return constants.ErrNotFound
	}
	return nil
}
