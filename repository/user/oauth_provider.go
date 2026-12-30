package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// OAuthProviderRepository covers the oauth_providers table.
type OAuthProviderRepository struct{ x *dbx.Executor }

func NewOAuthProviderRepository(x *dbx.Executor) *OAuthProviderRepository {
	return &OAuthProviderRepository{x: x}
}

func (r *OAuthProviderRepository) ProviderByCode(ctx context.Context, code string) (model.OAuthProvider, error) {
	var p model.OAuthProvider
	var scopes string
	err := r.x.Reader.QueryRowContext(ctx, r.x.Q(`SELECT id, code, name, auth_url, token_url, userinfo_url, scopes, enabled
		FROM oauth_providers WHERE code = ? AND deleted_at IS NULL`), code).
		Scan(&p.ID, &p.Code, &p.Name, &p.AuthURL, &p.TokenURL, &p.UserInfoURL, &scopes, &p.Enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return model.OAuthProvider{}, constants.ErrNotFound
	}
	p.Scopes = strings.Fields(scopes)
	return p, err
}
