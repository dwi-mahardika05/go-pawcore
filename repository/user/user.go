package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// UserRepository covers the users table.
type UserRepository struct{ x *dbx.Executor }

func NewUserRepository(x *dbx.Executor) *UserRepository { return &UserRepository{x: x} }

const userCols = `id, email, email_verified_at, name, password_hash, status, must_change_password,
	failed_login_attempts, locked_until, last_login_at, password_changed_at, created_at, updated_at`

func scanUser(row dbx.Scanner) (model.User, error) {
	var u model.User
	var hash sql.NullString
	err := row.Scan(&u.ID, &u.Email, &u.EmailVerifiedAt, &u.Name, &hash, &u.Status, &u.MustChangePassword,
		&u.FailedLoginAttempts, &u.LockedUntil, &u.LastLoginAt, &u.PasswordChangedAt, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, constants.ErrNotFound
	}
	u.PasswordHash = hash.String
	return u, err
}

func (r *UserRepository) CreateUser(ctx context.Context, u model.User) (model.User, error) {
	now := time.Now().UTC()
	_, err := r.x.Writer.ExecContext(ctx, r.x.Q(`INSERT INTO users
		(id, email, email_verified_at, name, password_hash, status, must_change_password, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		u.ID, u.Email, u.EmailVerifiedAt, u.Name, dbx.Nullable(u.PasswordHash), u.Status, u.MustChangePassword, now, now)
	if err != nil {
		if dbx.IsDuplicate(err) {
			return model.User{}, constants.ErrEmailTaken
		}
		return model.User{}, err
	}
	u.CreatedAt, u.UpdatedAt = now, now
	return u, nil
}

// UserByEmail reads from the primary: it runs at login, right after registration.
func (r *UserRepository) UserByEmail(ctx context.Context, email string) (model.User, error) {
	return scanUser(r.x.Writer.QueryRowContext(ctx,
		r.x.Q(`SELECT `+userCols+` FROM users WHERE email = ? AND deleted_at IS NULL`), email))
}

func (r *UserRepository) UserByID(ctx context.Context, id string) (model.User, error) {
	return r.byID(ctx, r.x.Reader, id)
}

// byID lets callers choose the pool (or transaction) to read from.
func (r *UserRepository) byID(ctx context.Context, db dbx.DBTX, id string) (model.User, error) {
	return scanUser(db.QueryRowContext(ctx,
		r.x.Q(`SELECT `+userCols+` FROM users WHERE id = ? AND deleted_at IS NULL`), id))
}

func (r *UserRepository) ListUsers(ctx context.Context, limit, offset int) ([]model.User, int, error) {
	var total int
	if err := r.x.Reader.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE deleted_at IS NULL`).Scan(&total); err != nil {
		return nil, 0, err
	}
	out := []model.User{}
	if offset >= total {
		return out, total, nil // nothing on this page: skip the second query
	}
	rows, err := r.x.Reader.QueryContext(ctx,
		r.x.Q(`SELECT `+userCols+` FROM users WHERE deleted_at IS NULL ORDER BY created_at, id LIMIT ? OFFSET ?`), limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

func (r *UserRepository) SoftDeleteUser(ctx context.Context, id, actorID string) error {
	return dbx.Affected(r.x.Writer.ExecContext(ctx,
		r.x.Q(`UPDATE users SET deleted_at = ?, deleted_by = ? WHERE id = ? AND deleted_at IS NULL`),
		time.Now().UTC(), dbx.Nullable(actorID), id))
}

func (r *UserRepository) SetPassword(ctx context.Context, userID, hash string, mustChange bool) error {
	return dbx.Affected(r.x.Writer.ExecContext(ctx,
		r.x.Q(`UPDATE users SET password_hash = ?, must_change_password = ?, password_changed_at = ?
			WHERE id = ? AND deleted_at IS NULL`),
		dbx.Nullable(hash), mustChange, time.Now().UTC(), userID))
}

func (r *UserRepository) SetUserStatus(ctx context.Context, userID, status string) error {
	return dbx.Affected(r.x.Writer.ExecContext(ctx,
		r.x.Q(`UPDATE users SET status = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`),
		status, time.Now().UTC(), userID))
}

func (r *UserRepository) MarkEmailVerified(ctx context.Context, userID string) error {
	_, err := r.x.Writer.ExecContext(ctx,
		r.x.Q(`UPDATE users SET email_verified_at = ? WHERE id = ? AND email_verified_at IS NULL`), time.Now().UTC(), userID)
	return err
}

func (r *UserRepository) RecordLoginSuccess(ctx context.Context, userID string) error {
	_, err := r.x.Writer.ExecContext(ctx,
		r.x.Q(`UPDATE users SET failed_login_attempts = 0, locked_until = NULL, last_login_at = ? WHERE id = ?`),
		time.Now().UTC(), userID)
	return err
}

func (r *UserRepository) RecordLoginFailure(ctx context.Context, userID string, maxAttempts int, lockFor time.Duration) error {
	_, err := r.x.Writer.ExecContext(ctx, r.x.Q(`UPDATE users SET
			failed_login_attempts = CASE WHEN failed_login_attempts + 1 >= ? THEN 0 ELSE failed_login_attempts + 1 END,
			locked_until = CASE WHEN failed_login_attempts + 1 >= ? THEN ? ELSE locked_until END
		WHERE id = ?`),
		maxAttempts, maxAttempts, time.Now().UTC().Add(lockFor), userID)
	return err
}
