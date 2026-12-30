package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// migrationsFS holds the SQL migrations that sit next to this file. They are compiled into the
// binary, so the service can migrate its own database without shipping the .sql files.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

// Pool sets the size and limits of each connection pool.
type Pool struct {
	MaxOpen          int
	MaxIdle          int
	ConnMaxLifetime  time.Duration
	StatementTimeout time.Duration // 0 leaves the server's default (usually none)
}

// DefaultPool matches the values that were hard-coded before they became configurable.
func DefaultPool() Pool {
	return Pool{MaxOpen: 20, MaxIdle: 5, ConnMaxLifetime: 30 * time.Minute, StatementTimeout: 10 * time.Second}
}

// ReaderWriter holds the connection pools of the primary (Writer) and, when configured,
// a read replica (Reader). Without a replica both fields point to the same pool, so code
// can always read from Reader and write to Writer.
//
// Replicas lag slightly behind the primary. Read from Writer when you need to see
// something you just wrote (for example right after a login or a password change).
type ReaderWriter struct {
	Reader *sql.DB
	Writer *sql.DB
}

// NewReaderWriter opens the primary at writerURL and, when readerURL is not empty, the replica.
func NewReaderWriter(ctx context.Context, writerURL, readerURL string, pool Pool) (*ReaderWriter, error) {
	w, err := open(ctx, writerURL, pool)
	if err != nil {
		return nil, err
	}
	rw := &ReaderWriter{Writer: w, Reader: w}
	if readerURL != "" && readerURL != writerURL {
		r, err := open(ctx, readerURL, pool)
		if err != nil {
			_ = w.Close()
			return nil, err
		}
		rw.Reader = r
	}
	return rw, nil
}

// Ping checks every pool. Use it for readiness checks.
func (rw *ReaderWriter) Ping(ctx context.Context) error {
	if err := rw.Writer.PingContext(ctx); err != nil {
		return err
	}
	if rw.Reader != rw.Writer {
		return rw.Reader.PingContext(ctx)
	}
	return nil
}

// Close closes every pool. The context is accepted so it fits lifecycle cleanup hooks.
func (rw *ReaderWriter) Close(context.Context) error {
	err := rw.Writer.Close()
	if rw.Reader != rw.Writer {
		err = errors.Join(err, rw.Reader.Close())
	}
	return err
}

// Migrate applies every pending migration to the primary at writerURL and returns how many
// it applied. Call it once at startup, before NewReaderWriter.
//
// It is safe to call from several instances at once: goose holds a PostgreSQL advisory lock
// while it works, so the others wait and then find nothing left to do.
//
// It uses its own short-lived connections with no statement_timeout, because a migration
// (building an index, say) can legitimately run longer than the cap that protects normal queries.
func Migrate(ctx context.Context, writerURL string) (applied int, err error) {
	conn, err := open(ctx, writerURL, Pool{MaxOpen: 2, MaxIdle: 1}) // one for the advisory lock, one to work
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return 0, fmt.Errorf("migrate: lock: %w", err)
	}
	// goose looks for the .sql files at the root of the FS, but go:embed keeps the folder name.
	sqlFS, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return 0, fmt.Errorf("migrate: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, sqlFS, goose.WithSessionLocker(locker))
	if err != nil {
		return 0, fmt.Errorf("migrate: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return len(results), fmt.Errorf("migrate: %w", err)
	}
	return len(results), nil
}

func open(ctx context.Context, url string, p Pool) (*sql.DB, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if p.StatementTimeout > 0 {
		// Server-side cap, so one runaway query cannot hold a connection (and its locks) forever.
		cfg.RuntimeParams["statement_timeout"] = strconv.FormatInt(p.StatementTimeout.Milliseconds(), 10)
	}
	conn := stdlib.OpenDB(*cfg)
	conn.SetMaxOpenConns(p.MaxOpen)
	conn.SetMaxIdleConns(p.MaxIdle)
	conn.SetConnMaxLifetime(p.ConnMaxLifetime)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := conn.PingContext(pingCtx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}
