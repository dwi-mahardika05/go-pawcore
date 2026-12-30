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

// UserIdentityRepository covers the user_identities table (a user's accounts at OAuth providers).
type UserIdentityRepository struct{ x *dbx.Executor }

func NewUserIdentityRepository(x *dbx.Executor) *UserIdentityRepository {
	return &UserIdentityRepository{x: x}
}

func (r *UserIdentityRepository) IdentityByProviderUser(ctx context.Context, providerID, providerUserID string) (model.Identity, error) {
	var i model.Identity
	var email sql.NullString
	err := r.x.Writer.QueryRowContext(ctx, r.x.Q(`SELECT id, user_id, provider_id, provider_user_id, email FROM user_identities
		WHERE provider_id = ? AND provider_user_id = ? AND deleted_at IS NULL`), providerID, providerUserID).
		Scan(&i.ID, &i.UserID, &i.ProviderID, &i.ProviderUserID, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Identity{}, constants.ErrNotFound
	}
	i.Email = email.String
	return i, err
}

func (r *UserIdentityRepository) CreateIdentity(ctx context.Context, i model.Identity) error {
	now := time.Now().UTC()
	_, err := r.x.Writer.ExecContext(ctx, r.x.Q(`INSERT INTO user_identities
		(id, user_id, provider_id, provider_user_id, email, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`),
		i.ID, i.UserID, i.ProviderID, i.ProviderUserID, dbx.Nullable(i.Email), now, now)
	if err != nil && dbx.IsDuplicate(err) {
		return constants.ErrIdentityExists
	}
	return err
}
