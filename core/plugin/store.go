package core

import (
	"context"

	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
)

// The persistence port, implemented in repository/plugin.
//
// Rules every implementation follows:
//   - lookups return constants.ErrNotFound when nothing matches;
//   - SavePlugin and DeletePlugin change the plugin row and the plugin's permissions in ONE
//     transaction, so a plugin never exists without its permissions (or the other way round).
type Store interface {
	ListPlugins(ctx context.Context) ([]model.Plugin, error)
	PluginByName(ctx context.Context, name string) (model.Plugin, error)
	// SavePlugin inserts the plugin or, on an upgrade, replaces version, title, description and
	// manifest (enabled is kept). It also creates the manifest's permissions and grants them to admin.
	SavePlugin(ctx context.Context, p model.Plugin, checksum, actorID string) error
	SetEnabled(ctx context.Context, name string, enabled bool) error
	SetPublic(ctx context.Context, name string, on bool) error
	// DeletePlugin removes the row and the plugin's permissions (and their role grants).
	// The plugin's own tables and its plugin_migrations records stay.
	DeletePlugin(ctx context.Context, name string) error
	// ApplyMigration runs sql in one transaction and records file for the plugin. When file was
	// already recorded it does nothing, so it is safe to call for every file on every install.
	ApplyMigration(ctx context.Context, plugin, file, sql string) error
}
