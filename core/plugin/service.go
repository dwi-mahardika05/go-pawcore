// Package core (plugin) is the business logic of the plugin system: installing a plugin from a
// zip, enabling and disabling it, and forwarding requests to it. Plugins are separate programs
// that core starts and supervises (runtime.go); core stays the only thing the outside world
// talks to, so login, permissions and audit stay in one place.
package core

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// Auditor records security-relevant events. core/user's auditor satisfies it.
type Auditor interface {
	Record(ctx context.Context, actorID, action, entityType, entityID string, meta map[string]any)
}

type Service struct {
	store Store
	audit Auditor
	rt    *Runtime
	dir   string

	mu   sync.Mutex // one install / enable / disable / remove at a time
	stop chan struct{}
	once sync.Once
}

func NewService(store Store, audit Auditor, rt *Runtime) *Service {
	return &Service{store: store, audit: audit, rt: rt, dir: rt.cfg.PluginDir, stop: make(chan struct{})}
}

func (s *Service) record(ctx context.Context, actorID, action, name string, meta map[string]any) {
	s.audit.Record(context.WithoutCancel(ctx), actorID, action, "plugin", name, meta)
}

// ---------------------------------------------------------------- lifecycle (Manager.Server + Manager.OnClose)

// Serve starts every enabled plugin and then blocks until Stop. Nothing here may fail the core:
// a plugin that does not start, or a plugin list that cannot be read, is logged and the core
// keeps serving (an administrator can enable the plugin again from the admin).
func (s *Service) Serve() error {
	ctx := context.Background()
	list, err := s.store.ListPlugins(ctx)
	if err != nil {
		slog.Error("plugins: cannot list installed plugins, none started", "err", err)
		list = nil
	}
	var wg sync.WaitGroup
	for _, p := range list {
		if !p.Enabled {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.rt.Start(p.Manifest); err != nil {
				slog.Error("plugin failed to start", "plugin", p.Name, "err", err)
			}
		}()
	}
	wg.Wait()
	<-s.stop
	return nil
}

// Stop makes Serve return. It leaves the plugins running on purpose: lifecycle stops all servers
// at the same time, and requests that are still being proxied need their plugin until the HTTP
// server has drained. Close, registered with Manager.OnClose, stops the plugins after that.
func (s *Service) Stop(context.Context) error {
	s.once.Do(func() { close(s.stop) })
	return nil
}

// Close stops every plugin (SIGTERM, then SIGKILL after a grace period) within ctx.
func (s *Service) Close(ctx context.Context) error {
	s.rt.StopAll(ctx)
	return nil
}

// ---------------------------------------------------------------- admin (plugin:manage)

func (s *Service) List(ctx context.Context, p user.Principal) ([]model.Plugin, error) {
	if err := acl.Require(ctx, p, permPluginManage); err != nil {
		return nil, err
	}
	list, err := s.store.ListPlugins(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Running = s.rt.Running(list[i].Name)
	}
	return list, nil
}

