package core

import (
	"context"
	"time"

	model "github.com/dwi-mahardika05/go-pawcore/model/site"
)

// The persistence port, implemented in repository/site.
//
// Like core/user it is split by table, and Store is the union. Rules every implementation
// follows:
//   - lookups return constants.ErrNotFound when nothing matches;
//   - soft-deleted rows (deleted_at set) are never returned;
//   - writes that change several rows (UpdateSettings, ReplaceMenu) are atomic and return the
//     result read inside the same transaction, so the caller never sees replica lag;
//   - actorID is the user who made the change ("" for the system).

// SettingStore covers the settings table.
type SettingStore interface {
	ListSettings(ctx context.Context, publicOnly bool) ([]model.Setting, error)
	// UpdateSettings changes the values of existing keys only and returns every setting as it
	// is afterwards. An unknown key fails the whole call with constants.ErrInvalid.
	UpdateSettings(ctx context.Context, values map[string]string, actorID string) ([]model.Setting, error)
}

// MenuStore covers the menu_items table.
type MenuStore interface {
	// Menus returns both menus (header, footer), inactive items included.
	Menus(ctx context.Context) ([]model.Menu, error)
	// ReplaceMenu replaces the whole menu of a location and returns it as it is afterwards.
	ReplaceMenu(ctx context.Context, location string, items []model.MenuItem, actorID string) (model.Menu, error)
}

// MessageStore covers the contact_messages table.
type MessageStore interface {
	CreateMessage(ctx context.Context, m model.Message) error
	// CountMessagesSince counts the messages sent from ip since the given time (for the rate limit).
	CountMessagesSince(ctx context.Context, ip string, since time.Time) (int, error)
	// ListMessages returns one page of messages (newest first), filtered by status ("" all,
	// "read" or "unread"), the number of messages matching the filter, and the number of unread
	// messages overall.
	ListMessages(ctx context.Context, status string, limit, offset int) (items []model.Message, total, unread int, err error)
	SetMessageRead(ctx context.Context, id string, read bool) (model.Message, error)
	DeleteMessage(ctx context.Context, id, actorID string) error
}

// Store is every table's port.
type Store interface {
	SettingStore
	MenuStore
	MessageStore
}
