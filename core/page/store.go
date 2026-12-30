package core

import (
	"context"

	model "github.com/dwi-mahardika05/go-pawcore/model/page"
)

// The persistence port, implemented in repository/page.
//
// Rules every implementation follows:
//   - soft-deleted rows are never returned and never counted for uniqueness;
//   - lookups return constants.ErrNotFound when nothing matches;
//   - a duplicate slug returns constants.ErrSlugTaken;
//   - actorID is the acting user and is stored in created_by / updated_by / deleted_by.
type Store interface {
	// ListPages returns one page of pages ordered by title, without their content
	// (ContentJSON and ContentHTML are empty), and how many pages match. status "" matches all.
	ListPages(ctx context.Context, kind, status string, limit, offset int) ([]model.Page, int, error)
	PageByID(ctx context.Context, id string) (model.Page, error)
	PublishedPageBySlug(ctx context.Context, slug string) (model.Page, error)
	CreatePage(ctx context.Context, p model.Page, actorID string) (model.Page, error)
	UpdatePage(ctx context.Context, p model.Page, actorID string) (model.Page, error)
	SoftDeletePage(ctx context.Context, id, actorID string) error
	// PageSlugExists reports whether a live page other than exceptID uses the slug.
	PageSlugExists(ctx context.Context, slug, exceptID string) (bool, error)
}
