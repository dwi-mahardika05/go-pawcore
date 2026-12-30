package core

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

type fakeStore struct {
	plugins    map[string]model.Plugin
	migrations []string
	perms      []string
}

func newFakeStore() *fakeStore { return &fakeStore{plugins: map[string]model.Plugin{}} }

func (f *fakeStore) ListPlugins(context.Context) ([]model.Plugin, error) {
	var out []model.Plugin
	for _, p := range f.plugins {
		out = append(out, p)
	}
	return out, nil
}
func (f *fakeStore) PluginByName(_ context.Context, n string) (model.Plugin, error) {
	if p, ok := f.plugins[n]; ok {
		return p, nil
	}
	return model.Plugin{}, constants.ErrNotFound
}
func (f *fakeStore) SavePlugin(_ context.Context, p model.Plugin, _, _ string) error {
	f.plugins[p.Name] = p
	for _, x := range p.Manifest.Permissions {
		f.perms = append(f.perms, x.Code)
	}
	return nil
}
func (f *fakeStore) SetPublic(context.Context, string, bool) error { return nil }
func (f *fakeStore) SetEnabled(_ context.Context, n string, on bool) error {
	p := f.plugins[n]
	p.Enabled = on
	f.plugins[n] = p
	return nil
}
func (f *fakeStore) DeletePlugin(_ context.Context, n string) error { delete(f.plugins, n); return nil }
func (f *fakeStore) ApplyMigration(_ context.Context, plugin, file, _ string) error {
	key := plugin + "/" + file
	for _, m := range f.migrations {
		if m == key {
			return nil
		}
	}
	f.migrations = append(f.migrations, key)
	return nil
}

type nopAudit struct{}

func (nopAudit) Record(context.Context, string, string, string, string, map[string]any) {}

// pluginZip packs <dir>/echo/1.0.0 (made by buildEcho) plus a manifest and a migration.
func pluginZip(t *testing.T, root, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, body []byte, mode fs.FileMode) {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		must(t, err)
		_, _ = w.Write(body)
	}
	add("manifest.json", []byte(`{"name":"echo","version":"`+version+`","title":"Echo",
		"permissions":[{"code":"echo:read","description":"read"}],"access_permission":"echo:read",
		"menu":[{"label":"Echo","path":"/","permission":"echo:read"}],"ui":{"entry":"entry.js"}}`), 0o644)
	add("migrations/002_more.up.sql", []byte("SELECT 2;"), 0o644)
	add("migrations/001_init.up.sql", []byte("SELECT 1;"), 0o644)
	add("migrations/001_init.down.sql", []byte("SELECT 0;"), 0o644) // never run automatically
	add("ui/entry.js", []byte("console.log(1)"), 0o644)
	bin, err := os.ReadFile(binaryPath(filepath.Join(root, "echo", "1.0.0")))
	must(t, err)
	add(filepath.ToSlash(binaryPath("")), bin, 0o755) // "bin/<os>-<arch>/plugin"
	must(t, zw.Close())
	return buf.Bytes()
}

func TestInstallEnableUninstall(t *testing.T) {
	built := t.TempDir()
	buildEcho(t, built)

	dir := t.TempDir()
	store := newFakeStore()
	rt := NewRuntime(RuntimeConfig{PluginDir: dir, RunDir: shortTempDir(t), StartTimeout: 10 * time.Second})
	svc := NewService(store, nopAudit{}, rt)
	t.Cleanup(func() { _ = svc.Close(context.Background()) })

	admin := user.Principal{UserID: "admin", Permissions: []string{"plugin:manage"}}
	nobody := user.Principal{UserID: "nobody"}
	ctx := context.Background()
	data := pluginZip(t, built, "1.0.0")

	if _, err := svc.Install(ctx, nobody, bytes.NewReader(data), int64(len(data)), ""); !errors.Is(err, constants.ErrForbidden) {
		t.Fatalf("install without plugin:manage: want ErrForbidden, got %v", err)
	}
	if _, err := svc.Install(ctx, admin, bytes.NewReader(data), int64(len(data)), strings.Repeat("0", 64)); !errors.Is(err, constants.ErrInvalid) {
		t.Fatalf("wrong checksum must be rejected, got %v", err)
	}

	pl, err := svc.Install(ctx, admin, bytes.NewReader(data), int64(len(data)), "")
	must(t, err)
	if pl.Enabled || rt.Running("echo") {
		t.Fatal("a new plugin must stay disabled until an administrator enables it")
	}
	if got := strings.Join(store.migrations, ","); got != "echo/001_init.up.sql,echo/002_more.up.sql" {
		t.Fatalf("migrations must run in name order and skip .down.sql, got %s", got)
	}
	if len(store.perms) != 1 || store.perms[0] != "echo:read" {
		t.Fatalf("manifest permissions not registered: %v", store.perms)
	}
	if _, err := svc.Install(ctx, admin, bytes.NewReader(data), int64(len(data)), ""); !errors.Is(err, constants.ErrInvalid) {
		t.Fatalf("installing the same version twice must fail, got %v", err)
	}

	// Menu and access depend on the caller's permissions.
	if _, err := svc.SetEnabled(ctx, admin, "echo", true); err != nil {
		t.Fatal(err)
	}
	if n := len(svc.Active(ctx, nobody)); n != 0 {
		t.Errorf("a user without echo:read must not see the plugin, got %d", n)
	}
	reader := user.Principal{UserID: "r", Permissions: []string{"echo:read"}}
	act := svc.Active(ctx, reader)
	if len(act) != 1 || len(act[0].Menu) != 1 {
		t.Fatalf("a user with echo:read must see the plugin and its menu: %+v", act)
	}
	if d, err := svc.AssetDir("echo", "1.0.0"); err != nil || !strings.HasSuffix(d, filepath.Join("echo", "1.0.0", "ui")) {
		t.Errorf("AssetDir: %q %v", d, err)
	}
	if _, err := svc.AssetDir("echo", "../../etc"); !errors.Is(err, constants.ErrNotFound) {
		t.Errorf("AssetDir must only serve installed versions, got %v", err)
	}

	if _, err := svc.SetEnabled(ctx, admin, "echo", false); err != nil || rt.Running("echo") {
		t.Fatalf("disable: %v running=%v", err, rt.Running("echo"))
	}
	must(t, svc.Uninstall(ctx, admin, "echo"))
	if _, err := os.Stat(filepath.Join(dir, "echo")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("program files must be removed on uninstall")
	}
}