// Install unpacks a plugin zip, runs its migrations and registers it. A new plugin stays disabled
// until an administrator enables it. Installing a different version of an installed plugin is an
// upgrade: the running copy is replaced and the old version folder is kept for a manual rollback.
// wantSHA256, when not empty, must match the zip.
func (s *Service) Install(ctx context.Context, p user.Principal, src io.ReaderAt, size int64, wantSHA256 string) (model.Plugin, error) {
	if err := acl.Require(ctx, p, permPluginManage); err != nil {
		return model.Plugin{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	sum, err := sha256Hex(io.NewSectionReader(src, 0, size))
	if err != nil {
		return model.Plugin{}, err
	}
	if wantSHA256 != "" && !strings.EqualFold(strings.TrimSpace(wantSHA256), sum) {
		return model.Plugin{}, validate.Invalid("the zip does not match the given sha256 (got " + sum + ")")
	}
	zr, err := zip.NewReader(src, size)
	if err != nil {
		return model.Plugin{}, validate.Invalid("not a valid zip file")
	}
	m, err := readManifest(zr)
	if err != nil {
		return model.Plugin{}, err
	}
	if !hasBinary(zr) {
		return model.Plugin{}, validate.Invalid("the zip has no bin/" + platform() + "/plugin: this server runs on " + platform() + ", build the plugin for it")
	}

	prev, err := s.store.PluginByName(ctx, m.Name)
	exists := err == nil
	if err != nil && !errors.Is(err, constants.ErrNotFound) {
		return model.Plugin{}, err
	}
	if exists && prev.Version == m.Version {
		return model.Plugin{}, validate.Invalid("version " + m.Version + " is already installed")
	}

	versionDir := filepath.Join(s.dir, m.Name, m.Version)
	tmp := versionDir + ".tmp"
	_ = os.RemoveAll(tmp)
	_ = os.RemoveAll(versionDir) // left over from a failed install, or an older version being put back
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return model.Plugin{}, err
	}
	if err := extractZip(zr, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return model.Plugin{}, err
	}
	if err := os.Rename(tmp, versionDir); err != nil {
		_ = os.RemoveAll(tmp)
		return model.Plugin{}, err
	}

	if err := s.migrate(ctx, m.Name, versionDir); err != nil {
		_ = os.RemoveAll(versionDir)
		return model.Plugin{}, err
	}

	pl := model.Plugin{
		Name: m.Name, Version: m.Version, Title: m.Title, Description: m.Description,
		Enabled: exists && prev.Enabled, Manifest: m,
	}
	if err := s.store.SavePlugin(ctx, pl, sum, p.UserID); err != nil {
		return model.Plugin{}, err
	}
	if pl.Enabled {
		if err := s.rt.Start(m); err != nil {
			_ = s.store.SetEnabled(ctx, m.Name, false)
			pl.Enabled = false
			s.record(ctx, p.UserID, "plugin.install", m.Name, map[string]any{"version": m.Version, "started": false})
			return pl, validate.Invalid("installed, but the plugin failed to start: " + err.Error())
		}
		pl.Running = true
	}
	s.record(ctx, p.UserID, "plugin.install", m.Name, map[string]any{"version": m.Version, "sha256": sum, "upgrade": exists})
	return pl, nil
}

// migrate applies <versionDir>/migrations/*.up.sql in file-name order. Each file runs in its own
// transaction and is recorded, so a file never runs twice.
func (s *Service) migrate(ctx context.Context, name, versionDir string) error {
	files, err := filepath.Glob(filepath.Join(versionDir, "migrations", "*.up.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := s.store.ApplyMigration(ctx, name, filepath.Base(f), string(b)); err != nil {
			return validate.Invalid(fmt.Sprintf("migration %s failed: %v", filepath.Base(f), err))
		}
	}
	return nil
}

func (s *Service) SetEnabled(ctx context.Context, p user.Principal, name string, enabled bool) (model.Plugin, error) {
	if err := acl.Require(ctx, p, permPluginManage); err != nil {
		return model.Plugin{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	pl, err := s.store.PluginByName(ctx, name)
	if err != nil {
		return model.Plugin{}, err
	}
	if enabled {
		if err := s.rt.Start(pl.Manifest); err != nil {
			return model.Plugin{}, validate.Invalid("the plugin failed to start: " + err.Error())
		}
	} else {
		s.rt.Stop(ctx, name)
	}
	if err := s.store.SetEnabled(ctx, name, enabled); err != nil {
		return model.Plugin{}, err
	}
	pl.Enabled, pl.Running = enabled, enabled
	s.record(ctx, p.UserID, map[bool]string{true: "plugin.enable", false: "plugin.disable"}[enabled], name, nil)
	return pl, nil
}

// Uninstall stops the plugin, removes its row, permissions and program files. Its database tables
// and the folder <dir>/_data/<name> are kept on purpose: removing data is a decision for a person.
func (s *Service) Uninstall(ctx context.Context, p user.Principal, name string) error {
	if err := acl.Require(ctx, p, permPluginManage); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.store.PluginByName(ctx, name); err != nil {
		return err
	}
	s.rt.Stop(ctx, name)
	if err := s.store.DeletePlugin(ctx, name); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(s.dir, name)); err != nil {
		slog.Warn("plugin files could not be removed", "plugin", name, "err", err)
	}
	s.record(ctx, p.UserID, "plugin.uninstall", name, nil)
	return nil
}

// ---------------------------------------------------------------- for every signed-in user

// ActivePlugin is what the admin frontend needs to load a plugin and show its menu.
type ActivePlugin struct {
	Name, Version, Title string
	UI                   *model.UI
	Menu                 []model.MenuItem
}

// Active lists the running plugins the caller may use, with the menu entries the caller may see.
func (s *Service) Active(_ context.Context, p user.Principal) []ActivePlugin {
	out := []ActivePlugin{}
	for _, m := range s.rt.Ready() {
		if m.AccessPermission != "" && !p.Can(m.AccessPermission) {
			continue
		}
		a := ActivePlugin{Name: m.Name, Version: m.Version, Title: m.Title, UI: m.UI, Menu: []model.MenuItem{}}
		for _, it := range m.Menu {
			if it.Permission == "" || p.Can(it.Permission) {
				a.Menu = append(a.Menu, it)
			}
		}
		out = append(out, a)
	}
	return out
}

// Forward passes an API call to the plugin. rest is the path after /plugins/<name>/.
// Core only enforces the plugin's access_permission; finer checks are the plugin's own job
// and it can read the caller's permissions from the identity headers.
func (s *Service) Forward(w http.ResponseWriter, r *http.Request, p user.Principal, name, rest, clientIP, requestID string) error {
	for _, m := range s.rt.Ready() {
		if m.Name == name && m.AccessPermission != "" {
			if err := acl.Require(r.Context(), p, m.AccessPermission); err != nil {
				return err
			}
		}
	}
	return s.rt.Forward(w, r, name, rest, Identity{
		UserID: p.UserID, Email: p.Email, Roles: p.Roles, Permissions: p.Permissions,
		ClientIP: clientIP, RequestID: requestID,
	})
}

// AssetDir returns the folder with the built frontend of a running plugin version, or
// constants.ErrNotFound. name and version are compared with what is installed, so a request
// cannot point anywhere else on disk.
func (s *Service) AssetDir(name, version string) (string, error) {
	for _, m := range s.rt.Ready() {
		if m.Name == name && m.Version == version && m.UI != nil {
			return filepath.Join(s.dir, m.Name, m.Version, "ui"), nil
		}
	}
	return "", constants.ErrNotFound
}

func sha256Hex(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
