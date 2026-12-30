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

// RefreshTokenRepository covers the refresh_tokens table. Tokens are looked up by hash only.
type RefreshTokenRepository struct{ x *dbx.Executor }

func NewRefreshTokenRepository(x *dbx.Executor) *RefreshTokenRepository {
	return &RefreshTokenRepository{x: x}
}

func (r *RefreshTokenRepository) SaveRefreshToken(ctx context.Context, t model.RefreshToken) error {
	now := time.Now().UTC()
	_, err := r.x.Writer.ExecContext(ctx, r.x.Q(`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`), t.ID, t.UserID, t.TokenHash, t.ExpiresAt.UTC(), now, now)
	return err
}

func (r *RefreshTokenRepository) RefreshTokenByHash(ctx context.Context, hash string) (model.RefreshToken, error) {
	var t model.RefreshToken
	err := r.x.Writer.QueryRowContext(ctx,
		r.x.Q(`SELECT id, user_id, token_hash, expires_at, revoked_at FROM refresh_tokens WHERE token_hash = ?`), hash).
		Scan(&t.ID, &t.UserID, &t.TokenHash, &t.ExpiresAt, &t.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.RefreshToken{}, constants.ErrNotFound
	}
	return t, err
}

func (r *RefreshTokenRepository) RevokeRefreshToken(ctx context.Context, hash string) error {
	_, err := r.x.Writer.ExecContext(ctx,
		r.x.Q(`UPDATE refresh_tokens SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL`), time.Now().UTC(), hash)
	return err
}

func (r *RefreshTokenRepository) RevokeUserRefreshTokens(ctx context.Context, userID string) error {
	_, err := r.x.Writer.ExecContext(ctx,
		r.x.Q(`UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`), time.Now().UTC(), userID)
	return err
}

// ConsumeRefreshToken revokes a live token in one statement. Two concurrent callers race on
// the row lock; the loser re-checks "revoked_at IS NULL", matches nothing and gets ErrNotFound.
func (r *RefreshTokenRepository) ConsumeRefreshToken(ctx context.Context, hash string) error {
	now := time.Now().UTC()
	return dbx.Affected(r.x.Writer.ExecContext(ctx, r.x.Q(`UPDATE refresh_tokens SET revoked_at = ?, updated_at = ?
		WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?`), now, now, hash, now))
}

func (r *RefreshTokenRepository) PurgeRefreshTokens(ctx context.Context, before time.Time) (int64, error) {
	b := before.UTC()
	return r.x.Purge(ctx, "refresh_tokens", "expires_at < ? OR revoked_at < ?", b, b)
}
